package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestProductPackSelectorUsesCatalogPrices(t *testing.T) {
	_, browser := authFixture(t, nil)
	for _, path := range []string{"/produk/bulat", "/produk/bulat-500g"} {
		page := browser().request("GET", path, nil)
		accessCode(t, page, http.StatusOK, "<strong>500 g</strong><span>"+rupiah(products[0].PackPrice(500))+"</span>")
		accessCode(t, page, http.StatusOK, "<strong>1 kg</strong><span>"+rupiah(products[0].PackPrice(1000))+"</span>")
	}
}

func TestCheckoutVariantPhotos(t *testing.T) {
	_, browser := authFixture(t, nil)
	guest := browser()
	image := regexp.MustCompile(`<img src="/static/((?:sample|varian)-[^"/]+\.webp[^"/]*)"`)
	want := []string{
		"varian-bulat.webp?v=4", "varian-warna-warni-bulat.webp?v=4", "varian-panjang.webp?v=4", "varian-warna-warni-panjang.webp?v=4",
	}
	for _, path := range []string{"/pesan", "/checkout", "/pesan/keranjang?bulat=1&panjang=1&warna-warni-panjang=1&warna-warni-bulat=1"} {
		t.Run(path, func(t *testing.T) {
			w := guest.request("GET", path, nil)
			if w.Code != http.StatusOK {
				t.Fatalf("GET %s returned %d", path, w.Code)
			}
			var got []string
			for _, match := range image.FindAllStringSubmatch(w.Body.String(), -1) {
				got = append(got, match[1])
			}
			if !slices.Equal(got, want) {
				t.Errorf("variant photos = %v, want %v", got, want)
			}
		})
	}
}

func TestWarnaWarniBulatCheckout(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	guest, customer, staff := browser(), browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)

	checkPage := func(w *httptest.ResponseRecorder, status int, want ...string) string {
		t.Helper()
		body := w.Body.String()
		if w.Code != status {
			t.Fatalf("HTTP %d, want %d: %s", w.Code, status, body)
		}
		for _, value := range want {
			if !strings.Contains(body, value) {
				t.Fatalf("response missing %q", value)
			}
		}
		return body
	}
	checkStock := func(bulat, warna, orders int) {
		t.Helper()
		var oldStock, newStock, count int
		err := store.QueryRow(`SELECT (SELECT kg FROM online_stock WHERE variant='bulat'),
			(SELECT kg FROM online_stock WHERE variant='warna-warna-bulat'), (SELECT count(*) FROM orders)`).Scan(&oldStock, &newStock, &count)
		if err != nil || oldStock != bulat || newStock != warna || count != orders {
			t.Fatalf("stock (Bulat, Warna Warni Bulat)=(%d,%d), orders=%d: %v", oldStock, newStock, count, err)
		}
	}

	const variant = "warna-warni-bulat"
	const legacy = "warna-warna-bulat"
	initial := [4]string{"0", "0", "0", "0"}
	beforeColor := [4]string{"5", "0", "0", "0"}
	expectRedirect(t, staff.request("POST", stockPath, stockForm(initial, beforeColor)), stockSavedPath)
	checkStock(5, 0, 0)
	checkPage(staff.request("GET", "/admin/stok", nil), 200, "Warna Warni Bulat", `id="stock-warna-warni-bulat" name="warna-warni-bulat"`)
	checkPage(guest.request("GET", "/checkout", nil), 200, "Warna Warni Bulat</h2>\n<p class=\"checkout-product__stock\">Stok habis</p>")
	for _, invalid := range []string{"-1", "1.5", "1&warna-warni-bulat=2", "4294967296"} {
		checkPage(guest.request("GET", "/pesan/keranjang?bulat=2&"+variant+"="+invalid, nil), 400, "Masukkan jumlah kemasan bulat", "Rp 240.000")
	}
	const selection = "?bulat=2&warna-warni-bulat=1"
	checkPage(guest.request("GET", "/pesan/keranjang"+selection, nil), 200, `aria-label="+5 × 1 kg Warna Warni Bulat"`, `value="warna-warni-bulat:5"`, `name="base" value="bulat=2&amp;warna-warni-bulat=1"`, "Rp 360.000")
	legacySelection := "?bulat=2&" + legacy + "=1"
	checkPage(guest.request("GET", "/pesan/keranjang"+legacySelection, nil), 200,
		`id="product-`+legacy+`"`, `name="`+variant+`" value="1"`, "Warna Warni Bulat", "Rp 360.000")
	expectRedirect(t, guest.request("GET", "/pesan/keranjang"+legacySelection+"&lanjut=1", nil), "/pesan/checkout"+selection)
	checkPage(guest.request("GET", "/pesan/keranjang"+selection+"&"+legacy+"=0", nil), 400, "Masukkan jumlah kemasan bulat", "Rp 240.000")
	checkPage(guest.request("GET", "/pesan/checkout"+selection, nil), 200, `next=%2Fpesan%2Fcheckout%3Fbulat%3D2%26warna-warni-bulat%3D1`)
	body := checkPage(customer.request("GET", "/pesan/checkout"+selection, nil), 200, `name="warna-warni-bulat" value="1"`)
	key := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(body)
	if len(key) != 2 {
		t.Fatal("delivery form is missing its quote key")
	}
	quote := "/checkout/quotes/" + key[1]
	form := url.Values{"key": {key[1]}, "bulat": {"2"}, variant: {"1"}, "method": {"pickup"}, "total": {"1"}, "contact_phone": {"6281122201"}}
	form.Set(legacy, "1")
	checkPage(customer.request("POST", "/checkout/quotes", form), 400, "Periksa kembali jumlah pesanan.")
	form.Del(legacy)
	expectRedirect(t, customer.request("POST", "/checkout/quotes", form), quote)
	form.Del(variant)
	form.Set(legacy, "1")
	expectRedirect(t, customer.request("POST", "/checkout/quotes", form), quote)
	var storedCart string
	if err := store.QueryRow("SELECT cart FROM delivery_quotes WHERE id=?", key[1]).Scan(&storedCart); err != nil || storedCart != "bulat=2&"+legacy+"=1" {
		t.Fatalf("stored cart = %q, err = %v", storedCart, err)
	}
	checkPage(customer.request("GET", quote, nil), 200, "Warna Warni Bulat · 1 kg", "Rp 360.000")
	checkPage(customer.request("POST", quote+"/reserve", nil), 409, "Stok tidak cukup untuk Warna Warni Bulat.")
	checkStock(5, 0, 0)

	beforeReserve := [4]string{"5", "0", "0", "3"}
	expectRedirect(t, staff.request("POST", stockPath, stockForm(beforeColor, beforeReserve)), stockSavedPath)
	restocked := checkPage(guest.request("GET", "/checkout", nil), 200, `aria-label="+1 × 1 kg Warna Warni Bulat" >+1</button>`)
	if strings.Contains(restocked, "Stok online") || strings.Contains(restocked, "Warna Warni Bulat</h2>\n<p class=\"checkout-product__stock\">Stok habis</p>") {
		t.Fatalf("restocked /checkout still showed stock count or sold-out badge: %s", restocked)
	}
	expectRedirect(t, customer.request("POST", quote+"/reserve", nil), "/orders/1")
	expectRedirect(t, customer.request("POST", quote+"/reserve", nil), "/orders/1")
	checkPage(customer.request("GET", "/orders/1", nil), 200, "Bulat · 2 kg", "Warna Warni Bulat · 1 kg", "Rp 360.000")
	checkStock(3, 2, 1)

	// The reservation lowered the last row. A conflict there must roll back
	// the attempted update to Panjang. A second save can still change Panjang
	// while leaving both quantities affected by the reservation untouched.
	var panjang int
	conflict := checkPage(staff.request("POST", stockPath, stockForm(beforeReserve, [4]string{"5", "7", "0", "4"})), 409,
		"Your changes were not saved", `name="previous-warna-warni-bulat" value="2"`)
	if strings.Contains(conflict, `value="7"`) {
		t.Fatal("recovery page did not show the persisted Panjang quantity")
	}
	if err := store.QueryRow("SELECT kg FROM online_stock WHERE variant='panjang'").Scan(&panjang); err != nil || panjang != 0 {
		t.Fatalf("conflicting save persisted Panjang = %d, err = %v", panjang, err)
	}
	expectRedirect(t, staff.request("POST", stockPath, stockForm(beforeReserve, [4]string{"5", "7", "0", "3"})), stockSavedPath)
	checkStock(3, 2, 1)
	if err := store.QueryRow("SELECT kg FROM online_stock WHERE variant='panjang'").Scan(&panjang); err != nil || panjang != 7 {
		t.Fatalf("staff save with stale untouched fields persisted Panjang = %d, err = %v", panjang, err)
	}
	var total, oldKg, newKg, newUnit int
	err := store.QueryRow(`SELECT o.total,b.kg,w.kg,w.unit_price FROM orders o
		JOIN order_lines b ON b.order_id=o.id AND b.variant='bulat'
		JOIN order_lines w ON w.order_id=o.id AND w.variant='warna-warna-bulat'`).Scan(&total, &oldKg, &newKg, &newUnit)
	if err != nil || total != (2+1)*120000 || oldKg != 2 || newKg != 1 || newUnit != 120000 {
		t.Fatalf("order total=%d Bulat kg=%d Warna Warni Bulat kg=%d unit price=%d err=%v", total, oldKg, newKg, newUnit, err)
	}
	if _, err := store.Exec("UPDATE orders SET expires_at=0 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if err := store.ExpireOrders(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	checkStock(5, 3, 1)
}

func TestShopperCheckoutAndFulfillment(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	guest, customer, stranger, owner, staff := browser(), browser(), browser(), browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, stranger, 2, "customer")
	legacySession(t, store, owner, 3, "owner")
	grantOwnerFixture(t, store, 3, owner.cookies[sessionCookie].Value)
	legacySession(t, store, staff, 4, "staff")
	exec := func(q string) {
		t.Helper()
		if _, err := store.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	assertPage := func(w *httptest.ResponseRecorder, status int, want ...string) {
		t.Helper()
		if w.Code != status {
			t.Fatalf("HTTP %d, want %d: %s", w.Code, status, w.Body)
		}
		for _, content := range want {
			if !strings.Contains(w.Body.String(), content) {
				t.Fatalf("response missing %q", content)
			}
		}
	}
	checkNumber := func(query string, want int64) {
		t.Helper()
		var got int64
		if err := store.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d (%v)", query, got, want, err)
		}
	}
	formKey := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		matches := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(w.Body.String())
		if len(matches) != 2 {
			t.Fatal("checkout lost the delivery form key")
		}
		return matches[1]
	}

	exec("UPDATE online_stock SET kg=30 WHERE variant='bulat'")
	exec("UPDATE online_stock SET kg=5 WHERE variant='panjang'")
	exec("INSERT INTO moro_delivery_eligibility VALUES (1)")
	exec("UPDATE accounts SET customer_name='Agus Prabayar' WHERE id=1")
	checkoutRes := guest.request("GET", "/checkout", nil)
	assertPage(checkoutRes, 200, "Pesan Kerupuk Atom", `name="panjang"`)
	if strings.Contains(checkoutRes.Body.String(), "Stok online") {
		t.Fatalf("/checkout unexpectedly showed online stock count")
	}
	const selection = "?bulat=19&panjang=1"
	assertPage(guest.request("GET", "/pesan/keranjang"+selection, nil), 200, "Rp 2.400.000", "Lanjut ke pengiriman", `name="panjang"`)
	expectRedirect(t, guest.request("GET", "/pesan/keranjang"+selection+"&lanjut=1", nil), "/pesan/checkout"+selection)
	assertPage(guest.request("GET", "/pesan/checkout"+selection, nil), 200, "Pesan sebagai tamu", "bulat%3D19%26panjang%3D1")
	for _, retired := range []string{"lonjong", "longjong"} {
		for _, path := range []string{"/checkout", "/pesan", "/pesan/keranjang", "/pesan/checkout"} {
			assertPage(guest.request("GET", path+"?bulat=20&"+retired+"=1&lanjut=1", nil), 400, invalidVariant)
		}
		assertPage(guest.request("GET", "/pesan/keranjang"+selection+"&"+retired+"=1", nil), 400, invalidVariant, "Rp 2.400.000")
	}
	assertPage(guest.request("GET", "/pesan/keranjang?bulat=19&panjang=1&panjang=1", nil), 400, "Masukkan jumlah kemasan bulat", "Rp 2.280.000")
	payment := customer.request("GET", "/pesan/checkout"+selection, nil)
	assertPage(payment, 200, "Antar ke alamat di Batam", "Rp 40.000", `name="panjang" value="1"`)
	payload := url.Values{"key": {formKey(payment)}, "bulat": {"19"}, "panjang": {"1"}, "method": {"batam"}, "total": {"1"}, "contact_phone": {"6281122201"}}
	endpoint := "/checkout/quotes/" + payload.Get("key")
	invalid := customer.request("POST", "/checkout/quotes", payload)
	assertPage(invalid, 400, "Isi alamat pengiriman", `aria-describedby="batam-delivery-rule" checked`)
	if invalid.Header().Get("HX-Push-Url") != "false" {
		t.Fatal("HTMX can navigate to a POST-only error path")
	}
	checkNumber("SELECT count(*) FROM delivery_quotes", 0)
	payload.Set("address", "Batam Kota")
	for _, retired := range []string{"lonjong", "longjong"} {
		payload.Set(retired, "1")
		assertPage(customer.request("POST", "/checkout/quotes", payload), 400, "Periksa kembali jumlah pesanan.")
		checkNumber("SELECT count(*) FROM delivery_quotes", 0)
		payload.Del(retired)
	}
	expectRedirect(t, customer.request("POST", "/checkout/quotes", payload), endpoint)
	expectRedirect(t, customer.request("POST", "/checkout/quotes", payload), endpoint)
	checkNumber("SELECT count(*) FROM delivery_quotes WHERE cart='bulat=19&panjang=1'", 1)
	checkNumber("SELECT count(*) FROM delivery_quotes", 1)
	assertPage(customer.request("GET", endpoint, nil), 200, "Batam Kota", "Rp 2.440.000", "Bayar online")
	edit := customer.request("GET", endpoint+"?ubah=1", nil)
	assertPage(edit, 200, "Batam Kota", `aria-describedby="batam-delivery-rule" checked`)
	if formKey(edit) == payload.Get("key") {
		t.Fatal("editing reused the saved quote key")
	}
	payload.Set("address", "Alamat baru")
	assertPage(customer.request("POST", "/checkout/quotes", payload), 409, "Formulir lama sudah digunakan", "Alamat baru")
	assertPage(customer.request("GET", endpoint, nil), 200, "Batam Kota")
	checkNumber("SELECT count(*) FROM delivery_quotes", 1)
	assertPage(stranger.request("GET", endpoint, nil), 404)
	assertPage(stranger.request("POST", endpoint+"/reserve", nil), 404)
	for _, retired := range []string{"lonjong", "longjong"} {
		assertPage(customer.request("GET", endpoint+"?"+retired+"=1", nil), 400, invalidVariant)
		assertPage(customer.request("POST", endpoint+"/reserve", url.Values{retired: {"1"}}), 400, invalidVariant)
		assertPage(customer.request("POST", endpoint+"/reserve?"+retired+"=1", nil), 400, invalidVariant)
	}
	checkNumber("SELECT kg FROM online_stock WHERE variant='panjang'", 5)
	checkNumber("SELECT count(*) FROM orders", 0)

	exec("UPDATE online_stock SET kg=0 WHERE variant='panjang'")
	assertPage(customer.request("POST", endpoint+"/reserve", nil), 409, "Stok tidak cukup untuk Panjang", "Kurangi 5 × 1 kg Panjang")
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 30)
	checkNumber("SELECT count(*) FROM orders", 0)
	exec("UPDATE online_stock SET kg=5 WHERE variant='panjang'")
	type reserveResult struct {
		status   int
		location string
	}
	results := make(chan reserveResult, 2)
	for i := 0; i < 2; i++ {
		go func() {
			w := customer.request("POST", endpoint+"/reserve", nil)
			results <- reserveResult{w.Code, w.Header().Get("Location")}
		}()
	}
	for i := 0; i < 2; i++ {
		if result := <-results; result.status != 303 || result.location != "/orders/1" {
			t.Fatalf("duplicate reservation returned %+v", result)
		}
	}
	checkNumber("SELECT count(*) FROM orders", 1)
	checkNumber("SELECT total FROM orders", 20*120000+40000)
	checkNumber("SELECT sum(kg*unit_price) FROM order_lines", 20*120000)
	checkNumber("SELECT expires_at-created_at FROM orders", 15*60)
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 30-19)
	checkNumber("SELECT kg FROM online_stock WHERE variant='panjang'", 5-1)
	assertPage(customer.request("GET", "/orders/1", nil), 200, "Menunggu pembayaran", "Bulat · 19 kg", "Panjang · 1 kg", "Rp 2.440.000")
	assertPage(stranger.request("GET", "/orders/1", nil), 404)

	fulfillment := url.Values{"action": {"dispatched"}}
	assertPage(staff.request("POST", "/admin/orders/1/fulfill", fulfillment), 403)
	// This test starts at cart review and exercises staff fulfillment. The
	// DOKU callback and idempotency are exercised by their end-to-end fixtures.
	exec("UPDATE orders SET status='paid' WHERE id=1")
	assertPage(customer.request("GET", "/orders/1", nil), 200, "Lunas")
	assertPage(owner.request("GET", "/admin/orders", nil), 200, "Narita account #1 · Agus Prabayar")
	if strings.Contains(staff.request("GET", "/admin/orders", nil).Body.String(), "Agus Prabayar") {
		t.Fatal("staff saw the owner-only registered name")
	}
	expectRedirect(t, owner.request("POST", "/admin/orders/1/fulfill", fulfillment), "/admin/orders?pesanan=1#pesanan-1")
	checkNumber("SELECT count(*) FROM order_alerts WHERE order_id=1 AND kind='dispatched'", 1)
	checkNumber("SELECT count(*) FROM bon_pickup_approvals", 0)
	checkNumber("SELECT count(*) FROM orders WHERE status='paid'", 1)
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 11)
	checkNumber("SELECT kg FROM online_stock WHERE variant='panjang'", 4)
}

func TestFiveKgReviewEditsAndReservation(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	buyer := browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=25 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	initial := buyer.request("GET", "/pesan/checkout?bulat=15", nil)
	keyPattern := regexp.MustCompile(`name="key" value="([0-9a-f]{32})"`)
	keyFrom := func(w *httptest.ResponseRecorder) string {
		t.Helper()
		match := keyPattern.FindStringSubmatch(w.Body.String())
		if len(match) != 2 {
			t.Fatal("missing checkout form key")
		}
		return match[1]
	}
	form := url.Values{"key": {keyFrom(initial)}, "bulat": {"15"}, "guest_name": {"Tamu"}, "contact_phone": {"081234567890"}, "method": {"pickup"}, "payment_method": {"online"}, "adjust": {"bulat:5"}}
	post := func() *httptest.ResponseRecorder { return buyer.request("POST", "/checkout/quotes", form) }
	shipping := post()
	accessCode(t, shipping, 200, "Antar ke alamat di Batam · Rp 40.000")
	form.Set("key", keyFrom(shipping))
	form.Set("bulat", "20")
	form.Set("method", "batam")
	form.Set("address", "Batam Kota")
	form.Del("adjust")
	first := "/checkout/quotes/" + form.Get("key")
	expectRedirect(t, post(), first)
	accessCode(t, buyer.request("GET", first, nil), 200, "Rp 2.440.000")
	form.Set("review", "1")
	form.Set("adjust", "bulat:-5")
	reselect := post()
	accessCode(t, reselect, 200, "Berat berubah. Pilih kembali")
	if strings.Contains(reselect.Body.String(), `name="method" value="batam"`) {
		t.Fatal("Batam remained selectable")
	}
	form.Set("method", "pickup")
	form.Set("bulat", "15")
	form.Set("key", keyFrom(reselect))
	form.Del("review")
	form.Del("adjust")
	last := "/checkout/quotes/" + form.Get("key")
	expectRedirect(t, post(), last)
	form.Set("review", "1")
	form.Set("adjust", "bulat:5")
	edited := post()
	last = edited.Header().Get("Location")
	if edited.Code != 303 || last == first {
		t.Fatalf("review adjustment: %d %s", edited.Code, last)
	}
	accessCode(t, buyer.request("GET", last, nil), 200, "Rp 2.400.000")
	handoff := buyer.request("POST", last+"/reserve/pay", nil)
	if handoff.Code != 307 || handoff.Header().Get("Location") != "/orders/1/pay" {
		t.Fatalf("handoff: %d %s", handoff.Code, handoff.Header().Get("Location"))
	}
	var kg, fee, total, stock int
	if err := store.QueryRow("SELECT total_kg,shipping_fee,total,(SELECT kg FROM online_stock WHERE variant='bulat') FROM orders WHERE id=1").Scan(&kg, &fee, &total, &stock); err != nil || kg != 20 || fee != 0 || total != 20*120000 || stock != 25-20 {
		t.Fatalf("reserved kg=%d fee=%d total=%d stock=%d err=%v", kg, fee, total, stock, err)
	}
	expectRedirect(t, buyer.request("GET", last, nil), "/orders/1")
}

func TestCheckoutDeliveryRuleAndCalculatedPortFees(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	buyer := browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=60 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}

	// Non-multiple of 20 kg explains that Batam, Karimun, and Tanjung Batu all require multiples of 20 kg.
	notMultiple := buyer.request("GET", "/pesan/checkout?bulat=15", nil)
	accessCode(t, notMultiple, 200, "Pengiriman ke Batam, Karimun, dan Tanjung Batu memerlukan total berat kelipatan 20 kg")

	// At 40 kg, Karimun and Tanjung Batu display their calculated fee alongside per-20kg rates.
	forty := buyer.request("GET", "/pesan/checkout?bulat=40", nil)
	for _, want := range []string{
		"Rp 60.000 (Rp 30.000 per 20 kg)",
		"Rp 40.000 (Rp 20.000 per 20 kg)",
		"Antar ke alamat di Batam · Rp 80.000",
		"data-delivery-address",
	} {
		accessCode(t, forty, 200, want)
	}
}

func TestRestoreLastHalfKgAtCheckout(t *testing.T) {
	store, browser := authFixture(t, nil)
	buyer := browser()
	accessExec(t, store, "UPDATE online_stock SET grams=500 WHERE variant='bulat'")
	form := regionalForm(t, buyer, url.Values{"bulat-500g": {"1"}}, "pickup", "", "at_pickup")
	form.Set("guest_name", "Tamu")
	adjust := func(action string) string {
		t.Helper()
		form.Set("adjust", action)
		page := buyer.request("POST", "/checkout/quotes", form)
		accessCode(t, page, http.StatusOK, `value="Tamu"`)
		key := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`).FindStringSubmatch(page.Body.String())
		if key == nil {
			t.Fatal("missing key after adjustment")
		}
		form.Set("key", key[1])
		return page.Body.String()
	}
	empty := adjust("bulat-500g:-1")
	if !strings.Contains(empty, `name="bulat-500g" value="0"`) || !regexp.MustCompile(`value="bulat-500g:1" aria-label="[^"]*"\s*>`).MatchString(empty) {
		t.Fatal("cannot restore the last 500 g pack in the delivery form")
	}
	form.Set("bulat-500g", "0")
	restored := adjust("bulat-500g:1")
	if !strings.Contains(restored, `name="bulat-500g" value="1"`) || !strings.Contains(restored, "Rp 60.000") {
		t.Fatal("expected one restored pack at Rp 60.000")
	}
	form.Set("bulat-500g", "1")
	form.Del("adjust")
	quote := "/checkout/quotes/" + form.Get("key")
	expectRedirect(t, buyer.request("POST", "/checkout/quotes", form), quote)
	expectRedirect(t, buyer.request("POST", quote+"/reserve", nil), "/orders/1")
	var grams, total, left int
	err := store.QueryRow(`SELECT o.total_grams,o.total,s.grams FROM orders o JOIN order_lines l ON l.order_id=o.id
		JOIN online_stock s ON s.variant=l.variant WHERE o.id=1 AND l.variant='bulat' AND l.pack_grams=500 AND l.quantity=1`).Scan(&grams, &total, &left)
	if err != nil || grams != 500 || total != 60000 || left != 0 {
		t.Fatalf("restored order: %d g, Rp %d, %d g left: %v", grams, total, left, err)
	}
}
