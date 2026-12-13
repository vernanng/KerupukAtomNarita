package httpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func signWhatsAppPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func TestCheckoutLeavesWhatsAppPreferencesUnchanged(t *testing.T) {
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=20 WHERE variant IN ('bulat','panjang')"); err != nil {
		t.Fatal(err)
	}

	guest := browser()
	checkPage := func(path string) {
		t.Helper()
		page := guest.request(http.MethodGet, path, nil)
		if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "whatsapp_marketing_opt_in") || strings.Contains(page.Body.String(), "Promo WhatsApp") {
			t.Fatalf("%s returned %d or offered marketing", path, page.Code)
		}
	}
	checkPage("/")
	checkPage("/pesan/checkout?bulat=1")
	// Even a stale checked form must respect an earlier STOP.
	if _, err := store.Exec("INSERT INTO whatsapp_marketing_consents(phone,opted_in,source) VALUES('6281234567890',0,'webhook_stop')"); err != nil {
		t.Fatal(err)
	}
	key := startQuickOrderFixture(t, guest)
	form := quickOrderFixture()
	form.Set("intent", "place")
	form.Set("total", "240000")
	form.Set("key", key)
	form.Set("whatsapp_marketing_opt_in", "1")
	res := guest.request(http.MethodPost, "/pesan/cepat", form)
	if res.Code != http.StatusSeeOther || !strings.HasPrefix(res.Header().Get("Location"), "/orders/") {
		t.Fatalf("quick order failed: HTTP %d (%s)", res.Code, res.Header().Get("Location"))
	}

	var optedIn bool
	var source string
	if err := store.QueryRow("SELECT opted_in,source FROM whatsapp_marketing_consents WHERE phone='6281234567890'").Scan(&optedIn, &source); err != nil || optedIn || source != "webhook_stop" {
		t.Fatalf("checkout changed STOP: optedIn=%t source=%q err=%v", optedIn, source, err)
	}
	if _, err := store.Exec("UPDATE whatsapp_marketing_consents SET opted_in=1,source='account' WHERE phone='6281234567890'"); err != nil {
		t.Fatal(err)
	}
	key2 := startQuickOrderFixture(t, guest)
	form2 := quickOrderFixture()
	form2.Set("intent", "place")
	form2.Set("total", "240000")
	form2.Set("key", key2)
	res2 := guest.request(http.MethodPost, "/pesan/cepat", form2)
	if res2.Code != http.StatusSeeOther {
		t.Fatalf("repeat quick order failed: HTTP %d", res2.Code)
	}
	if err := store.QueryRow("SELECT opted_in=1 FROM whatsapp_marketing_consents WHERE phone='6281234567890'").Scan(&optedIn); err != nil || !optedIn {
		t.Fatalf("repeat unchecked order unexpectedly revoked opt-in: optedIn=%t err=%v", optedIn, err)
	}

	// Invalid opt-in value is rejected cleanly.
	bad := quickOrderFixture()
	bad.Set("intent", "place")
	bad.Set("total", "240000")
	bad.Set("key", startQuickOrderFixture(t, guest))
	bad.Set("whatsapp_marketing_opt_in", "maybe")
	accessCode(t, guest.request(http.MethodPost, "/pesan/cepat", bad), http.StatusBadRequest, "Pilihan promo WhatsApp tidak valid.")

	// A previously saved quote must not enroll a new number on reservation.
	buyer := guest
	cartPage := buyer.request(http.MethodGet, "/pesan/checkout?bulat=1", nil).Body.String()
	_, afterKey, _ := strings.Cut(cartPage, `name="key" value="`)
	quoteKey, _, _ := strings.Cut(afterKey, `"`)
	quoteForm := url.Values{
		"key":                       {quoteKey},
		"bulat":                     {"1"},
		"guest_name":                {"Budi Checkout"},
		"contact_phone":             {"081399887766"},
		"method":                    {"pickup"},
		"payment_method":            {"at_pickup"},
		"whatsapp_marketing_opt_in": {"1"},
	}
	expectRedirect(t, buyer.request(http.MethodPost, "/checkout/quotes", quoteForm), "/checkout/quotes/"+quoteKey)
	if _, err := store.Exec("INSERT INTO quote_whatsapp_consents(quote_id,opted_in) VALUES(?,1)", quoteKey); err != nil {
		t.Fatal(err)
	}
	checkPage("/checkout/quotes/" + quoteKey)
	res3 := buyer.request(http.MethodPost, "/checkout/quotes/"+quoteKey+"/reserve", nil)
	if res3.Code != http.StatusSeeOther {
		t.Fatalf("reserve quote failed: HTTP %d", res3.Code)
	}
	var count int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_marketing_consents WHERE phone='6281399887766'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("cart consent count = %d (%v)", count, err)
	}
}

func TestCustomerAccountWhatsAppConsent(t *testing.T) {
	_, browser := authFixture(t, nil)
	shopper := browser()
	shopper.loginPage(testNext)
	expectRedirect(t, shopper.form("/masuk/email", registrationForm("promo-buyer@example.test", samplePassword)), testNext)

	accountPage := shopper.loginPage("/masuk")
	accessCode(t, accountPage, http.StatusOK, "Promo WhatsApp")
	accessCode(t, accountPage, http.StatusOK, "Nonaktif")

	// Reject invalid phone.
	expectNotice(t, shopper.form("/masuk/whatsapp", url.Values{
		"contact_phone": {"abc"},
		"action":        {"opt_in"},
	}), "wa-phone-invalid")

	// Opt in.
	expectNotice(t, shopper.form("/masuk/whatsapp", url.Values{
		"contact_phone": {"081277788899"},
		"action":        {"opt_in"},
	}), "wa-opt-in")
	accessCode(t, shopper.loginPage("/masuk"), http.StatusOK, "Aktif")
	accessCode(t, shopper.loginPage("/masuk"), http.StatusOK, "Berhenti dari promo WhatsApp")

	// Opt out.
	expectNotice(t, shopper.form("/masuk/whatsapp", url.Values{
		"contact_phone": {"081277788899"},
		"action":        {"opt_out"},
	}), "wa-opt-out")
	accessCode(t, shopper.loginPage("/masuk"), http.StatusOK, "Nonaktif")
}

func TestWhatsAppWebhookAndAdminCampaignFlow(t *testing.T) {
	t.Setenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN", "verify-narita-123")
	t.Setenv("WHATSAPP_APP_SECRET", "app-secret-narita")
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "graph-token-test")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "100200300400")
	t.Setenv("WHATSAPP_GRAPH_VERSION", "v27.0")
	t.Setenv("WHATSAPP_MARKETING_TEMPLATE", "promo_lebaran")
	t.Setenv("WHATSAPP_PAID_TEMPLATE", "order_paid_utility")
	t.Setenv("WHATSAPP_WABA_ID", "1668240228122324")

	var mu sync.Mutex
	var failHealth bool
	var captured []struct {
		Path string
		Body map[string]any
	}
	mockMeta := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		shouldFail := failHealth
		mu.Unlock()
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			if shouldFail {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"message":"Error validating access token: Session has expired","code":190,"error_subcode":463}}`))
				return
			}
			switch r.URL.Path {
			case "/v27.0/100200300400":
				_, _ = w.Write([]byte(`{"id":"100200300400","display_phone_number":"+62 898-3703-325","verified_name":"Kerupuk Atom Narita","status":"CONNECTED","quality_rating":"GREEN"}`))
			case "/v27.0/1668240228122324/message_templates":
				_, _ = w.Write([]byte(`{"data":[{"name":"narita_order_paid","status":"PENDING","category":"UTILITY","language":"id"},{"name":"promo_lebaran","status":"REJECTED","category":"MARKETING","language":"id","rejected_reason":"PROMOTIONAL_CONTENT"}]}`))
			default:
				http.NotFound(w, r)
			}
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		captured = append(captured, struct {
			Path string
			Body map[string]any
		}{Path: r.URL.Path, Body: body})
		n := len(captured)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.camp.` + string(rune('0'+n)) + `"}]}`))
	}))
	defer mockMeta.Close()
	t.Setenv("WHATSAPP_API_BASE_URL", mockMeta.URL)

	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")

	// 1. Webhook GET verification.
	handler := owner.handler
	req := httptest.NewRequest(http.MethodGet, "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=verify-narita-123&hub.challenge=challenge-ok", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "challenge-ok" {
		t.Fatalf("webhook verify failed: HTTP %d body=%q", rec.Code, rec.Body.String())
	}
	badVerify := httptest.NewRequest(http.MethodGet, "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=wrong&hub.challenge=x", nil)
	badRec := httptest.NewRecorder()
	handler.ServeHTTP(badRec, badVerify)
	if badRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for bad verify token, got %d", badRec.Code)
	}

	// 2. Seed an order alert and an opted-in customer, then verify Admin Console fails gracefully when audience is empty first.
	formToken := whatsappFormToken(owner.cookies[sessionCookie].Value)
	noAudience := owner.request(http.MethodPost, "/admin/whatsapp/campaigns", url.Values{
		"form_token":        {formToken},
		"template_name":     {"promo_lebaran"},
		"template_language": {"id"},
		"target_mode":       {"opted_in"},
	})
	accessCode(t, noAudience, http.StatusBadRequest, "There are no opted-in WhatsApp recipients yet.")

	// Add opted-in customers through Admin Console.
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/consents", url.Values{
		"form_token":    {formToken},
		"phone":         {"081211112222"},
		"customer_name": {"Ibu Ani"},
		"action":        {"opt_in"},
	}), "/admin/whatsapp?notice=consent-updated")
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/consents", url.Values{
		"form_token":    {formToken},
		"phone":         {"081233334444"},
		"customer_name": {"Pak Budi"},
		"action":        {"opt_in"},
	}), "/admin/whatsapp?notice=consent-updated")

	// Send marketing campaign via /marketing_messages.
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", url.Values{
		"form_token":        {formToken},
		"template_name":     {"promo_lebaran"},
		"template_language": {"id"},
		"body_param":        {"Diskon 10%"},
		"ttl_seconds":       {"86400"},
		"product_policy":    {"STRICT"},
		"target_mode":       {"opted_in"},
	}), "/admin/whatsapp?notice=campaign-sent")

	mu.Lock()
	if len(captured) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 marketing API calls, got %d", len(captured))
	}
	for _, call := range captured {
		if call.Path != "/v27.0/100200300400/marketing_messages" {
			mu.Unlock()
			t.Fatalf("expected /marketing_messages path, got %s", call.Path)
		}
		if call.Body["product_policy"] != "STRICT" || call.Body["ttl"] != float64(86400) {
			mu.Unlock()
			t.Fatalf("missing MM API fields: %+v", call.Body)
		}
	}
	mu.Unlock()

	// 3. POST /webhooks/whatsapp rejects unsigned requests and processes signed delivery, reclassification, and STOP opt-out.
	if _, err := store.Exec(`INSERT INTO accounts(id) VALUES(501);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
		VALUES(77,501,'pickup','',80000,0,80000,1,1000,2000,'paid','req-77','6281211112222');
		INSERT INTO order_alerts(order_id,kind,state) VALUES(77,'paid','sending');
		INSERT INTO whatsapp_messages(provider_message_id,order_id,order_alert_kind,phone,template_name,template_language,template_category,api_endpoint,status)
		VALUES('wamid.order.77',77,'paid','6281211112222','order_paid_utility','id','utility','messages','accepted')`); err != nil {
		t.Fatal(err)
	}

	webhookBody := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{
			"id": "waba-1",
			"changes": [
				{
					"field": "messages",
					"value": {
						"statuses": [{
							"id": "wamid.order.77",
							"status": "delivered",
							"recipient_id": "6281211112222",
							"pricing": {"category": "utility"}
						}],
						"messages": [{
							"id": "wamid.stop.1",
							"from": "6281233334444",
							"type": "text",
							"text": {"body": "STOP"}
						}]
					}
				},
				{
					"field": "template_category_update",
					"value": {
						"message_template_name": "order_paid_utility",
						"message_template_language": "id",
						"previous_category": "UTILITY",
						"new_category": "MARKETING"
					}
				},
				{
					"field": "template_category_update",
					"value": {
						"message_template_name": "order_pickup_notice",
						"message_template_language": "id",
						"new_category": "UTILITY",
						"correct_category": "MARKETING",
						"category_update_timestamp": 1760711433
					}
				}
			]
		}]
	}`)

	unsignedReq := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(string(webhookBody)))
	unsignedRec := httptest.NewRecorder()
	handler.ServeHTTP(unsignedRec, unsignedReq)
	if unsignedRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unsigned webhook, got %d", unsignedRec.Code)
	}

	signedReq := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(string(webhookBody)))
	signedReq.Header.Set("X-Hub-Signature-256", signWhatsAppPayload("app-secret-narita", webhookBody))
	signedRec := httptest.NewRecorder()
	handler.ServeHTTP(signedRec, signedReq)
	if signedRec.Code != http.StatusOK {
		t.Fatalf("signed webhook failed: HTTP %d (%s)", signedRec.Code, signedRec.Body.String())
	}

	// Verify status update propagated to whatsapp_messages and order_alerts.
	var msgStatus, alertState string
	if err := store.QueryRow("SELECT status FROM whatsapp_messages WHERE provider_message_id='wamid.order.77'").Scan(&msgStatus); err != nil || msgStatus != "delivered" {
		t.Fatalf("expected delivered message status, got %q (%v)", msgStatus, err)
	}
	if err := store.QueryRow("SELECT state FROM order_alerts WHERE order_id=77 AND kind='paid'").Scan(&alertState); err != nil || alertState != "sent" {
		t.Fatalf("expected sent alert state, got %q (%v)", alertState, err)
	}

	// Verify STOP webhook opted out 6281233334444 while keeping 6281211112222 opted in.
	var opted1, opted2 bool
	_ = store.QueryRow("SELECT opted_in=1 FROM whatsapp_marketing_consents WHERE phone='6281211112222'").Scan(&opted1)
	_ = store.QueryRow("SELECT opted_in=1 FROM whatsapp_marketing_consents WHERE phone='6281233334444'").Scan(&opted2)
	if !opted1 || opted2 {
		t.Fatalf("unexpected consent states after STOP webhook: opted1=%t opted2=%t", opted1, opted2)
	}

	// Verify reclassified template now shows marketing -> /marketing_messages on /admin/whatsapp,
	// while the scheduled 24h warning remains on utility -> /messages with a pending notice,
	// and default product_policy selects CLOUD_API_FALLBACK.
	adminPage := owner.request(http.MethodGet, "/admin/whatsapp", nil)
	accessCode(t, adminPage, http.StatusOK, "marketing → /marketing_messages")
	accessCode(t, adminPage, http.StatusOK, "Reclassified from utility")
	accessCode(t, adminPage, http.StatusOK, "Scheduled reclassification to marketing")
	accessCode(t, adminPage, http.StatusOK, "Inbound opt-out (STOP) from 6281233334444")
	accessCode(t, adminPage, http.StatusOK, `<option value="CLOUD_API_FALLBACK" selected>`)

	// Live connection check requires verified-owner access and CSRF token, displays connected phone + templates on 200,
	// and surfaces expired token errors on 502 and missing credentials on 503.
	anon := browser()
	accessCode(t, anon.request(http.MethodPost, "/admin/whatsapp/check", nil), http.StatusUnauthorized, "")
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/check", nil), http.StatusForbidden, "")
	checkOK := owner.request(http.MethodPost, "/admin/whatsapp/check", url.Values{"form_token": {formToken}})
	accessCode(t, checkOK, http.StatusOK, "&#43;62 898-3703-325")
	accessCode(t, checkOK, http.StatusOK, "CONNECTED")
	accessCode(t, checkOK, http.StatusOK, "narita_order_paid")
	accessCode(t, checkOK, http.StatusOK, "PENDING")
	accessCode(t, checkOK, http.StatusOK, "Rejected: PROMOTIONAL_CONTENT")

	mu.Lock()
	failHealth = true
	mu.Unlock()
	checkExpired := owner.request(http.MethodPost, "/admin/whatsapp/check", url.Values{"form_token": {formToken}})
	accessCode(t, checkExpired, http.StatusBadGateway, "code 190/463")

	// Missing credentials returns 503 with clear error message on both check and campaign send.
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "")
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/check", url.Values{"form_token": {formToken}}), http.StatusServiceUnavailable, "WhatsApp Cloud API credentials")
	unconfigured := owner.request(http.MethodPost, "/admin/whatsapp/campaigns", url.Values{
		"form_token":        {formToken},
		"template_name":     {"promo_lebaran"},
		"template_language": {"id"},
		"target_mode":       {"test_phone"},
		"test_phone":        {"081211112222"},
	})
	accessCode(t, unconfigured, http.StatusServiceUnavailable, "WhatsApp Cloud API credentials")
}
