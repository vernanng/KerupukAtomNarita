package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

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
	form.Set("total", "239999")
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "")
	form.Set("total", "240000")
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
		Scan(&total, &bulat, &panjang, &count); err != nil || total != 240000 || bulat != 5 || panjang != 6 || count != 1 {
		t.Fatalf("wrong order or stock: total=%d bulat=%d panjang=%d count=%d error=%v", total, bulat, panjang, count, err)
	}
	form.Set("panjang", "2")
	form.Set("total", "320000")
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "")
	form.Set("panjang", "10")
	form.Set("total", "960000")
	form.Set("key", startQuickOrderFixture(t, guest))
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", form), 409, "")
}

func TestQuickOrderNativeReview(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest, other := browser(), browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	f := quickOrderFixture()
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
	startQuickOrderFixture(t, other)
	accessCode(t, other.request(http.MethodGet, path, nil), 404, "")
	var orders int
	if err := store.QueryRow("SELECT count(*) FROM orders").Scan(&orders); err != nil || orders != 0 {
		t.Fatalf("native review placed an order: %d %v", orders, err)
	}
	expectRedirect(t, guest.request(http.MethodPost, "/checkout/quotes/"+key+"/reserve", nil), "/orders/1")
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
		if err := json.NewDecoder(r.Body).Decode(&sent); err != nil || sent.Order.Amount != 1640000 || sent.Order.Return != origin+"/orders/1" {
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
	form.Set("bulat", "20")
	form.Set("method", "batam")
	form.Set("address", "Alamat Batam Uji")
	form.Set("payment_method", "online")
	form.Set("intent", "place")
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("total", "1640000")
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), payURL)
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", form), payURL)
	if calls != 1 {
		t.Fatalf("DOKU started %d times for a single order", calls)
	}
}
