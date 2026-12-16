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
	sender := storeAnalytics{endpoint: sink.URL, client: sink.Client(), slots: make(chan struct{}, 1)}
	r := httptest.NewRequest("GET", "/pesan/keranjang?bulat=2&panjang=1", nil)
	r.AddCookie(&http.Cookie{Name: "narita_ga_client", Value: "123.456"})
	basket := readCart(r.URL.Query())
	sender.viewCart(r, basket)
	if len(sender.slots) != 0 || len(received) != 0 {
		t.Fatal("an event was queued without consent")
	}
	r.AddCookie(&http.Cookie{Name: "narita_statistik", Value: "yes"})
	r.AddCookie(&http.Cookie{Name: "narita_ga_session", Value: "1734000000"})
	sender.viewCart(r, readCart(url.Values{"bulat": {"-1"}}))
	sender.viewCart(r, basket)
	select {
	case body := <-received:
		events := body["events"].([]any)
		event := events[0].(map[string]any)
		params := event["params"].(map[string]any)
		items := params["items"].([]any)
		consent := body["consent"].(map[string]any)
		if body["client_id"] != "123.456" || event["name"] != "view_cart" || params["value"] != float64(360000) || len(items) != 2 || items[0].(map[string]any)["item_id"] != products[0].ShopifyVariant {
			t.Fatalf("unexpected event %#v", body)
		}
		if params["session_id"] != float64(1734000000) || params["engagement_time_msec"] != float64(1) || consent["ad_user_data"] != "DENIED" || consent["ad_personalization"] != "DENIED" {
			t.Fatalf("unexpected session or advertising consent %#v", body)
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
	pageBody := page.Body.String()
	if !strings.Contains(pageBody, `data-store-variant="`+products[0].ShopifyVariant+`"`) || !strings.Contains(pageBody, "data-store-statistics") || !strings.Contains(pageBody, `data-availability="in-stock">Tersedia</p>`) || strings.Contains(pageBody, "Stok online") || strings.Contains(pageBody, "7 kg") || !strings.Contains(pageBody, `"availability":"https://schema.org/InStock"`) {
		t.Fatalf("missing visible or structured inventory: %s", page.Body)
	}
	for _, path := range []string{"/grosir", "/pesan", "/blog", "/policies/shipping-policy"} {
		res := guest.request("GET", path, nil)
		if res.Code != 200 || !strings.Contains(res.Body.String(), "data-store-statistics") {
			t.Errorf("%s missing data-store-statistics (status=%d)", path, res.Code)
		}
	}
	if w := guest.request("GET", "/statistik/toko", nil); w.Code != 204 {
		t.Fatalf("analytics without consent %d", w.Code)
	}
	for _, path := range []string{"/", "/produk/bulat", "/policies/privacy-policy"} {
		body := guest.request("GET", path, nil).Body.String()
		if strings.Contains(body, "Izinkan Google") || strings.Contains(body, "data-google-preference") != (path == "/policies/privacy-policy") {
			t.Fatalf("unexpected Google preference on %s", path)
		}
	}
	guest.cookies["narita_statistik"] = &http.Cookie{Name: "narita_statistik", Value: "auto"}
	if w := guest.request("GET", "/statistik/toko", nil); w.Code != 200 || !strings.Contains(w.Body.String(), measurementID) || strings.Contains(w.Body.String(), "api_secret") {
		t.Fatal("invalid browser tag configuration")
	}
}

func TestStoreMeasurementDocument(t *testing.T) {
	t.Setenv("NARITA_GA4_API_SECRET", "fixture-secret")
	t.Setenv("NARITA_GOOGLE_EVENTS", "true")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	preview := http.NewServeMux()
	if registerAnalytics(preview) != nil {
		t.Fatal("measurement sender enabled in private preview")
	}
	r := httptest.NewRequest("GET", "/statistik/toko", nil)
	w := httptest.NewRecorder()
	preview.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound {
		t.Fatalf("tag document available in private preview: %d", w.Code)
	}

	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	public := http.NewServeMux()
	if registerAnalytics(public) == nil {
		t.Fatal("public measurement sender unavailable")
	}
	w = httptest.NewRecorder()
	public.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || w.Header().Get("Cache-Control") != "private, no-store" || w.Body.Len() != 0 {
		t.Fatal("non-consenting view may expose or cache the tag document")
	}
	r.AddCookie(&http.Cookie{Name: "narita_statistik", Value: "yes"})
	w = httptest.NewRecorder()
	public.ServeHTTP(w, r)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "fixture-secret") ||
		!strings.Contains(w.Body.String(), `data-ads-view-item="`+adsViewItem+`"`) {
		t.Fatal("consented tag document unavailable or exposes the private secret")
	}
	directives := strings.Split(w.Header().Get("Content-Security-Policy"), "; ")
	for _, prefix := range []string{"connect-src ", "img-src "} {
		found := false
		for _, directive := range directives {
			if strings.HasPrefix(directive, prefix) && strings.Contains(directive, "https://*.merchant-center-analytics.goog") {
				found = true
			}
		}
		if !found {
			t.Errorf("tag document blocks Merchant Center %s", prefix)
		}
	}
	if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-src https://www.googletagmanager.com; frame-ancestors 'self'") {
		t.Fatal("Google tag frame or storefront-only containment missing")
	}
}
