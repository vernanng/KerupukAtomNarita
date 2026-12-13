package httpserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
)

func TestGoogleConfigValidationErrors(t *testing.T) {
	cases := []struct {
		env, val string
	}{
		{"NARITA_GOOGLE_SITE_VERIFICATION", "bad token with spaces!"},
		{"NARITA_GOOGLE_SITE_VERIFICATION_FILE", "../etc/passwd.html"},
		{"NARITA_GOOGLE_SITE_VERIFICATION_FILE", "google123.html"},
		{"NARITA_GA4_MEASUREMENT_ID", "UA-12345-1"},
		{"NARITA_GOOGLE_ADS_ID", "G-123456"},
		{"NARITA_GOOGLE_ADS_PAGE_VIEW_LABEL", "bad/label"},
		{"NARITA_GOOGLE_ADS_VIEW_ITEM_LABEL", "x"},
		{"NARITA_GOOGLE_ADS_PURCHASE_LABEL", "bad label!"},
		{"NARITA_GOOGLE_MERCHANT_TAG_ID", "G-12345"},
		{"NARITA_GOOGLE_BUSINESS_PLACE_ID", "bad"},
		{"NARITA_GOOGLE_STORE_CODE", "moro store!"},
	}
	for _, tc := range cases {
		t.Run(tc.env+"="+tc.val, func(t *testing.T) {
			t.Setenv(tc.env, tc.val)
			if _, err := loadGoogleConfig(); err == nil {
				t.Fatalf("expected loadGoogleConfig to reject %s=%q", tc.env, tc.val)
			}
		})
	}
}

func TestSearchConsoleMerchantFeedsAndBusinessProfile(t *testing.T) {
	const origin = "https://shop.example.com"
	const verifyMeta = "AbCdEf1234567890_meta"
	const verifyFile = "google0123456789abcdef.html"
	const placeID = "ChIJN1t_tDeuEmsRUsoyG83frY4"
	const storeCode = "NARITA-MORO-01"

	t.Setenv("NARITA_PUBLIC_URL", origin)
	t.Setenv("NARITA_GOOGLE_SITE_VERIFICATION", verifyMeta)
	t.Setenv("NARITA_GOOGLE_SITE_VERIFICATION_FILE", verifyFile)
	t.Setenv("NARITA_GOOGLE_BUSINESS_PLACE_ID", placeID)
	t.Setenv("NARITA_GOOGLE_STORE_CODE", storeCode)

	// 1. Private preview must suppress verification meta/file and local inventory feed.
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	_, previewBrowser := authFixture(t, nil)
	previewHandler := previewBrowser().handler
	for _, path := range []string{"/" + verifyFile, "/feeds/local-inventory.csv"} {
		w := httptest.NewRecorder()
		previewHandler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("preview %s returned %d, want 404", path, w.Code)
		}
	}
	homePreview := httptest.NewRecorder()
	previewHandler.ServeHTTP(homePreview, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(homePreview.Body.String(), "google-site-verification") {
		t.Fatal("private preview leaked google-site-verification meta tag")
	}

	// 2. Public indexing enables Search Console verification, Merchant local inventory, and GBP schema.
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	store, publicBrowser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=12 WHERE variant='bulat'; UPDATE online_stock SET kg=0 WHERE variant='panjang'"); err != nil {
		t.Fatal(err)
	}
	handler := publicBrowser().handler
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, origin+path, nil))
		return w
	}

	home := get("/")
	homeBody := home.Body.String()
	for _, want := range []string{
		`<meta name="google-site-verification" content="` + verifyMeta + `">`,
		`"@type":"GeoCoordinates"`,
		`"latitude":0.752988`,
		`"longitude":103.709734`,
		`"branchCode":"` + storeCode + `"`,
		`"propertyID":"Google Place ID"`,
		`"value":"` + placeID + `"`,
	} {
		if !strings.Contains(homeBody, want) {
			t.Errorf("home missing %q", want)
		}
	}

	vf := get("/" + verifyFile)
	if vf.Code != http.StatusOK || vf.Body.String() != "google-site-verification: "+verifyFile+"\n" || vf.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("verification file returned %d body=%q xrobots=%q", vf.Code, vf.Body.String(), vf.Header().Get("X-Robots-Tag"))
	}
	if strings.Contains(get("/sitemap.xml").Body.String(), verifyFile) {
		t.Fatal("verification file must not appear in sitemap.xml")
	}

	xmlFeed := get("/feeds/products.xml").Body.String()
	for _, want := range []string{
		"<g:unit_pricing_measure>1 kg</g:unit_pricing_measure>",
		"<g:unit_pricing_base_measure>1 kg</g:unit_pricing_base_measure>",
		"<g:adult>no</g:adult>",
		"<g:is_bundle>no</g:is_bundle>",
		"<g:shipping_label>moro-pickup-kantor-pos-or-20kg-cargo</g:shipping_label>",
		"<g:min_handling_time>0</g:min_handling_time>",
		"<g:max_handling_time>1</g:max_handling_time>",
		"<g:min_transit_time>4</g:min_transit_time>",
		"<g:max_transit_time>14</g:max_transit_time>",
		"<g:service>Ambil di toko Narita, Moro</g:service>",
		"<g:service>Pos Indonesia (Pos Reguler · 500 g-50 kg seluruh Indonesia)</g:service>",
		"<g:price>192600 IDR</g:price>",
	} {
		if !strings.Contains(xmlFeed, want) {
			t.Errorf("products.xml missing %q", want)
		}
	}

	jsonFeed := get("/feeds/products.json").Body.String()
	for _, want := range []string{
		`"storeCode": "` + storeCode + `"`,
		`"placeId": "` + placeID + `"`,
		`"fullPlusCode": "6PG5QP35+5VX"`,
		`"localInventoryCsv": "` + origin + `/feeds/local-inventory.csv"`,
	} {
		if !strings.Contains(jsonFeed, want) {
			t.Errorf("products.json missing %q", want)
		}
	}

	localCSV := get("/feeds/local-inventory.csv")
	if localCSV.Code != http.StatusOK || localCSV.Header().Get("X-Robots-Tag") != "" {
		t.Fatalf("local-inventory.csv returned %d xrobots=%q", localCSV.Code, localCSV.Header().Get("X-Robots-Tag"))
	}
	rows, err := csv.NewReader(strings.NewReader(localCSV.Body.String())).ReadAll()
	if err != nil || len(rows) != 1+len(products)*2 {
		t.Fatalf("invalid local-inventory.csv (%d rows): %v", len(rows), err)
	}
	if rows[1][0] != storeCode || rows[1][1] != products[0].PackID(500) || rows[1][3] != "in_stock" || rows[1][4] != "24" || rows[1][5] != "buy" || rows[1][6] != "same_day" {
		t.Fatalf("unexpected 500g in-stock row: %v", rows[1])
	}
	if rows[2][0] != storeCode || rows[2][1] != products[0].ShopifyVariant || rows[2][3] != "in_stock" || rows[2][4] != "12" || rows[2][5] != "buy" || rows[2][6] != "same_day" {
		t.Fatalf("unexpected 1kg in-stock row: %v", rows[2])
	}
	if rows[5][0] != storeCode || rows[5][1] != products[2].PackID(500) || rows[5][3] != "out_of_stock" || rows[5][4] != "0" || rows[5][5] != "" {
		t.Fatalf("unexpected 500g out-of-stock row: %v", rows[5])
	}
	if rows[6][0] != storeCode || rows[6][1] != products[2].ShopifyVariant || rows[6][3] != "out_of_stock" || rows[6][4] != "0" || rows[6][5] != "" {
		t.Fatalf("unexpected 1kg out-of-stock row: %v", rows[6])
	}
}

func TestGoogleEcommerceFullFunnelAndPurchaseDeduplication(t *testing.T) {
	received := make(chan map[string]any, 16)
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- body
		w.WriteHeader(http.StatusNoContent)
	}))
	defer sink.Close()

	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_GOOGLE_EVENTS", "true")
	t.Setenv("NARITA_GA4_API_SECRET", "secret-fixture")
	t.Setenv("NARITA_GA4_MEASUREMENT_ID", "G-CUSTOM9999")
	t.Setenv("NARITA_GOOGLE_ADS_ID", "AW-999999999")
	t.Setenv("NARITA_GOOGLE_ADS_PURCHASE_LABEL", "PURCHASELBL")
	t.Setenv("NARITA_GOOGLE_MERCHANT_TAG_ID", "MC-CUSTOM99")

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "funnel.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Exec(`UPDATE online_stock SET kg=40 WHERE variant IN ('bulat','panjang')`); err != nil {
		t.Fatal(err)
	}

	gcfg, err := loadGoogleConfig()
	if err != nil {
		t.Fatal(err)
	}
	views := testViews(t)
	mux := http.NewServeMux()
	analytics := registerAnalyticsWithConfig(mux, store, gcfg)
	analytics.endpoint = sink.URL
	analytics.client = sink.Client()

	const dokuMerchant, dokuSecret = "fixture-merchant", "fixture-key"
	dokuSvc := &dokuPayments{
		store:     store,
		origin:    "https://shop.example.com",
		ready:     true,
		analytics: analytics,
		client: doku.Client{
			Merchant: dokuMerchant,
			Secret:   dokuSecret,
			Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: 200,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       http.NoBody,
				}, nil
			}),
		},
	}
	dokuSvc.register(mux, views)
	auth := registerAuth(mux, store, views, nil, nil, "owner@example.test", true, nil)
	registerOrderHistory(mux, store, views, true, analytics, nil)
	registerCheckout(mux, store, views, true, auth, analytics, dokuSvc, nil, "https://shop.example.com")
	registerStaffOrders(mux, store, views, true, analytics, nil)

	newBrowser := func() *authBrowser {
		return &authBrowser{t: t, handler: mux, cookies: map[string]*http.Cookie{}}
	}

	// Verify /statistik/toko uses custom tags and omits secret.
	consentUser := newBrowser()
	consentUser.cookies["narita_statistik"] = &http.Cookie{Name: "narita_statistik", Value: "yes"}
	consentUser.cookies["narita_ga_client"] = &http.Cookie{Name: "narita_ga_client", Value: "98765.43210"}
	consentUser.cookies["narita_ga_session"] = &http.Cookie{Name: "narita_ga_session", Value: "1734001122"}

	tagDoc := consentUser.request(http.MethodGet, "/statistik/toko", nil)
	if tagDoc.Code != http.StatusOK {
		t.Fatalf("/statistik/toko status=%d", tagDoc.Code)
	}
	for _, want := range []string{`data-stream="G-CUSTOM9999"`, `data-ads="AW-999999999/ZXQcCOCewskdEMbG1tRD"`, `data-ads-purchase="AW-999999999/PURCHASELBL"`, `data-merchant="MC-CUSTOM99"`} {
		if !strings.Contains(tagDoc.Body.String(), want) {
			t.Errorf("tag doc missing %q", want)
		}
	}
	if strings.Contains(tagDoc.Body.String(), "secret-fixture") {
		t.Fatal("tag doc leaked GA4 API secret")
	}

	// /grosir and /pesan render the Google consent control when NARITA_GOOGLE_EVENTS=true.
	for _, path := range []string{"/grosir", "/pesan"} {
		res := consentUser.request(http.MethodGet, path, nil)
		if res.Code != http.StatusOK || !strings.Contains(res.Body.String(), "data-store-statistics") {
			t.Errorf("%s missing data-store-statistics (status=%d)", path, res.Code)
		}
	}

	// Regular checkout quote creation emits begin_checkout and stores attribution.
	checkoutPage := consentUser.request(http.MethodGet, "/pesan/checkout?bulat=2&panjang=1", nil)
	_, afterKey, ok := strings.Cut(checkoutPage.Body.String(), `name="key" value="`)
	if !ok {
		t.Fatal("missing quote key on checkout page")
	}
	quoteKey, _, _ := strings.Cut(afterKey, `"`)
	quoteForm := url.Values{
		"key":            {quoteKey},
		"bulat":          {"2"},
		"panjang":        {"1"},
		"guest_name":     {"Siti Pembeli"},
		"contact_phone":  {"081234567890"},
		"method":         {"pickup"},
		"payment_method": {"at_pickup"},
	}
	expectRedirect(t, consentUser.request(http.MethodPost, "/checkout/quotes", quoteForm), "/checkout/quotes/"+quoteKey)

	ev1 := waitGAEvent(t, received)
	if ev1.name != "begin_checkout" || ev1.value != 360000 || ev1.clientID != "98765.43210" {
		t.Fatalf("unexpected regular checkout event: %+v", ev1)
	}

	// Confirm pickup_unpaid order: unpaid order must NOT send purchase yet.
	res := consentUser.request(http.MethodPost, "/checkout/quotes/"+quoteKey+"/reserve", nil)
	if res.Code != http.StatusSeeOther || res.Header().Get("Location") != "/orders/1" {
		t.Fatalf("reserve order 1 unexpected response: %d %s", res.Code, res.Header().Get("Location"))
	}
	select {
	case unexpected := <-received:
		t.Fatalf("unpaid order emitted event: %#v", unexpected)
	case <-time.After(80 * time.Millisecond):
	}
	order1Page := consentUser.request(http.MethodGet, "/orders/1", nil)
	if strings.Contains(order1Page.Body.String(), "data-google-purchase") {
		t.Fatal("unpaid order rendered data-google-purchase")
	}

	// Staff records pickup_paid -> triggers single GA4 purchase and enables one-time Ads conversion on /orders/1.
	owner := newBrowser()
	legacySession(t, store, owner, 99, "owner")
	expectRedirect(t, owner.request(http.MethodPost, "/admin/orders/1/fulfill", url.Values{"action": {"pickup_paid"}}), staffOrderURL(1))
	purchase1 := waitGAEvent(t, received)
	if purchase1.name != "purchase" || purchase1.transactionID != "NARITA-1" || purchase1.value != 360000 || purchase1.shipping != 0 || purchase1.sessionID != 1734001122 || purchase1.shippingTier != "pickup" || purchase1.paymentType != "at_pickup" {
		t.Fatalf("unexpected pickup_paid purchase event: %+v", purchase1)
	}
	if purchase1.adUserData != "DENIED" || purchase1.adPersonalization != "DENIED" {
		t.Fatalf("unexpected consent flags on purchase: %+v", purchase1)
	}

	// Wait briefly for DeliverPurchaseStatus to commit 'sent'.
	waitPurchaseStatus(t, store, 1, "sent")

	// First GET /orders/1 shows data-google-purchase once; second GET must NOT re-emit it.
	paidView1 := consentUser.request(http.MethodGet, "/orders/1", nil).Body.String()
	if !strings.Contains(paidView1, `data-google-purchase="NARITA-1" data-google-value="360000"`) {
		t.Fatalf("paid order 1 missing data-google-purchase: %s", paidView1)
	}
	paidView2 := consentUser.request(http.MethodGet, "/orders/1", nil).Body.String()
	if strings.Contains(paidView2, "data-google-purchase") {
		t.Fatal("second view of paid order 1 re-emitted data-google-purchase")
	}

	// Repeat order action on /pesan/keranjang emits add_to_cart.
	repeatRes := consentUser.request(http.MethodPost, "/pesan/keranjang", url.Values{
		"account": {"0"},
		"step":    {"shop"},
		"action":  {"repeat"},
		"order":   {"1"},
	})
	if repeatRes.Code != http.StatusSeeOther {
		t.Fatalf("repeat cart failed: %d", repeatRes.Code)
	}
	addEv := waitGAEvent(t, received)
	if addEv.name != "add_to_cart" || addEv.value != 360000 {
		t.Fatalf("unexpected repeat add_to_cart event: %+v", addEv)
	}

	// DOKU paid notification triggers purchase strictly once even on duplicate delivery.
	buyer2 := newBrowser()
	legacySession(t, store, buyer2, 50, "customer")
	if _, err := store.Exec(`
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,payment_method)
		VALUES('q-doku',50,'bulat=1','pickup','',120000,0,1,unixepoch(),'online');
		INSERT INTO quote_google_analytics(quote_id,ga_client_id,ga_session_id) VALUES('q-doku','555.666',998877);
		INSERT INTO orders(id,account_id,request_key,method,address,subtotal,shipping_fee,total_kg,total,status,created_at,expires_at,payment_method)
		VALUES(2,50,'q-doku','pickup','',120000,0,1,120000,'pending',unixepoch(),unixepoch()+900,'online');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(2,'bulat',1,120000);
		INSERT INTO order_google_analytics(order_id,ga_client_id,ga_session_id) VALUES(2,'555.666',998877);
		INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency,checkout_url)
		VALUES('doku-ref-2','doku-req-2',2,120000,'IDR','https://staging.doku.com/checkout-link-v2/2');
	`); err != nil {
		t.Fatal(err)
	}
	// Unconsented DOKU payment start must NOT emit add_payment_info.
	expectRedirect(t, buyer2.request(http.MethodPost, "/orders/2/pay", nil), "https://staging.doku.com/checkout-link-v2/2")
	select {
	case unexpected := <-received:
		t.Fatalf("unconsented DOKU pay start emitted event: %#v", unexpected)
	case <-time.After(80 * time.Millisecond):
	}
	// Consented DOKU payment start emits zero-PII add_payment_info.
	buyer2.cookies["narita_statistik"] = &http.Cookie{Name: "narita_statistik", Value: "yes"}
	buyer2.cookies["narita_ga_client"] = &http.Cookie{Name: "narita_ga_client", Value: "555.666"}
	buyer2.cookies["narita_ga_session"] = &http.Cookie{Name: "narita_ga_session", Value: "998877"}
	expectRedirect(t, buyer2.request(http.MethodPost, "/orders/2/pay", nil), "https://staging.doku.com/checkout-link-v2/2")
	payInfo := waitGAEvent(t, received)
	if payInfo.name != "add_payment_info" || payInfo.value != 120000 || payInfo.clientID != "555.666" || payInfo.sessionID != 998877 || payInfo.shippingTier != "pickup" || payInfo.paymentType != "online" {
		t.Fatalf("unexpected add_payment_info event: %+v", payInfo)
	}
	notifyBody := []byte(`{"order":{"invoice_number":"doku-ref-2","amount":120000,"currency":"IDR"},"transaction":{"original_request_id":"doku-req-2","status":"SUCCESS","type":"PAYMENT","date":"2026-12-12T10:00:00Z"},"service":{"id":"VIRTUAL_ACCOUNT"},"channel":{"id":"VIRTUAL_ACCOUNT_DOKU"}}`)
	sendDokuWebhook := func(reqID string) {
		ts := "2026-12-12T10:00:01Z"
		digestBytes := sha256.Sum256(notifyBody)
		digest := base64.StdEncoding.EncodeToString(digestBytes[:])
		stringToSign := fmt.Sprintf("Client-Id:%s\nRequest-Id:%s\nRequest-Timestamp:%s\nRequest-Target:/webhooks/doku\nDigest:%s", dokuMerchant, reqID, ts, digest)
		mac := hmac.New(sha256.New, []byte(dokuSecret))
		mac.Write([]byte(stringToSign))
		sig := "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
		req := httptest.NewRequest(http.MethodPost, "/webhooks/doku", bytes.NewReader(notifyBody))
		req.Header.Set("Client-Id", dokuMerchant)
		req.Header.Set("Request-Id", reqID)
		req.Header.Set("Request-Timestamp", ts)
		req.Header.Set("Signature", sig)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("DOKU webhook returned %d: %s", w.Code, w.Body.String())
		}
	}
	sendDokuWebhook("notify-1")
	purchase2 := waitGAEvent(t, received)
	if purchase2.name != "purchase" || purchase2.transactionID != "NARITA-2" || purchase2.value != 120000 || purchase2.clientID != "555.666" || purchase2.shippingTier != "pickup" || purchase2.paymentType != "online" {
		t.Fatalf("unexpected DOKU purchase event: %+v", purchase2)
	}
	sendDokuWebhook("notify-2")
	select {
	case dup := <-received:
		t.Fatalf("duplicate DOKU notification emitted second purchase: %#v", dup)
	case <-time.After(80 * time.Millisecond):
	}
}

func TestGoogleAdminConsoleAndDebugValidation(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_GOOGLE_EVENTS", "true")
	t.Setenv("NARITA_GA4_API_SECRET", "top-secret-ga4-key")
	t.Setenv("NARITA_GOOGLE_LOGIN_ENABLED", "true")
	t.Setenv("NARITA_GOOGLE_CLIENT_ID", "123456789012-abcdef.apps.googleusercontent.com")
	t.Setenv("NARITA_GOOGLE_CLIENT_SECRET", "top-secret-oauth-key")
	t.Setenv("NARITA_GOOGLE_SITE_VERIFICATION", "verifyMetaToken_12345")
	t.Setenv("NARITA_GOOGLE_STORE_CODE", "NARITA-MORO-01")
	t.Setenv("NARITA_GOOGLE_BUSINESS_PLACE_ID", "ChIJN1t_tDeuEmsRUsoyG83frY4")
	t.Setenv("NARITA_GOOGLE_ADS_PURCHASE_LABEL", "PURCHASELBL")

	var debugMode string
	debugServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if debugMode == "invalid" {
			_, _ = w.Write([]byte(`{"validationMessages":[{"fieldPath":"events[0].params.currency","description":"invalid currency"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"validationMessages":[]}`))
	}))
	defer debugServer.Close()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "admin-google.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	gcfg, err := loadGoogleConfig()
	if err != nil {
		t.Fatal(err)
	}
	views := testViews(t)
	mux := http.NewServeMux()
	analytics := registerAnalyticsWithConfig(mux, store, gcfg)
	analytics.debugEndpoint = debugServer.URL
	analytics.client = debugServer.Client()
	g := newMockGoogle(t, "https://accounts.example.test/auth")
	registerAuth(mux, store, views, g.googleProvider, nil, fixtureOwner, true, nil)
	registerGoogleAdmin(mux, store, views, gcfg, "https://shop.example.com", g.googleProvider, "123456789012-abcdef.apps.googleusercontent.com", true, fixtureOwner, analytics)

	// Gate /admin/* routes just like server.go does.
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, adminPath+"/") {
			owner, _ := verifiedOwner(store, r)
			if !owner {
				if _, _, signedIn := currentAccount(store, r); signedIn {
					http.Error(w, "Verified owner access is required.", http.StatusForbidden)
				} else if r.Method == http.MethodGet {
					loginRedirect(w, r, r.URL.RequestURI(), "")
				} else {
					http.Error(w, "Sign in to continue.", http.StatusUnauthorized)
				}
				return
			}
			w.Header().Set("Content-Language", "en")
		}
		mux.ServeHTTP(w, r)
	})

	guest := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
	expectRedirect(t, guest.request(http.MethodGet, "/admin/google", nil), "/masuk?next=%2Fadmin%2Fgoogle")
	accessCode(t, guest.request(http.MethodPost, "/admin/google/validate-mp", nil), http.StatusUnauthorized, "")

	customer := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
	legacySession(t, store, customer, 77, "customer")
	accessCode(t, customer.request(http.MethodGet, "/admin/google", nil), http.StatusForbidden, "")

	owner := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")

	res := owner.request(http.MethodGet, "/admin/google", nil)
	if res.Code != http.StatusOK || res.Header().Get("Content-Language") != "en" {
		t.Fatalf("/admin/google returned %d lang=%q", res.Code, res.Header().Get("Content-Language"))
	}
	body := res.Body.String()
	for _, want := range []string{
		"Google Products",
		"1. Google Search Console",
		"2. Google Merchant Center",
		"3. GA4 &amp; Measurement Protocol",
		"4. Google Ads Conversions",
		"5. Google Sign-In &amp; OAuth",
		"6. Business Profile &amp; Maps",
		testOrigin + "/masuk/google/callback",
		"/feeds/local-inventory.csv (store_code: NARITA-MORO-01)",
		"AW-18162754374/PURCHASELBL",
		"ChIJN1t_tDeuEmsRUsoyG83frY4",
		"0.752988, 103.709734",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/admin/google missing %q", want)
		}
	}
	for _, secret := range []string{"top-secret-ga4-key", "top-secret-oauth-key"} {
		if strings.Contains(body, secret) {
			t.Fatalf("/admin/google leaked secret %q", secret)
		}
	}

	// Bad CSRF token is rejected.
	accessCode(t, owner.request(http.MethodPost, "/admin/google/validate-mp", url.Values{"form_token": {"wrong"}}), http.StatusForbidden, "")

	_, afterToken, ok := strings.Cut(body, `name="form_token" value="`)
	if !ok {
		t.Fatal("missing form_token on /admin/google")
	}
	formToken, _, _ := strings.Cut(afterToken, `"`)

	// Valid debug validation redirects with mp-valid notice.
	debugMode = "valid"
	expectRedirect(t, owner.request(http.MethodPost, "/admin/google/validate-mp", url.Values{"form_token": {formToken}}), "/admin/google?notice=mp-valid")
	accessCode(t, owner.request(http.MethodGet, "/admin/google?notice=mp-valid", nil), http.StatusOK, "GA4 Measurement Protocol debug payload validated cleanly")

	// Validation issues return 400 with detail message.
	debugMode = "invalid"
	accessCode(t, owner.request(http.MethodPost, "/admin/google/validate-mp", url.Values{"form_token": {formToken}}), http.StatusBadRequest, "events[0].params.currency: invalid currency")

	// Transport error must never leak api_secret from debugEndpoint.
	analytics.debugEndpoint = "https://analytics.invalid/debug/mp/collect?measurement_id=G-WFMQGQ7MTS&api_secret=top-secret-ga4-key"
	analytics.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: connection refused")
	})}
	errRes := owner.request(http.MethodPost, "/admin/google/validate-mp", url.Values{"form_token": {formToken}})
	accessCode(t, errRes, http.StatusBadGateway, "Could not reach Google&#39;s /debug/mp/collect endpoint")
	if strings.Contains(errRes.Body.String(), "top-secret-ga4-key") {
		t.Fatal("502 error response leaked NARITA_GA4_API_SECRET")
	}

	// Missing debug endpoint returns 400 with actionable guidance.
	analytics.debugEndpoint = ""
	accessCode(t, owner.request(http.MethodPost, "/admin/google/validate-mp", url.Values{"form_token": {formToken}}), http.StatusBadRequest, "Configure NARITA_GA4_API_SECRET")
}

func TestMerchantCartCheckoutRedirect(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	_, browser := authFixture(t, nil)
	guest := browser()

	res := guest.request(http.MethodGet, "/cart/51578262388793:1", nil)
	if res.Code != http.StatusFound || res.Header().Get("Location") != "/pesan/checkout?bulat=1" {
		t.Fatalf("unexpected /cart/51578262388793:1 redirect: %d %q", res.Code, res.Header().Get("Location"))
	}
	if res.Header().Get("X-Robots-Tag") != "noindex" || res.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected /cart headers: X-Robots-Tag=%q Cache-Control=%q", res.Header().Get("X-Robots-Tag"), res.Header().Get("Cache-Control"))
	}
	checkoutRes := guest.request(http.MethodGet, res.Header().Get("Location"), nil)
	if checkoutRes.Code != http.StatusOK || !strings.Contains(checkoutRes.Body.String(), "Bulat") {
		t.Fatalf("followed /cart redirect returned %d", checkoutRes.Code)
	}

	multi := guest.request(http.MethodGet, "/cart/shopify_ZZ_10547608649785_51578262388793:2,51578262454329:1?srsltid=abc&utm_source=google", nil)
	if multi.Code != http.StatusFound || multi.Header().Get("Location") != "/pesan/checkout?bulat=2&panjang=1" {
		t.Fatalf("unexpected multi-item /cart redirect: %d %q", multi.Code, multi.Header().Get("Location"))
	}
	if multiFollow := guest.request(http.MethodGet, multi.Header().Get("Location"), nil); multiFollow.Code != http.StatusOK {
		t.Fatalf("followed multi-item /cart redirect returned %d", multiFollow.Code)
	}

	cartRoot := guest.request(http.MethodGet, "/cart", nil)
	if cartRoot.Code != http.StatusFound || cartRoot.Header().Get("Location") != "/pesan/keranjang" {
		t.Fatalf("unexpected /cart redirect: %d %q", cartRoot.Code, cartRoot.Header().Get("Location"))
	}

	for _, bad := range []string{
		"/cart/unknown:1",
		"/cart/51578262388793:0",
		"/cart/51578262388793:abc",
		"/cart/51578262388793:1001",
		"/cart/51578262388793:+1",
		"/cart/51578262388793",
	} {
		if w := guest.request(http.MethodGet, bad, nil); w.Code != http.StatusNotFound {
			t.Errorf("%s returned %d, want 404", bad, w.Code)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type capturedGAEvent struct {
	clientID          string
	name              string
	transactionID     string
	value             int64
	shipping          int64
	sessionID         int64
	shippingTier      string
	paymentType       string
	adUserData        string
	adPersonalization string
}

func testViews(t *testing.T) *template.Template {
	t.Helper()
	assets, err := embeddedAssets()
	if err != nil {
		t.Fatal(err)
	}
	gcfg, err := loadGoogleConfig()
	if err != nil {
		gcfg = mustDefaultGoogleConfig()
	}
	return loadServerViews(assets, nil, nil, gcfg)
}

func waitGAEvent(t *testing.T, ch <-chan map[string]any) capturedGAEvent {
	t.Helper()
	select {
	case body := <-ch:
		events := body["events"].([]any)
		ev := events[0].(map[string]any)
		params := ev["params"].(map[string]any)
		consent := body["consent"].(map[string]any)
		out := capturedGAEvent{
			clientID:          body["client_id"].(string),
			name:              ev["name"].(string),
			value:             int64(params["value"].(float64)),
			adUserData:        consent["ad_user_data"].(string),
			adPersonalization: consent["ad_personalization"].(string),
		}
		if tx, ok := params["transaction_id"].(string); ok {
			out.transactionID = tx
		}
		if ship, ok := params["shipping"].(float64); ok {
			out.shipping = int64(ship)
		}
		if sess, ok := params["session_id"].(float64); ok {
			out.sessionID = int64(sess)
		}
		if tier, ok := params["shipping_tier"].(string); ok {
			out.shippingTier = tier
		}
		if pt, ok := params["payment_type"].(string); ok {
			out.paymentType = pt
		}
		return out
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for GA4 Measurement Protocol event")
		return capturedGAEvent{}
	}
}

func waitPurchaseStatus(t *testing.T, store *sqlite.Store, orderID int64, want string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var status string
		if err := store.QueryRow("SELECT last_status FROM order_google_analytics WHERE order_id=?", orderID).Scan(&status); err == nil && status == want {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for order %d GA4 purchase status %q", orderID, want)
}
