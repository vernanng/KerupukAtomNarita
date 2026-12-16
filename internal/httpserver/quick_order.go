package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const (
	inlinePickupReceipt = `text/html; profile="narita-pickup-receipt"`
	genericInquiry      = "Halo Narita, saya ingin informasi lebih lanjut tentang pesanan grosir Kerupuk Atom Narita."
)

type quickOrderPage struct {
	checkoutPage
	Review    bool
	Locality  string
	HasLookup bool
}

func (c shopperCheckout) initialQuickQuote(basket cart) deliveryQuote {
	// Empty forms can start on Pos before the shopper chooses a quantity.
	if c.ready && basket.WeightGrams <= kantorPosMaxGrams {
		return deliveryQuote{Method: "kantor_pos", PaymentMethod: payOnline, Total: basket.Total}
	}
	return deliveryQuote{Method: "pickup", PaymentMethod: payAtPickup, Total: basket.Total}
}

func inquiryCity(values url.Values) (string, bool) {
	raw := values.Get("delivery_city")
	city := strings.TrimSpace(raw)
	valid := len(values["delivery_city"]) <= 1 && utf8.ValidString(raw) &&
		utf8.RuneCountInString(city) <= 100 && strings.IndexFunc(raw, unicode.IsControl) == -1 && !strings.ContainsAny(raw, "\u2028\u2029")
	return city, valid
}

func inquiryNote(values url.Values) (string, bool) {
	field := "inquiry_note"
	if !values.Has(field) {
		field = "order_note"
	}
	note := strings.TrimSpace(values.Get(field))
	valid := len(values["order_note"])+len(values["inquiry_note"]) <= 1 && utf8.ValidString(note) &&
		strings.IndexFunc(note, unicode.IsControl) < 0 && !strings.ContainsAny(note, "\u2028\u2029")
	return note, valid
}

func redirectWholesaleInquiry(w http.ResponseWriter, r *http.Request, basket cart, values url.Values) {
	city, ok := inquiryCity(values)
	if !ok {
		http.Error(w, "Kota tujuan tidak valid.", http.StatusBadRequest)
		return
	}
	note, ok := inquiryNote(values)
	if !ok {
		http.Error(w, "Catatan tidak valid.", http.StatusBadRequest)
		return
	}

	var message strings.Builder
	noteLabel := "Catatan pertanyaan:"
	if basket.HasWeight() {
		noteLabel = "Catatan pesanan:"
		message.WriteString("Halo Narita, saya ingin meminta penawaran grosir untuk Kerupuk Atom Narita berikut:")
		for _, line := range basket.Lines {
			if line.Qty > 0 {
				fmt.Fprintf(&message, "\n- %s, %s: %d kemasan", line.Name, line.PackLabel(), line.Qty)
			}
		}
	} else {
		message.WriteString(genericInquiry)
	}
	if note != "" {
		fmt.Fprintf(&message, "\n%s %s", noteLabel, note)
	}
	if city != "" {
		fmt.Fprintf(&message, "\nKota tujuan: %s\nMohon informasi ongkir ke %s.", city, city)
	}
	redirectPage(w, r, storeWhatsAppURL+"?text="+url.QueryEscape(message.String()))
}

func wholesaleBasketPath(query string) string {
	if query == "" {
		return "/grosir?basket=1"
	}
	return "/grosir?basket=1&" + query
}

type wholesaleRecovery struct{ City, Note string }

type wholesalePage struct {
	SignedIn       bool
	Basket         cart
	ExplicitBasket bool
	SEO            seoMeta
	Recovery       *wholesaleRecovery
}

func (c shopperCheckout) showWholesaleInquiry(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	buyer, _ := requestBuyer(c.store, r)
	var basket cart
	query := r.URL.Query()
	if query.Has("basket") {
		basket = readWholesaleCart(query, "basket", "delivery_city", "inquiry_note", "order_note")
		if len(query["basket"]) != 1 || query.Get("basket") != "1" || basket.Error != "" {
			http.Error(w, "Keranjang tidak valid.", http.StatusBadRequest)
			return
		}
	} else if r.URL.Path == "/grosir/whatsapp" && buyer.valid() {
		var err error
		basket, _, err = savedCart(r.Context(), c.store, buyer.cartOwner())
		if err != nil {
			authUnavailable(w)
			return
		}
	}
	if r.URL.Path == "/grosir/whatsapp" {
		redirectWholesaleInquiry(w, r, basket, query)
		return
	}
	shop, err := c.store.Shop(r.Context())
	if err != nil {
		authUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	page := wholesalePage{
		SignedIn:       buyer.account > 0,
		Basket:         basket,
		ExplicitBasket: query.Has("basket"),
		SEO:            grosirSEO(c.publicOrigin, shop),
	}
	if err := c.views.ExecuteTemplate(w, "grosir-page", page); err != nil {
		log.Printf("grosir page template: %v", err)
	}
}

// Only show form values for a recognizable basket with an invalid number.
func (c shopperCheckout) renderWholesaleRecovery(w http.ResponseWriter, r *http.Request, basket cart) bool {
	if basket.Error == invalidVariant {
		return false
	}
	for _, line := range basket.Lines {
		if len(quantityValues(r.PostForm, line.product, line.PackGrams)) > 1 ||
			(line.Entered && !wholesaleNumber.MatchString(line.Quantity)) {
			return false
		}
	}
	city, validCity := inquiryCity(r.PostForm)
	note, validNote := inquiryNote(r.PostForm)
	if !validCity || !validNote {
		return false
	}
	buyer, _ := requestBuyer(c.store, r)
	page := wholesalePage{SignedIn: buyer.account > 0, Basket: basket, Recovery: &wholesaleRecovery{City: city, Note: note}}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	if err := c.views.ExecuteTemplate(w, "grosir-page", page); err != nil {
		log.Printf("grosir recovery template: %v", err)
	}
	return true
}

func (c shopperCheckout) registerQuickOrder(mux *http.ServeMux, payments *dokuPayments) {
	mux.HandleFunc("GET /pesan/kode-pos", searchPostalDestinations)
	mux.HandleFunc("GET /grosir", c.showWholesaleInquiry)
	mux.HandleFunc("GET /grosir/whatsapp", c.showWholesaleInquiry)
	mux.HandleFunc("GET /pesan/cepat/start", c.startQuickOrder)
	mux.HandleFunc("GET /pesan/cepat", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		redirectPage(w, r, "/#produk")
	})
	mux.HandleFunc("POST /pesan/cepat", func(w http.ResponseWriter, r *http.Request) {
		c.submitQuickOrder(w, r, payments)
	})
	mux.HandleFunc("GET /pesan/cepat/{key}", func(w http.ResponseWriter, r *http.Request) {
		c.showOrderQuote(w, r, true)
	})
}

func (c shopperCheckout) renderQuickOrder(w http.ResponseWriter, r *http.Request, status int, p quickOrderPage) {
	shop, err := c.store.Shop(r.Context())
	if err != nil {
		authUnavailable(w)
		return
	}
	p.Ready = c.ready
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status >= 400 {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	var seo seoMeta
	if r.Method == http.MethodGet && r.URL.Path == "/" {
		seo = homeSEO(c.publicOrigin, shop)
	}
	if err := c.views.ExecuteTemplate(w, "home-page", storefrontPage{
		Shop: shop, SignedIn: p.SignedIn, OnlineReady: c.ready, Products: products, Quick: &p, SEO: seo,
	}); err != nil {
		log.Printf("quick order template: %v", err)
	}
}

func quickOrderSignature(secret, key string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("narita-quick-order:" + key))
	return hex.EncodeToString(mac.Sum(nil))
}

func quickOrderSecret(r *http.Request, b checkoutBuyer) string {
	if b.account > 0 {
		return readCookieToken(r, sessionCookie)
	}
	return readCookieToken(r, guestCheckoutCookie)
}

func validatedQuickOrderKey(r *http.Request, b checkoutBuyer, value string) string {
	key, signature, ok := strings.Cut(value, ".")
	secret := quickOrderSecret(r, b)
	if !ok || secret == "" || len(key) != 32 || len(signature) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(key); err != nil || !hmac.Equal([]byte(signature), []byte(quickOrderSignature(secret, key))) {
		return ""
	}
	return key
}

func (c shopperCheckout) startQuickOrder(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	b, _ := requestBuyer(c.store, r)
	secret := quickOrderSecret(r, b)
	if !b.valid() {
		var err error
		secret, err = ensureGuestCheckoutSession(w, r)
		if err != nil {
			authUnavailable(w)
			return
		}
	}
	key, err := checkoutKey()
	if err != nil {
		authUnavailable(w)
		return
	}
	options, err := optionsFor(r.Context(), c.store, b.account, 0)
	if err != nil {
		authUnavailable(w)
		return
	}
	stockGrams, err := c.store.OnlineStockGrams(r.Context())
	if err != nil {
		authUnavailable(w)
		return
	}
	availability := make(map[string]int64, len(products))
	availabilityGrams := make(map[string]int64, len(products))
	for _, item := range products {
		grams := stockGrams[catalog.StorageKey(item.Key)]
		availability[item.Key] = grams / 1000
		availabilityGrams[item.Key] = grams
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Key        string           `json:"key"`
		Phone      string           `json:"contact_phone"`
		GuestName  string           `json:"guest_name"`
		Stock      map[string]int64 `json:"stock"`
		StockGrams map[string]int64 `json:"stock_grams"`
	}{key + "." + quickOrderSignature(secret, key), options.AccountPhone, options.AccountName, availability, availabilityGrams})
}

func (c shopperCheckout) submitQuickOrder(w http.ResponseWriter, r *http.Request, payments *dokuPayments) {
	w.Header().Set("Cache-Control", "private, no-store")
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if r.ParseForm() != nil || r.URL.RawQuery != "" {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return
	}
	if r.PostForm.Has("from") {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return
	}
	fields := []string{"delivery_city", "inquiry_note", "order_note", "intent", "key", "total", "method", "province", "city", "postal_code", "address", "locality", "contact_phone", "guest_name", "payment_method", "whatsapp_marketing_opt_in"}
	intent := r.PostForm.Get("intent")
	if intent == "grosir" {
		// The native navigation button may belong to either the picker or the quick-order form.
		fields = append(fields, "account", "step", "base", "original")
	}
	readBasket := readCart
	if intent == "grosir" || intent == "grosir_whatsapp" {
		readBasket = readWholesaleCart
	}
	basket := readBasket(r.PostForm, fields...)
	for _, field := range fields {
		if len(r.PostForm[field]) > 1 {
			http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
			return
		}
	}
	if intent == "cart" && basket.Error == "" {
		redirectPage(w, r, basket.link("/pesan/keranjang"))
		return
	}
	if intent == "grosir_whatsapp" {
		if basket.Error != "" {
			if acceptsHTML(r) && c.renderWholesaleRecovery(w, r, basket) {
				return
			}
			http.Error(w, basket.Error, http.StatusBadRequest)
			return
		}
		redirectWholesaleInquiry(w, r, basket, r.PostForm)
		return
	}
	if intent == "grosir" {
		if basket.Error != "" {
			http.Error(w, basket.Error, http.StatusBadRequest)
			return
		}
		redirectPage(w, r, wholesaleBasketPath(basket.Query))
		return
	}
	b, _ := requestBuyer(c.store, r)
	signedIn := b.account > 0
	if signedIn {
		b.guest = nil
	}
	method, province, address := r.PostForm.Get("method"), strings.TrimSpace(r.PostForm.Get("province")), r.PostForm.Get("address")
	city, postalCode := strings.TrimSpace(r.PostForm.Get("city")), strings.TrimSpace(r.PostForm.Get("postal_code"))
	phone, guest := r.PostForm.Get("contact_phone"), r.PostForm.Get("guest_name")
	var q deliveryQuote
	var err error
	if method == "batam" || portShippingRate(method) > 0 {
		q = c.initialQuickQuote(basket)
		err = &deliveryError{"delivery-method", "Pemesanan grosir langsung dinonaktifkan. Buka halaman Grosir untuk menghubungi tim Narita melalui WhatsApp."}
	} else {
		q, err = quoteWithContact(basket, method, province, city, postalCode, address, r.PostForm.Get("payment_method"), guest, phone, signedIn, c.ready)
	}
	// Keep the street validation and its 350-character allowance independent of lookup text.
	locality := ""
	if method == "kantor_pos" {
		locality = strings.TrimSpace(r.PostForm.Get("locality"))
		if !utf8.ValidString(locality) || utf8.RuneCountInString(locality) > 150 || strings.ContainsAny(locality, "\r\n\x00") {
			locality = ""
			err = &deliveryError{"delivery-address", "Pilih kembali daerah tujuan atau isi alamat secara manual."}
		}
		if err == nil && locality != "" {
			q.ShippingStreet += "\n" + locality
			q.Address = q.ShippingStreet + ", " + q.ShippingCity + " " + q.ShippingPostalCode
		}
	}
	if err == nil {
		err = validateLegacyPromoField(r.PostForm)
	}
	p := quickOrderPage{
		Locality:     locality,
		checkoutPage: checkoutPage{Cart: basket, Quote: q, SignedIn: signedIn},
	}
	renderError := func(status int, message, field string) {
		p.Error, p.ErrorField = message, field
		if !p.Review {
			p.Quote.ContactPhone, p.Quote.Address = phone, address
			if !signedIn || method == "kantor_pos" {
				p.Quote.GuestName = strings.TrimSpace(guest)
			}
			if method == "kantor_pos" {
				p.Quote.ShippingProvince = province
				p.Quote.ShippingCity = city
				p.Quote.ShippingPostalCode = postalCode
				p.Quote.ShippingStreet = address
			}
		}
		if err := c.readStock(r, &p.Cart); err != nil {
			authUnavailable(w)
			return
		}
		c.renderQuickOrder(w, r, status, p)
	}
	if basket.Error != "" || basket.WeightGrams == 0 {
		message := basket.Error
		if message == "" {
			message = "Pilih minimal 500 g untuk melanjutkan."
		}
		renderError(http.StatusBadRequest, message, "products")
		return
	}
	if intent != "order" && intent != "place" {
		renderError(http.StatusBadRequest, "Pilih tindakan untuk melanjutkan.", "")
		return
	}
	if err != nil {
		field := ""
		var issue *deliveryError
		if errors.As(err, &issue) {
			field = issue.field
		}
		renderError(http.StatusBadRequest, err.Error(), field)
		return
	}

	if intent == "place" {
		q.ID = validatedQuickOrderKey(r, b, r.PostForm.Get("key"))
		if q.ID == "" || strconv.FormatInt(q.Total, 10) != r.PostForm.Get("total") {
			renderError(http.StatusConflict, "Periksa jumlah, ongkir, dan total terbaru sebelum memesan.", "")
			return
		}
	} else {
		if err := c.readStock(r, &p.Cart); err != nil {
			authUnavailable(w)
			return
		}
		for _, line := range p.Cart.Lines {
			if line.IsShort() {
				renderError(http.StatusConflict, fmt.Sprintf("Stok %s tersedia %s. Ubah jumlah dan coba lagi.", line.Name, catalog.FormatGramsID(line.AvailableGrams)), "products")
				return
			}
		}
		if !b.valid() {
			secret, err := ensureGuestCheckoutSession(w, r)
			if err != nil {
				authUnavailable(w)
				return
			}
			b.guest = hash(secret)
		}
		q.ID, err = checkoutKey()
		if err != nil {
			authUnavailable(w)
			return
		}
	}
	accepted, created, err := c.saveDeliveryQuote(r.Context(), b, basket, q)
	if err != nil {
		log.Printf("quick order quote: %v", err)
		authUnavailable(w)
		return
	}
	if !accepted {
		renderError(http.StatusConflict, "Formulir ini sudah digunakan. Periksa pesanan atau perbarui pilihan sebelum mencoba lagi.", "")
		return
	}
	if created {
		c.analytics.saveQuoteAttribution(r.Context(), r, q.ID)
		c.analytics.sendBasketEvent(r, basket, "begin_checkout")
	}
	if intent == "order" {
		if created {
			c.meta.beginCheckout(w, r, q.ID, basket, "/")
		}
		reviewPath := "/pesan/cepat/" + q.ID
		params := url.Values{}
		if locality != "" {
			params.Set("lookup", "1")
		}
		if len(params) > 0 {
			reviewPath += "?" + params.Encode()
		}
		redirectPage(w, r, reviewPath+"#quick-order")
		return
	}

	id, reserved, err := c.confirmOrder(r.Context(), b, q.ID)
	var shortage *sqlite.StockShortage
	if errors.As(err, &shortage) {
		if stockErr := c.readStock(r, &p.Cart); stockErr != nil {
			authUnavailable(w)
			return
		}
		var parts []string
		seen := make(map[string]bool)
		for _, line := range p.Cart.Lines {
			if line.Qty > 0 && slices.Contains(shortage.Variants, catalog.StorageKey(line.Key)) && !seen[line.Key] {
				seen[line.Key] = true
				parts = append(parts, fmt.Sprintf("%s tersedia %s", line.Name, catalog.FormatGramsID(line.AvailableGrams)))
			}
		}
		message := "Stok berubah. Sesuaikan jumlah yang dipesan dan coba lagi."
		if len(parts) > 0 {
			message = "Stok " + strings.Join(parts, ", ") + ". Ubah jumlah dan coba lagi."
		}
		renderError(http.StatusConflict, message, "products")
		return
	}
	if err != nil {
		log.Printf("quick order reservation: %v", err)
		authUnavailable(w)
		return
	}
	// ReserveQuote skips basket validation on an idempotent replay.
	if reserved.WeightGrams > 0 {
		c.meta.beginCheckout(w, r, q.ID, reserved, "/")
		c.meta.recordOrderAttribution(w, r, id)
	}
	if q.PaymentMethod == payOnline {
		r.SetPathValue("id", strconv.FormatInt(id, 10))
		payments.start(w, r, false)
		return
	}
	w.Header().Add("Vary", "Accept")
	if r.Header.Get("Accept") == inlinePickupReceipt {
		c.renderQuickPickupReceipt(w, r, b, id)
		return
	}
	redirectPage(w, r, fmt.Sprintf("/orders/%d", id))
}

func (c shopperCheckout) renderQuickPickupReceipt(w http.ResponseWriter, r *http.Request, b checkoutBuyer, id int64) {
	receipt := struct {
		ID, Kg, Grams, Total int64
		WeightLabel          string
	}{ID: id}
	err := c.store.QueryRowContext(r.Context(), `SELECT total_kg,CASE WHEN total_grams>0 THEN total_grams ELSE total_kg*1000 END,total FROM orders
		WHERE id=? AND payment_method=? AND (account_id=? OR guest_browser_hash=?)`,
		id, payAtPickup, b.accountValue(), b.guest).Scan(&receipt.Kg, &receipt.Grams, &receipt.Total)
	receipt.WeightLabel = catalog.FormatGramsID(receipt.Grams)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		authUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := c.views.ExecuteTemplate(w, "quick-pickup-receipt", receipt); err != nil {
		log.Printf("quick pickup receipt template: %v", err)
	}
}
