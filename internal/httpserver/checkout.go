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

const (
	quoteLifetime  = 24 * time.Hour
	invalidVariant = "Varian produk tidak valid. Pilih varian dari daftar produk."
)

var (
	errStaleDeliveryQuote       = errors.New("delivery quote no longer valid")
	errInvalidQuote             = errors.New("quote invalid")
	errOnlinePaymentUnavailable = errors.New("online payment unavailable")
)

type cartLine struct {
	product
	CartKey               string
	PackGrams, UnitPrice  int64
	Qty, Kg, Amount       int64
	Grams, AvailableGrams int64
	VarietyRequestedGrams int64
	Quantity              string
	Entered               bool
}

type cart struct {
	Lines              []cartLine
	WeightGrams, Total int64
	Query, Error       string
}

func (c cart) HasWeight() bool        { return c.WeightGrams > 0 }
func (c cart) BillableKg() int64      { return catalog.BillableKg(c.WeightGrams) }
func (c cart) WeightLabel() string    { return catalog.FormatGramsID(c.WeightGrams) }
func (c cart) NeedsCeilingNote() bool { return c.WeightGrams > 0 && c.WeightGrams%1000 != 0 }

func (c cart) SinglePackShortcut() bool {
	var packs int64
	for _, line := range c.Lines {
		packs += line.Qty
	}
	return packs == 1
}

func (c cart) LineFor(varietyKey string, packGrams int64) cartLine {
	for _, line := range c.Lines {
		if line.Key == varietyKey && line.PackGrams == packGrams {
			return line
		}
	}
	return cartLine{}
}

func (c cart) VarietyGrams(varietyKey string) int64 {
	for _, line := range c.Lines {
		if line.Key == varietyKey {
			return line.VarietyRequestedGrams
		}
	}
	return 0
}

func (c cart) VarietyStockGrams(varietyKey string) int64 {
	for _, line := range c.Lines {
		if line.Key == varietyKey {
			return line.AvailableGrams
		}
	}
	return 0
}

type cartVariety struct {
	product
	Pack500g              cartLine
	Pack1Kg               cartLine
	AvailableGrams        int64
	VarietyRequestedGrams int64
}

func (v cartVariety) IsShort() bool {
	return v.VarietyRequestedGrams > v.AvailableGrams
}

func (v cartVariety) AvailableLabel() string {
	return catalog.FormatGramsID(v.AvailableGrams)
}

func (c cart) Varieties() []cartVariety {
	out := make([]cartVariety, 0, len(products))
	for _, p := range products {
		p500 := c.LineFor(p.Key, catalog.Pack500g)
		p1000 := c.LineFor(p.Key, catalog.Pack1Kg)
		out = append(out, cartVariety{
			product:               p,
			Pack500g:              p500,
			Pack1Kg:               p1000,
			AvailableGrams:        p1000.AvailableGrams,
			VarietyRequestedGrams: p1000.VarietyRequestedGrams,
		})
	}
	return out
}

func (c cart) VarietyShort(varietyKey string) bool {
	return c.VarietyGrams(varietyKey) > c.VarietyStockGrams(varietyKey)
}

func (c cart) VarietyStockLabel(varietyKey string) string {
	return catalog.FormatGramsID(c.VarietyStockGrams(varietyKey))
}

func readCart(values url.Values, controls ...string) cart {
	var c cart
	selected := make(url.Values)
	varietyGrams := make(map[string]int64, len(products))
	for _, p := range products {
		for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
			cartKey := catalog.PackKey(p.Key, packGrams)
			line := cartLine{
				product:   p,
				CartKey:   cartKey,
				PackGrams: packGrams,
				UnitPrice: p.PackPrice(packGrams),
				Quantity:  "0",
			}
			if entries := quantityValues(values, p, packGrams); len(entries) != 0 {
				line.Quantity = entries[0]
				line.Entered = len(entries) > 1 || (line.Quantity != "" && line.Quantity != "0")
				if len(entries) != 1 {
					c.Error = "Masukkan jumlah kemasan bulat, minimal 0."
				} else if entries[0] != "" {
					qty, err := strconv.ParseUint(entries[0], 10, 32)
					if err != nil {
						c.Error = "Masukkan jumlah kemasan bulat, minimal 0."
					} else {
						line.Qty = int64(qty)
						if packGrams == catalog.Pack1Kg {
							line.Kg = line.Qty
						}
					}
				}
			}
			if line.Qty > 0 {
				selected.Set(cartKey, strconv.FormatInt(line.Qty, 10))
				line.Grams = line.Qty * packGrams
				line.Amount = line.Qty * line.UnitPrice
				c.WeightGrams += line.Grams
				c.Total += line.Amount
				varietyGrams[p.Key] += line.Grams
			}
			c.Lines = append(c.Lines, line)
		}
	}
	for i := range c.Lines {
		c.Lines[i].VarietyRequestedGrams = varietyGrams[c.Lines[i].Key]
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
		if line.Qty > 0 {
			selected.Set(catalog.PackKey(catalog.StorageKey(line.Key), line.PackGrams), strconv.FormatInt(line.Qty, 10))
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

func (line cartLine) PackLabel() string {
	if line.PackGrams == catalog.Pack500g {
		return "500 g"
	}
	return "1 kg"
}

func (line cartLine) QuantityLabel() string {
	return catalog.FormatLineQty(line.PackGrams, line.Qty)
}

func (line cartLine) LegacyCartKey() string {
	if key := line.LegacyKey(); key != "" {
		return catalog.PackKey(key, line.PackGrams)
	}
	return ""
}

func (line cartLine) RemainingForVariety() int64 {
	otherGrams := line.VarietyRequestedGrams - line.Grams
	return max(line.AvailableGrams-otherGrams, 0)
}

func (line cartLine) IsShort() bool {
	return line.Qty > 0 && line.VarietyRequestedGrams > line.AvailableGrams
}

func (line cartLine) MaxOfferableQty() int64 {
	return min(line.Qty, line.RemainingForVariety()/line.PackGrams)
}

func (line cartLine) MaxOfferableGrams() int64 {
	return line.MaxOfferableQty() * line.PackGrams
}

func (line cartLine) MaxOfferableLabel() string {
	return catalog.FormatLineQty(line.PackGrams, line.MaxOfferableQty())
}

func (line cartLine) MaxOfferablePrice() int64 {
	return line.MaxOfferableQty() * line.UnitPrice
}

func (line cartLine) CanAddOne() bool {
	return line.Qty < 4294967295 && line.RemainingForVariety()-line.Grams >= line.PackGrams
}

func (line cartLine) CanAddFive() bool {
	return line.Qty <= 4294967295-5 && line.RemainingForVariety()-line.Grams >= 5*line.PackGrams
}

func (line cartLine) Less() int64           { return max(line.Qty-1, 0) }
func (line cartLine) More(step int64) int64 { return min(line.Qty+step, 4294967295) }
func (line cartLine) AvailablePrice() int64 { return line.MaxOfferablePrice() }

func (p checkoutPage) LosesBatam(line cartLine) bool {
	usableGrams := line.MaxOfferableQty() * line.PackGrams
	return p.Cart.WeightGrams%shippingBlockGrams == 0 && (p.Cart.WeightGrams-line.Grams+usableGrams)%shippingBlockGrams != 0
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
		if p.Cart.WeightGrams > 0 {
			return p.DeliveryURL()
		}
	}
	return p.PickerURL()
}

func (checkoutPage) Price() int64     { return pricePerKg }
func (checkoutPage) Price500g() int64 { return pricePer500g }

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
	if r.URL.Path == "/checkout" && p.Cart.WeightGrams == 0 || r.URL.Path == "/pesan" || r.URL.Path == "/pesan/keranjang" {
		b, _ := requestBuyer(c.store, r)
		explicit := p.Cart.WeightGrams != 0 || p.Cart.Error != ""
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
	case r.URL.Path == "/pesan/checkout", r.URL.Path == "/checkout" && p.Cart.WeightGrams > 0:
		p.Step, p.Title = "delivery", "Cara menerima pesanan"
		if p.Cart.WeightGrams == 0 && p.Error == "" {
			status, p.Error = http.StatusBadRequest, "Pilih minimal 500 g untuk melanjutkan."
		}
		if p.Error == "" {
			p.Delivery, err = optionsFor(r.Context(), c.store, account, p.Cart.WeightGrams)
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
		if p.Error == "" && p.Cart.WeightGrams > 0 && query.Get("lanjut") == "1" {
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
		if line.IsShort() {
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
	if !p.SignedIn && p.Cart.WeightGrams > 0 && p.Cart.Error == "" {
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
	available, err := c.store.OnlineStockGrams(r.Context())
	if err != nil {
		return err
	}
	for i := range basket.Lines {
		basket.Lines[i].AvailableGrams = available[catalog.StorageKey(basket.Lines[i].Key)]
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
		if !ok || !catalog.ValidCartKey(key) || (step != "1" && step != "-1" && step != "5" && step != "-5") || e != nil || len(r.PostForm[key]) != 1 || len(r.PostForm["adjust"]) != 1 {
			http.Error(w, invalidVariant, 400)
			return
		}
		qty := int64(quantity)
		switch step {
		case "1":
			qty = min(qty+1, 4294967295)
		case "-1":
			qty = max(qty-1, 0)
		case "5":
			qty = min(qty+5, 4294967295)
		case "-5":
			qty = max(qty-5, 0)
		}
		r.PostForm.Set(key, strconv.FormatInt(qty, 10))
	}
	basket := readCart(r.PostForm, "adjust", "review", "key", "method", "province", "city", "postal_code", "address", "contact_phone", "guest_name", "payment_method", "total", "whatsapp_marketing_opt_in")
	options, err := optionsFor(r.Context(), c.store, b.account, basket.WeightGrams)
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
	if err == nil {
		err = validateLegacyPromoField(r.PostForm)
	}
	q.ID = key
	p := checkoutPage{Cart: basket, SignedIn: signedIn, Delivery: options,
		Quote: q, Step: "delivery", Title: "Cara menerima pesanan"}
	if stockErr := c.readStock(r, &p.Cart); stockErr != nil {
		authUnavailable(w)
		return
	}
	for _, line := range p.Cart.Lines {
		if adjust != "" && line.IsShort() {
			p.Error = fmt.Sprintf("%s: %s diminta, %s tersedia.", line.Name, catalog.FormatGramsID(line.VarietyRequestedGrams), catalog.FormatGramsID(line.AvailableGrams))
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
			if basket.WeightGrams == 0 {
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
	billableKg := basket.BillableKg()
	result, err := c.store.ExecContext(ctx, `INSERT INTO delivery_quotes
		(id,account_id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,total_grams,created_at,contact_phone,guest_browser_hash,guest_name,payment_method)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,NULLIF(?,''),?,NULLIF(?,''),?)
		ON CONFLICT(id) DO NOTHING`, q.ID, b.accountValue(), storedCart, q.Method, q.Address, q.ShippingProvince, basket.Total,
		q.ShippingFee, billableKg, basket.WeightGrams, now.Unix(), q.ContactPhone, b.guest, q.GuestName, q.PaymentMethod)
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
		  AND cart=? AND method=? AND address=? AND shipping_province=? AND subtotal=? AND shipping_fee=? AND total_kg=? AND total_grams=?
		  AND contact_phone IS NULLIF(?,'') AND payment_method=? AND created_at>=?)`,
		q.ID, b.accountValue(), b.guest, q.GuestName, storedCart, q.Method, q.Address, q.ShippingProvince, basket.Total,
		q.ShippingFee, billableKg, basket.WeightGrams, q.ContactPhone, q.PaymentMethod, now.Add(-quoteLifetime).Unix()).Scan(&accepted)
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
	if err != nil || !hasOnlyFields(queryValues, "ubah", "from", "lang", "lookup") ||
		(from != "" && (!quick || from != "grosir" || len(queryValues["from"]) != 1)) ||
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
	var subtotal, kg, totalGrams, createdAt int64
	var order sql.NullInt64
	err = c.store.QueryRowContext(r.Context(), `SELECT id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,
		CASE WHEN total_grams>0 THEN total_grams ELSE total_kg*1000 END,payment_method,
		COALESCE(contact_phone,''),COALESCE(guest_name,''),
		created_at, (SELECT o.id FROM orders o WHERE o.request_key=delivery_quotes.id
		 AND (o.account_id=delivery_quotes.account_id OR o.guest_browser_hash=delivery_quotes.guest_browser_hash))
		FROM delivery_quotes WHERE id=? AND (account_id=? OR guest_browser_hash=?)`, r.PathValue("key"), b.accountValue(), b.guest).Scan(
		&q.ID, &query, &q.Method, &q.Address, &q.ShippingProvince, &subtotal, &q.ShippingFee, &kg, &totalGrams, &q.PaymentMethod, &q.ContactPhone, &q.GuestName, &createdAt, &order)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Rincian belum tersedia.", http.StatusInternalServerError)
		return
	}
	if order.Valid {
		redirectPage(w, r, fmt.Sprintf("/orders/%d", order.Int64))
		return
	}
	// Expiry prevents a new reservation, never recovery of an existing one.
	if createdAt < time.Now().Add(-quoteLifetime).Unix() {
		pageNotFound(w)
		return
	}
	values, err := url.ParseQuery(query)
	basket := readCart(values)
	if err != nil || basket.Error != "" || basket.Total != subtotal || basket.WeightGrams != totalGrams || basket.BillableKg() != kg {
		http.Error(w, "Rincian tidak valid. Buka kembali keranjang.", http.StatusConflict)
		return
	}
	q.Total = subtotal + q.ShippingFee
	if q.Method == "kantor_pos" {
		q.ShippingStreet, q.ShippingCity, q.ShippingPostalCode = splitKantorPosAddress(q.Address)
	}
	q.ContactPhone = normalizedPhone(q.ContactPhone)
	deliveryIssue := savedDeliveryIssue(q.Method, q.ShippingProvince, basket.WeightGrams, q.ShippingFee)
	p := checkoutPage{Cart: basket, Quote: q, SignedIn: b.account > 0, Step: "quote", Title: "Periksa pesanan"}
	edit := queryValues.Get("ubah") == "1"
	if err := c.readStock(r, &p.Cart); err != nil {
		authUnavailable(w)
		return
	}
	missingContact := q.ContactPhone == ""
	if edit || ((c.ready || q.PaymentMethod == payAtPickup) && missingContact) {
		p.EditPath = p.DeliveryURL()
		p.Delivery, err = optionsFor(r.Context(), c.store, b.account, basket.WeightGrams)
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
		case (q.Method == "batam" || q.Method == "karimun" || q.Method == "tanjung_batu") && (quick || p.Delivery.BatamFee == 0):
			p.Quote.Method = "pickup"
			if quick {
				p.Quote.Address = ""
			}
		}
		if p.Quote.Method == "pickup" {
			p.Quote.ShippingFee = 0
			p.Quote.Total = basket.Total
		}
		p.Step, p.Title = "delivery", "Cara menerima pesanan"
		if quick {
			p.EditPath = "/pesan/cepat/" + q.ID + "?ubah=1#quick-order"
			c.renderQuickOrder(w, r, http.StatusOK, quickOrderPage{checkoutPage: p, HasLookup: lookup})
		} else {
			c.renderDelivery(w, r, http.StatusOK, p)
		}
		return
	}
	p.Error = deliveryIssue
	// A saved quote does not hold stock. Recheck both pack sizes together
	// before offering confirmation. Reservation still checks atomically.
	for _, line := range p.Cart.Lines {
		if p.Error == "" && line.IsShort() {
			p.Error = fmt.Sprintf("Stok tidak cukup untuk %s. Ubah jumlah kemasan sebelum melanjutkan.", line.Name)
			break
		}
	}
	if quick {
		c.renderQuickOrder(w, r, http.StatusOK, quickOrderPage{checkoutPage: p, Review: true, HasLookup: lookup})
		return
	}
	c.render(w, http.StatusOK, p)
}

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
			if line.Qty > 0 && slices.Contains(shortage.Variants, catalog.StorageKey(line.Key)) && !slices.Contains(names, line.Name) {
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
	case errors.Is(err, errInvalidQuote):
		http.Error(w, "Rincian tidak valid. Buka kembali keranjang.", http.StatusConflict)
	case errors.Is(err, errOnlinePaymentUnavailable):
		http.Error(w, "Pembayaran online sementara tidak tersedia.", http.StatusServiceUnavailable)
	case errors.Is(err, sql.ErrNoRows):
		pageNotFound(w)
	case err != nil:
		log.Printf("checkout reservation: %v", err)
		http.Error(w, "Stok belum dapat disisihkan.", http.StatusInternalServerError)
	default:
		if basket.WeightGrams > 0 {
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
	return c.reserveOrder(ctx, b, key, "")
}

func (c shopperCheckout) reserveOrder(ctx context.Context, b checkoutBuyer, key, payment string) (int64, cart, error) {
	now := time.Now().Unix()
	request := sqlite.ReservationRequest{
		Key:           key,
		AccountID:     b.accountValue(),
		GuestHash:     b.guest,
		Now:           now,
		OldestQuote:   now - int64(quoteLifetime.Seconds()),
		PaymentMethod: payment,
	}
	var basket cart
	id, err := c.store.ReserveQuote(ctx, request, func(q sqlite.ReservationQuote) ([]sqlite.ReservationLine, string, error) {
		values, err := url.ParseQuery(q.Cart)
		if err != nil {
			return nil, "", err
		}
		basket = readCart(values)
		if basket.Error != "" || basket.Total != q.Subtotal || basket.WeightGrams != q.TotalGrams || basket.BillableKg() != q.Kg {
			return nil, "", errInvalidQuote
		}
		if q.PaymentMethod == payOnline && !c.ready {
			return nil, "", errOnlinePaymentUnavailable
		}
		if savedDeliveryIssue(q.Method, q.ShippingProvince, q.TotalGrams, q.ShippingFee) != "" {
			return nil, "", errStaleDeliveryQuote
		}
		phone := normalizedPhone(q.ContactPhone)
		if phone == "" {
			return nil, "", errStaleDeliveryQuote
		}
		var lines []sqlite.ReservationLine
		for _, line := range basket.Lines {
			if line.Qty > 0 {
				lines = append(lines, sqlite.ReservationLine{
					Variant:   catalog.StorageKey(line.Key),
					Kg:        line.Kg,
					PackGrams: line.PackGrams,
					Quantity:  line.Qty,
					UnitPrice: line.UnitPrice,
				})
			}
		}
		return lines, phone, nil
	})
	if err == nil {
		c.analytics.attachOrderAttribution(ctx, id, key)
	}
	return id, basket, err
}
