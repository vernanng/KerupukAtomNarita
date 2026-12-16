package httpserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
	"example.com/go-web-app/internal/whatsappcampaign"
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
	form.Set("total", "360000")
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
	form2.Set("total", "360000")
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
	bad.Set("total", "360000")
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

	// Queue the campaign, then run the same worker used by cmd/server.
	expectRedirect(t, owner.request(http.MethodPost, "/admin/whatsapp/campaigns", url.Values{
		"form_token":        {formToken},
		"template_name":     {"promo_lebaran"},
		"template_language": {"id"},
		"body_param":        {"Diskon 10%"},
		"ttl_seconds":       {"86400"},
		"product_policy":    {"STRICT"},
		"target_mode":       {"opted_in"},
	}), "/admin/whatsapp?notice=campaign-queued")

	mu.Lock()
	if len(captured) != 0 {
		mu.Unlock()
		t.Fatal("campaign form contacted the provider before the queue was processed")
	}
	mu.Unlock()
	cfg := whatsapp.ConfigFromEnv()
	for range 2 {
		if worked, err := whatsappcampaign.DeliverNext(t.Context(), store, cfg, whatsapp.NewClient(cfg)); err != nil || !worked {
			t.Fatalf("deliver queued message: worked=%v err=%v", worked, err)
		}
	}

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
						"metadata": {"phone_number_id": "100200300400"},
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

func TestWhatsAppInboxWebhookAndReplyFlow(t *testing.T) {
	t.Setenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN", "verify-narita-123")
	t.Setenv("WHATSAPP_APP_SECRET", "app-secret-narita")
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "graph-token-test")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "1495408460319290")
	t.Setenv("WHATSAPP_GRAPH_VERSION", "v27.0")

	var mu sync.Mutex
	var failSend bool
	var failSend500 bool
	var breakTransport bool
	var mediaMime = "image/jpeg"
	var calls []map[string]any
	var mockMeta *httptest.Server
	mockMeta = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			switch r.URL.Path {
			case "/v27.0/img-77", "/v27.0/doc-svg":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"url":"` + mockMeta.URL + `/media-bin/` + strings.TrimPrefix(r.URL.Path, "/v27.0/") + `","mime_type":"` + mediaMime + `"}`))
			case "/media-bin/img-77", "/media-bin/doc-svg":
				w.Header().Set("Content-Type", mediaMime)
				_, _ = w.Write([]byte("raw-media-bytes"))
			default:
				http.NotFound(w, r)
			}
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/v27.0/1495408460319290/messages" {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		shouldFail := failSend
		shouldFail500 := failSend500
		shouldBreak := breakTransport
		calls = append(calls, body)
		idx := len(calls)
		mu.Unlock()
		if shouldBreak {
			if hj, ok := w.(http.Hijacker); ok {
				if conn, _, err := hj.Hijack(); err == nil {
					_ = conn.Close()
					return
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if shouldFail500 {
			w.WriteHeader(http.StatusGatewayTimeout)
			_, _ = w.Write([]byte(`{"error":{"message":"Gateway timeout","code":2}}`))
			return
		}
		if shouldFail {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Recipient phone number not in allowed list","code":131030,"error_user_msg":"Add this number in Meta test list."}}`))
			return
		}
		if body["status"] == "read" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(fmt.Sprintf(`{"messages":[{"id":"wamid.inbox.out.%d"}]}`, idx)))
	}))
	defer mockMeta.Close()
	t.Setenv("WHATSAPP_API_BASE_URL", mockMeta.URL)

	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner, guest, staff, shopper := browser(), browser(), browser(), browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	legacySession(t, store, staff, 40, "staff")
	legacySession(t, store, shopper, 41, "customer")

	// Seed a customer registered via Google/Facebook (registration_contacts stores '+62...'), a supported paid order (#77), and an unsupported pending order without lines (#78).
	if _, err := store.Exec(`INSERT INTO accounts(id,role,customer_name) VALUES(502,'customer','Ibu Sari');
		INSERT INTO registration_contacts(account_id,whatsapp) VALUES(502,'+6281211112222');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
		VALUES(77,502,'pickup','',160000,0,160000,2,1000,2000,'paid','req-inbox-77','6281211112222'),
		      (78,502,'pickup','',80000,0,80000,1,900,1900,'pending','req-inbox-78','6281211112222');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(77,'bulat',2,80000);`); err != nil {
		t.Fatal(err)
	}

	now := time.Now().Unix()
	handler := owner.handler
	postWebhook := func(payload []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(string(payload)))
		req.Header.Set("X-Hub-Signature-256", signWhatsAppPayload("app-secret-narita", payload))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("signed webhook failed: HTTP %d (%s)", rec.Code, rec.Body.String())
		}
	}

	inboundPayload := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{
			"id": "waba-1",
			"changes": [{
				"field": "messages",
				"value": {
					"metadata": {"phone_number_id": "1495408460319290"},
					"contacts": [{"wa_id": "6281211112222", "profile": {"name": "Sari WA"}}],
					"messages": [
						{"id": "wamid.in.101", "from": "6281211112222", "timestamp": "%d", "type": "text", "text": {"body": "Halo, pesanan #77 bisa diambil jam berapa?"}},
						{"id": "wamid.in.102", "from": "6281211112222", "timestamp": "%d", "type": "image", "image": {"id": "img-77", "caption": "Catatan ambil"}}
					]
				}
			}]
		}]
	}`, now-120, now-60))

	postWebhook(inboundPayload)
	// Duplicate webhook retry with identical message IDs must not duplicate rows or inflate unread_count.
	postWebhook(inboundPayload)

	// Webhooks destined for another business phone_number_id must be ignored by this inbox.
	otherNumberPayload := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "999999999"},
			"messages": [{"id": "wamid.other.1", "from": "6281999998888", "timestamp": "%d", "type": "text", "text": {"body": "Wrong number"}}]
		}}]}]
	}`, now-30))
	postWebhook(otherNumberPayload)
	var otherCount int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_conversations WHERE phone='6281999998888'").Scan(&otherCount); err != nil || otherCount != 0 {
		t.Fatalf("expected foreign phone_number_id webhook to be ignored, got %d (%v)", otherCount, err)
	}

	var msgCount, unread int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_inbox_messages WHERE phone='6281211112222'").Scan(&msgCount); err != nil || msgCount != 2 {
		t.Fatalf("expected 2 deduplicated inbox messages, got %d (%v)", msgCount, err)
	}
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 2 {
		t.Fatalf("expected unread_count=2, got %d (%v)", unread, err)
	}

	// Access control checks.
	expectRedirect(t, guest.request(http.MethodGet, "/admin/whatsapp/inbox", nil), "/masuk?next=%2Fadmin%2Fwhatsapp%2Finbox")
	accessCode(t, staff.request(http.MethodGet, "/admin/whatsapp/inbox", nil), http.StatusForbidden, "Verified owner access is required")
	accessCode(t, shopper.request(http.MethodGet, "/admin/whatsapp/inbox", nil), http.StatusForbidden, "Verified owner access is required")
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{"phone": {"6281211112222"}, "body": {"No token"}}), http.StatusForbidden, "")

	// Background poll GET (X-Narita-Poll: 1) must NOT clear unread_count before the client renders it.
	pollReq := httptest.NewRequest(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil)
	pollReq.Header.Set("X-Narita-Poll", "1")
	pollReq.AddCookie(&http.Cookie{Name: sessionCookie, Value: owner.cookies[sessionCookie].Value})
	pollRec := httptest.NewRecorder()
	handler.ServeHTTP(pollRec, pollReq)
	if pollRec.Code != http.StatusOK {
		t.Fatalf("poll GET failed: HTTP %d", pollRec.Code)
	}
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 2 {
		t.Fatalf("poll GET cleared unread_count prematurely: %d (%v)", unread, err)
	}

	formToken := whatsappFormToken(owner.cookies[sessionCookie].Value)

	// Local-only read acknowledgment clears unread only up to seen_msg_id.
	var maxMsgID int64
	if err := store.QueryRow("SELECT MAX(id) FROM whatsapp_inbox_messages WHERE phone='6281211112222'").Scan(&maxMsgID); err != nil || maxMsgID == 0 {
		t.Fatalf("missing maxMsgID: %v", err)
	}
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/inbox/read", url.Values{
		"form_token":  {formToken},
		"phone":       {"6281211112222"},
		"local_only":  {"1"},
		"seen_msg_id": {fmt.Sprintf("%d", maxMsgID-1)},
	}), http.StatusNoContent, "")
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 2 {
		t.Fatalf("stale seen_msg_id cleared newer unread message: %d (%v)", unread, err)
	}
	accessCode(t, owner.request(http.MethodPost, "/admin/whatsapp/inbox/read", url.Values{
		"form_token":  {formToken},
		"phone":       {"6281211112222"},
		"local_only":  {"1"},
		"seen_msg_id": {fmt.Sprintf("%d", maxMsgID)},
	}), http.StatusNoContent, "")
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 0 {
		t.Fatalf("matching seen_msg_id did not clear unread_count: %d (%v)", unread, err)
	}

	// Re-bump unread_count=2 to verify normal user GET still clears unread_count.
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=2 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}

	// Unread filter shows the conversation before viewing it.
	unreadPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?filter=unread", nil)
	accessCode(t, unreadPage, http.StatusOK, "Ibu Sari")
	accessCode(t, unreadPage, http.StatusOK, "2 unread")

	// Viewing the conversation clears local unread_count, links Order #77 to staff ticket, renders unsupported #78 statically, and shows inline media & live poll markers.
	threadPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil)
	accessCode(t, threadPage, http.StatusOK, "Ibu Sari")
	accessCode(t, threadPage, http.StatusOK, `href="/admin/orders?pesanan=77#pesanan-77"`)
	accessCode(t, threadPage, http.StatusOK, `<div class="wa-order-chip is-static">`)
	accessCode(t, owner.request(http.MethodGet, "/admin/orders?pesanan=77", nil), http.StatusOK, "Order #77")
	accessCode(t, threadPage, http.StatusOK, "24h window open")
	accessCode(t, threadPage, http.StatusOK, "[Image] Catatan ambil")
	accessCode(t, threadPage, http.StatusOK, `src="/admin/whatsapp/inbox/media/img-77"`)
	accessCode(t, threadPage, http.StatusOK, `data-wa-inbox-poll="/admin/whatsapp/inbox?phone=6281211112222"`)
	accessCode(t, threadPage, http.StatusOK, `id="wa-inbox-list-live"`)
	accessCode(t, threadPage, http.StatusOK, `id="wa-inbox-thread-live"`)
	accessCode(t, threadPage, http.StatusOK, `id="wa-inbox-window-live"`)
	if body := threadPage.Body.String(); strings.Index(body, `id="inbox-reply-body"`) < strings.Index(body, `id="wa-inbox-window-live"`) {
		t.Fatal("reply textarea must stay outside live-swapped thread/window containers")
	}
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 0 {
		t.Fatalf("expected unread_count=0 after opening thread, got %d (%v)", unread, err)
	}

	// Media proxy enforces verified owner access, database presence, download mode, and safe MIME types.
	expectRedirect(t, guest.request(http.MethodGet, "/admin/whatsapp/inbox/media/img-77", nil), "/masuk?next=%2Fadmin%2Fwhatsapp%2Finbox%2Fmedia%2Fimg-77")
	accessCode(t, staff.request(http.MethodGet, "/admin/whatsapp/inbox/media/img-77", nil), http.StatusForbidden, "Verified owner access is required")
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/not-in-db", nil), http.StatusNotFound, "")

	mediaRes := owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/img-77", nil)
	accessCode(t, mediaRes, http.StatusOK, "raw-media-bytes")
	if cc := mediaRes.Header().Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on private media, got %q", cc)
	}
	if ct := mediaRes.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("expected image/jpeg Content-Type, got %q", ct)
	}
	if cd := mediaRes.Header().Get("Content-Disposition"); cd != "inline" {
		t.Fatalf("expected inline Content-Disposition, got %q", cd)
	}

	downloadRes := owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/img-77?download=1", nil)
	if cd := downloadRes.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") {
		t.Fatalf("expected attachment Content-Disposition, got %q", cd)
	}

	if _, err := store.Exec(`INSERT INTO whatsapp_inbox_messages(phone,provider_message_id,direction,message_type,body,media_id,status)
		VALUES('6281211112222','wamid.in.svg','inbound','document','[Document: evil.svg]','doc-svg','received')`); err != nil {
		t.Fatal(err)
	}
	mediaMime = "image/svg+xml"
	svgRes := owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/doc-svg", nil)
	if ct := svgRes.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("expected unsafe SVG forced to application/octet-stream, got %q", ct)
	}
	if cd := svgRes.Header().Get("Content-Disposition"); !strings.Contains(cd, "attachment;") {
		t.Fatalf("expected unsafe SVG forced to attachment, got %q", cd)
	}
	mediaMime = "image/jpeg"

	// Empty reply returns 400 without calling Meta.
	emptyReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"body":       {"   "},
	})
	accessCode(t, emptyReply, http.StatusBadRequest, "between 1 and 4096 characters")

	// Reply with seen_msg_id must preserve unread messages that arrive while composing,
	// mark read ONLY up to seen_msg_id, and preserve unread even after following the redirect.
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=1 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}
	replyWithStaleSeen := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token":  {formToken},
		"phone":       {"6281211112222"},
		"seen_msg_id": {fmt.Sprintf("%d", maxMsgID-1)},
		"body":        {"Siap Ibu Sari, pesanan #77 bisa diambil mulai pukul 10:00 WIB."},
	})
	redirectTarget := "/admin/whatsapp/inbox?notice=reply-sent&phone=6281211112222"
	expectRedirect(t, replyWithStaleSeen, redirectTarget)
	afterRedirect := owner.request(http.MethodGet, redirectTarget, nil)
	accessCode(t, afterRedirect, http.StatusOK, "Reply sent via WhatsApp Cloud API.")
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 1 {
		t.Fatalf("reply redirect cleared unread message newer than seen_msg_id: unread=%d (%v)", unread, err)
	}
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=0 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if len(calls) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 Graph API calls (send text + mark read), got %d: %+v", len(calls), calls)
	}
	if calls[0]["type"] != "text" || calls[0]["to"] != "6281211112222" {
		mu.Unlock()
		t.Fatalf("unexpected text reply payload: %+v", calls[0])
	}
	if calls[1]["status"] != "read" || calls[1]["message_id"] != "wamid.in.101" {
		mu.Unlock()
		t.Fatalf("expected MarkRead for seen wamid.in.101 only, got %+v", calls[1])
	}
	mu.Unlock()

	// A 4096-rune multi-byte Unicode reply passes URL-encoded form body limit and sends cleanly,
	// and when seen_msg_id matches the latest inbound message it clears unread_count despite the new outbound row ID.
	var latestInboundID int64
	if err := store.QueryRow("SELECT MAX(id) FROM whatsapp_inbox_messages WHERE phone='6281211112222' AND direction='inbound'").Scan(&latestInboundID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=1 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}
	unicodeReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token":  {formToken},
		"phone":       {"6281211112222"},
		"seen_msg_id": {fmt.Sprintf("%d", latestInboundID)},
		"body":        {strings.Repeat("👍", 4096)},
	})
	expectRedirect(t, unicodeReply, redirectTarget)
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 0 {
		t.Fatalf("expected reply with current seen_msg_id to clear unread_count, got %d (%v)", unread, err)
	}

	var outboundProviderID, outboundStatus string
	if err := store.QueryRow("SELECT provider_message_id,status FROM whatsapp_inbox_messages WHERE direction='outbound' ORDER BY id DESC LIMIT 1").
		Scan(&outboundProviderID, &outboundStatus); err != nil || outboundStatus != "accepted" || outboundProviderID == "" {
		t.Fatalf("unexpected saved outbound message: id=%q status=%q err=%v", outboundProviderID, outboundStatus, err)
	}

	// Delivery/read webhook advances outbound inbox message status.
	statusWebhook := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {"statuses": [
			{"id": "%s", "status": "delivered", "recipient_id": "6281211112222"},
			{"id": "%s", "status": "read", "recipient_id": "6281211112222"}
		]}}]}]
	}`, outboundProviderID, outboundProviderID))
	postWebhook(statusWebhook)
	if err := store.QueryRow("SELECT status FROM whatsapp_inbox_messages WHERE provider_message_id=?", outboundProviderID).Scan(&outboundStatus); err != nil || outboundStatus != "read" {
		t.Fatalf("expected outbound status to advance to read, got %q (%v)", outboundStatus, err)
	}

	// Explicit mark-read endpoint respects seen_msg_id and preserves unseen messages across redirect.
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=1 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}
	markReadRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/read", url.Values{
		"form_token":  {formToken},
		"phone":       {"6281211112222"},
		"seen_msg_id": {fmt.Sprintf("%d", maxMsgID-1)},
	})
	markRedirect := "/admin/whatsapp/inbox?notice=marked-read&phone=6281211112222"
	expectRedirect(t, markReadRes, markRedirect)
	accessCode(t, owner.request(http.MethodGet, markRedirect, nil), http.StatusOK, "Read receipt sent to WhatsApp.")
	if err := store.QueryRow("SELECT unread_count FROM whatsapp_conversations WHERE phone='6281211112222'").Scan(&unread); err != nil || unread != 1 {
		t.Fatalf("explicit read receipt with stale seen_msg_id cleared newer unread message: %d (%v)", unread, err)
	}
	if _, err := store.Exec("UPDATE whatsapp_conversations SET unread_count=0 WHERE phone='6281211112222'"); err != nil {
		t.Fatal(err)
	}

	// Pre-response status webhook arriving before UpdateWhatsAppInboxMessageOutcome reconciles cleanly.
	earlyStatusWebhook := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {"statuses": [
			{"id": "wamid.inbox.early.99", "status": "delivered", "recipient_id": "6281211112222"}
		]}}]}]
	}`)
	postWebhook(earlyStatusWebhook)
	earlyMsgID, err := store.CreateOutboundWhatsAppInboxMessage(t.Context(), "6281211112222", "Early status check", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateWhatsAppInboxMessageOutcome(t.Context(), earlyMsgID, "wamid.inbox.early.99", "accepted", ""); err != nil {
		t.Fatal(err)
	}
	var reconciledStatus string
	if err := store.QueryRow("SELECT status FROM whatsapp_inbox_messages WHERE id=?", earlyMsgID).Scan(&reconciledStatus); err != nil || reconciledStatus != "delivered" {
		t.Fatalf("expected early webhook status 'delivered' after reconciliation, got %q (%v)", reconciledStatus, err)
	}

	// Early template/order status webhook retains pricing_category across UpdateWhatsAppMessageOutcome.
	earlyTmplStatusWebhook := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {"statuses": [
			{"id": "wamid.tmpl.early.1", "status": "delivered", "recipient_id": "6281211112222", "pricing": {"category": "utility"}}
		]}}]}]
	}`)
	postWebhook(earlyTmplStatusWebhook)
	tmplMsgID, err := store.CreateWhatsAppMessage(t.Context(), sqlite.WhatsAppMessage{
		Phone:            "6281211112222",
		TemplateName:     "narita_order_paid",
		TemplateLanguage: "id",
		TemplateCategory: "utility",
		APIEndpoint:      "messages",
		Status:           "queued",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdateWhatsAppMessageOutcome(t.Context(), tmplMsgID, "wamid.tmpl.early.1", "accepted", ""); err != nil {
		t.Fatal(err)
	}
	var reconciledTmplStatus, reconciledPricing string
	if err := store.QueryRow("SELECT status,pricing_category FROM whatsapp_messages WHERE id=?", tmplMsgID).Scan(&reconciledTmplStatus, &reconciledPricing); err != nil {
		t.Fatal(err)
	}
	if reconciledTmplStatus != "delivered" || reconciledPricing != "utility" {
		t.Fatalf("expected early template status='delivered' pricing='utility', got status=%q pricing=%q", reconciledTmplStatus, reconciledPricing)
	}

	// Inbound system notification with valid timestamp must NOT open a 24-hour service window.
	sysPayload := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"messages": [{"id": "wamid.sys.1", "from": "628166667777", "timestamp": "%d", "type": "system", "system": {"body": "Customer changed number"}}]
		}}]}]
	}`, now-10))
	postWebhook(sysPayload)
	sysReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"628166667777"},
		"body":       {"Should stay closed after system event"},
	})
	accessCode(t, sysReply, http.StatusBadRequest, "24-hour customer service window is closed")

	// Delayed webhook with an older timestamp inserts with a higher row ID; data-wa-latest-msg-id must still reflect MAX(id).
	delayedPayload := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"messages": [{"id": "wamid.in.delayed", "from": "6281211112222", "timestamp": "%d", "type": "text", "text": {"body": "Delayed older message"}}]
		}}]}]
	}`, now-600))
	postWebhook(delayedPayload)
	var highestID int64
	if err := store.QueryRow("SELECT MAX(id) FROM whatsapp_inbox_messages WHERE phone='6281211112222'").Scan(&highestID); err != nil {
		t.Fatal(err)
	}
	delayedView := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil)
	accessCode(t, delayedView, http.StatusOK, fmt.Sprintf(`data-wa-latest-msg-id="%d"`, highestID))

	// Search & pagination beyond 50 conversations.
	for i := 0; i < 52; i++ {
		p := fmt.Sprintf("628550000%04d", i)
		if _, err := store.Exec(`INSERT INTO whatsapp_conversations(phone,profile_name,last_message_preview,last_message_direction,last_message_at,last_inbound_at,unread_count)
			VALUES(?,?,?,'inbound',?,?,0)`, p, fmt.Sprintf("Pelanggan %02d", i), "Pesan lama", now-1000-int64(i), now-1000-int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	page50 := owner.request(http.MethodGet, "/admin/whatsapp/inbox", nil)
	accessCode(t, page50, http.StatusOK, "Load older conversations")
	page100 := owner.request(http.MethodGet, "/admin/whatsapp/inbox?limit=100", nil)
	accessCode(t, page100, http.StatusOK, "Pelanggan 51")
	searchPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?q=Pelanggan+51", nil)
	accessCode(t, searchPage, http.StatusOK, "Pelanggan 51")
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox?q=%2B6281211112222", nil), http.StatusOK, "Ibu Sari")
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox?q=0812-1111-2222", nil), http.StatusOK, "Ibu Sari")

	// Meta API error marks the failed message and preserves the draft.
	mu.Lock()
	failSend = true
	mu.Unlock()
	failedReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"body":       {"Draft preserved on failure"},
	})
	accessCode(t, failedReply, http.StatusBadGateway, "code 131030")
	accessCode(t, failedReply, http.StatusBadGateway, "Draft preserved on failure")

	var failedDetail string
	if err := store.QueryRow("SELECT error_detail FROM whatsapp_inbox_messages WHERE status='failed' ORDER BY id DESC LIMIT 1").Scan(&failedDetail); err != nil || !strings.Contains(failedDetail, "131030") {
		t.Fatalf("expected persisted failed error detail, got %q (%v)", failedDetail, err)
	}

	// Transport failure after request dispatch records uncertain 'unknown' status and warns before retrying.
	mu.Lock()
	failSend = false
	breakTransport = true
	mu.Unlock()
	uncertainReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"body":       {"Might have arrived"},
	})
	accessCode(t, uncertainReply, http.StatusBadGateway, "Delivery outcome is uncertain")
	var unknownStatus string
	if err := store.QueryRow("SELECT status FROM whatsapp_inbox_messages ORDER BY id DESC LIMIT 1").Scan(&unknownStatus); err != nil || unknownStatus != "unknown" {
		t.Fatalf("expected unknown status on transport failure, got %q (%v)", unknownStatus, err)
	}
	mu.Lock()
	breakTransport = false
	mu.Unlock()

	// 5xx/timeout Graph API response also records uncertain 'unknown' status (not 'failed').
	mu.Lock()
	failSend500 = true
	mu.Unlock()
	timeoutReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"body":       {"Gateway timeout ambiguity"},
	})
	accessCode(t, timeoutReply, http.StatusBadGateway, "Delivery outcome is uncertain")
	if err := store.QueryRow("SELECT status FROM whatsapp_inbox_messages ORDER BY id DESC LIMIT 1").Scan(&unknownStatus); err != nil || unknownStatus != "unknown" {
		t.Fatalf("expected unknown status on HTTP 504, got %q (%v)", unknownStatus, err)
	}
	mu.Lock()
	failSend500 = false
	mu.Unlock()

	// Message history beyond 100 messages exposes Load older messages and msg_limit=200.
	for i := 0; i < 105; i++ {
		if _, err := store.Exec(`INSERT INTO whatsapp_inbox_messages(phone,provider_message_id,direction,message_type,body,status,created_at)
			VALUES('6281211112222',?,'inbound','text',?,'received',?)`,
			fmt.Sprintf("wamid.hist.%03d", i), fmt.Sprintf("Older msg %03d", i), now-2000+int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	hist100 := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil)
	accessCode(t, hist100, http.StatusOK, "Load older messages")
	hist200 := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222&msg_limit=200", nil)
	accessCode(t, hist200, http.StatusOK, "Older msg 000")

	// Inbound message without a valid timestamp must NOT open a 24-hour service window.
	noTsPayload := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"messages": [{"id": "wamid.nots.1", "from": "628144445555", "type": "text", "text": {"body": "No timestamp message"}}]
		}}]}]
	}`)
	postWebhook(noTsPayload)
	noTsReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"628144445555"},
		"body":       {"Should remain closed"},
	})
	accessCode(t, noTsReply, http.StatusBadRequest, "24-hour customer service window is closed")

	// Closed 24-hour window blocks free-form reply with 400 without calling Meta.
	oldTime := now - (25 * 60 * 60)
	if _, err := store.Exec(`INSERT INTO whatsapp_conversations(phone,profile_name,last_message_preview,last_message_direction,last_message_at,last_inbound_at,unread_count)
		VALUES('6281399990000','Pak Lama','Kemarin saya tanya','inbound',?,?,0)`, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	callsBeforeClosed := len(calls)
	mu.Unlock()
	closedPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281399990000", nil)
	accessCode(t, closedPage, http.StatusOK, "24h window closed")
	closedReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281399990000"},
		"body":       {"Should be blocked"},
	})
	accessCode(t, closedReply, http.StatusBadRequest, "24-hour customer service window is closed")
	mu.Lock()
	if len(calls) != callsBeforeClosed {
		mu.Unlock()
		t.Fatal("closed-window reply unexpectedly called Meta Graph API")
	}
	mu.Unlock()

	// Missing WHATSAPP_PHONE_NUMBER_ID must ignore inbound inbox webhooks (sender isolation).
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "")
	unscopedPayload := []byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "waba-1", "changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"messages": [{"id": "wamid.unscoped.1", "from": "628177776666", "timestamp": "%d", "type": "text", "text": {"body": "Unscoped"}}]
		}}]}]
	}`, now-20))
	postWebhook(unscopedPayload)
	var unscopedCount int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_conversations WHERE phone='628177776666'").Scan(&unscopedCount); err != nil || unscopedCount != 0 {
		t.Fatalf("expected unscoped inbound webhook to be ignored when WHATSAPP_PHONE_NUMBER_ID is unset, got %d (%v)", unscopedCount, err)
	}
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "1495408460319290")

	// Missing credentials returns 503 on both reply and media download, and preserves reply draft.
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "")
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/img-77", nil), http.StatusServiceUnavailable, "WhatsApp Cloud API credentials")
	unconfiguredReply := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"body":       {"Draft when unconfigured"},
	})
	accessCode(t, unconfiguredReply, http.StatusServiceUnavailable, "WhatsApp Cloud API credentials")
	accessCode(t, unconfiguredReply, http.StatusServiceUnavailable, "Draft when unconfigured")

	// Transient SQLite failure during inbound webhook returns 500 so Meta can retry.
	if _, err := store.Exec("ALTER TABLE whatsapp_inbox_messages RENAME TO broken_inbox_messages"); err != nil {
		t.Fatal(err)
	}
	failWebhook := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(string(noTsPayload)))
	failWebhook.Header.Set("X-Hub-Signature-256", signWhatsAppPayload("app-secret-narita", noTsPayload))
	failRec := httptest.NewRecorder()
	handler.ServeHTTP(failRec, failWebhook)
	if failRec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on webhook persistence failure, got %d", failRec.Code)
	}
}

func TestWhatsAppInboxToolsUploadPhonebookQuickRepliesQuoteLocationTemplate(t *testing.T) {
	var mu sync.Mutex
	var mediaUploads int
	storedMedia := map[string][]byte{}
	storedTypes := map[string]string{}
	type apiCall struct {
		path string
		body map[string]any
	}
	var calls []apiCall

	var mockMeta *httptest.Server
	mockMeta = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v27.0/1495408460319290/media" && r.Method == http.MethodPost {
			mr, err := r.MultipartReader()
			if err != nil {
				t.Fatalf("MultipartReader: %v", err)
			}
			var mimeType string
			var fileData []byte
			for {
				p, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("NextPart: %v", err)
				}
				data, _ := io.ReadAll(p)
				if p.FormName() == "type" {
					mimeType = string(data)
				} else if p.FormName() == "file" {
					fileData = data
				}
			}
			mu.Lock()
			mediaUploads++
			id := fmt.Sprintf("up-media-%d", mediaUploads)
			storedMedia[id] = fileData
			storedTypes[id] = mimeType
			mu.Unlock()
			_, _ = w.Write([]byte(fmt.Sprintf(`{"id":%q}`, id)))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v27.0/up-media-") && r.Method == http.MethodGet {
			id := strings.TrimPrefix(r.URL.Path, "/v27.0/")
			mu.Lock()
			ct := storedTypes[id]
			mu.Unlock()
			_, _ = w.Write([]byte(fmt.Sprintf(`{"url":"%s/bin/%s","mime_type":%q}`, mockMeta.URL, id, ct)))
			return
		}
		if strings.HasPrefix(r.URL.Path, "/bin/") && r.Method == http.MethodGet {
			id := strings.TrimPrefix(r.URL.Path, "/bin/")
			mu.Lock()
			ct := storedTypes[id]
			data := storedMedia[id]
			mu.Unlock()
			w.Header().Set("Content-Type", ct)
			_, _ = w.Write(data)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		calls = append(calls, apiCall{path: r.URL.Path, body: body})
		n := len(calls)
		mu.Unlock()
		if body["status"] == "read" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(fmt.Sprintf(`{"messages":[{"id":"wamid.out.tool.%d"}]}`, n)))
	}))
	defer mockMeta.Close()

	t.Setenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN", "verify-narita-123")
	t.Setenv("WHATSAPP_APP_SECRET", "app-secret-narita")
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "graph-token-test")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "1495408460319290")
	t.Setenv("WHATSAPP_GRAPH_VERSION", "v27.0")
	t.Setenv("WHATSAPP_API_BASE_URL", mockMeta.URL)
	t.Setenv("WHATSAPP_PICKUP_TEMPLATE", "narita_pickup_ready")
	t.Setenv("WHATSAPP_MARKETING_TEMPLATE", "promo_lebaran")
	t.Setenv("NARITA_ADMIN_EMAIL", fixtureOwner)

	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	if _, err := store.Exec(`INSERT INTO google_identities(subject,account_id,linked_at) VALUES('fixture-owner',1,unixepoch()) ON CONFLICT(account_id) DO NOTHING`); err != nil {
		// Ensure owner exists via google fixture login below.
	}
	expectRedirect(t, accessGoogle(owner, g, "signin", "fixture-owner", fixtureOwner, "", true), "/admin")

	handler, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	owner.handler = handler
	formToken := whatsappFormToken(owner.cookies[sessionCookie].Value)

	// Helper to submit multipart/form-data to inbox endpoints.
	postMultipart := func(path string, fields map[string]string, fileField, fileName string, fileBytes []byte) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		for k, v := range fields {
			_ = mw.WriteField(k, v)
		}
		if fileName != "" {
			part, err := mw.CreateFormFile(fileField, fileName)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = part.Write(fileBytes)
		}
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, path, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: owner.cookies[sessionCookie].Value})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	now := time.Now().Unix()
	postWebhook := func(payload []byte) {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(string(payload)))
		req.Header.Set("X-Hub-Signature-256", signWhatsAppPayload("app-secret-narita", payload))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("webhook failed: HTTP %d %s", rec.Code, rec.Body.String())
		}
	}

	// Inbound messages in two separate threads (Ibu Sari open, Pak Hendra closed).
	postWebhook([]byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"contacts": [{"wa_id": "6281211112222", "profile": {"name": "Sari WA"}}],
			"messages": [{"id": "wamid.sari.1", "from": "6281211112222", "timestamp": "%d", "type": "text", "text": {"body": "Halo admin, pesanan #101 sudah siap?"}}]
		}}]}]
	}`, now-60)))
	postWebhook([]byte(fmt.Sprintf(`{
		"object": "whatsapp_business_account",
		"entry": [{"changes": [{"field": "messages", "value": {
			"metadata": {"phone_number_id": "1495408460319290"},
			"contacts": [{"wa_id": "6281399990000", "profile": {"name": "Pak Hendra"}}],
			"messages": [{"id": "wamid.hendra.old", "from": "6281399990000", "timestamp": "%d", "type": "text", "text": {"body": "Kapan ready stok baru?"}}]
		}}]}]
	}`, now-(26*3600))))

	// 1. SQLite Phonebook CRUD + Phonebook tab + tag search + vCard export.
	saveContactRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/contact", url.Values{
		"form_token":   {formToken},
		"phone":        {"0812-1111-2222"},
		"display_name": {"Ibu Sari; Grosir, VIP"},
		"tags":         {"grosir, moro, Grosir"},
		"notes":        {"Prefers 500g packs\nDeliver Tuesday"},
	})
	expectRedirect(t, saveContactRes, "/admin/whatsapp/inbox?notice=contact-saved&phone=6281211112222")

	// Display name override + tags render in thread and conversation list.
	threadPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222&q=grosir", nil)
	accessCode(t, threadPage, http.StatusOK, "Ibu Sari; Grosir, VIP")
	accessCode(t, threadPage, http.StatusOK, "grosir, moro")
	accessCode(t, threadPage, http.StatusOK, "Prefers 500g packs")

	// Create brand-new phonebook contact and open thread stub cleanly.
	newContactRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/contact", url.Values{
		"form_token":   {formToken},
		"phone":        {"+62 815-7777-8888"},
		"display_name": {"Toko Pelita"},
		"tags":         {"reseller"},
		"notes":        {"Batam buyer"},
		"open_thread":  {"1"},
	})
	expectRedirect(t, newContactRes, "/admin/whatsapp/inbox?notice=contact-saved&phone=6281577778888")
	phonebookTab := owner.request(http.MethodGet, "/admin/whatsapp/inbox?filter=phonebook&q=reseller", nil)
	accessCode(t, phonebookTab, http.StatusOK, "Toko Pelita")

	// Download vCard (.vcf) and confirm escaping & security headers.
	vcardRes := owner.request(http.MethodGet, "/admin/whatsapp/inbox/contact/vcard?phone=6281211112222", nil)
	if vcardRes.Code != http.StatusOK ||
		!strings.Contains(vcardRes.Header().Get("Content-Type"), "text/vcard") ||
		vcardRes.Header().Get("Cache-Control") != "no-store" ||
		vcardRes.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected vCard response headers: code=%d headers=%v", vcardRes.Code, vcardRes.Header())
	}
	vcardBody := vcardRes.Body.String()
	if !strings.Contains(vcardBody, `FN:Ibu Sari\; Grosir\, VIP`) || !strings.Contains(vcardBody, "TEL;TYPE=CELL,VOICE:+6281211112222") {
		t.Fatalf("unexpected vCard body:\n%s", vcardBody)
	}

	// 2. Quick replies seeded by migration 042 + custom create/delete.
	accessCode(t, threadPage, http.StatusOK, "Konfirmasi pesanan")
	qrAddRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/quick-replies", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"title":      {"Ongkir Batam"},
		"shortcut":   {"/ongkir"},
		"body":       {"Ongkir ke Batam mengikuti tarif ferry harian ya Kak."},
	})
	expectRedirect(t, qrAddRes, "/admin/whatsapp/inbox?notice=quick-reply-saved&phone=6281211112222")
	qrID, err := func() (int64, error) {
		var id int64
		return id, store.QueryRow("SELECT id FROM whatsapp_quick_replies WHERE title='Ongkir Batam'").Scan(&id)
	}()
	if err != nil || qrID <= 0 {
		t.Fatalf("expected persisted quick reply, got id=%d (%v)", qrID, err)
	}
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil), http.StatusOK, "Ongkir Batam")

	qrDelRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/quick-replies", url.Values{
		"form_token": {formToken},
		"action":     {"delete"},
		"id":         {fmt.Sprintf("%d", qrID)},
		"phone":      {"6281211112222"},
	})
	expectRedirect(t, qrDelRes, "/admin/whatsapp/inbox?notice=quick-reply-deleted&phone=6281211112222")

	// 3. Upload & send PNG + PDF with quote-reply (plus SVG & cross-thread rejection).
	badSVG := postMultipart("/admin/whatsapp/inbox/reply", map[string]string{
		"form_token": formToken,
		"phone":      "6281211112222",
		"body":       "Keep my caption draft",
	}, "attachment", "evil.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	accessCode(t, badSVG, http.StatusBadRequest, "Only JPEG or PNG images")
	accessCode(t, badSVG, http.StatusBadRequest, "Keep my caption draft")

	badWebP := postMultipart("/admin/whatsapp/inbox/reply", map[string]string{
		"form_token": formToken,
		"phone":      "6281211112222",
		"body":       "Keep webp draft",
	}, "attachment", "sticker.webp", []byte("RIFF\x00\x00\x00\x00WEBP\x00\x00\x00\x00"))
	accessCode(t, badWebP, http.StatusBadRequest, "Only JPEG or PNG images")

	crossThreadQuote := owner.request(http.MethodPost, "/admin/whatsapp/inbox/reply", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"reply_to":   {"wamid.hendra.old"},
		"body":       {"Should reject cross-thread quote"},
	})
	accessCode(t, crossThreadQuote, http.StatusBadRequest, "Quoted message was not found")

	// Valid 1x1 PNG + quote target wamid.sari.1.
	pngBytes := []byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D,
		0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
		0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53, 0xDE,
	}
	pngReply := postMultipart("/admin/whatsapp/inbox/reply", map[string]string{
		"form_token": formToken,
		"phone":      "6281211112222",
		"reply_to":   "wamid.sari.1",
		"body":       "Ini foto stok bulat siap kirim",
	}, "attachment", "stok-bulat.png", pngBytes)
	expectRedirect(t, pngReply, "/admin/whatsapp/inbox?notice=reply-sent&phone=6281211112222")

	// Valid PDF attachment.
	pdfReply := postMultipart("/admin/whatsapp/inbox/reply", map[string]string{
		"form_token": formToken,
		"phone":      "6281211112222",
		"body":       "Nota #101 terlampir",
	}, "attachment", "nota-101.pdf", []byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n"))
	expectRedirect(t, pdfReply, "/admin/whatsapp/inbox?notice=reply-sent&phone=6281211112222")

	// Outbound uploaded PNG serves cleanly via inline media endpoint.
	mediaFetch := owner.request(http.MethodGet, "/admin/whatsapp/inbox/media/up-media-1", nil)
	if mediaFetch.Code != http.StatusOK || mediaFetch.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("expected HTTP 200 image/png for outbound uploaded media, got %d (%q)", mediaFetch.Code, mediaFetch.Header().Get("Content-Type"))
	}
	// Quote block + hx-boost="false" + media filename appear in rendered thread.
	afterMedia := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281211112222", nil)
	accessCode(t, afterMedia, http.StatusOK, "wa-msg-quote")
	accessCode(t, afterMedia, http.StatusOK, `hx-boost="false"`)
	accessCode(t, afterMedia, http.StatusOK, "Download nota-101.pdf")

	// 4. 1-click store location pin (open 24h succeeds, closed 24h rejected).
	locRes := owner.request(http.MethodPost, "/admin/whatsapp/inbox/location", url.Values{
		"form_token": {formToken},
		"phone":      {"6281211112222"},
		"reply_to":   {"wamid.sari.1"},
	})
	expectRedirect(t, locRes, "/admin/whatsapp/inbox?notice=location-sent&phone=6281211112222")
	closedLoc := owner.request(http.MethodPost, "/admin/whatsapp/inbox/location", url.Values{
		"form_token": {formToken},
		"phone":      {"6281399990000"},
	})
	accessCode(t, closedLoc, http.StatusBadRequest, "24-hour customer service window is closed")

	// 5. In-thread approved template rejects unknown template category, enforces marketing opt-in,
	// succeeds on closed 24h thread, and preserves selected template language + pricing.
	unknownTmpl := owner.request(http.MethodPost, "/admin/whatsapp/inbox/template", url.Values{
		"form_token":        {formToken},
		"phone":             {"6281399990000"},
		"template_name":     {"unregistered_promo"},
		"template_language": {"id"},
	})
	accessCode(t, unknownTmpl, http.StatusBadRequest, "Save this template&#39;s category under API &amp; Campaigns")

	noConsentMkt := owner.request(http.MethodPost, "/admin/whatsapp/inbox/template", url.Values{
		"form_token":        {formToken},
		"phone":             {"6281399990000"},
		"template_name":     {"promo_lebaran"},
		"template_language": {"id"},
	})
	accessCode(t, noConsentMkt, http.StatusBadRequest, "opted in to Narita promos")

	// Pre-populate a pending status for wamid.out.tool.4 to verify atomic reconciliation preserves pricing_category.
	if err := store.ApplyWhatsAppStatusWebhook(t.Context(), "wamid.out.tool.4", "delivered", "utility", ""); err != nil {
		t.Fatal(err)
	}
	utilityTmpl := owner.request(http.MethodPost, "/admin/whatsapp/inbox/template", url.Values{
		"form_token":        {formToken},
		"phone":             {"6281399990000"},
		"template_name":     {"narita_pickup_ready"},
		"template_language": {"id"},
		"body_param":        {"101"},
	})
	expectRedirect(t, utilityTmpl, "/admin/whatsapp/inbox?notice=template-sent&phone=6281399990000")
	accessCode(t, owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281399990000", nil), http.StatusOK, "[Template: narita_pickup_ready] 101")

	var loggedStatus, loggedPricing, inboxStatus string
	if err := store.QueryRow(`SELECT status, pricing_category FROM whatsapp_messages WHERE phone='6281399990000' AND template_name='narita_pickup_ready'`).Scan(&loggedStatus, &loggedPricing); err != nil || loggedStatus != "delivered" || loggedPricing != "utility" {
		t.Fatalf("expected delivered/utility in whatsapp_messages, got (%q, %q, %v)", loggedStatus, loggedPricing, err)
	}
	if err := store.QueryRow(`SELECT status FROM whatsapp_inbox_messages WHERE provider_message_id='wamid.out.tool.4'`).Scan(&inboxStatus); err != nil || inboxStatus != "delivered" {
		t.Fatalf("expected delivered in whatsapp_inbox_messages, got (%q, %v)", inboxStatus, err)
	}

	// Register an en_US template that sorts alphabetically first ("aaa_order_notice") and confirm default language matches it.
	if err := store.UpsertWhatsAppTemplate(t.Context(), "aaa_order_notice", "en_US", "utility", "manual"); err != nil {
		t.Fatal(err)
	}
	langInitPage := owner.request(http.MethodGet, "/admin/whatsapp/inbox?phone=6281399990000", nil)
	accessCode(t, langInitPage, http.StatusOK, `id="wa-template-lang" type="text" name="template_language" maxlength="20" value="en_US"`)

	// Enforce quick reply creation limit cleanly.
	for i := 0; i < sqlite.MaxWhatsAppQuickReplies-3; i++ {
		if _, err := store.CreateWhatsAppQuickReply(t.Context(), fmt.Sprintf("Extra %03d", i), "", "Body"); err != nil {
			t.Fatalf("seed quick reply %d: %v", i, err)
		}
	}
	overLimitQR := owner.request(http.MethodPost, "/admin/whatsapp/inbox/quick-replies", url.Values{
		"form_token": {formToken},
		"phone":      {"6281399990000"},
		"title":      {"One Too Many"},
		"body":       {"Should reject"},
	})
	accessCode(t, overLimitQR, http.StatusBadRequest, "Remove an unused quick reply before adding more")

	mu.Lock()
	if mediaUploads != 2 || len(calls) != 4 {
		mu.Unlock()
		t.Fatalf("expected 2 media uploads and 4 /messages calls, got uploads=%d calls=%d", mediaUploads, len(calls))
	}
	// Verify location payload coordinates & template payload.
	locObj, _ := calls[2].body["location"].(map[string]any)
	if calls[2].body["type"] != "location" || locObj["latitude"] != shopGeoLatitude || locObj["longitude"] != shopGeoLongitude {
		mu.Unlock()
		t.Fatalf("unexpected location call: %+v", calls[2])
	}
	if calls[3].body["type"] != "template" {
		mu.Unlock()
		t.Fatalf("unexpected template call: %+v", calls[3])
	}
	mu.Unlock()
}

func TestWhatsAppStopReceivingNumberAndConsentRetry(t *testing.T) {
	t.Setenv("WHATSAPP_APP_SECRET", "test-secret")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "12345")
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	handler := browser().handler
	const phone = "6281233334444"
	const first = "6281233335555"
	optIn := func(number string) {
		if err := store.UpsertWhatsAppConsent(t.Context(), number, 0, "", true, "admin"); err != nil {
			t.Fatal(err)
		}
	}
	optIn(first)
	optIn(phone)
	send := func(receiver string, code int, optedIn bool) {
		t.Helper()
		body := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"%s"},"messages":[{"id":"wamid.stop.first","from":"%s","type":"text","text":{"body":"STOP"}},{"id":"wamid.stop.retry","from":"%s","type":"text","text":{"body":"STOP"}}]}}]}]}`, receiver, first, phone)
		req := httptest.NewRequest(http.MethodPost, "/webhooks/whatsapp", strings.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", signWhatsAppPayload("test-secret", []byte(body)))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != code {
			t.Fatalf("receiver %q: got %d, want %d: %s", receiver, rec.Code, code, rec.Body.String())
		}
		if got, err := store.IsWhatsAppOptedIn(t.Context(), phone); err != nil || got != optedIn {
			t.Fatalf("opted in = %t, want %t (%v)", got, optedIn, err)
		}
	}
	send("", 200, true)
	send("999", 200, true)
	if _, err := store.Exec("CREATE TRIGGER fail_stop BEFORE UPDATE ON whatsapp_marketing_consents WHEN NEW.phone='6281233334444' BEGIN SELECT RAISE(ABORT,'unavailable'); END"); err != nil {
		t.Fatal(err)
	}
	send("12345", 500, true)
	if yes, err := store.IsWhatsAppOptedIn(t.Context(), first); err != nil || yes {
		t.Fatalf("first STOP was not applied: %v", err)
	}
	optIn(first)
	if _, err := store.Exec("DROP TRIGGER fail_stop"); err != nil {
		t.Fatal(err)
	}
	send("12345", 200, false)
	if yes, err := store.IsWhatsAppOptedIn(t.Context(), first); err != nil || !yes {
		t.Fatalf("replayed STOP replaced a newer opt-in: %v", err)
	}
	var count int
	if err := store.QueryRow("SELECT COUNT(*) FROM whatsapp_inbox_messages WHERE provider_message_id='wamid.stop.retry'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("inbox count %d (%v)", count, err)
	}
}
