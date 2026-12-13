package httpserver

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

func (b checkoutBuyer) cartOwner() string {
	if b.account > 0 {
		return "a" + strconv.FormatInt(b.account, 10)
	}
	if b.guest != nil {
		return "g" + hex.EncodeToString(b.guest)
	}
	return ""
}

type repeatOrder struct {
	ID      int64
	Payable bool
	Cart    cart
}
type cartDB interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type orderBasketCache struct {
	owner, query string
	id           int64
}

func (c shopperCheckout) latestOrder(ctx context.Context, db cartDB, b checkoutBuyer, id int64) (o repeatOrder, status string, err error) {
	if !b.valid() {
		return
	}
	field, owner := "guest_browser_hash", any(b.guest)
	if b.account > 0 {
		field, owner = "account_id", b.account
	}
	var expires int64
	var held bool
	query := "SELECT id,status,expires_at,EXISTS(SELECT 1 FROM order_payment_holds WHERE order_id=orders.id) FROM orders WHERE " + field + "=?"
	args := []any{owner}
	if id != 0 {
		query += " AND id=?"
		args = append(args, id)
	}
	err = db.QueryRowContext(ctx, query+" ORDER BY created_at DESC,id DESC LIMIT 1", args...).Scan(&o.ID, &status, &expires, &held)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
		return
	}
	if err != nil {
		return
	}
	o.Payable = status == "pending" && !held && expires > time.Now().Unix()
	if cached := c.lastBasket.Load(); cached != nil && cached.owner == b.cartOwner() && cached.id == o.ID {
		values, _ := url.ParseQuery(cached.query)
		o.Cart = readCart(values)
		return
	}
	rows, e := db.QueryContext(ctx, "SELECT variant,pack_grams,quantity FROM order_lines WHERE order_id=?", o.ID)
	if e != nil {
		err = e
		return
	}
	defer rows.Close()
	items := url.Values{}
	for rows.Next() {
		var key, qty string
		var packGrams int64
		if err = rows.Scan(&key, &packGrams, &qty); err != nil {
			return
		}
		items.Set(catalog.PackKey(catalog.Slug(key), packGrams), qty)
	}
	o.Cart = readCart(items)
	err = rows.Err()
	if err == nil {
		c.lastBasket.Store(&orderBasketCache{b.cartOwner(), o.Cart.Query, o.ID})
	}
	return
}

func savedCart(ctx context.Context, db cartDB, owner string) (cart, int64, error) {
	var raw string
	var skipped int64
	err := db.QueryRowContext(ctx, "SELECT cart,COALESCE(skipped_by,0) FROM saved_carts WHERE owner=?", owner).Scan(&raw, &skipped)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return cart{}, 0, err
	}
	values, err := url.ParseQuery(raw)
	return readCart(values), skipped, err
}

func (c shopperCheckout) loadPicker(r *http.Request, p *checkoutPage, b checkoutBuyer, explicit bool) error {
	ctx := r.Context()
	saved, skipped, err := savedCart(ctx, c.store, b.cartOwner())
	if err != nil {
		return err
	}
	if p.Base == saved.Query {
		p.Base = ""
	}
	if !explicit {
		p.Cart = saved
	}
	p.ResumeGuest = b.account == 0 && skipped != 0 && saved.WeightGrams > 0
	if b.account > 0 && b.guest != nil {
		guest, skip, err := savedCart(ctx, c.store, (checkoutBuyer{guest: b.guest}).cartOwner())
		if err != nil {
			return err
		}
		if skip != b.account {
			p.GuestDraft = guest
		}
	}
	p.Last, _, err = c.latestOrder(ctx, c.store, b, 0)
	return err
}

func mergeCarts(a, b cart) (cart, error) {
	values := url.Values{}
	for i, line := range a.Lines {
		qty := line.Qty + b.Lines[i].Qty
		if qty > 4294967295 {
			return cart{}, fmt.Errorf("jumlah terlalu besar")
		}
		values.Set(line.CartKey, strconv.FormatInt(qty, 10))
	}
	return readCart(values), nil
}

func (c shopperCheckout) editCart(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "private, no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil {
		http.Error(w, "Jumlah tidak valid.", 400)
		return
	}
	b, _ := requestBuyer(c.store, r)
	if !b.valid() {
		secret, err := token()
		if err != nil {
			authUnavailable(w)
			return
		}
		writeCookie(w, r, guestCheckoutCookie, secret, int(guestCheckoutLifetime.Seconds()))
		b.guest = hash(secret)
	}
	owner := b.cartOwner()
	action := r.PostForm.Get("action")
	if r.PostForm.Get("account") != strconv.FormatInt(b.account, 10) {
		http.Error(w, "Akun berubah. Buka kembali Pesan.", 409)
		return
	}
	dest := "/pesan/keranjang"
	if r.PostForm.Get("step") == "shop" {
		dest = "/pesan"
	}
	tx, err := c.store.BeginTx(ctx, nil)
	if err != nil {
		authUnavailable(w)
		return
	}
	defer tx.Rollback()
	basket, _, err := savedCart(ctx, tx, owner)
	if err != nil {
		authUnavailable(w)
		return
	}
	if base := r.PostForm.Get("base"); base != "" && action != "import" && action != "skip" {
		v, e := url.ParseQuery(base)
		if e != nil {
			http.Error(w, invalidVariant, 400)
			return
		}
		basket = readCart(v)
		if basket.Error != "" {
			http.Error(w, invalidVariant, 400)
			return
		}
	}
	beforeQty := make(map[string]int64, len(basket.Lines))
	for _, line := range basket.Lines {
		beforeQty[line.CartKey] = line.Qty
	}
	variant, _, adjusting := strings.Cut(action, ":")
	if (adjusting && r.PostForm.Has(variant)) || action == "update" || action == "cart" || action == "delivery" {
		if r.PostForm.Has("original") && r.PostForm.Get("original") != basket.Query {
			http.Error(w, "Keranjang berubah. Muat ulang sebelum mengubah jumlah.", 409)
			return
		}
		basket = readCart(r.PostForm, "account", "step", "base", "action", "original")
		if basket.Error != "" {
			http.Error(w, basket.Error, 400)
			return
		}
	}
	switch action {
	case "update":
	case "cart", "delivery":
		dest = "/pesan/keranjang"
	case "repeat", "merge", "replace", "pay":
		id, e := strconv.ParseInt(r.PostForm.Get("order"), 10, 64)
		if e != nil || id <= 0 {
			pageNotFound(w)
			return
		}
		if err = sqlite.ReleaseExpiredOrders(ctx, tx, time.Now().Unix()); err != nil {
			authUnavailable(w)
			return
		}
		order, status, e := c.latestOrder(ctx, tx, b, id)
		if e != nil {
			authUnavailable(w)
			return
		}
		if order.ID == 0 {
			pageNotFound(w)
			return
		}
		if action == "pay" && status != "expired" {
			if tx.Commit() != nil {
				authUnavailable(w)
				return
			}
			redirectPage(w, r, fmt.Sprintf("/orders/%d", id))
			return
		}
		if (action == "repeat" || action == "pay") && basket.WeightGrams > 0 {
			if tx.Commit() != nil {
				authUnavailable(w)
				return
			}
			p := checkoutPage{Step: "shop", Title: "Pilih isi keranjang", Cart: basket, Choice: order, SignedIn: b.account > 0, Account: b.account}
			if action == "pay" {
				p.Notice = "Waktu pembayaran sudah habis."
			}
			c.render(w, 200, p)
			return
		}
		if (action == "merge" || action == "replace") && r.PostForm.Get("expected") != basket.Query {
			http.Error(w, "Keranjang berubah. Buka kembali Pesan.", 409)
			return
		}
		if action == "merge" {
			basket, err = mergeCarts(basket, order.Cart)
		} else {
			basket = order.Cart
		}
		dest = "/pesan/keranjang"
		if action == "pay" {
			dest += "?kedaluwarsa=1"
		}
	case "import", "skip":
		if b.account == 0 || b.guest == nil {
			pageNotFound(w)
			return
		}
		guestOwner := (checkoutBuyer{guest: b.guest}).cartOwner()
		guest, _, e := savedCart(ctx, tx, guestOwner)
		if e != nil {
			authUnavailable(w)
			return
		}
		if action == "skip" {
			_, err = tx.ExecContext(ctx, "UPDATE saved_carts SET skipped_by=? WHERE owner=?", b.account, guestOwner)
		} else if guest.WeightGrams > 0 {
			basket, err = mergeCarts(basket, guest)
			if err == nil {
				_, err = tx.ExecContext(ctx, "DELETE FROM saved_carts WHERE owner=?", guestOwner)
			}
		}
		if r.PostForm.Get("step") != "cart" {
			dest = "/pesan"
		}
	case "fresh":
		basket = readCart(nil)
	case "resume":
	default:
		key, op, ok := strings.Cut(action, ":")
		if !ok || !catalog.ValidCartKey(key) {
			http.Error(w, invalidVariant, 400)
			return
		}
		values, _ := url.ParseQuery(basket.Query)
		for _, line := range basket.Lines {
			if line.CartKey != key {
				continue
			}
			qty := line.Qty
			op, rawOffer, _ := strings.Cut(op, ":")
			switch op {
			case "1":
				qty = line.More(1)
			case "5":
				qty = line.More(5)
			case "-5":
				qty = max(qty-5, 0)
			case "-1":
				qty = line.Less()
			case "remove":
				qty = 0
			case "available":
				var availableGrams int64
				if e := tx.QueryRowContext(ctx, "SELECT grams FROM online_stock WHERE variant=?", catalog.StorageKey(line.Key)).Scan(&availableGrams); e != nil {
					authUnavailable(w)
					return
				}
				offeredGrams, e := strconv.ParseUint(rawOffer, 10, 63)
				if e != nil {
					http.Error(w, invalidVariant, 400)
					return
				}
				if availableGrams < int64(offeredGrams) {
					http.Error(w, "Stok berubah. Buka kembali keranjang.", 409)
					return
				}
				otherGrams := line.VarietyRequestedGrams - line.Grams
				usableGrams := max(int64(offeredGrams)-otherGrams, 0)
				qty = min(qty, usableGrams/line.PackGrams)
			default:
				http.Error(w, invalidVariant, 400)
				return
			}
			values.Set(key, strconv.FormatInt(qty, 10))
			anchor := line.Key
			if dest == "/pesan/keranjang" {
				anchor = line.CartKey
			}
			dest += "#product-" + anchor
		}
		basket = readCart(values)
	}
	if err != nil {
		http.Error(w, "Keranjang belum dapat disimpan.", 409)
		return
	}
	if basket.WeightGrams == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM saved_carts WHERE owner=?", owner)
	} else {
		_, err = tx.ExecContext(ctx, "INSERT INTO saved_carts(owner,cart) VALUES(?,?) ON CONFLICT(owner) DO UPDATE SET cart=excluded.cart,skipped_by=NULL", owner, basket.storedQuery())
	}
	if err != nil || tx.Commit() != nil {
		authUnavailable(w)
		return
	}
	addedValues := url.Values{}
	for _, line := range basket.Lines {
		if delta := line.Qty - beforeQty[line.CartKey]; delta > 0 {
			addedValues.Set(line.CartKey, strconv.FormatInt(delta, 10))
		}
	}
	if len(addedValues) > 0 {
		c.meta.addToCart(w, r, readCart(addedValues))
	}
	if (action == "repeat" || action == "merge" || action == "replace" || action == "import") && basket.WeightGrams > 0 {
		c.analytics.addToCart(r, basket)
	}
	if action == "delivery" && basket.WeightGrams > 0 {
		dest = basket.link("/pesan/checkout")
		if err := c.readStock(r, &basket); err != nil {
			authUnavailable(w)
			return
		}
		for _, line := range basket.Lines {
			if line.IsShort() {
				dest = "/pesan/keranjang"
				break
			}
		}
	}
	if r.Header.Get("HX-Request") == "true" {
		dest, _, _ = strings.Cut(dest, "#")
	}
	redirectPage(w, r, dest)
}
