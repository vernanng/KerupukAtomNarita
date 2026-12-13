package httpserver

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const pricePerKg int64 = 80000
const quoteLifetime = 24 * time.Hour
const invalidVariant = "Varian produk tidak valid. Pilih varian dari daftar produk."

var errStaleDeliveryQuote = errors.New("delivery quote no longer valid")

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
		if entries := quantityValues(values, p); len(entries) != 0 {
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

func (c cart) storedQuery() string {
	selected := make(url.Values)
	for _, line := range c.Lines {
		if line.Kg > 0 {
			selected.Set(catalog.StorageKey(line.Key), strconv.FormatInt(line.Kg, 10))
		}
	}
	return selected.Encode()
}

type checkoutPage struct {
	Account            int64
	Last, Choice       repeatOrder
	GuestDraft         cart
	Base, Notice       string
	EditPath           string
	ResumeGuest, Short bool

	Cart               cart
	Quote              deliveryQuote
	Delivery           deliveryOptions
	Step, Title, Error string
	ErrorField         string
	Ready, SignedIn    bool
	Google             loginView
	SEO                seoMeta
}

func (line cartLine) CanAddOne() bool  { return line.Kg < 4294967295 && line.Available-line.Kg >= 1 }
func (line cartLine) CanAddFive() bool { return line.Kg <= 4294967295-5 && line.Available-line.Kg >= 5 }

func (line cartLine) Less() int64           { return max(line.Kg-1, 0) }
func (line cartLine) More(step int64) int64 { return min(line.Kg+step, 4294967295) }
func (line cartLine) AvailablePrice() int64 { return line.Available * pricePerKg }
func (p checkoutPage) LosesBatam(line cartLine) bool {
	return p.Cart.Weight%20 == 0 && (p.Cart.Weight-line.Kg+line.Available)%20 != 0
}
func (p checkoutPage) PickerURL() string { return p.Cart.link("/pesan") }
func (p checkoutPage) CartURL() string   { return p.Cart.link("/pesan/keranjang") }
func (p checkoutPage) DeliveryURL() string {
	if p.Step == "quote" {
		return "/checkout/quotes/" + url.PathEscape(p.Quote.ID) + "?ubah=1"
	}
	return p.Cart.link("/pesan/checkout")
}
func (p checkoutPage) ReturnPath() string {
	if p.EditPath != "" {
		return p.EditPath
	}
	if p.Cart.Error != "" {
		return "/pesan"
	}
	switch p.Step {
	case "cart":
		return p.CartURL()
	case "quote":
		return "/checkout/quotes/" + url.PathEscape(p.Quote.ID)
	case "delivery":
		if p.Cart.Weight > 0 {
			return p.DeliveryURL()
		}
	}
	return p.PickerURL()
}

func (p checkoutPage) UnitPrice() int64 { return pricePerKg }

type shopperCheckout struct {
	analytics    *storeAnalytics
	meta         *metaEvents
	lastBasket   *atomic.Pointer[orderBasketCache]
	store        *sqlite.Store
	views        *template.Template
	ready        bool
	auth         *authHTTP
	publicOrigin string
}

func checkoutKey() (string, error) {
	var nonce [16]byte
	_, err := rand.Read(nonce[:])
	return hex.EncodeToString(nonce[:]), err
}

func registerCheckout(mux *http.ServeMux, store *sqlite.Store, views *template.Template, ready bool, auth *authHTTP, analytics *storeAnalytics, payments *dokuPayments, meta *metaEvents, publicOrigin string) {
	c := shopperCheckout{meta: meta, analytics: analytics, lastBasket: new(atomic.Pointer[orderBasketCache]), store: store, views: views, ready: ready, auth: auth, publicOrigin: publicOrigin}
	for _, path := range []string{"/pesan", "/pesan/keranjang", "/pesan/checkout", "/checkout"} {
		mux.HandleFunc("GET "+path, c.get)
	}
	mux.HandleFunc("POST /pesan/keranjang", c.editCart)
	mux.HandleFunc("POST /checkout/quotes", c.createQuote)
	mux.HandleFunc("GET /checkout/quotes/{key}", c.showQuote)
	mux.HandleFunc("POST /checkout/quotes/{key}/reserve", c.reserve)
	mux.HandleFunc("POST /checkout/quotes/{key}/reserve/pay", c.reserve)
	c.registerQuickOrder(mux, payments)
}

func (c shopperCheckout) render(w http.ResponseWriter, status int, p checkoutPage) {
	c.renderView(w, status, p, "checkout-page")
}

func (c shopperCheckout) renderView(w http.ResponseWriter, status int, p checkoutPage, view string) {
	p.Ready = c.ready
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status >= 400 {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	if err := c.views.ExecuteTemplate(w, view, p); err != nil {
		log.Printf("checkout template: %v", err)
	}
}

func (c shopperCheckout) get(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	account, _, signedIn := currentAccount(c.store, r)
	p := checkoutPage{Cart: readCart(query, "lang", "lanjut", "kedaluwarsa"), SignedIn: signedIn}
	if err != nil {
		p.Cart.Error = "Jumlah produk tidak valid."
	}
	p.Account = account
	if r.URL.Path == "/checkout" && p.Cart.Weight == 0 || r.URL.Path == "/pesan" || r.URL.Path == "/pesan/keranjang" {
		b, _ := requestBuyer(c.store, r)
		explicit := p.Cart.Weight != 0 || p.Cart.Error != ""
		if explicit {
			p.Base = p.Cart.Query
		}
		if err := c.loadPicker(r, &p, b, explicit); err != nil {
			authUnavailable(w)
			return
		}
		if query.Get("kedaluwarsa") == "1" {
			p.Notice = "Waktu pembayaran sudah habis. Periksa keranjang baru Anda."
		}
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
		if p.Error == "" {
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
			p.Quote.Method, p.Quote.PaymentMethod = "pickup", payAtPickup
			if c.ready {
				p.Quote.PaymentMethod = payOnline
				if p.Delivery.KantorPosReady {
					p.Quote.Method = "kantor_pos"
				}
			}
			p.Quote.ContactPhone = p.Delivery.AccountPhone
			if signedIn {
				p.Quote.GuestName = p.Delivery.AccountName
			}
			if !signedIn && guestCheckoutSession(w, r) != nil {
				authUnavailable(w)
				return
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
		if r.URL.Path == "/pesan" {
			p.SEO = catalogPickerSEO(c.publicOrigin)
		}
	}
	if err := c.readStock(r, &p.Cart); err != nil {
		http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
		return
	}
	for _, line := range p.Cart.Lines {
		if line.Kg > line.Available {
			p.Short = true
		}
	}
	if p.Step == "cart" && status == http.StatusOK {
		c.analytics.viewCart(r, p.Cart)
	}
	if p.Step == "delivery" && !p.SignedIn && p.Error == "" {
		c.renderDelivery(w, r, status, p)
	} else if status == http.StatusOK && (p.Step == "cart" || p.Step == "shop") && wantsFragment(r, p.Step, p.Account) {
		fragmentTarget(w, "konten-utama")
		c.renderView(w, status, p, "cart-panel")
	} else {
		c.render(w, status, p)
	}
}

func (c shopperCheckout) renderDelivery(w http.ResponseWriter, r *http.Request, status int, p checkoutPage) {
	if !p.SignedIn && p.Cart.Weight > 0 && p.Cart.Error == "" {
		p.Google = loginView{Next: p.Cart.link("/pesan/checkout"), GoogleReady: c.auth.googleAvailable(r), GoogleAction: checkoutGooglePath, GoogleIntent: "register"}
		if p.Google.GoogleReady {
			var err error
			p.Google.FormToken, err = authFormToken(w, r, checkoutGoogleCookie, "/")
			if err != nil {
				authUnavailable(w)
				return
			}
		} else {
			p.Google.GoogleLoginURL = c.auth.alternateGoogleLogin(p.Google.Next, "")
		}
	}
	c.render(w, status, p)
}

func (c shopperCheckout) readStock(r *http.Request, basket *cart) error {
	available, err := c.store.OnlineStock(r.Context())
	if err != nil {
		return err
	}
	for i := range basket.Lines {
		basket.Lines[i].Available = available[catalog.StorageKey(basket.Lines[i].Key)]
	}
	return nil
}

func (c shopperCheckout) createQuote(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	b, _ := requestBuyer(c.store, r)
	signedIn := b.account > 0
	if !b.valid() {
		http.Error(w, "Buka kembali checkout sebelum memesan.", http.StatusUnauthorized)
		return
	}
	if signedIn {
		b.guest = nil
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil || r.URL.RawQuery != "" {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return
	}
	// The server calculates totals even if a client supplies one.
	adjust := r.PostForm.Get("adjust")
	if adjust != "" {
		key, step, ok := strings.Cut(adjust, ":")
		quantity, e := strconv.ParseUint(r.PostForm.Get(key), 10, 32)
		if !ok || !catalog.ValidStorageKey(catalog.StorageKey(key)) || (step != "5" && step != "-5") || e != nil || len(r.PostForm[key]) != 1 || len(r.PostForm["adjust"]) != 1 {
			http.Error(w, invalidVariant, 400)
			return
		}
		kg := int64(quantity)
		if step == "5" {
			kg = min(kg+5, 4294967295)
		} else {
			kg = max(kg-5, 0)
		}
		r.PostForm.Set(key, strconv.FormatInt(kg, 10))
	}
	basket := readCart(r.PostForm, "adjust", "review", "key", "method", "province", "city", "postal_code", "address", "contact_phone", "guest_name", "payment_method", "total", "whatsapp_marketing_opt_in")
	options, err := optionsFor(r.Context(), c.store, b.account, basket.Weight)
	if err != nil {
		http.Error(w, "Pilihan pengiriman belum tersedia.", http.StatusInternalServerError)
		return
	}
	key := r.PostForm.Get("key")
	if decoded, err := hex.DecodeString(key); err != nil || len(decoded) != 16 {
		http.Error(w, "Buka kembali pilihan pengiriman sebelum melanjutkan.", http.StatusBadRequest)
		return
	}
	method, province, address := r.PostForm.Get("method"), strings.TrimSpace(r.PostForm.Get("province")), r.PostForm.Get("address")
	city, postalCode := strings.TrimSpace(r.PostForm.Get("city")), strings.TrimSpace(r.PostForm.Get("postal_code"))
	rawPhone := strings.TrimSpace(r.PostForm.Get("contact_phone"))
	payment := r.PostForm.Get("payment_method")
	// Forms opened before the upgrade use online payment.
	if !r.PostForm.Has("payment_method") {
		payment = payOnline
	}
	q, err := quoteWithContact(basket, method, province, city, postalCode, address, payment, r.PostForm.Get("guest_name"), rawPhone, signedIn, c.ready)
	optIn, optErr := parseMarketingOptIn(r.PostForm)
	if err == nil && optErr != nil {
		err = optErr
	}
	q.MarketingOptIn = optIn
	q.ID = key
	p := checkoutPage{Cart: basket, SignedIn: signedIn, Delivery: options,
		Quote: q, Step: "delivery", Title: "Cara menerima pesanan"}
	if stockErr := c.readStock(r, &p.Cart); stockErr != nil {
		authUnavailable(w)
		return
	}
	for _, line := range p.Cart.Lines {
		if adjust != "" && line.Kg > line.Available {
			p.Error = fmt.Sprintf("%s: %d kg diminta, %d kg tersedia.", line.Name, line.Kg, line.Available)
			err = errors.New(p.Error)
			break
		}
	}
	if adjust != "" {
		fresh, keyErr := checkoutKey()
		if keyErr != nil {
			authUnavailable(w)
			return
		}
		q.ID, p.Quote.ID = fresh, fresh
		if r.PostForm.Get("review") != "1" || err != nil {
			p.Quote.ContactPhone = rawPhone
			if method != "moro" {
				p.Quote.GuestName = strings.TrimSpace(r.PostForm.Get("guest_name"))
				p.Quote.Address = address
				p.Quote.ShippingProvince = province
				p.Quote.ShippingCity = city
				p.Quote.ShippingPostalCode = postalCode
				p.Quote.ShippingStreet = address
			}
			if basket.Error != "" {
				p.Error = basket.Error
			}
			if basket.Weight == 0 {
				p.Error = "Keranjang kosong. Pilih produk untuk melanjutkan."
			}
			switch method {
			case "", "pickup":
			case "kantor_pos":
				if !options.KantorPosReady {
					p.Quote.Method = ""
					p.Error = "Berat berubah. Pilih kembali cara menerima pesanan."
				}
			default:
				if options.BatamFee == 0 {
					p.Quote.Method = ""
					p.Error = "Berat berubah. Pilih kembali cara menerima pesanan."
				}
			}
			w.Header().Set("HX-Push-Url", "false")
			c.renderDelivery(w, r, http.StatusOK, p)
			return
		}
	}
	if err != nil {
		p.Quote.ContactPhone = rawPhone
		if !signedIn || method == "kantor_pos" {
			p.Quote.GuestName = strings.TrimSpace(r.PostForm.Get("guest_name"))
		}
		if method != "moro" {
			p.Quote.Address = address
		}
		if method == "kantor_pos" {
			p.Quote.ShippingProvince = province
			p.Quote.ShippingCity = city
			p.Quote.ShippingPostalCode = postalCode
			p.Quote.ShippingStreet = address
		}
		p.Error = err.Error()
		var fieldErr *deliveryError
		if errors.As(err, &fieldErr) {
			p.ErrorField = fieldErr.field
		}
		c.renderDelivery(w, r, http.StatusBadRequest, p)
		return
	}
	accepted, created, err := c.saveDeliveryQuote(r.Context(), b, basket, q)
	if err != nil {
		log.Printf("checkout quote: %v", err)
		http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
		return
	}
	if !accepted {
		p.Quote.ID, err = checkoutKey()
		if err != nil {
			http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
			return
		}
		p.Error = "Formulir lama sudah digunakan. Periksa perubahan lalu pilih Lihat Pesanan lagi."
		c.renderDelivery(w, r, http.StatusConflict, p)
		return
	}
	if created {
		c.analytics.saveQuoteAttribution(r.Context(), r, q.ID)
		c.analytics.sendBasketEvent(r, basket, "begin_checkout")
	}
	if q.MarketingOptIn {
		if err := c.store.SetQuoteWhatsAppOptIn(r.Context(), q.ID, true); err != nil {
			log.Printf("checkout whatsapp opt-in: %v", err)
			http.Error(w, "Pesanan belum dapat ditinjau.", http.StatusInternalServerError)
			return
		}
	}
	if created {
		c.meta.beginCheckout(w, r, q.ID, basket, "/pesan/checkout")
	}
	redirectPage(w, r, "/checkout/quotes/"+q.ID)
}

func quoteWithContact(basket cart, method, province, city, postalCode, address, payment, guestName, phone string, signedIn, ready bool) (deliveryQuote, error) {
	q, err := newQuote(basket, method, province, city, postalCode, address, payment, ready)
	if !signedIn || method == "kantor_pos" {
		q.GuestName = strings.TrimSpace(guestName)
		if err == nil && (q.GuestName == "" || !utf8.ValidString(q.GuestName) || utf8.RuneCountInString(q.GuestName) > 100) {
			err = &deliveryError{"guest-name", "Isi nama penerima, maksimal 100 karakter."}
		}
	}
	if err == nil {
		q.ContactPhone = normalizedPhone(phone)
		if q.ContactPhone == "" {
			err = &deliveryError{"contact-phone", checkoutPhoneError}
		}
	}
	return q, err
}

// Each form key can be retried with the same buyer and purchase details.
func (c shopperCheckout) saveDeliveryQuote(ctx context.Context, b checkoutBuyer, basket cart, q deliveryQuote) (accepted, created bool, err error) {
	now := time.Now()
	storedCart := basket.storedQuery()
	result, err := c.store.ExecContext(ctx, `INSERT INTO delivery_quotes
		(id,account_id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,created_at,contact_phone,guest_browser_hash,guest_name,payment_method)
		VALUES(?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),?,NULLIF(?,''),?)
		ON CONFLICT(id) DO NOTHING`, q.ID, b.accountValue(), storedCart, q.Method, q.Address, q.ShippingProvince, basket.Total,
		q.ShippingFee, basket.Weight, now.Unix(), q.ContactPhone, b.guest, q.GuestName, q.PaymentMethod)
	if err != nil {
		return false, false, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return false, false, err
	}
	if count != 0 {
		return true, true, nil
	}
	err = c.store.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM delivery_quotes
		WHERE id=? AND account_id IS ? AND guest_browser_hash IS ? AND guest_name IS NULLIF(?,'')
		  AND cart=? AND method=? AND address=? AND shipping_province=? AND subtotal=? AND shipping_fee=? AND total_kg=?
		  AND contact_phone IS NULLIF(?,'') AND payment_method=? AND created_at>=?)`,
		q.ID, b.accountValue(), b.guest, q.GuestName, storedCart, q.Method, q.Address, q.ShippingProvince, basket.Total,
		q.ShippingFee, basket.Weight, q.ContactPhone, q.PaymentMethod, now.Add(-quoteLifetime).Unix()).Scan(&accepted)
	return accepted, false, err
}

func (c shopperCheckout) showQuote(w http.ResponseWriter, r *http.Request) {
	c.showOrderQuote(w, r, false)
}

func (c shopperCheckout) showOrderQuote(w http.ResponseWriter, r *http.Request, quick bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	queryValues, err := url.ParseQuery(r.URL.RawQuery)
	from := queryValues.Get("from")
	lookup := queryValues.Has("lookup")
	if err != nil || !hasOnlyFields(queryValues, "ubah", "from", "lang", "lookup") || (from != "" && (!quick || from != "grosir")) ||
		(lookup && (!quick || queryValues.Get("lookup") != "1" || len(queryValues["lookup"]) != 1)) {
		http.Error(w, invalidVariant, http.StatusBadRequest)
		return
	}
	b, _ := requestBuyer(c.store, r)
	if !b.valid() {
		loginRedirect(w, r, r.URL.RequestURI(), "")
		return
	}
	var q deliveryQuote
	var query string
	var subtotal, kg int64
	var order sql.NullInt64
	err = c.store.QueryRowContext(r.Context(), `SELECT id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,payment_method,
		COALESCE(contact_phone,''),COALESCE(guest_name,''),
		(SELECT o.id FROM orders o WHERE o.request_key=delivery_quotes.id
		 AND (o.account_id=delivery_quotes.account_id OR o.guest_browser_hash=delivery_quotes.guest_browser_hash))
		FROM delivery_quotes WHERE id=? AND (account_id=? OR guest_browser_hash=?) AND created_at>=?`, r.PathValue("key"), b.accountValue(), b.guest,
		time.Now().Add(-quoteLifetime).Unix()).Scan(&q.ID, &query, &q.Method, &q.Address, &q.ShippingProvince, &subtotal, &q.ShippingFee, &kg, &q.PaymentMethod, &q.ContactPhone, &q.GuestName, &order)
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
	if err != nil || basket.Error != "" || basket.Total != subtotal || basket.Weight != kg {
		http.Error(w, "Rincian tidak valid. Buka kembali keranjang.", http.StatusConflict)
		return
	}
	q.Total = subtotal + q.ShippingFee
	if q.Method == "kantor_pos" {
		q.ShippingStreet, q.ShippingCity, q.ShippingPostalCode = splitKantorPosAddress(q.Address)
	}
	q.ContactPhone = normalizedPhone(q.ContactPhone)
	q.MarketingOptIn, _ = c.store.QuoteWhatsAppOptIn(r.Context(), q.ID)
	deliveryIssue := savedDeliveryIssue(q.Method, q.ShippingProvince, basket.Weight, q.ShippingFee)
	p := checkoutPage{Cart: basket, Quote: q, SignedIn: b.account > 0, Step: "quote", Title: "Periksa pesanan"}
	edit := queryValues.Get("ubah") == "1"
	if order.Valid {
		redirectPage(w, r, fmt.Sprintf("/orders/%d", order.Int64))
		return
	}
	if err := c.readStock(r, &p.Cart); err != nil {
		authUnavailable(w)
		return
	}
	missingContact := q.ContactPhone == ""
	if edit || ((c.ready || q.PaymentMethod == payAtPickup) && missingContact) {
		p.EditPath = p.DeliveryURL()
		p.Delivery, err = optionsFor(r.Context(), c.store, b.account, basket.Weight)
		if err == nil {
			p.Quote.ID, err = checkoutKey()
		}
		if err != nil {
			http.Error(w, "Pilihan pengiriman belum tersedia.", http.StatusInternalServerError)
			return
		}
		if missingContact {
			p.Quote.ContactPhone = p.Delivery.AccountPhone
		}
		if p.SignedIn && p.Quote.GuestName == "" {
			p.Quote.GuestName = p.Delivery.AccountName
		}
		if !edit && missingContact {
			switch {
			case deliveryIssue != "":
				p.Error = deliveryIssue
			case p.Quote.ContactPhone == "":
				p.Error, p.ErrorField = checkoutPhoneError, "contact-phone"
			default:
				p.Error = "Tinjauan lama belum memiliki nomor WhatsApp. Periksa nomor di bawah, lalu pilih Lihat Pesanan."
			}
		}
		if !c.ready {
			p.Quote.Method, p.Quote.PaymentMethod = "pickup", payAtPickup
		}
		switch {
		case q.Method == "moro":
			p.Error = moroDeliveryError
			p.Quote.Method = "pickup"
			p.Quote.Address = ""
		case q.Method == "kantor_pos" && !p.Delivery.KantorPosReady:
			p.Quote.Method = "pickup"
		case (q.Method == "batam" || q.Method == "karimun" || q.Method == "tanjung_batu") && p.Delivery.BatamFee == 0:
			p.Quote.Method = "pickup"
		}
		p.Step, p.Title = "delivery", "Cara menerima pesanan"
		grosir := quick && (from == "grosir" || q.Method == "batam" || portShippingRate(q.Method) > 0)
		if quick {
			p.EditPath = "/pesan/cepat/" + q.ID + "?ubah=1"
			if grosir {
				p.EditPath += "&from=grosir"
			}
			p.EditPath += "#quick-order"
			c.renderQuickOrder(w, r, http.StatusOK, quickOrderPage{checkoutPage: p, Grosir: grosir, HasLookup: lookup})
		} else {
			c.renderDelivery(w, r, http.StatusOK, p)
		}
		return
	}
	p.Error = deliveryIssue
	if quick {
		grosir := from == "grosir" || q.Method == "batam" || portShippingRate(q.Method) > 0
		c.renderQuickOrder(w, r, http.StatusOK, quickOrderPage{checkoutPage: p, Review: true, Grosir: grosir, HasLookup: lookup})
		return
	}
	c.render(w, http.StatusOK, p)
}

var errOnlinePaymentUnavailable = errors.New("online payment unavailable")

func (c shopperCheckout) reserve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	b, _ := requestBuyer(c.store, r)
	if !b.valid() {
		http.Error(w, "Buka kembali checkout sebelum memesan.", http.StatusUnauthorized)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil || len(r.Form) != 0 {
		http.Error(w, invalidVariant, http.StatusBadRequest)
		return
	}
	id, basket, err := c.confirmOrder(r.Context(), b, r.PathValue("key"))
	var shortage *sqlite.StockShortage
	switch {
	case errors.As(err, &shortage):
		var names []string
		for _, line := range basket.Lines {
			if slices.Contains(shortage.Variants, catalog.StorageKey(line.Key)) {
				names = append(names, line.Name)
			}
		}
		p := checkoutPage{Cart: basket, SignedIn: b.account > 0, Account: b.account, Base: basket.Query, Step: "cart", Title: "Keranjang",
			Error: "Stok tidak cukup untuk " + strings.Join(names, ", ") + ". Ubah jumlah dan coba lagi."}
		if err := c.readStock(r, &p.Cart); err != nil {
			http.Error(w, "Stok belum dapat dimuat.", http.StatusServiceUnavailable)
			return
		}
		c.render(w, http.StatusConflict, p)
	case errors.Is(err, errStaleDeliveryQuote):
		redirectPage(w, r, "/checkout/quotes/"+r.PathValue("key"))

	case errors.Is(err, errOnlinePaymentUnavailable):
		http.Error(w, "Pembayaran online sementara tidak tersedia.", http.StatusServiceUnavailable)
	case errors.Is(err, sql.ErrNoRows):
		pageNotFound(w)
	case err != nil:
		log.Printf("checkout reservation: %v", err)
		http.Error(w, "Stok belum dapat disisihkan.", http.StatusInternalServerError)
	default:
		if basket.Weight > 0 {
			c.meta.recordOrderAttribution(w, r, id)
		}
		if strings.HasSuffix(r.URL.Path, "/reserve/pay") {
			http.Redirect(w, r, fmt.Sprintf("/orders/%d/pay", id), http.StatusTemporaryRedirect)
			return
		}
		redirectPage(w, r, fmt.Sprintf("/orders/%d", id))
	}
}

func (c shopperCheckout) confirmOrder(ctx context.Context, b checkoutBuyer, key string) (int64, cart, error) {
	now := time.Now().Unix()
	request := sqlite.ReservationRequest{
		Key:         key,
		AccountID:   b.accountValue(),
		GuestHash:   b.guest,
		Now:         now,
		OldestQuote: now - int64(quoteLifetime.Seconds()),
	}
	var basket cart
	id, err := c.store.ReserveQuote(ctx, request, func(q sqlite.ReservationQuote) ([]sqlite.ReservationLine, string, error) {
		values, err := url.ParseQuery(q.Cart)
		if err != nil {
			return nil, "", err
		}
		basket = readCart(values)
		if basket.Error != "" || basket.Total != q.Subtotal || basket.Weight != q.Kg {
			return nil, "", errors.New("quote invalid")
		}
		if q.PaymentMethod == payOnline && !c.ready {
			return nil, "", errOnlinePaymentUnavailable
		}
		if savedDeliveryIssue(q.Method, q.ShippingProvince, q.Kg, q.ShippingFee) != "" {
			return nil, "", errStaleDeliveryQuote
		}
		phone := normalizedPhone(q.ContactPhone)
		if phone == "" {
			return nil, "", errStaleDeliveryQuote
		}
		var lines []sqlite.ReservationLine
		for _, line := range basket.Lines {
			if line.Kg > 0 {
				lines = append(lines, sqlite.ReservationLine{Variant: catalog.StorageKey(line.Key), Kg: line.Kg, UnitPrice: pricePerKg})
			}
		}
		return lines, phone, nil
	})
	if err == nil {
		c.analytics.attachOrderAttribution(ctx, id, key)
		if optedIn, optErr := c.store.QuoteWhatsAppOptIn(ctx, key); optErr == nil && optedIn {
			var phone, name string
			var acctID int64
			if scanErr := c.store.QueryRowContext(ctx, `SELECT COALESCE(o.contact_phone,''), COALESCE(o.account_id,0),
				CASE WHEN o.account_id IS NOT NULL THEN COALESCE(a.customer_name,'') ELSE COALESCE(o.guest_name,'') END
				FROM orders o LEFT JOIN accounts a ON a.id=o.account_id WHERE o.id=?`, id).
				Scan(&phone, &acctID, &name); scanErr == nil && normalizedPhone(phone) != "" {
				_ = c.store.UpsertWhatsAppConsent(ctx, normalizedPhone(phone), acctID, name, true, "checkout")
			}
		}
	}
	return id, basket, err
}
