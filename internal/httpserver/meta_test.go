package httpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"html"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/web"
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
			if event.Data["value"] != float64(pricePerKg) || tag.Get("cd[value]") != "80000" {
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

func TestMetaAddToCart(t *testing.T) {
	store, browser := authFixture(t, nil)
	m, events := metaFixtureWithStore(t, store)
	checkout := shopperCheckout{store: store, meta: m, lastBasket: new(atomic.Pointer[orderBasketCache]), views: template.Must(template.New("checkout-page").Parse("Cart"))}
	guest := browser()
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}

	postCart := func(action string, withConsent bool) {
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
		}
	}

	// Without consent: no AddToCart
	postCart("bulat:1", false)
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatal("unconsented cart edit emitted AddToCart")
	}

	// With consent and positive delta: emits AddToCart for the added 5 kg
	postCart("bulat:5", true)
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 AddToCart event, got %d", len(events))
	}
	ev := <-events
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
	form.Set("total", "240000")
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.123456"}
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader(form.Encode()))
		req.RemoteAddr = "203.0.113.55:1111"
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.submitQuickOrder(res, req, nil)
		expectRedirect(t, res, "/orders/1")
	}
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatal("checkout retry sent repeated Conversions API events")
	}
	event := <-events
	key, _, _ := strings.Cut(form.Get("key"), ".")
	if event.Name != "InitiateCheckout" || event.Data["value"] != float64(240000) || event.Data["num_items"] != float64(3) {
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
	pixel := metaPixelValues(t, res.Body.String())["InitiateCheckout"]
	if res.Code != http.StatusOK || pixel.Get("eid") != event.ID || pixel.Get("cd[value]") != "240000" ||
		strings.Contains(res.Body.String(), key) || strings.Contains(res.Body.String(), form.Get("contact_phone")) {
		t.Fatal("checkout browser Pixel exposed private data or did not match the server event")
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
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/checkout/quotes", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(guest.cookies[guestCheckoutCookie])
		req.AddCookie(consent)
		req.AddCookie(fbp)
		res := httptest.NewRecorder()
		checkout.createQuote(res, req)
		expectRedirect(t, res, "/checkout/quotes/"+quoteKey)
	}
	flushMetaSlots(m)
	if len(events) != 1 {
		t.Fatalf("expected 1 InitiateCheckout from standard checkout, got %d", len(events))
	}
	ev := <-events
	if ev.Name != "InitiateCheckout" || ev.URL != "https://shop.example.com/pesan/checkout" || ev.Data["value"] != float64(240000) {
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
	registerStaffOrders(mux, store, template.New("empty"), true, m)

	guest := browser()
	consent := &http.Cookie{Name: metaConsentCookie, Value: "yes"}
	fbp := &http.Cookie{Name: "narita_meta_fbp", Value: "fb.1.1768000000000.999888"}

	// 1. Place pickup_unpaid order with consent -> no Purchase until paid
	form := quickOrderFixture()
	form.Set("key", startQuickOrderFixture(t, guest))
	form.Set("intent", "place")
	form.Set("total", "240000")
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
	if ev.Name != "Purchase" || ev.ID != metaPurchaseID(1) || ev.Data["value"] != float64(240000) ||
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
	if pixel.Get("eid") != ev.ID || pixel.Get("cd[order_id]") != "1" || pixel.Get("cd[value]") != "240000" {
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
	quote2, err := quoteWithContact(basket2, "pickup", "", payOnline, "Budi", "081234567890", false, true)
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
	m.recordOrderAttribution(req2, id2)
	attempt, err := store.ClaimDokuAttempt(t.Context(), sql.NullInt64{}, buyer2.guest, id2, 0, false, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	dokuEvent := doku.Event{}
	dokuEvent.Order.Reference = attempt.Ref
	dokuEvent.Order.Amount = 240000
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
	quote3, err := quoteWithContact(basket3, "pickup", "", payAtPickup, "Sari", "081234567890", false, true)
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
	m.recordOrderAttribution(reqNoConsent, id3)
	if err := finishPickup(t.Context(), store, id3, staffID, "pickup_paid"); err != nil {
		t.Fatal(err)
	}
	m.recordPaidOrder(t.Context(), id3)
	flushMetaSlots(m)
	if len(events) != 0 {
		t.Fatal("unconsented paid order emitted Purchase")
	}
}

func metaTestViews(t *testing.T) *template.Template {
	t.Helper()
	return template.Must(template.New("").Funcs(template.FuncMap{
		"layoutStyle": func(filename, layouts, activeLayout string) templateLayoutStyle {
			return templateLayoutStyle{Path: "static/" + filename, Layouts: layouts, Active: true}
		},
		"staticAsset": func(s string) string { return "/" + s },
		"navigation": func(signedIn bool, section string, destinations ...string) navigationView {
			return navigationView{SignedIn: signedIn, Section: section, ActiveAdmin: "meta"}
		},
		"metaEvents":         func() bool { return false },
		"googleEvents":       func() bool { return false },
		"rupiah":             rupiah,
		"storeNumberField":   storeNumberField,
		"dokuName":           func() string { return "DOKU Sandbox" },
		"wibPaymentTime":     wibPaymentTime,
		"productName":        productName,
		"productSlug":        catalog.Slug,
		"deliveryLabel":      deliveryLabel,
		"adminDeliveryLabel": adminDeliveryLabel,
		"adminPaymentTime":   adminPaymentTime,
	}).ParseFS(web.Files, "templates/*.html"))
}

func TestMetaCompleteRegistration(t *testing.T) {
	store, browser := authFixture(t, nil)
	m, events := metaFixtureWithStore(t, store)
	views := metaTestViews(t)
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
	views := metaTestViews(t)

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
	_ = context.Background()
}
