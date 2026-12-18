package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type iosOrderAPI struct {
	checkout *shopperCheckout
	payments *dokuPayments
}

func registerIOSOrders(mux *http.ServeMux, store *sqlite.Store, payments *dokuPayments, analytics *storeAnalytics) {
	api := iosOrderAPI{
		checkout: &shopperCheckout{store: store, ready: payments != nil && payments.ready, analytics: analytics},
		payments: payments,
	}
	for path, handler := range map[string]http.HandlerFunc{
		"GET /api/v1/cart": api.cart, "PUT /api/v1/cart": api.cart,
		"POST /api/v1/cart/repeat":     api.repeatCart,
		"POST /api/v1/checkout/quotes": api.quote, "POST /api/v1/checkout/quotes/{key}/reserve": api.reserve,
		"GET /api/v1/orders": api.list, "GET /api/v1/orders/{id}": api.receipt,
		"GET /api/v1/orders/{id}/resolution": api.resolution, "POST /api/v1/orders/{id}/resolution": api.resolution,
		"POST /api/v1/orders/{id}/pay": api.pay, "POST /api/v1/orders/{id}/check-payment": api.checkPayment,
	} {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			handler(w, r)
		})
	}
}

type iosCartItem struct {
	Variant   string `json:"variant"`
	Quantity  int64  `json:"quantity"`
	PackGrams int64  `json:"pack_grams"`
}

type iosCart struct {
	Items []iosCartItem `json:"items"`
}

func iosReadCart(items []iosCartItem) cart {
	values := url.Values{}
	for _, item := range items {
		key := catalog.StorageKey(item.Variant)
		if !catalog.ValidStorageKey(key) || item.Quantity <= 0 ||
			(item.PackGrams != catalog.Pack500g && item.PackGrams != catalog.Pack1Kg) {
			return cart{Error: invalidVariant}
		}
		packKey := catalog.PackKey(key, item.PackGrams)
		if values.Has(packKey) {
			return cart{Error: invalidVariant}
		}
		values.Set(packKey, strconv.FormatInt(item.Quantity, 10))
	}
	return readCart(values)
}

func iosCartFromBasket(c cart) iosCart {
	items := make([]iosCartItem, 0, len(c.Lines))
	for _, line := range c.Lines {
		if line.Qty != 0 {
			items = append(items, iosCartItem{line.Key, line.Qty, line.PackGrams})
		}
	}
	return iosCart{items}
}

func iosOrderJSON(w http.ResponseWriter, status int, v any) {
	writeJSON(w, status, "id", v)
}

func iosOrderError(w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	type problem struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"field_errors,omitempty"`
	}
	iosOrderJSON(w, status, struct {
		Error problem `json:"error"`
	}{problem{code, message, fields}})
}

func iosOrderFault(w http.ResponseWriter, err error) {
	log.Printf("iOS orders: %v", err)
	iosOrderError(w, http.StatusInternalServerError, "unavailable", "Pesanan belum tersedia. Coba lagi.", nil)
}

func iosOrderInput(w http.ResponseWriter, r *http.Request, v any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	decoder.DisallowUnknownFields()
	err := decoder.Decode(v)
	if err == nil && errors.Is(decoder.Decode(new(any)), io.EOF) {
		return true
	}
	iosOrderError(w, http.StatusBadRequest, "invalid_request", "Data pesanan tidak valid.", nil)
	return false
}

func iosOrderToken(value string, size int) bool {
	if len(value) != size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// Native order routes accept Bearer sessions only. A failed session must not
// silently downgrade to a guest checkout or allow access to a saved cart.
func (a iosOrderAPI) buyer(w http.ResponseWriter, r *http.Request, requireAccount bool) (checkoutBuyer, bool) {
	var b checkoutBuyer
	if auth := r.Header.Get("Authorization"); auth != "" {
		scheme, raw, _ := strings.Cut(auth, " ")
		if strings.EqualFold(scheme, "Bearer") && iosOrderToken(raw, 32) {
			err := a.checkout.store.QueryRowContext(r.Context(),
				"SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>?", hash(raw), time.Now().Unix()).Scan(&b.account)
			if err == nil {
				return b, true
			}
			if !errors.Is(err, sql.ErrNoRows) {
				iosOrderFault(w, err)
				return b, false
			}
		}
	} else if !requireAccount {
		return b, true
	}
	iosOrderError(w, http.StatusUnauthorized, "unauthorized", "Masuk kembali untuk melanjutkan.", nil)
	return b, false
}

// repeatCart previews whole varieties without saving a cart, exposing stock
// counts or reserving inventory. Checkout rechecks stock before committing.
func (a iosOrderAPI) repeatCart(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.buyer(w, r, false); !ok {
		return
	}
	var input struct {
		Current []iosCartItem `json:"current"`
		Add     []iosCartItem `json:"add"`
	}
	if !iosOrderInput(w, r, &input) {
		return
	}
	current, add := iosReadCart(input.Current), iosReadCart(input.Add)
	if input.Current == nil || current.Error != "" || add.Error != "" || !add.HasWeight() {
		iosOrderError(w, http.StatusBadRequest, "invalid_cart", invalidVariant, nil)
		return
	}
	if err := a.checkout.readStock(r, &add); err != nil {
		iosOrderFault(w, err)
		return
	}
	allowed := []string{}
	for _, v := range add.Varieties() {
		if v.VarietyRequestedGrams > 0 && v.VarietyRequestedGrams+current.VarietyGrams(v.Key) <= v.AvailableGrams &&
			v.Pack500g.Qty+current.LineFor(v.Key, catalog.Pack500g).Qty <= 4294967295 &&
			v.Pack1Kg.Qty+current.LineFor(v.Key, catalog.Pack1Kg).Qty <= 4294967295 {
			allowed = append(allowed, v.Key)
		}
	}
	iosOrderJSON(w, http.StatusOK, map[string]any{"allowed": allowed})
}

func (a iosOrderAPI) cart(w http.ResponseWriter, r *http.Request) {
	b, ok := a.buyer(w, r, true)
	if !ok {
		return
	}
	ctx := r.Context()
	store := a.checkout.store
	if r.Method == http.MethodGet {
		basket, _, err := savedCart(ctx, store, b.cartOwner())
		if err != nil {
			iosOrderFault(w, err)
			return
		}
		iosOrderJSON(w, http.StatusOK, iosCartFromBasket(basket))
		return
	}
	var input iosCart
	if !iosOrderInput(w, r, &input) {
		return
	}
	basket := iosReadCart(input.Items)
	if input.Items == nil || basket.Error != "" {
		iosOrderError(w, http.StatusBadRequest, "invalid_cart", invalidVariant, nil)
		return
	}
	var err error
	if !basket.HasWeight() {
		_, err = store.ExecContext(ctx, "DELETE FROM saved_carts WHERE owner=?", b.cartOwner())
	} else {
		_, err = store.ExecContext(ctx, `INSERT INTO saved_carts(owner,cart) VALUES(?,?)
			ON CONFLICT(owner) DO UPDATE SET cart=excluded.cart,skipped_by=NULL`, b.cartOwner(), basket.storedQuery())
	}
	if err != nil {
		iosOrderFault(w, err)
		return
	}
	iosOrderJSON(w, http.StatusOK, iosCartFromBasket(basket))
}

type iosQuoteInput struct {
	iosCart
	DeliveryMethod string `json:"delivery_method"`
	RecipientName  string `json:"recipient_name"`
	WhatsApp       string `json:"whatsapp"`
	Province       string `json:"province"`
	City           string `json:"city"`
	PostalCode     string `json:"postal_code"`
	Address        string `json:"address"`
}

type iosQuoteResponse struct {
	Items          []iosOrderItem `json:"items,omitempty"`
	Key            string         `json:"quote_key"`
	Subtotal       int64          `json:"subtotal"`
	ShippingFee    int64          `json:"shipping_fee"`
	Total          int64          `json:"total"`
	PaymentMethods []string       `json:"payment_methods"`
	GuestToken     string         `json:"guest_token,omitempty"`
}

func (a iosOrderAPI) quote(w http.ResponseWriter, r *http.Request) {
	b, ok := a.buyer(w, r, false)
	if !ok {
		return
	}
	var input iosQuoteInput
	if !iosOrderInput(w, r, &input) {
		return
	}
	basket := iosReadCart(input.Items)
	if basket.Error != "" || !basket.HasWeight() {
		iosOrderError(w, http.StatusBadRequest, "invalid_cart", "Periksa kembali jumlah pesanan.", nil)
		return
	}
	method, payment := input.DeliveryMethod, payOnline
	payments := []string{"doku"}
	switch method {
	case "moro_pickup":
		method, payment = "pickup", payAtPickup
		payments = []string{"pay_at_store"}
		if a.checkout.ready {
			payments = append(payments, "doku")
		}
	case "kantor_pos", "batam", "karimun", "tanjung_batu":
		if !a.checkout.ready {
			iosOrderError(w, http.StatusServiceUnavailable, "payment_unavailable", "Pembayaran online sementara tidak tersedia.", nil)
			return
		}
	default:
		iosOrderError(w, http.StatusBadRequest, "invalid_delivery", "Pilih cara menerima pesanan yang tersedia.", nil)
		return
	}
	q, err := quoteWithContact(basket, method, strings.TrimSpace(input.Province), input.City, input.PostalCode,
		input.Address, payment, input.RecipientName, input.WhatsApp, false, a.checkout.ready)
	if err != nil {
		var fields map[string]string
		var field *deliveryError
		if errors.As(err, &field) {
			key := map[string]string{"delivery-method": "delivery_method", "guest-name": "recipient_name",
				"contact-phone": "whatsapp", "shipping-province": "province", "shipping-city": "city",
				"shipping-postal-code": "postal_code", "delivery-address": "address"}[field.field]
			if key != "" {
				fields = map[string]string{key: err.Error()}
			}
		}
		iosOrderError(w, http.StatusBadRequest, "invalid_quote", err.Error(), fields)
		return
	}
	if err = a.checkout.store.ExpireOrders(r.Context(), time.Now().Unix()); err != nil {
		iosOrderFault(w, err)
		return
	}
	if err = a.checkout.readStock(r, &basket); err != nil {
		iosOrderFault(w, err)
		return
	}
	for _, line := range basket.Lines {
		if line.IsShort() {
			iosOrderError(w, http.StatusConflict, "out_of_stock", "Stok tidak cukup untuk "+line.Name+". Ubah jumlah dan coba lagi.", nil)
			return
		}
	}
	guest := ""
	if b.account == 0 {
		guest, err = token()
		if err != nil {
			iosOrderFault(w, err)
			return
		}
		b.guest = hash(guest)
	}
	q.ID, err = checkoutKey()
	if err != nil {
		iosOrderFault(w, err)
		return
	}
	accepted, _, err := a.checkout.saveDeliveryQuote(r.Context(), b, basket, q)
	if err != nil {
		iosOrderFault(w, err)
		return
	}
	if !accepted {
		iosOrderError(w, http.StatusConflict, "quote_conflict", "Tinjau ulang pesanan sebelum melanjutkan.", nil)
		return
	}
	response := iosQuoteResponse{
		Key: q.ID, Subtotal: basket.Total, ShippingFee: q.ShippingFee, Total: q.Total,
		PaymentMethods: payments, GuestToken: guest,
	}
	if r.URL.Query().Get("include") == "items" {
		for _, line := range basket.Lines {
			if line.Qty > 0 {
				response.Items = append(response.Items, iosOrderItem{
					iosCartItem: iosCartItem{line.Key, line.Qty, line.PackGrams}, UnitPrice: line.UnitPrice,
				})
			}
		}
	}
	iosOrderJSON(w, http.StatusCreated, response)
}

func (a iosOrderAPI) reserve(w http.ResponseWriter, r *http.Request) {
	b, ok := a.buyer(w, r, false)
	if !ok {
		return
	}
	if b.account == 0 {
		raw := r.Header.Get("X-Guest-Token")
		if !iosOrderToken(raw, 32) {
			iosOrderError(w, http.StatusUnauthorized, "unauthorized", "Tinjau ulang pesanan sebelum melanjutkan.", nil)
			return
		}
		b.guest = hash(raw)
	}
	key := r.PathValue("key")
	if !iosOrderToken(key, 16) {
		iosOrderError(w, http.StatusNotFound, "quote_not_found", "Tinjauan pesanan tidak tersedia.", nil)
		return
	}
	var input struct {
		PaymentMethod string `json:"payment_method"`
	}
	if !iosOrderInput(w, r, &input) {
		return
	}
	var payment string
	switch input.PaymentMethod {
	case "pay_at_store":
		payment = payAtPickup
	case "doku":
		payment = payOnline
	default:
		iosOrderError(w, http.StatusBadRequest, "invalid_payment_method", "Pilih cara pembayaran yang tersedia.", nil)
		return
	}
	// The quote key is the reservation idempotency key. Retries with any client
	// Idempotency-Key header still refer to the same atomically reserved order.
	id, _, err := a.checkout.reserveOrder(r.Context(), b, key, payment)
	var shortage *sqlite.StockShortage
	switch {
	case errors.As(err, &shortage):
		iosOrderError(w, http.StatusConflict, "out_of_stock", "Stok tidak cukup. Ubah jumlah dan coba lagi.", nil)
	case errors.Is(err, errStaleDeliveryQuote), errors.Is(err, errInvalidQuote):
		iosOrderError(w, http.StatusConflict, "stale_quote", "Tinjau ulang pesanan sebelum melanjutkan.", nil)
	case errors.Is(err, errOnlinePaymentUnavailable):
		iosOrderError(w, http.StatusServiceUnavailable, "payment_unavailable", "Pembayaran online sementara tidak tersedia.", nil)
	case errors.Is(err, sqlite.ErrReservationPaymentConflict):
		// A different method cannot replace a committed order. Recover only
		// the receipt belonging to this buyer and this exact quote.
		orders, readErr := a.readOrders(r, "SELECT "+iosOrderColumns+" FROM orders o"+iosOrderJoins+
			" WHERE o.request_key=? AND (o.account_id=? OR o.guest_browser_hash=?) ORDER BY l.variant,l.pack_grams", key, b.accountValue(), b.guest)
		if readErr != nil {
			iosOrderFault(w, readErr)
			return
		}
		if len(orders) != 1 {
			iosOrderError(w, http.StatusConflict, "payment_method_conflict", "Periksa riwayat pesanan sebelum mencoba lagi.", nil)
			return
		}
		original := orders[0]
		if b.guest != nil {
			original.AccessToken = iosGuestOrderToken(original.ID, b.guest)
		}
		iosOrderJSON(w, http.StatusConflict, map[string]any{"error": map[string]any{
			"code": "payment_method_conflict", "message": "Pesanan sudah dibuat dengan cara pembayaran lain.",
			"quote_key": key, "order": original,
		}})
	case errors.Is(err, sqlite.ErrReservationPaymentMethod):
		iosOrderError(w, http.StatusBadRequest, "invalid_payment_method", "Pilih cara pembayaran yang tersedia.", nil)
	case errors.Is(err, sql.ErrNoRows):
		iosOrderError(w, http.StatusNotFound, "quote_not_found", "Tinjauan pesanan tidak tersedia.", nil)
	case err != nil:
		iosOrderFault(w, err)
	default:
		a.writeReceipt(w, r, b, id, b.guest != nil)
	}
}

func iosGuestOrderToken(id int64, guestHash []byte) string {
	mac := hmac.New(sha256.New, guestHash)
	_, _ = fmt.Fprintf(mac, "narita-ios-order:%d", id)
	return hex.EncodeToString(mac.Sum(nil))
}

func (a iosOrderAPI) orderBuyer(w http.ResponseWriter, r *http.Request) (checkoutBuyer, int64, bool) {
	b, ok := a.buyer(w, r, false)
	if !ok {
		return b, 0, false
	}
	id, err := bonID(r)
	if err != nil {
		iosOrderError(w, http.StatusNotFound, "order_not_found", "Pesanan tidak ditemukan.", nil)
		return b, 0, false
	}
	if b.account > 0 {
		return b, id, true
	}
	access := r.Header.Get("X-Order-Token")
	if !iosOrderToken(access, 32) {
		iosOrderError(w, http.StatusUnauthorized, "unauthorized", "Masuk kembali untuk melihat pesanan.", nil)
		return b, 0, false
	}
	err = a.checkout.store.QueryRowContext(r.Context(), "SELECT guest_browser_hash FROM orders WHERE id=? AND account_id IS NULL", id).Scan(&b.guest)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		iosOrderFault(w, err)
		return b, 0, false
	}
	if len(b.guest) == 0 || !hmac.Equal([]byte(access), []byte(iosGuestOrderToken(id, b.guest))) {
		iosOrderError(w, http.StatusNotFound, "order_not_found", "Pesanan tidak ditemukan.", nil)
		return b, 0, false
	}
	return b, id, true
}
