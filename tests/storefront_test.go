package tests

import (
	"encoding/json"
	"io"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/httpserver"
	"example.com/go-web-app/internal/sqlite"
)

func storefront(t testing.TB) (*httptest.Server, *sqlite.Store) {
	t.Helper()
	t.Setenv("NARITA_GOOGLE_LOGIN_ENABLED", "false")
	t.Setenv("NARITA_DOKU_MODE", "")
	t.Setenv("DOKU_API_BASE_URL", "")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	t.Setenv("NARITA_OWNER_EMAIL", "")
	t.Setenv("NARITA_PUBLIC_URL", "")
	store, err := sqlite.OpenStorefront(filepath.Join(t.TempDir(), "shop.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if _, err := store.Exec("UPDATE online_stock SET kg=60"); err != nil {
		t.Fatal(err)
	}
	handler, err := httpserver.New(store)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server, store
}

func TestGuestPickup(t *testing.T) {
	server, store := storefront(t)
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	res, err := client.Get(server.URL + "/pesan/cepat/start")
	if err != nil {
		t.Fatal(err)
	}
	var quote struct{ Key string }
	err = json.NewDecoder(res.Body).Decode(&quote)
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || quote.Key == "" {
		t.Fatalf("quote: %s, %v", res.Status, err)
	}

	form := url.Values{
		"intent": {"place"}, "key": {quote.Key}, "total": {"120000"}, "bulat": {"1"},
		"method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Uji"}, "contact_phone": {"123"},
	}
	submit := func(status int, want ...string) {
		t.Helper()
		r, err := client.PostForm(server.URL+"/pesan/cepat", form)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		body, err := io.ReadAll(r.Body)
		if err != nil || r.StatusCode != status {
			t.Fatalf("pickup: %s, %v, expected %d", r.Status, err, status)
		}
		for _, text := range want {
			if !strings.Contains(string(body), text) {
				t.Fatalf("pickup: missing %q", text)
			}
		}
	}
	check := func(orders int) {
		t.Helper()
		var count int
		if err := store.QueryRow("SELECT count(*) FROM orders").Scan(&count); err != nil || count != orders {
			t.Fatalf("orders=%d, want %d, err=%v", count, orders, err)
		}
		stock, err := store.OnlineStock(t.Context())
		if err != nil || len(stock) != 4 || stock["bulat"] != int64(60-orders) {
			t.Fatalf("stock=%v, err=%v", stock, err)
		}
		for variant, kg := range stock {
			if variant != "bulat" && kg != 60 {
				t.Errorf("%s changed to %d kg", variant, kg)
			}
		}
	}
	submit(400, "Masukkan nomor WhatsApp yang valid", `value="Tamu Uji"`)
	check(0)
	form.Set("contact_phone", "081234567890")
	submit(200, "Rp 120.000")
	check(1)
	var total int
	err = store.QueryRow(`SELECT total FROM orders JOIN order_lines ON orders.id=order_id
 WHERE status='pickup_unpaid' AND guest_name='Tamu Uji' AND shipping_fee=0
 AND (SELECT count(*) FROM order_lines)=1 AND variant='bulat' AND kg=1 AND pack_grams=1000 AND quantity=1 AND unit_price=120000`).Scan(&total)
	if err != nil || total != 120000 {
		t.Fatalf("pickup total=%d, err=%v", total, err)
	}
}

func TestGuestPickup500gAndMixed(t *testing.T) {
	server, store := storefront(t)
	client := server.Client()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client.Jar = jar
	getQuote := func() string {
		t.Helper()
		res, err := client.Get(server.URL + "/pesan/cepat/start")
		if err != nil {
			t.Fatal(err)
		}
		var quote struct{ Key string }
		err = json.NewDecoder(res.Body).Decode(&quote)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || quote.Key == "" {
			t.Fatalf("quote: %s, %v", res.Status, err)
		}
		return quote.Key
	}

	form := url.Values{
		"intent": {"place"}, "key": {getQuote()}, "total": {"60000"}, "bulat-500g": {"1"},
		"method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Hemat"}, "contact_phone": {"081234567890"},
	}
	r, err := client.PostForm(server.URL+"/pesan/cepat", form)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if r.StatusCode != 200 || !strings.Contains(string(body), "Rp 60.000") {
		t.Fatalf("500g pickup: %s, body missing Rp 60.000", r.Status)
	}
	var grams, kg int64
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 59500 || kg != 59 {
		t.Fatalf("after 500g stock = %d g / %d kg, err=%v", grams, kg, err)
	}

	mixed := url.Values{
		"intent": {"place"}, "key": {getQuote()}, "total": {"180000"}, "bulat": {"1"}, "bulat-500g": {"1"},
		"method": {"pickup"}, "payment_method": {"at_pickup"},
		"guest_name": {"Tamu Campur"}, "contact_phone": {"081234567891"},
	}
	r2, err := client.PostForm(server.URL+"/pesan/cepat", mixed)
	if err != nil {
		t.Fatal(err)
	}
	body2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != 200 || !strings.Contains(string(body2), "Rp 180.000") {
		t.Fatalf("mixed pickup: %s, body missing Rp 180.000", r2.Status)
	}
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 58000 || kg != 58 {
		t.Fatalf("after mixed stock = %d g / %d kg, err=%v", grams, kg, err)
	}
	var lineCount, total, totalGrams int
	if err := store.QueryRow(`SELECT total, total_grams, (SELECT count(*) FROM order_lines WHERE order_id=orders.id)
		FROM orders WHERE guest_name='Tamu Campur'`).Scan(&total, &totalGrams, &lineCount); err != nil || total != 180000 || totalGrams != 1500 || lineCount != 2 {
		t.Fatalf("mixed order = total=%d, total_grams=%d, lines=%d, err=%v", total, totalGrams, lineCount, err)
	}
}

func BenchmarkHomepage(b *testing.B) {
	server, _ := storefront(b)
	client := server.Client()
	get := func() {
		r, err := client.Get(server.URL)
		if err != nil {
			b.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil || r.StatusCode != 200 || !strings.Contains(string(body), `id="quick-order"`) {
			b.Fatalf("homepage: %s, %v", r.Status, err)
		}
	}
	for range 30 {
		get()
	}
	var samples []time.Duration
	for b.Loop() {
		start := time.Now()
		get()
		samples = append(samples, time.Since(start))
	}
	slices.Sort(samples)
	b.ReportMetric(float64(samples[(len(samples)-1)/2].Nanoseconds())/1000, "us/p50")
	b.ReportMetric(float64(samples[(95*len(samples)-1)/100].Nanoseconds())/1000, "us/p95")
}
