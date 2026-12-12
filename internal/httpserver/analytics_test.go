package httpserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestStoreEvents(t *testing.T) {
	received := make(chan map[string]any, 1)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		received <- body
		w.WriteHeader(204)
	}))
	defer sink.Close()
	sender := storeAnalytics{sink.URL, sink.Client(), make(chan struct{}, 1)}
	r := httptest.NewRequest("GET", "/pesan/keranjang?bulat=2&panjang=1", nil)
	r.AddCookie(&http.Cookie{Name: "narita_ga_client", Value: "123.456"})
	basket := readCart(r.URL.Query())
	sender.viewCart(r, basket)
	if len(sender.slots) != 0 || len(received) != 0 {
		t.Fatal("an event was queued without consent")
	}
	r.AddCookie(&http.Cookie{Name: "narita_statistik", Value: "yes"})
	sender.viewCart(r, readCart(url.Values{"bulat": {"-1"}}))
	sender.viewCart(r, basket)
	select {
	case body := <-received:
		events := body["events"].([]any)
		event := events[0].(map[string]any)
		params := event["params"].(map[string]any)
		items := params["items"].([]any)
		if body["client_id"] != "123.456" || event["name"] != "view_cart" || params["value"] != float64(240000) || len(items) != 2 || items[0].(map[string]any)["item_id"] != products[0].ShopifyVariant {
			t.Fatalf("unexpected event %#v", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("event missing")
	}
}

func TestShopifyLandingPages(t *testing.T) {
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_GOOGLE_EVENTS", "true")
	store, browser := authFixture(t, nil)
	guest := browser()
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	alias := guest.request("GET", "/products/kerupuk-atom-narita-1-kg?variant="+products[0].ShopifyVariant, nil)
	if alias.Code != 301 || alias.Header().Get("Location") != "/produk/bulat" {
		t.Fatalf("bad legacy link: %d %v", alias.Code, alias.Header())
	}
	page := guest.request("GET", "/produk/bulat", nil)
	if !strings.Contains(page.Body.String(), "Stok online 7 kg") || !strings.Contains(page.Body.String(), `"availability":"https://schema.org/InStock"`) {
		t.Fatalf("missing visible or structured inventory: %s", page.Body)
	}
	if w := guest.request("GET", "/statistik/toko", nil); w.Code != 204 {
		t.Fatalf("analytics without consent %d", w.Code)
	}
	guest.cookies["narita_statistik"] = &http.Cookie{Name: "narita_statistik", Value: "yes"}
	if w := guest.request("GET", "/statistik/toko", nil); w.Code != 200 || !strings.Contains(w.Body.String(), measurementID) || strings.Contains(w.Body.String(), "api_secret") {
		t.Fatal("invalid browser tag configuration")
	}
}
