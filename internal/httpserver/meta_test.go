package httpserver

import (
	"encoding/json"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func TestMetaDisabledAndConsent(t *testing.T) {
	t.Setenv("NARITA_META_EVENTS", "true")
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	t.Setenv("NARITA_META_ACCESS_TOKEN", "fixture-secret")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	if configuredMeta() != nil {
		t.Fatal("private preview enabled Meta measurement")
	}
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	m := configuredMeta()
	if m == nil || m.endpoint != "https://graph.facebook.com/v26.0/1131900442997359/events" {
		t.Fatal("valid public configuration unavailable")
	}
	page := url.Values{"page": {"/"}}.Encode()
	mux := http.NewServeMux()
	m.register(mux, nil)
	for _, consent := range []bool{false, true} {
		r := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+page, nil)
		r.Header.Set("Sec-Fetch-Dest", "iframe")
		if consent {
			r.AddCookie(&http.Cookie{Name: metaConsentCookie, Value: "yes"})
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		} else {
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		}
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, r)
		if res.Code != http.StatusNoContent || res.Body.Len() != 0 || len(res.Result().Cookies()) != 0 {
			t.Fatal("measurement response bypassed consent or first-party frame requirement")
		}
	}
}

func metaFixture(t *testing.T) (*metaEvents, chan metaEvent) {
	t.Helper()
	events := make(chan metaEvent, 8)
	return &metaEvents{
		pixel: "1131900442997359", token: "test-access", testCode: "TEST123",
		origin: "https://shop.example.com", endpoint: "https://graph.example.test/events",
		slots: make(chan struct{}, 1),
		client: &http.Client{Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer test-access" || r.Method != http.MethodPost ||
				r.Header.Get("Content-Type") != "application/json" {
				t.Error("unexpected Meta request method or headers")
			}
			var payload struct {
				Data     []metaEvent `json:"data"`
				TestCode string      `json:"test_event_code"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || len(payload.Data) != 1 || payload.TestCode != "TEST123" {
				t.Errorf("invalid Meta payload: %v", err)
			} else {
				events <- payload.Data[0]
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"events_received":1}`))}, nil
		})},
	}, events
}

func metaPixelValues(t *testing.T, doc string) map[string]url.Values {
	t.Helper()
	matches := regexp.MustCompile(`src="(https://[^"]+)"`).FindAllStringSubmatch(doc, -1)
	values := make(map[string]url.Values)
	for _, match := range matches {
		u, err := url.Parse(html.UnescapeString(match[1]))
		if err != nil || u.Host != "www.facebook.com" || u.Path != "/tr" {
			t.Fatal("invalid browser Pixel URL")
		}
		values[u.Query().Get("ev")] = u.Query()
	}
	return values
}

func TestMetaViewContentDeduplicates(t *testing.T) {
	m, events := metaFixture(t)
	m.slots = make(chan struct{}, 8)
	mux := http.NewServeMux()
	m.register(mux, nil)
	path := "/produk/bulat"
	values := url.Values{"page": {path}, "click": {"fbCLICK_123"}, "contact": {"secret"}}
	req := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+values.Encode(), nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	req.AddCookie(&http.Cookie{Name: metaConsentCookie, Value: "yes"})
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	pixel := metaPixelValues(t, res.Body.String())
	if res.Code != http.StatusOK || len(pixel) != 2 ||
		strings.Contains(res.Body.String(), "test-access") || strings.Contains(res.Body.String(), "secret") {
		t.Fatal("invalid frame response")
	}
	for i := 0; i < cap(m.slots); i++ {
		m.slots <- struct{}{}
	}
	if len(events) != 2 {
		t.Fatal("missing consented page or product Conversions API event")
	}
	for range 2 {
		event := <-events
		tag := pixel[event.Name]
		if event.ID == "" || tag.Get("eid") != event.ID || tag.Get("dl") != event.URL ||
			event.URL != "https://shop.example.com"+path || tag.Get("fbp") != event.User["fbp"] ||
			tag.Get("fbc") != event.User["fbc"] || !metaBrowserID.MatchString(event.User["fbp"]) ||
			!metaClickCookie.MatchString(event.User["fbc"]) {
			t.Fatal("browser and server event IDs, URL or match keys differ")
		}
		if event.Name == "ViewContent" && (event.Data["value"] != float64(pricePerKg) || tag.Get("cd[value]") != "80000") {
			t.Fatal("product event emitted the wrong unit price")
		}
	}
}

func TestMetaDirectCheckoutDeduplicates(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	m, events := metaFixture(t)
	checkout := shopperCheckout{store: store, meta: m, views: template.Must(template.New("home-page").Parse("Quick checkout"))}
	mux := http.NewServeMux()
	m.register(mux, store)
	guest := browser()
	form := quickOrderFixture()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("intent", "place")
	form.Set("total", "240000")
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.submitQuickOrder(res, req, nil)
		expectRedirect(t, res, "/orders/1")
	}
	m.slots <- struct{}{}
	<-m.slots
	if len(events) != 1 {
		t.Fatal("checkout retry sent repeated Conversions API events")
	}
	event := <-events
	key, _, _ := strings.Cut(form.Get("key"), ".")
	if event.Name != "InitiateCheckout" || event.Data["value"] != float64(240000) || event.Data["num_items"] != float64(3) {
		t.Fatal("unexpected checkout event data")
	}

	req := httptest.NewRequest(http.MethodGet, "/statistik/meta?checkout="+key, nil)
	req.AddCookie(consent)
	req.AddCookie(fbp)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusNotFound {
		t.Fatal("checkout browser Pixel available to unauthorized visitor")
	}
	req.AddCookie(guest.cookies[guestCheckoutCookie])
	res = httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	pixel := metaPixelValues(t, res.Body.String())["InitiateCheckout"]
	if res.Code != http.StatusOK || pixel.Get("eid") != event.ID || pixel.Get("cd[value]") != "240000" ||
		strings.Contains(res.Body.String(), key) || strings.Contains(res.Body.String(), form.Get("contact_phone")) {
		t.Fatal("checkout browser Pixel exposed private data or did not match the server event")
	}
}
