package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

func TestGuestCheckout(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, other, customer, staff := browser(), browser(), browser(), browser()
	legacySession(t, store, customer, 31, "customer")
	legacySession(t, store, staff, 32, "owner")
	grantOwnerFixture(t, store, 32, staff.cookies[sessionCookie].Value)
	exec := func(q string) {
		t.Helper()
		if _, err := store.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE online_stock SET kg=30 WHERE variant='bulat';
		INSERT INTO moro_delivery_eligibility VALUES (31);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,31,'batam','Alamat lama',1680000,50000,1730000,21,1000,1900,'history','paid'),
	      (2,31,'moro','Alamat Moro lama',480000,0,480000,6,1000,1900,'moro-history','paid');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(2,'bulat',6,80000);
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
		VALUES('prior-moro',31,'bulat=20','moro','Alamat Moro lama',2400000,0,20,unixepoch()),
		      ('moro-history',31,'bulat=6','moro','Alamat Moro lama',480000,0,6,unixepoch());`)

	const merchant, secret = "fixture-merchant", "fixture-payment-key"
	const origin, order = "https://shop.example", "/orders/3"
	const expected = 6 * 120000
	var starts int
	var dokuOrder doku.Order
	var dokuRequestID, dokuReturnPath string
	payLink := "https://staging.doku.com/checkout-link-v2/guest"
	d := &dokuPayments{store: store, origin: origin, ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	d.client.Transport = dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		starts++
		var input struct {
			Order struct {
				doku.Order
				Return string `json:"callback_url"`
			} `json:"order"`
		}
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil || input.Order.Amount != expected {
			t.Fatalf("unexpected DOKU order %v (%v)", input, err)
		}
		dokuOrder, dokuRequestID = input.Order.Order, r.Header.Get("Request-Id")
		expectedReturn := origin + order + "/terima-kasih/" + dokuReturnToken(secret, 3, dokuOrder.Reference, dokuRequestID)
		if input.Order.Return != expectedReturn {
			t.Fatalf("unexpected DOKU return URL %q, want %q", input.Order.Return, expectedReturn)
		}
		dokuReturnPath = strings.TrimPrefix(expectedReturn, origin)
		stamp := r.Header.Get("Request-Timestamp")
		raw, _ := json.Marshal(map[string]any{"response": map[string]any{"order": dokuOrder, "payment": map[string]string{"url": payLink}}})
		header := make(http.Header)
		header.Set("Client-Id", merchant)
		header.Set("Request-Id", dokuRequestID)
		header.Set("Response-Timestamp", stamp)
		header.Set("Signature", fixtureDokuSign(secret, merchant, dokuRequestID, stamp, r.URL.Path, raw, true))
		return &http.Response{StatusCode: 200, Header: header, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})
	handler, err := serverWithDoku(store, nil, "", d)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []*authBrowser{guest, other, customer, staff} {
		b.handler = handler
	}
	check := func(b *authBrowser, method, path string, form url.Values, status int, want string) *httptest.ResponseRecorder {
		t.Helper()
		r := b.request(method, path, form)
		accessCode(t, r, status, want)
		return r
	}
	one := check(guest, "GET", "/pesan/checkout?bulat=1", nil, 200, "Pesan sebagai tamu")
	for _, want := range []string{`autocomplete="name"`, `type="tel"`, `next=%2Fpesan%2Fcheckout%3Fbulat%3D1`} {
		accessCode(t, one, 200, want)
	}
	if cookie := guest.cookies[guestCheckoutCookie]; cookie == nil || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal("missing browser-bound checkout cookie")
	}
	keyPattern := regexp.MustCompile(`name="key" value="([a-f0-9]{32})"`)
	noMoroChoice := func(w *httptest.ResponseRecorder) {
		t.Helper()
		for _, obsolete := range []string{`value="moro"`, "Antar di Kecamatan Moro · gratis", "pesanan di atas 5 kg"} {
			if strings.Contains(w.Body.String(), obsolete) {
				t.Errorf("checkout offers obsolete delivery: %q", obsolete)
			}
		}
	}
	makeMoroForm := func(b *authBrowser, path, kg string) url.Values {
		t.Helper()
		page := check(b, "GET", path+"?bulat="+kg, nil, 200, "Ambil di toko Narita, Moro · gratis")
		noMoroChoice(page)
		if kg == "20" {
			accessCode(t, page, 200, "Batam · Rp 40.000")
			accessCode(t, page, 200, "Kirim via Kantor Pos (Pos Reguler")
		} else {
			accessCode(t, page, 200, "Kirim via Kantor Pos (Pos Reguler")
			if strings.Contains(page.Body.String(), `value="batam"`) {
				t.Fatalf("Batam offered at %s kg", kg)
			}
		}
		key := keyPattern.FindStringSubmatch(page.Body.String())
		if len(key) != 2 {
			t.Fatal("checkout is missing the quote key")
		}
		form := url.Values{"key": {key[1]}, "bulat": {kg}, "method": {"moro"}, "address": {"Alamat tamu privat"}, "guest_name": {"Tamu Contoh"}, "contact_phone": {"081234567890"}, "total": {"1"}}
		rejected := check(b, "POST", "/checkout/quotes", form, 400, moroDeliveryError)
		noMoroChoice(rejected)
		if strings.Contains(rejected.Body.String(), form.Get("address")) {
			t.Fatal("disabled Moro address carried over to another delivery method")
		}
		return form
	}
	form := makeMoroForm(guest, "/pesan/checkout", "6")
	makeMoroForm(customer, "/checkout", "20")
	check(customer, "GET", "/pesan/checkout?bulat=20&method=moro", nil, 400, invalidVariant)
	check(other, "GET", "/pesan/checkout?bulat=6", nil, 200, "Pesan sebagai tamu")

	if _, err := store.Exec(`INSERT INTO delivery_quotes(id,guest_browser_hash,guest_name,contact_phone,cart,method,address,subtotal,shipping_fee,total_kg,created_at)
		VALUES('guest-moro',?,'Tamu Contoh','6281234567890','bulat=20','moro','Alamat Moro lama',2400000,0,20,unixepoch())`,
		hash(guest.cookies[guestCheckoutCookie].Value)); err != nil {
		t.Fatal(err)
	}
	for b, staleQuote := range map[*authBrowser]string{guest: "/checkout/quotes/guest-moro", customer: "/checkout/quotes/prior-moro"} {
		review := check(b, "GET", staleQuote, nil, 200, moroDeliveryError)
		if strings.Contains(review.Body.String(), "Bayar online</button>") {
			t.Fatal("an unreserved Moro quote offers order creation")
		}
		if strings.Contains(review.Body.String(), "<h2>Pembayaran</h2>") {
			t.Fatal("a stale Moro quote shows payment instructions")
		}
		expectRedirect(t, b.request("POST", staleQuote+"/reserve", nil), staleQuote)
		edit := check(b, "GET", staleQuote+"?ubah=1", nil, 200, moroDeliveryError)
		noMoroChoice(edit)
		for _, want := range []string{`value="pickup" required checked`, `name="bulat" value="20"`, "Batam · Rp 40.000"} {
			accessCode(t, edit, 200, want)
		}
		if keyPattern.FindString(edit.Body.String()) == "" || strings.Contains(edit.Body.String(), "Alamat Moro lama") {
			t.Fatal("editing a stale quote needs a new form without its old delivery address")
		}
	}
	check(other, "GET", "/checkout/quotes/guest-moro", nil, 404, "")
	exec("UPDATE delivery_quotes SET created_at=0 WHERE id='guest-moro'")
	check(guest, "GET", "/checkout/quotes/guest-moro", nil, 404, "")
	check(guest, "POST", "/checkout/quotes/guest-moro/reserve", nil, 404, "")
	check(other, "GET", "/checkout/quotes/moro-history", nil, 404, "")
	expectRedirect(t, customer.request("GET", "/checkout/quotes/moro-history", nil), "/orders/2")
	expectRedirect(t, customer.request("POST", "/checkout/quotes/moro-history/reserve", nil), "/orders/2")
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM delivery_quotes":              3,
		"SELECT COUNT(*) FROM orders":                       2,
		"SELECT kg FROM online_stock WHERE variant='bulat'": 30,
	} {
		var got int
		if err := store.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d (%v)", query, got, want, err)
		}
	}

	form.Set("method", "pickup")
	form.Set("contact_phone", "invalid")
	check(guest, "POST", "/checkout/quotes", form, 400, `href="#contact-phone"`)
	form.Set("contact_phone", "081234567890")
	quote := "/checkout/quotes/" + form.Get("key")
	expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
	expectRedirect(t, guest.request("POST", "/checkout/quotes", form), quote)
	review := check(guest, "GET", quote, nil, 200, "Rp 720.000")
	accessCode(t, review, 200, "<h2>Pembayaran</h2><p>Pilih Bayar online untuk melanjutkan ke DOKU. Stok disisihkan selama 15 menit.</p>")
	check(other, "GET", quote, nil, 404, "")
	check(other, "POST", quote+"/reserve", nil, 404, "")
	for range 2 {
		expectRedirect(t, guest.request("POST", quote+"/reserve", nil), order)
	}
	// A lost redirect must remain recoverable after the quote window closes.
	if _, err := store.Exec("UPDATE delivery_quotes SET created_at=0 WHERE id=?", form.Get("key")); err != nil {
		t.Fatal(err)
	}
	expectRedirect(t, guest.request("GET", quote, nil), order)
	check(other, "GET", quote, nil, 404, "")
	expectRedirect(t, guest.request("POST", quote+"/reserve", nil), order)
	orderPage := check(guest, "GET", order+"?status=SUCCESS", nil, 200, "Menunggu pembayaran")
	accessCode(t, orderPage, 200, `method="post" action="/orders/3/pay" target="_top" hx-boost="false"`)
	accessCode(t, orderPage, 200, "Bayar dengan DOKU Sandbox</button>")
	for _, b := range []*authBrowser{other, customer} {
		check(b, "GET", order, nil, 404, "")
		check(b, "POST", order+"/pay", nil, 404, "")
	}
	for _, path := range []string{"/bon/1/bayar", "/bon/1/periksa"} {
		check(guest, "POST", path, url.Values{"amount": {"1"}}, 401, "")
	}
	check(guest, "GET", "/orders", nil, 303, "")
	for range 2 {
		expectRedirect(t, guest.request("POST", order+"/pay", nil), payLink)
	}
	if starts != 1 {
		t.Fatalf("started %d provider checkouts", starts)
	}
	check(other, "GET", dokuReturnPath, nil, 200, "Terima kasih! Pesanan #3 telah kami terima.")
	expectRedirect(t, guest.request("GET", dokuReturnPath, nil), order+"?terima_kasih=1")
	check(guest, "GET", order, nil, 200, "Menunggu pembayaran")
	for range 2 {
		now := time.Now().UTC()
		raw := dokuTestEvent(dokuOrder.Reference, dokuRequestID, "SUCCESS", "", expected, "IDR", "VIRTUAL_ACCOUNT_DOKU", now)
		req := httptest.NewRequest("POST", testOrigin+doku.NotificationPath, bytes.NewReader(raw))
		stamp := now.Format(time.RFC3339)
		req.Header.Set("Client-Id", merchant)
		req.Header.Set("Request-Id", "guest-payment")
		req.Header.Set("Request-Timestamp", stamp)
		req.Header.Set("Signature", fixtureDokuSign(secret, merchant, "guest-payment", stamp, doku.NotificationPath, raw, false))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		accessCode(t, rec, 200, "")
	}
	check(guest, "GET", order, nil, 200, "Lunas")
	queue := check(staff, "GET", "/admin/orders", nil, 200, "Guest · Tamu Contoh")
	accessCode(t, queue, 200, "Moro delivery · Alamat Moro lama")
	check(staff, "POST", "/admin/orders/3/fulfill", url.Values{"action": {"pickup_ready"}}, 303, "")
	check(guest, "GET", order, nil, 200, "Siap diambil")
	check(staff, "POST", "/admin/orders/2/fulfill", url.Values{"action": {"dispatched"}}, 303, "")
	check(customer, "GET", "/orders/1", nil, 200, "Rp 1.730.000")
	history := check(customer, "GET", "/orders/2", nil, 200, "Antar di Kecamatan Moro · Alamat Moro lama")
	accessCode(t, history, 200, "Rp 480.000")
	accessCode(t, history, 200, "Dikirim")
	for _, result := range []struct {
		query string
		want  int
	}{
		{"SELECT total FROM orders WHERE id=3 AND account_id IS NULL AND shipping_fee=0 AND method='pickup' AND address=''", expected},
		{"SELECT total FROM orders WHERE id=2 AND shipping_fee=0 AND method='moro' AND status='paid'", 6 * 80_000},
		{"SELECT SUM(kg*unit_price) FROM order_lines WHERE order_id=3", expected},
		{"SELECT kg FROM online_stock WHERE variant='bulat'", 30 - 6},
		{"SELECT COUNT(*) FROM orders WHERE account_id IS NULL", 1},
		{"SELECT COUNT(*) FROM delivery_quotes WHERE account_id IS NULL", 2},
		{"SELECT COUNT(*) FROM moro_paid_weights WHERE order_id=3", 0},
		{"SELECT COUNT(*) FROM order_alerts WHERE order_id=3 AND kind='paid'", 1},
	} {
		var got int
		if err := store.QueryRow(result.query).Scan(&got); err != nil || got != result.want {
			t.Errorf("%s = %d, want %d (%v)", result.query, got, result.want, err)
		}
	}
}
