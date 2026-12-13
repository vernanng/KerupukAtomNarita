package httpserver

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
)

func TestMetaDisabledAndConsent(t *testing.T) {
	t.Setenv("NARITA_META_EVENTS", "true")
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	t.Setenv("NARITA_META_ACCESS_TOKEN", "fixture-secret")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	if configuredMeta(nil) != nil {
		t.Fatal("private preview enabled Meta measurement")
	}
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	m := configuredMeta(nil)
	if m == nil || m.endpoint != "https://graph.facebook.com/v27.0/1131900442997359/events" {
		t.Fatalf("valid public configuration unavailable or wrong default version: %#v", m)
	}
	t.Setenv("NARITA_META_GRAPH_VERSION", "v26.0")
	m = configuredMeta(nil)
	if m == nil || m.endpoint != "https://graph.facebook.com/v26.0/1131900442997359/events" {
		t.Fatalf("Graph API version override failed: %#v", m)
	}
	t.Setenv("NARITA_META_GRAPH_VERSION", "invalid-ver")
	m = configuredMeta(nil)
	if m == nil || m.endpoint != "https://graph.facebook.com/v27.0/1131900442997359/events" {
		t.Fatalf("invalid Graph API version should fall back to v27.0: %#v", m)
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

func TestMetaClientIP(t *testing.T) {
	cases := []struct {
		remote string
		want   string
	}{
		{"203.0.113.9:43210", "203.0.113.9"},
		{"[2001:db8:1::2]:443", "2001:db8:1::2"},
		{"[::ffff:203.0.113.9]:443", "203.0.113.9"},
		{"127.0.0.1:18478", ""},
		{"10.0.0.12:8080", ""},
		{"192.168.1.5:8080", ""},
		{"172.16.0.5:8080", ""},
		{"169.254.1.1:80", ""},
		{"invalid", ""},
		{"", ""},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = tc.remote
		if got := metaClientIP(req); got != tc.want {
			t.Errorf("metaClientIP(%q) = %q, want %q", tc.remote, got, tc.want)
		}
	}

	// Untrusted proxy headers must be ignored by default.
	untrusted := httptest.NewRequest(http.MethodGet, "/", nil)
	untrusted.RemoteAddr = "127.0.0.1:8080"
	untrusted.Header.Set("CF-Connecting-IP", "203.0.113.10")
	untrusted.Header.Set("X-Forwarded-For", "203.0.113.11")
	if got := metaClientIP(untrusted); got != "" {
		t.Fatalf("untrusted proxy headers leaked IP %q", got)
	}

	// Trusted proxy headers resolve the client's public IP cleanly.
	t.Setenv("NARITA_TRUST_PROXY_IP", "true")
	cfReq := httptest.NewRequest(http.MethodGet, "/", nil)
	cfReq.RemoteAddr = "127.0.0.1:8080"
	cfReq.Header.Set("CF-Connecting-IP", "203.0.113.21")
	if got := metaClientIP(cfReq); got != "203.0.113.21" {
		t.Fatalf("CF-Connecting-IP got %q, want 203.0.113.21", got)
	}
	xffReq := httptest.NewRequest(http.MethodGet, "/", nil)
	xffReq.RemoteAddr = "10.0.0.2:8080"
	xffReq.Header.Set("X-Forwarded-For", "192.168.1.5, 203.0.113.33, 198.51.100.2")
	if got := metaClientIP(xffReq); got != "203.0.113.33" {
		t.Fatalf("X-Forwarded-For got %q, want 203.0.113.33", got)
	}
}

func metaFixture(t *testing.T) (*metaEvents, chan metaEvent) {
	t.Helper()
	return metaFixtureWithStore(t, nil)
}

func metaFixtureWithStore(t *testing.T, store *sqlite.Store) (*metaEvents, chan metaEvent) {
	t.Helper()
	events := make(chan metaEvent, 16)
	return &metaEvents{
		store: store, graphVersion: "v27.0",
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
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"events_received":1,"fbtrace_id":"TraceFixture123"}`))}, nil
		})},
	}, events
}

func flushMetaSlots(m *metaEvents) {
	for i := 0; i < cap(m.slots); i++ {
		m.slots <- struct{}{}
	}
	for i := 0; i < cap(m.slots); i++ {
		<-m.slots
	}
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
	store, err := sqlite.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	m, events := metaFixtureWithStore(t, store)
	m.slots = make(chan struct{}, 8)
	mux := http.NewServeMux()
	m.register(mux, store)
	path := "/produk/bulat"
	values := url.Values{"page": {path}, "click": {"fbCLICK_123"}, "contact": {"secret"}}
	req := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+values.Encode(), nil)
	req.RemoteAddr = "203.0.113.42:54321"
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
	flushMetaSlots(m)
	if len(events) != 2 {
		t.Fatal("missing consented page or product Conversions API event")
	}
	for range 2 {
		event := <-events
		tag := pixel[event.Name]
		if event.ID == "" || tag.Get("eid") != event.ID || tag.Get("dl") != event.URL ||
			event.URL != "https://shop.example.com"+path || tag.Get("fbp") != event.User["fbp"] ||
			tag.Get("fbc") != event.User["fbc"] || !metaBrowserID.MatchString(event.User["fbp"]) ||
			!metaClickCookie.MatchString(event.User["fbc"]) || event.User["client_ip_address"] != "203.0.113.42" {
			t.Fatal("browser and server event IDs, URL, IP, or match keys differ")
		}
		if event.Name == "ViewContent" {
			if event.Data["value"] != float64(pricePerKg) || tag.Get("cd[value]") != "120000" {
				t.Fatal("product event emitted the wrong unit price")
			}
			if !strings.Contains(tag.Get("cd[contents]"), products[0].ShopifyVariant) {
				t.Fatalf("ViewContent Pixel missing contents: %q", tag.Get("cd[contents]"))
			}
		}
	}
	logged, err := store.ListMetaCAPIEvents(t.Context(), 10)
	if err != nil || len(logged) != 2 || logged[0].FBTraceID != "TraceFixture123" || logged[0].Status != "sent" {
		t.Fatalf("expected 2 logged Meta CAPI events, got %+v (%v)", logged, err)
	}
}

func checkPendingPixel(t *testing.T, m *metaEvents, cookies []*http.Cookie, event metaEvent) {
	t.Helper()
	mux := http.NewServeMux()
	m.register(mux, m.store)
	req := httptest.NewRequest("GET", "/statistik/meta?pending=1", nil)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Dest", "iframe")
	for _, c := range cookies {
		if strings.HasPrefix(c.Name, metaPendingPrefix) {
			if !c.Secure || c.Value != "1" || c.MaxAge != 1800 || len(c.Name) != len(metaPendingPrefix)+32 {
				t.Fatal("unsafe Pixel handoff")
			}
			req.AddCookie(c)
		}
	}
	get := func(want int) string {
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("pending frame got %d want %d", res.Code, want)
		}
		return res.Body.String()
	}
	get(204)
	req.AddCookie(&http.Cookie{Name: metaConsentCookie, Value: "yes"})
	doc := get(200)
	p := metaPixelValues(t, doc)[event.Name]
	if p.Get("eid") != event.ID || p.Get("dl") != event.URL || p.Get("id") != m.pixel || p.Get("fbp") != event.User["fbp"] || p.Get("ud[external_id]") != event.User["external_id"] {
		t.Fatalf("mismatched %s Pixel", event.Name)
	}
	for k, v := range event.Data {
		want := fmt.Sprint(v)
		if _, ok := v.([]any); ok {
			var actual any
			if json.Unmarshal([]byte(p.Get("cd["+k+"]")), &actual) != nil || !reflect.DeepEqual(actual, v) {
				t.Fatalf("mismatched %s %s", event.Name, k)
			}
		} else if p.Get("cd["+k+"]") != want {
			t.Fatalf("mismatched %s %s", event.Name, k)
		}
	}
	get(204)
}

func TestMetaBeforePageView(t *testing.T) {
	m, events := metaFixture(t)
	req := httptest.NewRequest(http.MethodPost, "/masuk/email", nil)
	req.AddCookie(&http.Cookie{Name: metaConsentCookie, Value: "yes"})
	res := httptest.NewRecorder()
	m.completeRegistration(res, req)
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatal("missing registration before first page view")
	}
	event := <-events
	if !metaBrowserID.MatchString(event.User["fbp"]) {
		t.Fatal("missing browser identifier")
	}
	checkPendingPixel(t, m, res.Result().Cookies(), event)
}

func TestMetaAddToCart(t *testing.T) {
	store, browser := authFixture(t, nil)
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, lastBasket: new(atomic.Pointer[orderBasketCache]), views: template.Must(template.New("checkout-page").Parse("Cart"))}
	guest := browser()
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}

	postCart := func(action string, withConsent bool) []*http.Cookie {
		form := url.Values{"account": {"0"}, "step": {"cart"}, "action": {action}}
		req := httptest.NewRequest(http.MethodPost, "/pesan/keranjang", strings.NewReader(form.Encode()))
		req.RemoteAddr = "203.0.113.77:50000"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if guest.cookies[guestCheckoutCookie] != nil {
			req.AddCookie(guest.cookies[guestCheckoutCookie])
		}
		req.AddCookie(fbp)
		if withConsent {
			req.AddCookie(consent)
		}
		res := httptest.NewRecorder()
		checkout.editCart(res, req)
		if res.Code != http.StatusSeeOther {
			t.Fatalf("editCart(%s) status = %d", action, res.Code)
		}
		for _, c := range res.Result().Cookies() {
			guest.cookies[c.Name] = c
			if (!withConsent || action == "bulat:-1") && strings.HasPrefix(c.Name, metaPendingPrefix) {
				t.Fatal("unexpected cart Pixel")
			}
		}
		return res.Result().Cookies()
	}

	// Without consent: no AddToCart
	postCart("bulat:1", false)
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatal("unconsented cart edit emitted AddToCart")
	}

	// With consent and positive delta: emits AddToCart for the added 5 kg
	cookies := postCart("bulat:5", true)
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 AddToCart event, got %d", len(events))
	}
	ev := <-events
	checkPendingPixel(t, m, cookies, ev)
	if ev.Name != "AddToCart" || ev.Data["value"] != float64(5*pricePerKg) || ev.Data["num_items"] != float64(5) || ev.User["client_ip_address"] != "203.0.113.77" {
		t.Fatalf("unexpected AddToCart event: %+v", ev)
	}

	// Removing/decrementing: no AddToCart
	postCart("bulat:-1", true)
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatal("cart decrement emitted AddToCart")
	}
}

func TestMetaDirectCheckoutDeduplicates(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, views: template.Must(template.New("home-page").Parse("Quick checkout"))}
	mux := http.NewServeMux()
	m.register(mux, store)
	guest := browser()
	form := quickOrderFixture()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("intent", "place")
	form.Set("total", "360000")
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	var handoff []*http.Cookie
	for attempt := range 3 {
		if attempt < 2 {
			if _, err := store.Exec("UPDATE online_stock SET kg=? WHERE variant='bulat'", 7*attempt); err != nil {
				t.Fatal(err)
			}
		}
		req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
		req.RemoteAddr = "203.0.113.55:1111"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.submitQuickOrder(res, req, nil)
		if attempt == 0 {
			flushMetaSlots(m)
			if res.Code != 409 || len(events) != 0 || strings.Contains(res.Header().Get("Set-Cookie"), metaPendingPrefix) {
				t.Fatal("stock rejection triggered tracking")
			}
			continue
		}
		handoff = append(handoff, res.Result().Cookies()...)
		expectRedirect(t, res, "/orders/1")
	}
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatal("checkout retry sent repeated Conversions API events")
	}
	event := <-events
	checkPendingPixel(t, m, handoff, event)
	key, _, _ := strings.Cut(form.Get("key"), ".")
	if event.Name != "InitiateCheckout" || event.Data["value"] != float64(360000) || event.Data["num_items"] != float64(3) {
		t.Fatal("unexpected checkout event data")
	}
	attributed, err := store.HasMetaOrderAttribution(t.Context(), 1)
	if err != nil || !attributed {
		t.Fatalf("expected attribution saved on order #1, got %v (%v)", attributed, err)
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
	if res.Code != http.StatusNotFound {
		t.Fatal("quote key alone replayed checkout Pixel")
	}
}

func TestMetaStandardCheckoutInitiateCheckout(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, views: template.Must(template.New("checkout-page").Parse("Checkout"))}
	guest := browser()
	guestCookieVal := strings.Repeat("a", 64)
	guest.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guestCookieVal}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	quoteKey := "0123456789abcdef0123456789abcdef"

	form := url.Values{
		"key":            {quoteKey},
		"bulat":          {"2"},
		"panjang":        {"1"},
		"method":         {"pickup"},
		"payment_method": {"at_pickup"},
		"guest_name":     {"Budi"},
		"contact_phone":  {"081234567890"},
	}
	var handoff []*http.Cookie
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/checkout/quotes", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.createQuote(res, req)
		handoff = append(handoff, res.Result().Cookies()...)
		expectRedirect(t, res, "/checkout/quotes/"+quoteKey)
	}
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 InitiateCheckout from standard checkout, got %d", len(events))
	}
	ev := <-events
	checkPendingPixel(t, m, handoff, ev)
	if ev.Name != "InitiateCheckout" || ev.URL != "https://shop.example.com/pesan/checkout" || ev.Data["value"] != float64(360000) {
		t.Fatalf("unexpected standard checkout event: %+v", ev)
	}
}

func TestMetaPurchasePaidOnlyAndDeduplicates(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, ready: true, views: template.Must(template.New("home-page").Parse("Quick checkout"))}
	mux := http.NewServeMux()
	m.register(mux, store)
	registerStaffOrders(mux, store, template.New("empty"), true, nil, m)

	guest := browser()
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.999888"}

	// 1. Place pickup_unpaid order with consent -> no Purchase until paid
	form := quickOrderFixture()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("intent", "place")
	form.Set("total", "360000")
	req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
	req.RemoteAddr = "203.0.113.88:4444"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(guest.cookies[guestCheckoutCookie])
	req.AddCookie(consent)
	req.AddCookie(fbp)
	res := httptest.NewRecorder()
	checkout.submitQuickOrder(res, req, nil)
	expectRedirect(t, res, "/orders/1")
	flushMetaSlots(m)
	if len(events) != 1 || (<-events).Name != "InitiateCheckout" {
		t.Fatal("expected only InitiateCheckout before payment")
	}

	// Purchase Pixel must return 404 before order is paid
	pxReq := httptest.NewRequest(http.MethodGet, "/statistik/meta?purchase=1", nil)
	pxReq.Header.Set("Sec-Fetch-Site", "same-origin")
	pxReq.Header.Set("Sec-Fetch-Dest", "iframe")
	pxReq.AddCookie(consent)
	pxReq.AddCookie(fbp)
	pxReq.AddCookie(guest.cookies[guestCheckoutCookie])
	pxRes := httptest.NewRecorder()
	mux.ServeHTTP(pxRes, pxReq)
	if pxRes.Code != http.StatusNotFound {
		t.Fatalf("unpaid order purchase pixel returned %d, want 404", pxRes.Code)
	}

	// 2. Staff marks pickup_paid twice -> Purchase fires exactly once
	staffRes, err := store.Exec(`INSERT INTO accounts(phone,role) VALUES('62811111001','owner')`)
	if err != nil {
		t.Fatal(err)
	}
	staffID, err := staffRes.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if err := finishPickup(t.Context(), store, 1, staffID, "pickup_paid"); err != nil {
		t.Fatal(err)
	}
	m.recordPaidOrder(t.Context(), 1)
	m.recordPaidOrder(t.Context(), 1)
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 Purchase event for paid pickup, got %d", len(events))
	}
	ev := <-events
	if ev.Name != "Purchase" || ev.ID != metaPurchaseID(1) || ev.Data["value"] != float64(360000) ||
		ev.Data["order_id"] != "1" || ev.User["client_ip_address"] != "203.0.113.88" || ev.User["fbp"] != fbp.Value {
		t.Fatalf("unexpected Purchase event: %+v", ev)
	}

	// 3. Browser Purchase Pixel deduplicates with identical eid and rejects non-owners
	pxRes = httptest.NewRecorder()
	mux.ServeHTTP(pxRes, pxReq)
	if pxRes.Code != http.StatusOK {
		t.Fatalf("paid order purchase pixel returned %d", pxRes.Code)
	}
	pixel := metaPixelValues(t, pxRes.Body.String())["Purchase"]
	if pixel.Get("eid") != ev.ID || pixel.Get("cd[order_id]") != "1" || pixel.Get("cd[value]") != "360000" {
		t.Fatalf("Purchase Pixel mismatch: %v vs %+v", pixel, ev)
	}
	unauthReq := httptest.NewRequest(http.MethodGet, "/statistik/meta?purchase=1", nil)
	unauthReq.Header.Set("Sec-Fetch-Site", "same-origin")
	unauthReq.Header.Set("Sec-Fetch-Dest", "iframe")
	unauthReq.AddCookie(consent)
	unauthRes := httptest.NewRecorder()
	mux.ServeHTTP(unauthRes, unauthReq)
	if unauthRes.Code != http.StatusNotFound {
		t.Fatalf("unauthorized visitor received Purchase pixel: %d", unauthRes.Code)
	}

	// 4. Online DOKU payment verifies -> Purchase fires once and ignores duplicate events
	form2 := quickOrderFixture()
	form2.Set("key", startQuickOrderFixture(t, guest))
	form2.Set("payment_method", "online")
	qKey2, _, _ := strings.Cut(form2.Get("key"), ".")
	basket2 := readCart(form2, "intent", "key", "total", "method", "address", "contact_phone", "guest_name", "payment_method")
	quote2, err := quoteWithContact(basket2, "pickup", "", "", "", "", payOnline, "Budi", "081234567890", false, true)
	if err != nil {
		t.Fatal(err)
	}
	quote2.ID = qKey2
	buyer2 := checkoutBuyer{guest: hash(guest.cookies[guestCheckoutCookie].Value)}
	if accepted, _, err := checkout.saveDeliveryQuote(t.Context(), buyer2, basket2, quote2); err != nil || !accepted {
		t.Fatalf("saveDeliveryQuote failed: accepted=%v err=%v", accepted, err)
	}
	req2 := httptest.NewRequest(http.MethodPost, "/pesan/cepat", nil)
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req2.AddCookie(guest.cookies[guestCheckoutCookie])
	req2.AddCookie(consent)
	req2.AddCookie(fbp)
	id2, _, err := checkout.confirmOrder(t.Context(), buyer2, qKey2)
	if err != nil {
		t.Fatal(err)
	}
	m.recordOrderAttribution(httptest.NewRecorder(), req2, id2)
	attempt, err := store.ClaimDokuAttempt(t.Context(), sql.NullInt64{}, buyer2.guest, id2, 0, false, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dokuEvent := doku.Event{}
	dokuEvent.Order.Reference = attempt.Ref
	dokuEvent.Order.Amount = 360000
	dokuEvent.Order.Currency = "IDR"
	dokuEvent.Service.ID = "VIRTUAL_ACCOUNT"
	dokuEvent.Channel.ID = "VIRTUAL_ACCOUNT_DOKU"
	dokuEvent.Transaction.Status = "SUCCESS"
	dokuEvent.Transaction.Type = "PAYMENT"
	dokuEvent.Transaction.OriginalRequest = attempt.RequestID
	dokuEvent.Transaction.Date = "2026-12-13T03:00:00Z"
	if err := store.RecordDokuEvent(t.Context(), dokuEvent, "notification", "req-doku-1", "digest-1"); err != nil {
		t.Fatal(err)
	}
	m.recordPaidDokuReference(t.Context(), attempt.Ref)
	m.recordPaidDokuReference(t.Context(), attempt.Ref)
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 Purchase event for DOKU paid order, got %d", len(events))
	}
	ev2 := <-events
	if ev2.Name != "Purchase" || ev2.ID != metaPurchaseID(id2) || ev2.Data["order_id"] != strconv.FormatInt(id2, 10) {
		t.Fatalf("unexpected DOKU Purchase event: %+v", ev2)
	}

	// 5. Unconsented order never records attribution or emits Purchase
	guestNoConsent := browser()
	form3 := quickOrderFixture()
	form3.Set("key", startQuickOrderFixture(t, guestNoConsent))
	qKey3, _, _ := strings.Cut(form3.Get("key"), ".")
	basket3 := readCart(form3, "intent", "key", "total", "method", "address", "contact_phone", "guest_name", "payment_method")
	quote3, err := quoteWithContact(basket3, "pickup", "", "", "", "", payAtPickup, "Sari", "081234567890", false, true)
	if err != nil {
		t.Fatal(err)
	}
	quote3.ID = qKey3
	buyer3 := checkoutBuyer{guest: hash(guestNoConsent.cookies[guestCheckoutCookie].Value)}
	if accepted, _, err := checkout.saveDeliveryQuote(t.Context(), buyer3, basket3, quote3); err != nil || !accepted {
		t.Fatalf("saveDeliveryQuote failed: accepted=%v err=%v", accepted, err)
	}
	id3, _, err := checkout.confirmOrder(t.Context(), buyer3, qKey3)
	if err != nil {
		t.Fatal(err)
	}
	reqNoConsent := httptest.NewRequest(http.MethodPost, "/pesan/cepat", nil)
	reqNoConsent.AddCookie(fbp)
	m.recordOrderAttribution(httptest.NewRecorder(), reqNoConsent, id3)
	if ok, err := store.HasMetaOrderAttribution(t.Context(), id3); err != nil || ok {
		t.Fatal("unconsented attribution")
	}
	// Opting out after reservation must suppress the later server Purchase too.
	reqNoConsent.AddCookie(consent)
	saved := httptest.NewRecorder()
	m.recordOrderAttribution(saved, reqNoConsent, id3)
	revoke := httptest.NewRequest("POST", metaRevokePath, nil)
	revoke.Header.Set("Sec-Fetch-Site", "same-origin")
	revoke.AddCookie(&http.Cookie{Name: metaRevokePrefix + strconv.FormatInt(id3, 10), Value: "invalid"})
	mux.ServeHTTP(httptest.NewRecorder(), revoke)
	if ok, err := store.HasMetaOrderAttribution(t.Context(), id3); err != nil || !ok {
		t.Fatal("unrelated browser revoked attribution")
	}
	for _, cookie := range saved.Result().Cookies() {
		revoke.AddCookie(cookie)
	}
	mux.ServeHTTP(httptest.NewRecorder(), revoke)
	if ok, err := store.HasMetaOrderAttribution(t.Context(), id3); err != nil || ok {
		t.Fatal("opt-out left attribution")
	}
	// Older orders can still be withdrawn by the original buyer and browser.
	m.recordOrderAttribution(httptest.NewRecorder(), reqNoConsent, id3)
	for _, sameBuyer := range []bool{false, true} {
		legacy := httptest.NewRequest("POST", metaRevokePath, strings.NewReader("fbp="+fbp.Value))
		legacy.Header.Set("Sec-Fetch-Site", "same-origin")
		legacy.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if sameBuyer {
			legacy.AddCookie(guestNoConsent.cookies[guestCheckoutCookie])
		}
		mux.ServeHTTP(httptest.NewRecorder(), legacy)
		if ok, err := store.HasMetaOrderAttribution(t.Context(), id3); err != nil || ok == sameBuyer {
			t.Fatal("legacy withdrawal ignored ownership")
		}
	}
	if err := finishPickup(t.Context(), store, id3, staffID, "pickup_paid"); err != nil {
		t.Fatal(err)
	}
	m.recordPaidOrder(t.Context(), id3)
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatal("unconsented paid order emitted Purchase")
	}
}

func metaTestViews(t *testing.T, meta *metaEvents) *template.Template {
	t.Helper()
	assets, err := embeddedAssets()
	if err != nil {
		t.Fatal(err)
	}
	return loadServerViews(assets, nil, meta, googleConfig{})
}

func TestMetaCompleteRegistration(t *testing.T) {
	store, browser := authFixture(t, nil)
	m, events := metaFixtureWithStore(t, store)
	views := metaTestViews(t, m)
	mux := http.NewServeMux()
	registerAuth(mux, store, views, nil, nil, "", false, m)

	b := browser()
	// Fetch /masuk to get form_token cookie
	loginRes := b.request(http.MethodGet, "/masuk", nil)
	formToken := ""
	if c := b.cookies[formCookie]; c != nil {
		formToken = c.Value
	}
	if loginRes.Code != http.StatusOK || formToken == "" {
		t.Fatal("could not open login page for registration")
	}
	regForm := url.Values{
		"mode":               {"register"},
		"next":               {"/masuk"},
		"form_token":         {formToken},
		"customer_name":      {"Dewi"},
		"email":              {"dewi@example.com"},
		"registration_phone": {"081234567890"},
		"password":           {"Password123!"},
	}
	b.cookies[metaConsentCookie] = &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	b.cookies["narita_meta_fbp"] = &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.555666"}
	req := httptest.NewRequest(http.MethodPost, "/masuk/email", strings.NewReader(regForm.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range b.cookies {
		req.AddCookie(c)
	}
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	expectRedirect(t, res, "/masuk")
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 CompleteRegistration event, got %d", len(events))
	}
	ev := <-events
	checkPendingPixel(t, m, res.Result().Cookies(), ev)
	if ev.Name != "CompleteRegistration" || ev.Data["content_name"] != "Akun Narita" || ev.Data["status"] != true {
		t.Fatalf("unexpected CompleteRegistration event: %+v", ev)
	}
	raw, _ := json.Marshal(ev)
	if strings.Contains(string(raw), "dewi@example.com") || strings.Contains(string(raw), "Dewi") || strings.Contains(string(raw), "081234567890") {
		t.Fatalf("CompleteRegistration leaked PII: %s", string(raw))
	}

	// Without consent: registration succeeds without emitting CompleteRegistration
	b2 := browser()
	if login2 := b2.request(http.MethodGet, "/masuk", nil); login2.Code != http.StatusOK || b2.cookies[formCookie] == nil {
		t.Fatal("could not open login page for second registration")
	}
	regForm2 := url.Values{
		"mode":               {"register"},
		"next":               {"/masuk"},
		"form_token":         {b2.cookies[formCookie].Value},
		"customer_name":      {"Sari"},
		"email":              {"sari@example.com"},
		"registration_phone": {"081234567891"},
		"password":           {"Password123!"},
	}
	req2 := httptest.NewRequest(http.MethodPost, "/masuk/email", strings.NewReader(regForm2.Encode()))
	req2.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range b2.cookies {
		req2.AddCookie(c)
	}
	res2 := httptest.NewRecorder()
	mux.ServeHTTP(res2, req2)
	expectRedirect(t, res2, "/masuk")
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatalf("unconsented registration emitted %d events, want 0", len(events))
	}
}

func TestMetaAdminDiagnosticsAndTestEvents(t *testing.T) {
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	t.Setenv("NARITA_META_ACCESS_TOKEN", "super-secret-admin-token")
	t.Setenv("NARITA_META_TEST_EVENT_CODE", "TEST35463")
	t.Setenv("NARITA_PUBLIC_URL", "https://kerupukatomnarita.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	t.Setenv("NARITA_META_EVENTS", "false")

	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")

	// Inject mock Meta client through metaAdminHTTP directly to verify full POST -> SQLite -> GET round-trip.
	views := metaTestViews(t, nil)

	called := 0
	mockClient := &http.Client{Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		called++
		if r.Header.Get("Authorization") != "Bearer super-secret-admin-token" {
			t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
		}
		return &http.Response{
			StatusCode: 200,
			Body:       io.NopCloser(strings.NewReader(`{"events_received":1,"fbtrace_id":"TraceAdmin999"}`)),
		}, nil
	})}
	adminMux := http.NewServeMux()
	registerMetaAdmin(adminMux, store, views, &metaEvents{
		store:    store,
		endpoint: "https://graph.example.test/v27.0/1131900442997359/events",
		client:   mockClient,
	})

	session := owner.cookies[sessionCookie]
	formToken := metaFormToken(session.Value)

	// 1. Reject bad CSRF
	badCSRF := httptest.NewRequest(http.MethodPost, "/admin/meta/test-event", strings.NewReader(url.Values{
		"form_token": {"wrong"}, "event_name": {"Purchase"}, "test_event_code": {"TEST35463"},
	}.Encode()))
	badCSRF.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badCSRF.AddCookie(session)
	res := httptest.NewRecorder()
	adminMux.ServeHTTP(res, badCSRF)
	if res.Code != http.StatusForbidden {
		t.Fatalf("bad CSRF returned %d, want 403", res.Code)
	}

	// 2. Reject missing test_event_code
	noCode := httptest.NewRequest(http.MethodPost, "/admin/meta/test-event", strings.NewReader(url.Values{
		"form_token": {formToken}, "event_name": {"Purchase"}, "test_event_code": {""},
	}.Encode()))
	noCode.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	noCode.AddCookie(session)
	res = httptest.NewRecorder()
	adminMux.ServeHTTP(res, noCode)
	if res.Code != http.StatusBadRequest || called != 0 {
		t.Fatalf("missing test_event_code returned %d (called=%d), want 400 and 0 calls", res.Code, called)
	}

	// 3. Valid test event dispatches, logs to SQLite, and renders without leaking token
	good := httptest.NewRequest(http.MethodPost, "/admin/meta/test-event", strings.NewReader(url.Values{
		"form_token": {formToken}, "event_name": {"Purchase"}, "test_event_code": {"TEST35463"},
	}.Encode()))
	good.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	good.AddCookie(session)
	res = httptest.NewRecorder()
	adminMux.ServeHTTP(res, good)
	expectRedirect(t, res, "/admin/meta?notice=test-sent")
	if called != 1 {
		t.Fatalf("expected 1 Meta HTTP dispatch, got %d", called)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/admin/meta?notice=test-sent", nil)
	getReq.AddCookie(session)
	getRes := httptest.NewRecorder()
	adminMux.ServeHTTP(getRes, getReq)
	body := getRes.Body.String()
	if getRes.Code != http.StatusOK || !strings.Contains(body, "TraceAdmin999") || !strings.Contains(body, "TEST35463") || !strings.Contains(body, "1131900442997359") {
		t.Fatalf("/admin/meta missing expected diagnostics or trace: %d", getRes.Code)
	}
	if strings.Contains(body, "super-secret-admin-token") {
		t.Fatal("/admin/meta exposed raw access token!")
	}
}

func TestMetaSiteWidePublicPagesAndExternalID(t *testing.T) {
	t.Setenv("NARITA_META_EVENTS", "true")
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	t.Setenv("NARITA_META_ACCESS_TOKEN", "test-access")
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")

	store, browser := authFixture(t, nil)
	guest := browser()
	// Only Privasi exposes preferences. Other public pages have a hidden frame host.
	for _, path := range []string{"/", "/produk/bulat", "/pesan", "/blog", "/policies/privacy-policy", "/policies/contact-information"} {
		res := guest.request(http.MethodGet, path, nil)
		accessCode(t, res, http.StatusOK, "data-meta-statistics")
		if strings.Contains(res.Body.String(), "Izinkan Meta") || strings.Contains(res.Body.String(), "data-meta-preference") != (path == "/policies/privacy-policy") {
			t.Fatalf("unexpected Meta preference on %s", path)
		}
	}
	// Private paths (and legacy empty /checkout) never render the public measurement host.
	for _, path := range []string{"/masuk", "/pesan/keranjang", "/checkout"} {
		res := guest.request(http.MethodGet, path, nil)
		if strings.Contains(res.Body.String(), "data-meta-statistics") {
			t.Fatalf("path %s unexpectedly exposed data-meta-statistics", path)
		}
	}
	acctExtID := metaExternalIDForBuyer(42, nil)
	if len(acctExtID) != 64 || acctExtID == "42" || acctExtID == metaExternalIDForBuyer(0, hash(strings.Repeat("b", 64))) {
		t.Fatalf("unexpected signed-in external_id: %q", acctExtID)
	}

	m, events := metaFixtureWithStore(t, store)
	m.slots = make(chan struct{}, 8)
	mux := http.NewServeMux()
	m.register(mux, store)

	guestToken := strings.Repeat("b", 64)
	guestCookie := &http.Cookie{Name: guestCheckoutCookie, Value: guestToken}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.445566"}

	for _, path := range []string{"/pesan", "/blog", "/policies/privacy-policy", "/policies/shipping-policy"} {
		req := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+url.Values{"page": {path}}.Encode(), nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Dest", "iframe")
		req.AddCookie(consent)
		req.AddCookie(fbp)
		req.AddCookie(guestCookie)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("public page %s returned %d, want 200", path, res.Code)
		}
		pixel := metaPixelValues(t, res.Body.String())["PageView"]
		flushMetaSlots(m)
		if len(events) != 1 {
			t.Fatalf("missing PageView CAPI event for %s", path)
		}
		ev := <-events
		wantExtID := metaExternalIDForBuyer(0, hash(guestToken))
		if ev.URL != "https://shop.example.com"+path || ev.User["external_id"] != wantExtID || pixel.Get("ud[external_id]") != wantExtID {
			t.Fatalf("external_id or URL mismatch on %s: ev=%+v pixel=%v", path, ev, pixel)
		}
		if strings.Contains(ev.User["external_id"], guestToken) {
			t.Fatal("external_id exposed raw guest token")
		}
	}

	// Private paths return 404 on /statistik/meta.
	for _, privatePath := range []string{"/orders/1", "/masuk", "/checkout/quotes/abc", "/admin/meta"} {
		req := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+url.Values{"page": {privatePath}}.Encode(), nil)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Dest", "iframe")
		req.AddCookie(consent)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		if res.Code != http.StatusNotFound {
			t.Fatalf("private path %s returned %d, want 404", privatePath, res.Code)
		}
	}
}

func TestMetaAddPaymentInfoAndCheckoutSource(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, ready: true, views: metaTestViews(t, m)}
	mux := http.NewServeMux()
	m.register(mux, store)

	guest := browser()
	guestToken := strings.Repeat("c", 64)
	guest.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guestToken}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.778899"}
	buyer := checkoutBuyer{guest: hash(guestToken)}

	quoteKey := "fedcba9876543210fedcba9876543210"
	basket := readCart(url.Values{"bulat": {"2"}, "panjang": {"1"}})
	quote, err := quoteWithContact(basket, "pickup", "", "", "", "", payOnline, "Siti", "081234567890", false, true)
	if err != nil {
		t.Fatal(err)
	}
	quote.ID = quoteKey
	if accepted, _, err := checkout.saveDeliveryQuote(t.Context(), buyer, basket, quote); err != nil || !accepted {
		t.Fatalf("saveDeliveryQuote failed: %v", err)
	}

	// A quote accepted without consent cannot acquire a Pixel on a later visit.
	mux.HandleFunc("GET /checkout/quotes/{key}", checkout.showQuote)
	quoteReq := httptest.NewRequest(http.MethodGet, "/checkout/quotes/"+quoteKey, nil)
	quoteReq.AddCookie(guest.cookies[guestCheckoutCookie])
	quoteReq.AddCookie(consent)
	quoteRes := httptest.NewRecorder()
	mux.ServeHTTP(quoteRes, quoteReq)
	if quoteRes.Code != http.StatusOK || strings.Contains(quoteRes.Body.String(), "data-meta-checkout") || len(quoteRes.Result().Cookies()) != 0 {
		t.Fatal("quote review created a retroactive checkout Pixel")
	}

	orderID, _, err := checkout.confirmOrder(t.Context(), buyer, quoteKey)
	if err != nil {
		t.Fatal(err)
	}
	dokuSvc := &dokuPayments{
		store:  store,
		meta:   m,
		origin: "https://shop.example.com",
		ready:  true,
		client: doku.Client{
			Merchant: "BRN-TEST",
			Secret:   "SK-TEST",
			Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
				input, _ := io.ReadAll(r.Body)
				var req struct {
					Order doku.Order `json:"order"`
				}
				_ = json.Unmarshal(input, &req)
				raw, _ := json.Marshal(map[string]any{
					"response": map[string]any{
						"order":   req.Order,
						"payment": map[string]string{"url": "https://sandbox.doku.com/checkout-link-v2/fixture"},
					},
				})
				id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
				h := make(http.Header)
				h.Set("Content-Type", "application/json")
				h.Set("Client-Id", "BRN-TEST")
				h.Set("Request-Id", id)
				h.Set("Response-Timestamp", stamp)
				h.Set("Signature", fixtureDokuSign("SK-TEST", "BRN-TEST", id, stamp, r.URL.Path, raw, true))
				return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			}),
		},
	}

	payReq := httptest.NewRequest(http.MethodPost, "/orders/1/pay", nil)
	payReq.SetPathValue("id", strconv.FormatInt(orderID, 10))
	payReq.AddCookie(guest.cookies[guestCheckoutCookie])
	payReq.AddCookie(consent)
	payReq.AddCookie(fbp)
	payRes := httptest.NewRecorder()
	dokuSvc.start(payRes, payReq, false)
	if payRes.Code != http.StatusSeeOther {
		t.Fatalf("doku start returned %d", payRes.Code)
	}
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 AddPaymentInfo event, got %d", len(events))
	}
	ev := <-events
	checkPendingPixel(t, m, payRes.Result().Cookies(), ev)
	if ev.Name != "AddPaymentInfo" || ev.ID != metaPaymentInfoID(orderID) || ev.Data["order_id"] != strconv.FormatInt(orderID, 10) || ev.Data["value"] != float64(360000) {
		t.Fatalf("unexpected AddPaymentInfo event: %+v", ev)
	}

	// Unconsented pay start emits no AddPaymentInfo.
	quoteKey2 := "0123456789abcdef0123456789abcdee"
	quote2 := quote
	quote2.ID = quoteKey2
	if accepted, _, err := checkout.saveDeliveryQuote(t.Context(), buyer, basket, quote2); err != nil || !accepted {
		t.Fatalf("saveDeliveryQuote 2 failed: %v", err)
	}
	orderID2, _, err := checkout.confirmOrder(t.Context(), buyer, quoteKey2)
	if err != nil {
		t.Fatal(err)
	}
	payReq2 := httptest.NewRequest(http.MethodPost, "/orders/2/pay", nil)
	payReq2.SetPathValue("id", strconv.FormatInt(orderID2, 10))
	payReq2.AddCookie(guest.cookies[guestCheckoutCookie])
	payReq2.AddCookie(fbp)
	payRes2 := httptest.NewRecorder()
	dokuSvc.start(payRes2, payReq2, false)
	if payRes2.Code != http.StatusSeeOther {
		t.Fatalf("unconsented doku start returned %d", payRes2.Code)
	}
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatalf("unconsented doku start emitted %d AddPaymentInfo events", len(events))
	}
}

func TestMetaPurchaseRetryAndDatasetQualityAdmin(t *testing.T) {
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	t.Setenv("NARITA_META_ACCESS_TOKEN", "retry-secret-token")
	t.Setenv("NARITA_META_TEST_EVENT_CODE", "TEST35463")
	t.Setenv("NARITA_PUBLIC_URL", "https://kerupukatomnarita.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_META_EVENTS", "true")

	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")

	var mode atomic.Int32 // 0 = 500 transient, 1 = 200 ok, 2 = 400 permanent, 3 = 429 rate-limit
	var sentEvents atomic.Int32
	client := &http.Client{Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if strings.Contains(r.URL.Path, "dataset_quality") {
			return &http.Response{
				StatusCode: 200,
				Body: io.NopCloser(strings.NewReader(`{
					"web": [
						{
							"event_name": "PageView",
							"event_match_quality": {"composite_score": 6.0},
							"event_coverage": {"percentage": 63.8},
							"dedupe_key_feedback": [
								{"dedupe_key":"event_id","browser_events_with_dedupe_key":{"percentage":97.8},"server_events_with_dedupe_key":{"percentage":100}},
								{"dedupe_key":"fbp","browser_events_with_dedupe_key":{"percentage":100},"server_events_with_dedupe_key":{"percentage":0}}
							]
						},
						{"event_name": "AddPaymentInfo", "event_match_quality": {"composite_score": 7.4}, "event_coverage": {"percentage": 100}}
					]
				}`)),
			}, nil
		}
		switch mode.Load() {
		case 0:
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"temporary server error"}}`))}, nil
		case 2:
			return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"permanent bad payload"}}`))}, nil
		case 3:
			return &http.Response{StatusCode: 429, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"rate limited"}}`))}, nil
		default:
			sentEvents.Add(1)
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"events_received":1,"fbtrace_id":"TraceRetryOK"}`))}, nil
		}
	})}
	m := &metaEvents{
		store: store, graphVersion: "v27.0", pixel: "1131900442997359", token: "retry-secret-token",
		origin: "https://kerupukatomnarita.com", endpoint: "https://graph.example.test/v27.0/1131900442997359/events",
		client: client, slots: make(chan struct{}, 1),
	}

	// Create and pay two attributed orders.
	checkout := shopperCheckout{store: store, meta: m, ready: true, views: metaTestViews(t, m)}
	guest := browser()
	guestToken := strings.Repeat("d", 64)
	guest.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guestToken}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.112233"}

	placePaidOrder := func() int64 {
		form := quickOrderFixture()
		form.Set("key", startQuickOrderFixture(t, guest))
		form.Set("intent", "place")
		form.Set("total", "360000")
		req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.submitQuickOrder(res, req, nil)
		loc := res.Header().Get("Location")
		if res.Code != http.StatusSeeOther || !strings.HasPrefix(loc, "/orders/") {
			t.Fatalf("unexpected quick order response: %d %q", res.Code, loc)
		}
		id, _ := strconv.ParseInt(strings.TrimPrefix(loc, "/orders/"), 10, 64)
		if err := finishPickup(t.Context(), store, id, 1, "pickup_paid"); err != nil {
			t.Fatal(err)
		}
		return id
	}
	// Ensure staff account ID 1 exists for finishPickup.
	_, _ = store.Exec(`INSERT OR IGNORE INTO accounts(id,phone,role) VALUES(1,'62811111001','owner')`)
	order1 := placePaidOrder()
	order2 := placePaidOrder()
	flushMetaSlots(m)

	// 1. Transient HTTP 500 releases claim so order1 stays pending retry (alongside unsent order2).
	mode.Store(0)
	m.recordPaidOrder(t.Context(), order1)
	flushMetaSlots(m)
	pending, err := store.PendingMetaPurchaseOrders(t.Context(), 10)
	if err != nil || len(pending) != 2 || pending[0] != order1 || pending[1] != order2 {
		t.Fatalf("expected [order1 order2] pending retry after 500, got %v (%v)", pending, err)
	}

	// 1b. Transient HTTP 429 also releases claim cleanly; mismatched claimedAt is ignored.
	mode.Store(3)
	m.recordPaidOrder(t.Context(), order1)
	flushMetaSlots(m)
	pending, err = store.PendingMetaPurchaseOrders(t.Context(), 10)
	if err != nil || len(pending) != 2 || pending[0] != order1 {
		t.Fatalf("expected order1 still pending after 429, got %v (%v)", pending, err)
	}
	if _, _, _, _, _, _, claimed, err := store.ClaimMetaOrderPurchase(t.Context(), order1, 999999); err != nil || !claimed {
		t.Fatalf("ClaimMetaOrderPurchase failed: claimed=%v err=%v", claimed, err)
	}
	if err := store.ReleaseMetaOrderPurchaseClaim(t.Context(), order1, 123456); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, _, _, claimed2, err := store.ClaimMetaOrderPurchase(t.Context(), order1, 999999); err != nil || claimed2 {
		t.Fatalf("mismatched claimedAt cleared active claim: claimed=%v err=%v", claimed2, err)
	}
	if err := store.ReleaseMetaOrderPurchaseClaim(t.Context(), order1, 999999); err != nil {
		t.Fatal(err)
	}

	// 2. Permanent HTTP 400 stays claimed (not infinitely retried).
	mode.Store(2)
	m.recordPaidOrder(t.Context(), order2)
	flushMetaSlots(m)
	pending, err = store.PendingMetaPurchaseOrders(t.Context(), 10)
	if err != nil || len(pending) != 1 || pending[0] != order1 {
		t.Fatalf("expected permanent 400 order2 to stay claimed, got %v (%v)", pending, err)
	}

	// 3. Admin /admin/meta shows active test-code warning, pending retry button, and Dataset Quality API.
	views := metaTestViews(t, m)
	adminMux := http.NewServeMux()
	h := &metaAdminHTTP{store: store, views: views, meta: m, qualityEndpoint: "https://graph.example.test/v27.0/dataset_quality"}
	adminMux.HandleFunc("GET "+metaAdminPath, h.adminPage)
	adminMux.HandleFunc("POST "+metaAdminPath+"/retry-purchases", h.retryPurchases)

	session := owner.cookies[sessionCookie]
	formToken := metaFormToken(session.Value)

	qReq := httptest.NewRequest(http.MethodGet, "/admin/meta?quality=1", nil)
	qReq.AddCookie(session)
	qRes := httptest.NewRecorder()
	adminMux.ServeHTTP(qRes, qReq)
	qBody := qRes.Body.String()
	for _, want := range []string{"EMQ 6.0 / 10", "EMQ 7.4 / 10", "Coverage 63.8%", "Clear it in .env", "Retry 1 pending paid Purchase"} {
		if !strings.Contains(qBody, want) {
			t.Fatalf("/admin/meta?quality=1 missing %q", want)
		}
	}
	if strings.Contains(qBody, "retry-secret-token") {
		t.Fatal("/admin/meta?quality=1 leaked token")
	}

	// 4. Retry-purchases requires CSRF token, retries pending orders, and reports purchases-none afterward.
	badRetry := httptest.NewRequest(http.MethodPost, "/admin/meta/retry-purchases", strings.NewReader(url.Values{"form_token": {"invalid"}}.Encode()))
	badRetry.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRetry.AddCookie(session)
	badRes := httptest.NewRecorder()
	adminMux.ServeHTTP(badRes, badRetry)
	if badRes.Code != http.StatusForbidden {
		t.Fatalf("invalid CSRF retry-purchases returned %d, want 403", badRes.Code)
	}

	mode.Store(1)
	retryReq := httptest.NewRequest(http.MethodPost, "/admin/meta/retry-purchases", strings.NewReader(url.Values{"form_token": {formToken}}.Encode()))
	retryReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	retryReq.AddCookie(session)
	retryRes := httptest.NewRecorder()
	adminMux.ServeHTTP(retryRes, retryReq)
	expectRedirect(t, retryRes, "/admin/meta?notice=purchases-retried")
	flushMetaSlots(m)
	if sentEvents.Load() != 1 {
		t.Fatalf("expected 1 retried Purchase sent, got %d", sentEvents.Load())
	}
	pending, _ = store.PendingMetaPurchaseOrders(t.Context(), 10)
	if len(pending) != 0 {
		t.Fatalf("expected 0 pending purchases after retry, got %v", pending)
	}
	noneReq := httptest.NewRequest(http.MethodPost, "/admin/meta/retry-purchases", strings.NewReader(url.Values{"form_token": {formToken}}.Encode()))
	noneReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	noneReq.AddCookie(session)
	noneRes := httptest.NewRecorder()
	adminMux.ServeHTTP(noneRes, noneReq)
	expectRedirect(t, noneRes, "/admin/meta?notice=purchases-none")

	// 5. GET /orders/{id} auto-retries a transiently failed paid Purchase once and deduplicates repeat views.
	order3 := placePaidOrder()
	flushMetaSlots(m)
	orderMux := http.NewServeMux()
	registerOrderHistory(orderMux, store, views, true, nil, m)
	// First simulate transient failure on order3 so purchase_sent_at stays 0.
	if _, err := store.Exec(`UPDATE meta_order_attribution SET purchase_sent_at=0 WHERE order_id=?`, order3); err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		orderReq := httptest.NewRequest(http.MethodGet, "/orders/"+strconv.FormatInt(order3, 10), nil)
		orderReq.AddCookie(guest.cookies[guestCheckoutCookie])
		orderReq.AddCookie(consent)
		orderReq.AddCookie(fbp)
		orderRes := httptest.NewRecorder()
		orderMux.ServeHTTP(orderRes, orderReq)
		if orderRes.Code != http.StatusOK {
			t.Fatalf("GET /orders/%d attempt %d returned %d", order3, attempt, orderRes.Code)
		}
		flushMetaSlots(m)
	}
	if sentEvents.Load() != 3 { // order1 retried + order3 initial before reset + order3 once on first /orders view
		t.Fatalf("expected 3 total successful Purchase sends without duplicate on repeat /orders view, got %d", sentEvents.Load())
	}
}
