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

	"example.com/go-web-app/internal/xendit"
)

func TestShopperCheckoutAndPayment(t *testing.T) {
	t.Setenv("XENDIT_SECRET_KEY", "fixture-only")
	t.Setenv("XENDIT_WEBHOOK_TOKEN", "fixture-token")
	t.Setenv("XENDIT_BUSINESS_ID", "fixture-merchant")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example")
	t.Setenv("NARITA_XENDIT_CALLBACK_READY", "true")

	store, browser := authFixture(t, nil)
	guest, customer, stranger := browser(), browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, stranger, 2, "customer")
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
	exec("UPDATE online_stock SET kg=5 WHERE variant='lonjong'")
	exec("INSERT INTO moro_delivery_eligibility VALUES (1)")
	assertPage(guest.request("GET", "/checkout", nil), 200, "Pesan Kerupuk Atom", "Stok online 30 kg")
	assertPage(guest.request("GET", "/pesan/keranjang?bulat=20&lonjong=1", nil), 200, "Rp 1.680.000", "Lanjut ke pengiriman")
	expectRedirect(t, guest.request("GET", "/pesan/keranjang?bulat=20&lonjong=1&lanjut=1", nil), "/pesan/checkout?bulat=20&lonjong=1")
	assertPage(guest.request("GET", "/pesan/checkout?bulat=20&lonjong=1", nil), 200, "Masuk untuk memesan")
	atThreshold := customer.request("GET", "/pesan/checkout?bulat=20", nil)
	assertPage(atThreshold, 200, "Antar di Kecamatan Moro", "Ambil di toko Narita")
	if strings.Contains(atThreshold.Body.String(), `value="batam"`) {
		t.Fatal("Batam offered at 20 kg")
	}
	payment := customer.request("GET", "/pesan/checkout?bulat=20&lonjong=1", nil)
	assertPage(payment, 200, "Antar ke alamat di Batam", "Rp 50.000")
	payload := url.Values{"key": {formKey(payment)}, "bulat": {"20"}, "lonjong": {"1"}, "method": {"batam"}, "total": {"1"}}
	endpoint := "/checkout/quotes/" + payload.Get("key")
	invalid := customer.request("POST", "/checkout/quotes", payload)
	assertPage(invalid, 400, "Isi alamat pengiriman", `value="batam" checked`)
	if invalid.Header().Get("HX-Push-Url") != "false" {
		t.Fatal("HTMX can navigate to a POST-only error path")
	}
	checkNumber("SELECT count(*) FROM delivery_quotes", 0)
	payload.Set("address", "Batam Kota")
	for i := 0; i < 2; i++ {
		expectRedirect(t, customer.request("POST", "/checkout/quotes", payload), endpoint)
	}
	checkNumber("SELECT count(*) FROM delivery_quotes", 1)
	assertPage(customer.request("GET", endpoint, nil), 200, "Batam Kota", "Rp 1.730.000", "Buat pesanan")
	edit := customer.request("GET", endpoint+"?ubah=1", nil)
	assertPage(edit, 200, "Batam Kota", `value="batam" checked`)
	if formKey(edit) == payload.Get("key") {
		t.Fatal("editing reused the saved quote key")
	}
	payload.Set("address", "Alamat baru")
	assertPage(customer.request("POST", "/checkout/quotes", payload), 409, "Formulir lama sudah digunakan", "Alamat baru")
	assertPage(customer.request("GET", endpoint, nil), 200, "Batam Kota")
	checkNumber("SELECT count(*) FROM delivery_quotes", 1)
	assertPage(stranger.request("GET", endpoint, nil), 404)
	assertPage(stranger.request("POST", endpoint+"/reserve", nil), 404)

	exec("UPDATE online_stock SET kg=0 WHERE variant='lonjong'")
	assertPage(customer.request("POST", endpoint+"/reserve", nil), 409, "Stok tidak cukup untuk Panjang", "Perbarui jumlah")
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 30)
	checkNumber("SELECT count(*) FROM orders", 0)
	exec("UPDATE online_stock SET kg=5 WHERE variant='lonjong'")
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
	checkNumber("SELECT total FROM orders", 21*80000+50000)
	checkNumber("SELECT sum(kg*unit_price) FROM order_lines", 21*80000)
	checkNumber("SELECT expires_at-created_at FROM orders", 15*60)
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 30-20)
	checkNumber("SELECT kg FROM online_stock WHERE variant='lonjong'", 5-1)
	assertPage(customer.request("GET", "/orders/1", nil), 200, "Menunggu pembayaran", "Bulat · 20 kg", "Rp 1.730.000")
	assertPage(stranger.request("GET", "/orders/1", nil), 404)

	p := payments{store: store, client: xendit.Client{Key: "fixture-only"}, token: "fixture-token", business: "fixture-merchant", origin: "https://shop.example"}
	var receipt xendit.Session
	calls := 0
	p.client.HTTP = &http.Client{Transport: xenditTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		var request struct {
			Reference string `json:"reference_id"`
			Amount    int64  `json:"amount"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Amount != 21*80000+50000 {
			t.Fatalf("provider request %+v: %v", request, err)
		}
		if calls == 1 {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		}
		receipt = xendit.Session{ID: "ps-order-1", Reference: request.Reference, Amount: request.Amount, Type: "PAY",
			Status: "ACTIVE", URL: "https://dev.xen.to/order-1", BusinessID: p.business, Currency: "IDR"}
		result, _ := json.Marshal(receipt)
		return &http.Response{StatusCode: 201, Body: io.NopCloser(bytes.NewReader(result))}, nil
	})}
	pay := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/orders/1/pay?amount=1", nil)
		r.SetPathValue("id", "1")
		r.Header.Set("Accept", "text/html")
		r.AddCookie(customer.cookies[sessionCookie])
		w := httptest.NewRecorder()
		p.pay(w, r)
		return w
	}
	expectRedirect(t, pay(), "/orders/1?pembayaran=gagal")
	assertPage(customer.request("GET", "/orders/1?pembayaran=gagal", nil), 200, "Coba lagi dari pesanan ini.")
	expectRedirect(t, pay(), "/orders/1?pembayaran=sedang-disiapkan")
	exec("UPDATE xendit_attempts SET created_at=unixepoch()-61")
	expectRedirect(t, pay(), "https://dev.xen.to/order-1")
	expectRedirect(t, pay(), "https://dev.xen.to/order-1")
	if calls != 2 {
		t.Fatalf("issued %d provider calls, expected one failed and one successful", calls)
	}
	receipt.Status, receipt.PaymentID = "COMPLETED", "pay-order-1"
	body, _ := json.Marshal(map[string]any{"event": "payment_session.completed", "business_id": p.business, "data": receipt})
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("POST", "/webhooks/xendit", bytes.NewReader(body))
		req.Header.Set("x-callback-token", p.token)
		w := httptest.NewRecorder()
		p.webhook(w, req)
		assertPage(w, http.StatusOK)
	}
	assertPage(customer.request("GET", "/orders/1", nil), 200, "Lunas")
	checkNumber("SELECT count(*) FROM orders WHERE status='paid'", 1)
	checkNumber("SELECT kg FROM online_stock WHERE variant='bulat'", 10)
	checkNumber("SELECT kg FROM online_stock WHERE variant='lonjong'", 4)
}
