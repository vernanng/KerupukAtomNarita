package httpserver

import (
	"bytes"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

func startQuickOrderFixture(t *testing.T, buyer *authBrowser) string {
	t.Helper()
	result := buyer.request(http.MethodGet, "/pesan/cepat/start", nil)
	var payload struct {
		Key   string
		Stock map[string]int64
	}
	if result.Code != 200 || result.Header().Get("Cache-Control") != "private, no-store" ||
		json.Unmarshal(result.Body.Bytes(), &payload) != nil || len(payload.Key) != 97 ||
		len(payload.Stock) != 4 {
		t.Fatalf("quick order did not return a private quote key and stock: %d", result.Code)
	}
	return payload.Key
}

func quickOrderFixture() url.Values {
	return url.Values{
		"bulat": {"2"}, "panjang": {"1"}, "method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Uji"}, "contact_phone": {"081234567890"},
	}
}

func TestQuickOrderPlaceAndConcurrentRetry(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, other := browser(), browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	form := quickOrderFixture()
	form.Set("intent", "place")
	form.Set("key", startQuickOrderFixture(t, guest))
	cookie := guest.cookies[guestCheckoutCookie]
	if cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("missing private checkout cookie")
	}
	form.Set("total", "359999")
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "")
	form.Set("total", "360000")
	startQuickOrderFixture(t, other)
	accessCode(t, other.request(http.MethodPost, "/pesan/cepat", form), 409, "")
	var existing int
	if err := store.QueryRow("SELECT COUNT(*) FROM orders").Scan(&existing); err != nil || existing != 0 {
		t.Fatalf("unconfirmed or foreign quote reserved stock: %d %v", existing, err)
	}

	var group sync.WaitGroup
	locations := make(chan string, 2)
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(cookie)
			result := httptest.NewRecorder()
			guest.handler.ServeHTTP(result, req)
			if result.Code != 303 {
				t.Errorf("concurrent checkout returned %d", result.Code)
			}
			locations <- result.Header().Get("Location")
		}()
	}
	group.Wait()
	first, second := <-locations, <-locations
	if first != "/orders/1" || second != first {
		t.Fatalf("duplicate checkout returned %q and %q", first, second)
	}
	var total, bulat, panjang, count int
	if err := store.QueryRow("SELECT total,(SELECT kg FROM online_stock WHERE variant='bulat'),(SELECT kg FROM online_stock WHERE variant='panjang'),(SELECT count(*) FROM orders) FROM orders WHERE id=1 AND status='pickup_unpaid'").
		Scan(&total, &bulat, &panjang, &count); err != nil || total != 360000 || bulat != 5 || panjang != 6 || count != 1 {
		t.Fatalf("wrong order or stock: total=%d bulat=%d panjang=%d count=%d error=%v", total, bulat, panjang, count, err)
	}
	form.Set("panjang", "2")
	form.Set("total", "480000")
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "")
	form.Set("panjang", "10")
	form.Set("total", "1440000")
	form.Set("key", startQuickOrderFixture(t, guest))
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "Stok Panjang tersedia 6 kg. Ubah jumlah dan coba lagi.")

	// Multiple short variants name each variant and its available kg.
	form.Set("bulat", "8")
	form.Set("panjang", "9")
	form.Set("total", "2040000")
	form.Set("key", startQuickOrderFixture(t, guest))
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "Stok Bulat tersedia 5 kg, Panjang tersedia 6 kg. Ubah jumlah dan coba lagi.")
}

func TestQuickOrderGetRedirectsToProducts(t *testing.T) {
	_, browser := authFixture(t, nil)
	guest := browser()
	res := guest.request(http.MethodGet, "/pesan/cepat", nil)
	expectRedirect(t, res, "/#produk")
	if res.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected Cache-Control %q", res.Header().Get("Cache-Control"))
	}
	req := httptest.NewRequest(http.MethodGet, testOrigin+"/pesan/cepat", nil)
	req.Header.Set("HX-Request", "true")
	hx := httptest.NewRecorder()
	guest.handler.ServeHTTP(hx, req)
	if hx.Code != http.StatusNoContent || !strings.Contains(hx.Header().Get("HX-Location"), `"/#produk"`) {
		t.Fatalf("HTMX GET /pesan/cepat returned %d %q", hx.Code, hx.Header().Get("HX-Location"))
	}
}

func TestQuickOrderImplicitSubmitReviewsBeforePlacement(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest := browser()
	home := guest.request("GET", "/", nil).Body.String()
	// Implicit Enter activates the first submit button in tree order. This
	// button must exist even when JS upgrades the visible button to "place".
	before, _, found := strings.Cut(home, `<button hidden form="quick-basket" type="submit" name="intent" value="order">`)
	if !found || strings.Contains(before, `form="quick-basket"`) || strings.Contains(before, `id="quick-basket"`) ||
		strings.LastIndex(before, "<noscript>") > strings.LastIndex(before, "</noscript>") {
		t.Fatal("implicit Enter must select retail review with or without scripting")
	}
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	form := quickOrderFixture()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("inquiry_note", "Untuk grosir")
	form.Set("intent", "order")
	res := guest.request("POST", "/pesan/cepat", form)
	if res.Code != 303 || !strings.HasPrefix(res.Header().Get("Location"), "/pesan/cepat/") {
		t.Fatalf("expected retail review, got %d %q", res.Code, res.Header().Get("Location"))
	}
	var orders, quotes int
	if err := store.QueryRow("SELECT (SELECT count(*) FROM orders), (SELECT count(*) FROM delivery_quotes)").Scan(&orders, &quotes); err != nil || orders != 0 || quotes != 1 {
		t.Fatalf("expected one quote and no orders, got %d quotes and %d orders, err %v", quotes, orders, err)
	}
}

func TestQuickOrderNativeReview(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, other := browser(), browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	f := quickOrderFixture()
	f.Set("order_note", "Pisahkan kemasan")
	f.Set("intent", "cart")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", f), "/pesan/keranjang?bulat=2&panjang=1")
	f.Set("intent", "order")
	result := guest.request(http.MethodPost, "/pesan/cepat", f)
	destination := result.Header().Get("Location")
	path, fragment, _ := strings.Cut(destination, "#")
	key := strings.TrimPrefix(path, "/pesan/cepat/")
	if result.Code != 303 || len(key) != 32 || fragment != "quick-order" {
		t.Fatalf("native review did not keep the shopper at the form: %d %q", result.Code, destination)
	}
	review := guest.request(http.MethodGet, path, nil)
	if review.Code != 200 || review.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("private quote unavailable: %d", review.Code)
	}
	accessCode(t, review, 200, `name="inquiry_note" form="quote-basket" autocomplete="off"`)
	if strings.Contains(review.Body.String(), "Pisahkan kemasan") {
		t.Fatal("retail review carried over an inquiry note")
	}
	accessCode(t, review, 200, `href="`+path+`?ubah=1#quick-order"`)
	edit := guest.request("GET", path+"?ubah=1", nil)
	for _, want := range []string{`class="warisan-order"`, `value="Tamu Uji"`, `data-order-weight>3 kg`, `value="6281234567890"`} {
		accessCode(t, edit, 200, want)
	}
	startQuickOrderFixture(t, other)
	accessCode(t, other.request("GET", path+"?ubah=1", nil), 404, "")
	accessCode(t, other.request(http.MethodGet, path, nil), 404, "")
	var orders int
	if err := store.QueryRow("SELECT count(*) FROM orders").Scan(&orders); err != nil || orders != 0 {
		t.Fatalf("native review placed an order: %d %v", orders, err)
	}
	expectRedirect(t, guest.request(http.MethodPost, "/checkout/quotes/"+key+"/reserve", nil), "/orders/1")
}

func TestPaymentLinkDefaults(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest := browser()
	accessCode(t, guest.request("GET", "/?bulat=1", nil), 200, `name="method" value="pickup"`)
	handler, err := serverWithDoku(store, nil, "", &dokuPayments{store: store, ready: true})
	if err != nil {
		t.Fatal(err)
	}
	guest.handler = handler
	for _, path := range []string{"/", "/?bulat=1", "/?lanjut=1&bulat=50"} {
		page := guest.request("GET", path, nil)
		accessCode(t, page, 200, `value="kantor_pos" selected`)
		accessCode(t, page, 200, `data-order-shipping>Pilih provinsi tujuan`)
		accessCode(t, page, 200, `data-order-total>—`)
		accessCode(t, page, 200, `value="online" selected`)
	}
	for _, path := range []string{"/checkout?bulat=1", "/pesan/checkout?bulat=50"} {
		accessCode(t, guest.request("GET", path, nil), 200, `value="kantor_pos" checked`)
	}
	accessCode(t, guest.request("GET", "/pesan/checkout?bulat=51", nil), 200, `value="pickup" required checked`)
	form := quickOrderFixture()
	form.Set("contact_phone", "1")
	form.Set("intent", "order")
	rejected := guest.request("POST", "/pesan/cepat", form)
	accessCode(t, rejected, 400, `value="pickup" selected`)
	accessCode(t, rejected, 400, `value="at_pickup" selected`)
}

func TestGrosirUsesCurrentBasket(t *testing.T) {
	_, newBrowser := authFixture(t, nil)
	guest := newBrowser()
	guest.request("POST", "/pesan/keranjang", url.Values{"action": {"panjang:5"}, "account": {"0"}})
	const intro = "Halo Narita, saya ingin meminta penawaran grosir untuk Kerupuk Atom Narita berikut:"
	const generic = "Halo Narita, saya ingin informasi lebih lanjut tentang pesanan grosir Kerupuk Atom Narita."
	check := func(b *authBrowser, path, want string) {
		t.Helper()
		expectRedirect(t, b.request("GET", path, nil), storeWhatsAppURL+"?text="+url.QueryEscape(want))
	}
	page := guest.request("GET", "/grosir?basket=1&panjang=2&bulat-500g=3&delivery_city=Batam", nil)
	accessCode(t, page, 200, `href="/grosir?basket=1&amp;bulat-500g=3&amp;panjang=2" aria-current="page"`)
	empty := guest.request("GET", "/grosir?basket=1", nil)
	accessCode(t, empty, 200, `href="/grosir?basket=1" aria-current="page"`)
	accessCode(t, empty, 200, `data-wholesale-basket=""`)
	for _, field := range []string{`name="basket" value="1"`, `name="panjang" value="2"`, `name="bulat-500g" value="3"`} {
		accessCode(t, page, http.StatusOK, field)
	}
	if strings.Contains(page.Body.String(), `value="Batam"`) {
		t.Fatal("new inquiry prefilled a city")
	}
	check(guest, "/grosir/whatsapp", intro+"\n- Panjang, 1 kg: 5 kemasan")
	check(guest, "/grosir/whatsapp?basket=1&bulat-500g=3&panjang=2", intro+"\n- Bulat, 500 g: 3 kemasan\n- Panjang, 1 kg: 2 kemasan")
	check(guest, "/grosir/whatsapp?basket=1&bulat-500g=0&panjang=1", intro+"\n- Panjang, 1 kg: 1 kemasan")
	const batamDestination = "\nKota tujuan: Batam\nMohon informasi ongkir ke Batam."
	check(guest, "/grosir/whatsapp?basket=1&delivery_city=Batam", generic+batamDestination)
	check(guest, "/grosir/whatsapp?basket=1&panjang=2&delivery_city=Batam&order_note=++Satu+%26+dua++", intro+"\n- Panjang, 1 kg: 2 kemasan\nCatatan pesanan: Satu & dua"+batamDestination)
	check(guest, "/grosir/whatsapp?basket=1&delivery_city=Batam&order_note=Hubungi+saya", generic+"\nCatatan pertanyaan: Hubungi saya"+batamDestination)
	check(guest, "/grosir/whatsapp?basket=1&order_note=++", generic)
	check(guest, "/grosir/whatsapp?basket=1", generic)
	check(guest, "/grosir/whatsapp?basket=1&delivery_city=++", generic)
	check(guest, "/grosir/whatsapp?delivery_city=Batam", intro+"\n- Panjang, 1 kg: 5 kemasan"+batamDestination)
	singleURL := storeWhatsAppURL + "?text=" + url.QueryEscape(intro+"\n- Bulat, 500 g: 4 kemasan")
	expectRedirect(t, guest.request("GET", "/grosir/whatsapp?basket=1&bulat-500g=4", nil), singleURL)
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"intent": {"grosir_whatsapp"}, "bulat-500g": {"4"}, "contact_phone": {"081234567890"},
	}), singleURL)
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"intent": {"grosir_whatsapp"}, "order_note": {"  Hubungi saya  "}, "delivery_city": {"Batam"},
	}), storeWhatsAppURL+"?text="+url.QueryEscape(generic+"\nCatatan pertanyaan: Hubungi saya"+batamDestination))
	city := "Tanjung Pinang & Sekitar"
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"intent": {"grosir_whatsapp"}, "bulat-500g": {"4"}, "delivery_city": {" " + city + " "}, "order_note": {"  Pisahkan A & B  "},
	}), singleURL+url.QueryEscape("\nCatatan pesanan: Pisahkan A & B\nKota tujuan: "+city+"\nMohon informasi ongkir ke "+city+"."))
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"intent": {"grosir_whatsapp"}, "bulat-500g": {"4"}, "delivery_city": {""}, "order_note": {"　 "},
	}), singleURL)
	for _, invalid := range []string{"a\nb", "a\u2028b", "a\u2029b", strings.Repeat("x", 101)} {
		accessCode(t, guest.request("GET", "/grosir/whatsapp?delivery_city="+url.QueryEscape(invalid), nil), 400, "Kota tujuan tidak valid.")
		accessCode(t, guest.request("POST", "/pesan/cepat", url.Values{"intent": {"grosir_whatsapp"}, "delivery_city": {invalid}}), 400, "Kota tujuan tidak valid.")
	}
	for _, invalid := range []string{"a\nb", "a\u2028b"} {
		accessCode(t, guest.request("GET", "/grosir/whatsapp?order_note="+url.QueryEscape(invalid), nil), 400, "Catatan tidak valid.")
		accessCode(t, guest.request("POST", "/pesan/cepat", url.Values{"intent": {"grosir_whatsapp"}, "order_note": {invalid}}), 400, "Catatan tidak valid.")
	}
	check(newBrowser(), "/grosir/whatsapp", generic)
	check(guest, "/grosir/whatsapp", intro+"\n- Panjang, 1 kg: 5 kemasan")
	accessCode(t, guest.request("GET", "/grosir?basket=1&panjang=1&panjang=2", nil), 400, "Keranjang tidak valid.")
}

func TestGrosirWhatsAppInquiry(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest := browser()
	checkGrosirPage := func(res *httptest.ResponseRecorder) {
		if res.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("grosir Cache-Control = %q", res.Header().Get("Cache-Control"))
		}
		for _, want := range []string{
			"Ingin informasi lebih lanjut tentang pesanan grosir?",
			`action="/grosir/whatsapp"`,
			`name="delivery_city"`,
			`name="inquiry_note"`,
			"Hubungi via WhatsApp",
			`href="/#produk"`,
			`href="/grosir" aria-current="page">Grosir</a>`,
		} {
			accessCode(t, res, http.StatusOK, want)
		}
		body := res.Body.String()
		for _, forbidden := range []string{`action="/pesan/cepat"`, `id="delivery-method"`, `value="batam"`, `Pembayaran online`, "628983703325"} {
			if strings.Contains(body, forbidden) {
				t.Errorf("/grosir leaked buying UI fragment %s", forbidden)
			}
		}
	}
	checkGrosirPage(guest.request("GET", "/grosir", nil))

	handler, err := serverWithDoku(store, nil, "", &dokuPayments{store: store, ready: true})
	if err != nil {
		t.Fatal(err)
	}
	guest.handler = handler
	home := guest.request("GET", "/", nil)
	accessCode(t, home, 200, `href="/grosir?basket=1">Grosir</a>`)
	for _, want := range []string{`id="delivery-method"`, `value="pickup"`, `value="kantor_pos"`, `id="postal-query"`, `id="delivery-address"`} {
		accessCode(t, home, 200, want)
	}
	for _, wholesaleOnly := range []string{`value="batam"`, `value="karimun"`, `value="tanjung_batu"`} {
		if strings.Contains(home.Body.String(), wholesaleOnly) {
			t.Errorf("homepage quick-order form leaked wholesale option %s", wholesaleOnly)
		}
	}
	checkGrosirPage(guest.request("GET", "/grosir", nil))
	checkGrosirPage(guest.request("GET", "/grosir?bulat=20", nil))
	accessCode(t, guest.request("POST", "/grosir", nil), http.StatusMethodNotAllowed, "")

	native := `form="quick-basket" formaction="/pesan/cepat" type="submit" name="intent" value="grosir" formnovalidate`
	if strings.Count(home.Body.String(), native) != 2 {
		t.Fatal("homepage header and FAQ must submit the visible basket")
	}
	for _, path := range []string{"/pesan?bulat=20", "/pesan/keranjang?bulat=20"} {
		accessCode(t, guest.request("GET", path, nil), 200, `form="edit-cart" formaction="/pesan/cepat"`)
	}
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"bulat": {"20"}, "panjang": {"0"}, "intent": {"grosir"}, "contact_phone": {"081234567890"}, "address": {"Moro"},
	}), "/grosir?basket=1&bulat=20")
	expectRedirect(t, guest.request("POST", "/pesan/cepat", url.Values{
		"bulat": {""}, "intent": {"grosir"}, "account": {"0"}, "step": {"cart"}, "original": {"bulat=20"}, "base": {"bulat=20"},
	}), "/grosir?basket=1")

	fromGrosir := quickOrderFixture()
	fromGrosir.Set("from", "grosir")
	fromGrosir.Set("intent", "order")
	accessCode(t, guest.request("POST", "/pesan/cepat", fromGrosir), http.StatusBadRequest, "Formulir tidak valid.")

	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"batam", "karimun", "tanjung_batu"} {
		form := quickOrderFixture()
		form.Del("panjang")
		form.Set("bulat", "20")
		form.Set("intent", "order")
		form.Set("method", method)
		form.Set("address", "Alamat Uji")
		form.Set("payment_method", "online")
		accessCode(t, guest.request("POST", "/pesan/cepat", form), http.StatusBadRequest, "Pemesanan grosir langsung dinonaktifkan.")
	}
	var quotes, orders int
	if err := store.QueryRow("SELECT (SELECT COUNT(*) FROM delivery_quotes), (SELECT COUNT(*) FROM orders)").Scan(&quotes, &orders); err != nil || quotes != 0 || orders != 0 {
		t.Fatalf("disabled wholesale quick order wrote records: quotes=%d orders=%d err=%v", quotes, orders, err)
	}

	// Legacy saved quick quotes from before release keep review links working and reset wholesale shipping on edit.
	startQuickOrderFixture(t, guest)
	guestHash := hash(guest.cookies[guestCheckoutCookie].Value)
	now := time.Now().Unix()
	if _, err := store.Exec(`INSERT INTO delivery_quotes (id,guest_browser_hash,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,payment_method,contact_phone,guest_name,created_at)
		VALUES ('legacy-pos-quote', ?, 'bulat=2', 'kantor_pos', 'Jl. Kebon Sirih No. 5, Jakarta Pusat 10110', 'dki_jakarta', 240000, 87300, 2, 'online', '081234567890', 'Tamu Pos', ?),
		       ('legacy-batam-quote', ?, 'bulat=20', 'batam', 'Alamat Batam Lama', '', 2400000, 40000, 20, 'online', '081234567890', 'Tamu Batam', ?)`,
		guestHash, now, guestHash, now); err != nil {
		t.Fatal(err)
	}
	legacyReview := guest.request("GET", "/pesan/cepat/legacy-pos-quote?from=grosir", nil)
	accessCode(t, legacyReview, http.StatusOK, "Rp 327.300")
	if strings.Contains(legacyReview.Body.String(), "from=grosir") {
		t.Fatal("legacy quick review propagated from=grosir into edit link")
	}
	legacyEdit := guest.request("GET", "/pesan/cepat/legacy-pos-quote?ubah=1&from=grosir", nil)
	accessCode(t, legacyEdit, http.StatusOK, "Pilih varian kerupuk")
	if strings.Contains(legacyEdit.Body.String(), `name="from"`) {
		t.Fatal("legacy quick edit rendered hidden from=grosir field")
	}
	accessCode(t, guest.request("GET", "/pesan/cepat/legacy-pos-quote?from=unexpected", nil), http.StatusBadRequest, invalidVariant)

	batamEdit := guest.request("GET", "/pesan/cepat/legacy-batam-quote?ubah=1", nil)
	for _, want := range []string{`value="pickup" selected`, `data-order-shipping>Rp 0`, `data-order-total>Rp 2.400.000`} {
		accessCode(t, batamEdit, http.StatusOK, want)
	}
	if strings.Contains(batamEdit.Body.String(), "Alamat Batam Lama") {
		t.Fatal("legacy wholesale quick edit leaked cleared Batam address")
	}
}

func TestQuickOrderOnlineUsesSavedDokuAmount(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest := browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=30 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	const merchant, secret = "fixture-merchant", "fixture-key"
	const origin, payURL = "https://shop.example", "https://staging.doku.com/checkout-link-v2/quick-order"
	calls := 0
	d := &dokuPayments{store: store, origin: origin, ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	d.client.Transport = dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var sent struct {
			Order struct {
				doku.Order
				Return string `json:"callback_url"`
			} `json:"order"`
		}
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.Order.Amount != 327300 ||
			sent.Order.Return != origin+"/orders/1/terima-kasih/"+dokuReturnToken(secret, 1, sent.Order.Reference, r.Header.Get("Request-Id")) {
			t.Fatalf("DOKU did not use sealed order amount and return path: %#v, %v", sent.Order, err)
		}
		body, _ := json.Marshal(map[string]any{"response": map[string]any{"order": sent.Order.Order, "payment": map[string]string{"url": payURL}}})
		stamp, id := r.Header.Get("Request-Timestamp"), r.Header.Get("Request-Id")
		headers := make(http.Header)
		headers.Set("Client-Id", merchant)
		headers.Set("Request-Id", id)
		headers.Set("Response-Timestamp", stamp)
		headers.Set("Signature", fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, body, true))
		return &http.Response{StatusCode: 200, Header: headers, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})
	handler, err := serverWithDoku(store, nil, "", d)
	if err != nil {
		t.Fatal(err)
	}
	guest.handler = handler
	form := quickOrderFixture()
	form.Del("panjang")
	form.Set("bulat", "2")
	form.Set("method", "kantor_pos")
	form.Set("province", "dki_jakarta")
	form.Set("city", "Jakarta Pusat")
	form.Set("postal_code", "10110")
	form.Set("address", "Jl. Kebon Sirih No. 5")
	form.Set("payment_method", "online")
	form.Set("intent", "place")
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("total", "327300")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), payURL)
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), payURL)
	if calls != 1 {
		t.Fatalf("DOKU started %d times for a single order", calls)
	}
}

func TestQuickOrderBeginCheckout(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=40 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	events := make(chan []byte, 2)
	sender := &storeAnalytics{
		endpoint: "https://analytics.example.test/collect",
		client: &http.Client{Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
			body, err := io.ReadAll(r.Body)
			if err == nil {
				events <- body
			}
			return &http.Response{StatusCode: 204, Body: http.NoBody}, err
		})},
		slots: make(chan struct{}, 1),
	}
	checkout := shopperCheckout{
		store: store, analytics: sender, ready: true,
		views: template.Must(template.New("home-page").Parse("Quick checkout")),
	}
	const privateAddress = "Alamat Uji untuk Pengiriman"
	form := quickOrderFixture()
	form.Del("panjang")
	form.Set("bulat", "2")
	form.Set("method", "kantor_pos")
	form.Set("province", "dki_jakarta")
	form.Set("city", "Jakarta Pusat")
	form.Set("postal_code", "10110")
	form.Set("address", privateAddress)
	form.Set("payment_method", "online")
	guest := browser()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("intent", "place")
	form.Set("total", "327299")
	request := func(consent bool, path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(&http.Cookie{Name: "narita_ga_client", Value: "123.456"})
		if consent {
			req.AddCookie(&http.Cookie{Name: "narita_statistik", Value: "yes"})
		}
		res := httptest.NewRecorder()
		checkout.submitQuickOrder(res, req, nil)
		sender.slots <- struct{}{}
		<-sender.slots
		return res
	}
	const path = "/pesan/cepat"
	accessCode(t, request(true, path), 409, "")
	if len(events) != 0 {
		t.Fatal("invalid total queued a begin_checkout event")
	}
	form.Set("intent", "order")
	accessCode(t, request(false, path), 303, "")
	if len(events) != 0 {
		t.Fatal("checkout without consent queued a begin_checkout event")
	}
	accessCode(t, request(true, path), 303, "")
	if len(events) != 1 {
		t.Fatal("consented checkout did not queue exactly one event")
	}
	body := <-events
	var data struct {
		Events []struct {
			Name   string
			Params struct {
				Currency string
				Value    int
				Items    []struct{ Quantity int }
			}
		}
	}
	if err := json.Unmarshal(body, &data); err != nil || len(data.Events) != 1 {
		t.Fatalf("invalid event body: %s", body)
	}
	event := data.Events[0]
	if event.Name != "begin_checkout" || event.Params.Value != 240000 || event.Params.Currency != "IDR" ||
		len(event.Params.Items) != 1 || event.Params.Items[0].Quantity != 2 {
		t.Fatalf("unexpected event payload: %s", body)
	}
	for _, field := range []string{privateAddress, form.Get("guest_name"), form.Get("contact_phone"), form.Get("key")} {
		if strings.Contains(string(body), field) {
			t.Fatal("event payload exposes checkout data")
		}
	}

	form.Set("intent", "place")
	form.Set("payment_method", "at_pickup")
	form.Set("method", "pickup")
	form.Del("province")
	form.Del("city")
	form.Del("postal_code")
	form.Del("address")
	form.Set("total", "240000")
	expectRedirect(t, request(true, path), "/orders/1")
	expectRedirect(t, request(true, path), "/orders/1")
	if len(events) != 1 {
		t.Fatalf("quick checkout retries queued %d events", len(events))
	}
}

func TestQuickPickupInlineReceipt(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, other := browser(), browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	form := quickOrderFixture()
	form.Set("intent", "place")
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("total", "360000")
	startQuickOrderFixture(t, other)
	submit := func(buyer *authBrowser) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Accept", inlinePickupReceipt)
		req.AddCookie(buyer.cookies[guestCheckoutCookie])
		result := httptest.NewRecorder()
		buyer.handler.ServeHTTP(result, req)
		return result
	}

	blocked := submit(other)
	if blocked.Code != http.StatusConflict || strings.Contains(blocked.Body.String(), "quick-receipt-title") {
		t.Fatalf("foreign client saw receipt: %d", blocked.Code)
	}
	for range 2 {
		receipt := submit(guest)
		page := receipt.Body.String()
		if receipt.Code != http.StatusOK || receipt.Header().Get("Cache-Control") != "private, no-store" ||
			receipt.Header().Get("Location") != "" || !strings.Contains(page, "<dd>3 kg</dd>") ||
			!strings.Contains(page, "<dd>Rp 360.000</dd>") || !strings.Contains(page, `href="/orders/1"`) ||
			!strings.Contains(page, `href="/?belanja=baru#produk">Belanja lagi</a>`) ||
			strings.Contains(page, "Tamu Uji") || strings.Contains(page, "081234567890") || strings.Contains(page, "<form") {
			t.Fatalf("invalid inline receipt: %d %s", receipt.Code, page)
		}
	}
	// Reloading the storefront via "Belanja lagi" (1st or repeated click) always serves a clean storefront.
	for _, again := range []string{"/?belanja=baru", "/?belanja=baru&r=1700000001"} {
		fresh := guest.request(http.MethodGet, again, nil)
		body := fresh.Body.String()
		if fresh.Code != http.StatusOK || !strings.Contains(body, `class="warisan-order"`) || strings.Contains(body, `data-private-navigation`) {
			t.Fatalf("GET %s did not return a clean storefront: %d", again, fresh.Code)
		}
	}
	accessCode(t, guest.request(http.MethodGet, "/orders/1", nil), http.StatusOK, "Rp 360.000")
	accessCode(t, other.request(http.MethodGet, "/orders/1", nil), http.StatusNotFound, "")
	var count, total, bulat, panjang int
	if err := store.QueryRow(`SELECT COUNT(*),SUM(total),
		(SELECT kg FROM online_stock WHERE variant='bulat'),
		(SELECT kg FROM online_stock WHERE variant='panjang') FROM orders`).
		Scan(&count, &total, &bulat, &panjang); err != nil || count != 1 || total != 360000 || bulat != 5 || panjang != 6 {
		t.Fatalf("order retry affected stock or total: %d %d %d %d %v", count, total, bulat, panjang, err)
	}
}
