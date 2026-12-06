package httpserver

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const pricePerKg int64 = 80000
const quoteLifetime = 24 * time.Hour
const checkoutUnavailable = "Pemesanan online sementara tidak tersedia. Kunjungi toko Narita di Moro."
const invalidVariant = "Varian produk tidak valid. Pilih varian dari daftar produk."

type cartLine struct {
	product
	Kg, Amount, Available int64
	Quantity              string
	Entered               bool
}

type cart struct {
	Lines         []cartLine
	Weight, Total int64
	Query, Error  string
}

func readCart(values url.Values, controls ...string) cart {
	var c cart
	selected := make(url.Values)
	for _, p := range products {
		line := cartLine{product: p, Quantity: "0"}
		if entries := values[p.Key]; len(entries) != 0 {
			line.Quantity = entries[0]
			line.Entered = len(entries) > 1 || (line.Quantity != "" && line.Quantity != "0")
			if len(entries) != 1 {
				c.Error = "Masukkan jumlah kilogram bulat, minimal 0."
			} else if entries[0] != "" {
				kg, err := strconv.ParseUint(entries[0], 10, 32)
				if err != nil {
					c.Error = "Masukkan jumlah kilogram bulat, minimal 0."
				} else {
					line.Kg = int64(kg)
				}
			}
		}
		if line.Kg > 0 {
			selected.Set(p.Key, strconv.FormatInt(line.Kg, 10))
			line.Amount = line.Kg * pricePerKg
			c.Weight += line.Kg
			c.Total += line.Amount
		}
		c.Lines = append(c.Lines, line)
	}
	c.Query = selected.Encode()
	if !validQuantityFields(values, controls...) {
		c.Error = invalidVariant
	}
	return c
}

func (c cart) link(path string) string {
	if c.Query == "" {
		return path
	}
	return path + "?" + c.Query
}

type checkoutPage struct {
	Cart               cart
	Quote              deliveryQuote
	Delivery           deliveryOptions
	Step, Title, Error string
	Ready, SignedIn    bool
	PaymentLabel       string
	Google             loginView
}

// PickerStepURL keeps all other variants when a shopper adjusts a line without JavaScript.
func (p checkoutPage) PickerStepURL(key string, kg int64) string {
	values, _ := url.ParseQuery(p.Cart.Query)
	if kg == 0 {
		values.Del(key)
	} else {
		values.Set(key, strconv.FormatInt(kg, 10))
	}
	path := "/pesan"
	if p.Step == "cart" {
		path += "/keranjang"
	}
	return (&url.URL{Path: path, RawQuery: values.Encode(), Fragment: "product-" + key}).String()
}

type quantityControl struct {
	cartLine
	MinusURL, PlusURL, PlusFiveURL string
}

func (p checkoutPage) QuantityControl(line cartLine) quantityControl {
	return quantityControl{
		cartLine:    line,
		MinusURL:    p.PickerStepURL(line.Key, line.Less()),
		PlusURL:     p.PickerStepURL(line.Key, line.More(1)),
		PlusFiveURL: p.PickerStepURL(line.Key, line.More(5)),
	}
}

func (line cartLine) Less() int64           { return max(line.Kg-1, 0) }
func (line cartLine) More(step int64) int64 { return min(line.Kg+step, 4294967295) }

func (p checkoutPage) PickerURL() string { return p.Cart.link("/pesan") }
func (p checkoutPage) CartURL() string   { return p.Cart.link("/pesan/keranjang") }
func (p checkoutPage) DeliveryURL() string {
	if p.Step == "quote" {
		return "/checkout/quotes/" + url.PathEscape(p.Quote.ID) + "?ubah=1"
	}
	return p.Cart.link("/pesan/checkout")
}
func (p checkoutPage) LoginURL() string {
	if p.Cart.Weight == 0 || p.Cart.Error != "" {
		return "/masuk"
	}
	next := p.Cart.link("/pesan/checkout")
	if p.Step == "quote" && p.Quote.ID != "" {
		next = "/checkout/quotes/" + url.PathEscape(p.Quote.ID)
	}
	return "/masuk?" + url.Values{"next": {next}}.Encode()
}
func (p checkoutPage) RegisterURL() string {
	return "/masuk?" + url.Values{"mode": {"register"}, "next": {p.Cart.link("/pesan/checkout")}}.Encode()
}

func (p checkoutPage) UnitPrice() int64 { return pricePerKg }

type shopperCheckout struct {
	store        *sqlite.Store
	views        *template.Template
	ready        bool
	paymentLabel string
	auth         *authHTTP
}

func checkoutKey() (string, error) {
	var nonce [16]byte
	_, err := rand.Read(nonce[:])
	return hex.EncodeToString(nonce[:]), err
}

func registerCheckout(mux *http.ServeMux, store *sqlite.Store, views *template.Template, ready bool, paymentLabel string, auth *authHTTP) {
	c := shopperCheckout{store: store, views: views, ready: ready, paymentLabel: paymentLabel, auth: auth}
	for _, path := range []string{"/pesan", "/pesan/keranjang", "/pesan/checkout", "/checkout"} {
		mux.HandleFunc("GET "+path, c.get)
	}
	mux.HandleFunc("POST /checkout/quotes", c.createQuote)
	mux.HandleFunc("GET /checkout/quotes/{key}", c.showQuote)
	mux.HandleFunc("POST /checkout/quotes/{key}/reserve", c.reserve)
}

func (c shopperCheckout) render(w http.ResponseWriter, status int, p checkoutPage) {
	p.Ready, p.PaymentLabel = c.ready, c.paymentLabel
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status >= 400 {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := c.views.ExecuteTemplate(w, "checkout-page", p); err != nil {
		log.Printf("checkout template: %v", err)
	}
}

func (c shopperCheckout) get(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	account, _, signedIn := currentAccount(c.store, r)
	p := checkoutPage{Cart: readCart(query, "lang", "lanjut"), SignedIn: signedIn}
	if err != nil {
		p.Cart.Error = "Jumlah produk tidak valid."
	}
	status := http.StatusOK
	if p.Cart.Error != "" {
		status, p.Error = http.StatusBadRequest, p.Cart.Error
	}

	switch {
	case r.URL.Path == "/pesan/checkout", r.URL.Path == "/checkout" && p.Cart.Weight > 0:
		p.Step, p.Title = "delivery", "Cara menerima pesanan"
		if p.Cart.Weight == 0 && p.Error == "" {
			status, p.Error = http.StatusBadRequest, "Pilih minimal 1 kg untuk melanjutkan."
		}
		if c.ready && p.Error == "" && signedIn {
			p.Delivery, err = optionsFor(r.Context(), c.store, account, p.Cart.Weight)
			if err != nil {
				http.Error(w, "Pilihan pengiriman belum tersedia.", http.StatusInternalServerError)
				return
			}
			p.Quote.ID, err = checkoutKey()
			if err != nil {
				http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
				return
			}
			p.Quote.Method = "pickup"
		}
		if !signedIn && p.Error == "" {
			p.Google = loginView{Next: p.DeliveryURL(), GoogleReady: c.auth.googleAvailable(r), GoogleAction: checkoutGooglePath, GoogleIntent: "register"}
			if p.Google.GoogleReady {
				p.Google.FormToken, err = authFormToken(w, r, checkoutGoogleCookie, "/")
				if err != nil {
					authUnavailable(w)
					return
				}
			} else {
				p.Google.GoogleLoginURL = c.auth.alternateGoogleLogin(p.Google.Next, "")
			}
		}
	case r.URL.Path == "/pesan/keranjang":
		p.Step, p.Title = "cart", "Keranjang"
		if p.Error == "" && p.Cart.Weight > 0 && query.Get("lanjut") == "1" {
			redirectPage(w, r, p.DeliveryURL())
			return
		}
	default:
		// The installed GTA health check expects 200 from /checkout without a cart.
		p.Step, p.Title = "shop", "Pesan Kerupuk Atom"
	}
	if c.ready && (p.Step == "shop" || p.Step == "cart") {
		if err := c.readStock(r, &p.Cart); err != nil {
			http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
			return
		}
	}
	c.render(w, status, p)
}

func (c shopperCheckout) readStock(r *http.Request, basket *cart) error {
	rows, err := c.store.QueryContext(r.Context(), "SELECT variant,kg FROM online_stock")
	if err != nil {
		return err
	}
	defer rows.Close()
	available := make(map[string]int64)
	for rows.Next() {
		var key string
		var kg int64
		if err := rows.Scan(&key, &kg); err != nil {
			return err
		}
		available[key] = kg
	}
	for i := range basket.Lines {
		basket.Lines[i].Available = available[basket.Lines[i].Key]
	}
	return rows.Err()
}

func (c shopperCheckout) createQuote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	if !c.ready {
		http.Error(w, checkoutUnavailable, http.StatusServiceUnavailable)
		return
	}
	account, _, signedIn := currentAccount(c.store, r)
	if !signedIn {
		http.Error(w, "Masuk sebelum memesan.", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil || r.URL.RawQuery != "" {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return
	}
	// The server calculates totals even if a client supplies one.
	basket := readCart(r.PostForm, "key", "method", "address", "contact_phone", "total")
	options, err := optionsFor(r.Context(), c.store, account, basket.Weight)
	if err != nil {
		http.Error(w, "Pilihan pengiriman belum tersedia.", http.StatusInternalServerError)
		return
	}
	key := r.PostForm.Get("key")
	if decoded, err := hex.DecodeString(key); err != nil || len(decoded) != 16 {
		http.Error(w, "Buka kembali pilihan pengiriman sebelum melanjutkan.", http.StatusBadRequest)
		return
	}
	method, address := r.PostForm.Get("method"), r.PostForm.Get("address")
	rawPhone := strings.TrimSpace(r.PostForm.Get("contact_phone"))
	q, err := newQuote(basket, options, method, address)
	q.ID = key
	if err == nil && options.NeedsContact && rawPhone != "" {
		q.ContactPhone = normalizedPhone(rawPhone)
		if q.ContactPhone == "" {
			err = errors.New("Masukkan nomor WhatsApp yang benar untuk pemberitahuan pesanan.")
		}
	}
	if err != nil {
		q.Address, q.ContactPhone = address, rawPhone
		c.render(w, http.StatusBadRequest, checkoutPage{Cart: basket, SignedIn: true, Delivery: options,
			Quote: q, Step: "delivery", Title: "Cara menerima pesanan", Error: err.Error()})
		return
	}
	// Each rendered delivery form can create only one quote, even across retries.
	now := time.Now()
	result, err := c.store.ExecContext(r.Context(), `INSERT INTO delivery_quotes
		(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone)
		VALUES(?,?,?,?,?,?,?,?,?,NULLIF(?,''))
		ON CONFLICT(id) DO UPDATE SET id=excluded.id
		WHERE delivery_quotes.account_id=excluded.account_id AND delivery_quotes.cart=excluded.cart
		  AND delivery_quotes.method=excluded.method AND delivery_quotes.address=excluded.address
		  AND delivery_quotes.contact_phone IS excluded.contact_phone AND delivery_quotes.created_at>=?`,
		q.ID, account, basket.Query, q.Method, q.Address, basket.Total, q.ShippingFee, basket.Weight,
		now.Unix(), q.ContactPhone, now.Add(-quoteLifetime).Unix())
	if err != nil {
		log.Printf("checkout quote: %v", err)
		http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
		return
	}
	accepted, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
		return
	}
	if accepted == 0 {
		q.ID, err = checkoutKey()
		if err != nil {
			http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
			return
		}
		c.render(w, http.StatusConflict, checkoutPage{Cart: basket, SignedIn: true, Delivery: options,
			Quote: q, Step: "delivery", Title: "Cara menerima pesanan",
			Error: "Formulir lama sudah digunakan. Periksa perubahan lalu pilih Tinjau pesanan lagi."})
		return
	}
	redirectPage(w, r, "/checkout/quotes/"+q.ID)
}

func (c shopperCheckout) showQuote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	queryValues, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !hasOnlyFields(queryValues, "ubah", "lang") {
		http.Error(w, invalidVariant, http.StatusBadRequest)
		return
	}
	account, _, signedIn := currentAccount(c.store, r)
	if !signedIn {
		loginRedirect(w, r, r.URL.RequestURI(), "")
		return
	}
	var q deliveryQuote
	var query string
	var subtotal int64
	err = c.store.QueryRowContext(r.Context(), `SELECT id,cart,method,address,subtotal,shipping_fee,COALESCE(contact_phone,(SELECT phone FROM accounts WHERE id=delivery_quotes.account_id),'')
		FROM delivery_quotes WHERE id=? AND account_id=? AND created_at>=?`, r.PathValue("key"), account,
		time.Now().Add(-quoteLifetime).Unix()).Scan(&q.ID, &query, &q.Method, &q.Address, &subtotal, &q.ShippingFee, &q.ContactPhone)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Rincian belum tersedia.", http.StatusInternalServerError)
		return
	}
	values, err := url.ParseQuery(query)
	basket := readCart(values)
	if err != nil || basket.Error != "" || basket.Total != subtotal {
		http.Error(w, "Rincian tidak valid. Buka kembali keranjang.", http.StatusConflict)
		return
	}
	q.Total = subtotal + q.ShippingFee
	if queryValues.Get("ubah") == "1" {
		var options deliveryOptions
		if c.ready {
			options, err = optionsFor(r.Context(), c.store, account, basket.Weight)
			if err == nil {
				q.ID, err = checkoutKey()
			}
			if err != nil {
				http.Error(w, "Pilihan pengiriman belum tersedia.", http.StatusInternalServerError)
				return
			}
		}
		c.render(w, http.StatusOK, checkoutPage{Cart: basket, Quote: q, Delivery: options, SignedIn: true,
			Step: "delivery", Title: "Cara menerima pesanan"})
		return
	}
	c.render(w, http.StatusOK, checkoutPage{Cart: basket, Quote: q, SignedIn: true, Step: "quote", Title: "Periksa pesanan"})
}

func (c shopperCheckout) reserve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	account, _, signedIn := currentAccount(c.store, r)
	if !signedIn {
		http.Error(w, "Masuk sebelum memesan.", http.StatusUnauthorized)
		return
	}
	if !c.ready {
		http.Error(w, checkoutUnavailable, http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil || len(r.Form) != 0 {
		http.Error(w, invalidVariant, http.StatusBadRequest)
		return
	}
	id, err := reserveQuote(r.Context(), c.store, account, r.PathValue("key"), time.Now().Unix())
	var shortage *shortStock
	switch {
	case errors.As(err, &shortage):
		p := checkoutPage{Cart: shortage.Cart, SignedIn: true, Step: "cart", Title: "Keranjang",
			Error: "Stok tidak cukup untuk " + strings.Join(shortage.Names, ", ") + ". Ubah jumlah dan coba lagi."}
		if err := c.readStock(r, &p.Cart); err != nil {
			http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
			return
		}
		c.render(w, http.StatusConflict, p)
	case errors.Is(err, sql.ErrNoRows):
		pageNotFound(w)
	case err != nil:
		log.Printf("checkout reservation: %v", err)
		http.Error(w, "Stok belum dapat disisihkan.", http.StatusInternalServerError)
	default:
		redirectPage(w, r, fmt.Sprintf("/orders/%d", id))
	}
}
