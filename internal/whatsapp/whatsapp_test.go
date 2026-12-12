package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendTemplateRoutesByCategory(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &gotBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.123"}]}`))
	}))
	defer server.Close()

	sharing := true
	client := NewClient(Config{
		AccessToken:            "secret-token",
		PhoneNumberID:          "1234567890",
		GraphVersion:           "v27.0",
		BaseURL:                server.URL,
		MarketingEnabled:       true,
		MarketingProductPolicy: "STRICT",
		MessageActivitySharing: &sharing,
	})

	// Utility template must route to /messages and omit MM-only fields.
	res, err := client.SendTemplate(t.Context(), TemplateRequest{
		To:       "628123456789",
		Template: "order_paid",
		Language: "id",
		Category: CategoryUtility,
		Components: []map[string]any{
			{"type": "body", "parameters": []map[string]string{{"type": "text", "text": "42"}}},
		},
	})
	if err != nil {
		t.Fatalf("utility send failed: %v", err)
	}
	if res.Endpoint != EndpointMessages || res.MessageID != "wamid.123" || gotPath != "/v27.0/1234567890/messages" || gotAuth != "Bearer secret-token" {
		t.Fatalf("unexpected utility result: %+v path=%q auth=%q", res, gotPath, gotAuth)
	}
	if _, hasPolicy := gotBody["product_policy"]; hasPolicy {
		t.Fatalf("utility payload should not include product_policy: %+v", gotBody)
	}

	// Marketing template must route to /marketing_messages with MM fields.
	gotBody = nil
	res, err = client.SendTemplate(t.Context(), TemplateRequest{
		To:            "628123456789",
		Template:      "promo_lebaran",
		Language:      "id",
		Category:      CategoryMarketing,
		TTLSeconds:    86400,
		ProductPolicy: "CLOUD_API_FALLBACK",
	})
	if err != nil {
		t.Fatalf("marketing send failed: %v", err)
	}
	if res.Endpoint != EndpointMarketingMessages || gotPath != "/v27.0/1234567890/marketing_messages" {
		t.Fatalf("unexpected marketing result: %+v path=%q", res, gotPath)
	}
	if gotBody["product_policy"] != "CLOUD_API_FALLBACK" || gotBody["message_activity_sharing"] != true || gotBody["ttl"] != float64(86400) {
		t.Fatalf("unexpected marketing payload: %+v", gotBody)
	}

	// Out-of-range TTL must fail before making an HTTP request.
	if _, err := client.SendTemplate(t.Context(), TemplateRequest{
		To:         "628123456789",
		Template:   "promo_lebaran",
		Language:   "id",
		Category:   CategoryMarketing,
		TTLSeconds: 100,
	}); err == nil {
		t.Fatal("expected TTL validation error")
	}
}

func TestSendTemplateParsesMetaAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"Template does not exist","code":132001,"error_subcode":2494001,"error_user_title":"Missing template","error_user_msg":"Wait for template approval before sending.","error_data":{"details":"Template narita_promo_stok (id) is still PENDING."},"fbtrace_id":"trace-123"}}`))
	}))
	defer server.Close()

	client := NewClient(Config{
		AccessToken:      "secret-token",
		PhoneNumberID:    "1234567890",
		GraphVersion:     "v27.0",
		BaseURL:          server.URL,
		MarketingEnabled: true,
	})
	_, err := client.SendTemplate(t.Context(), TemplateRequest{
		To:       "628123456789",
		Template: "missing",
		Language: "id",
		Category: CategoryMarketing,
	})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 132001 || apiErr.Subcode != 2494001 {
		t.Fatalf("expected structured APIError, got %v", err)
	}
	msg := err.Error()
	for _, want := range []string{"code 132001/2494001", "Template does not exist", "still PENDING", "Wait for template approval"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("expected error %q to contain %q", msg, want)
		}
	}
	if strings.Contains(msg, "secret-token") {
		t.Fatal("error leaked access token")
	}
}

func TestConfigDefaultPolicyAndPhoneNormalization(t *testing.T) {
	t.Setenv("WHATSAPP_MARKETING_PRODUCT_POLICY", "")
	t.Setenv("WHATSAPP_WABA_ID", "1668240228122324")
	t.Setenv("WHATSAPP_MESSAGING_ID", "1736527471515595")
	cfg := ConfigFromEnv()
	if cfg.MarketingProductPolicy != "CLOUD_API_FALLBACK" {
		t.Fatalf("expected default CLOUD_API_FALLBACK policy, got %q", cfg.MarketingProductPolicy)
	}
	if cfg.WABAID != "1668240228122324" {
		t.Fatalf("expected WABAID to prefer WHATSAPP_WABA_ID, got %q", cfg.WABAID)
	}
	t.Setenv("WHATSAPP_WABA_ID", "")
	if got := ConfigFromEnv().WABAID; got != "1736527471515595" {
		t.Fatalf("expected WABAID to fall back to WHATSAPP_MESSAGING_ID, got %q", got)
	}

	cases := []struct {
		in   string
		want string
	}{
		{"+62 898-3703-325", "628983703325"},
		{"0812-3456-7890", "6281234567890"},
		{"628001234", "628001234"},
		{"(0813) 1111 2222", "6281311112222"},
		{"abc", ""},
		{"123", ""},
	}
	for _, tc := range cases {
		if got := NormalizeRecipientPhone(tc.in); got != tc.want {
			t.Fatalf("NormalizeRecipientPhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCheckHealthSuccessAndExpiredToken(t *testing.T) {
	var failTemplates bool
	okServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer valid-token" {
			t.Fatalf("unexpected auth header: %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v27.0/1495408460319290":
			_, _ = w.Write([]byte(`{"id":"1495408460319290","display_phone_number":"+62 898-3703-325","verified_name":"Kerupuk Atom Narita","status":"CONNECTED","quality_rating":"GREEN"}`))
		case "/v27.0/1668240228122324/message_templates":
			if failTemplates {
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"message":"Missing whatsapp_business_management permission","code":200}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[{"name":"narita_order_paid","status":"PENDING","category":"UTILITY","language":"id"},{"name":"narita_promo_stok","status":"APPROVED","category":"MARKETING","language":"id"}]}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer okServer.Close()

	report, err := NewClient(Config{
		AccessToken:   "valid-token",
		PhoneNumberID: "1495408460319290",
		WABAID:        "1668240228122324",
		GraphVersion:  "v27.0",
		BaseURL:       okServer.URL,
	}).CheckHealth(t.Context())
	if err != nil {
		t.Fatalf("CheckHealth failed: %v", err)
	}
	if report.Status != "CONNECTED" || report.DisplayPhoneNumber != "+62 898-3703-325" || len(report.Templates) != 2 {
		t.Fatalf("unexpected health report: %+v", report)
	}

	// Empty WABAID skips template fetch while still checking phone status.
	noWABA, err := NewClient(Config{
		AccessToken:   "valid-token",
		PhoneNumberID: "1495408460319290",
		GraphVersion:  "v27.0",
		BaseURL:       okServer.URL,
	}).CheckHealth(t.Context())
	if err != nil || noWABA.PhoneID != "1495408460319290" || len(noWABA.Templates) != 0 {
		t.Fatalf("unexpected empty-WABA CheckHealth result: %+v err=%v", noWABA, err)
	}

	// Non-numeric WABAID is rejected without calling the template endpoint.
	if _, err := NewClient(Config{
		AccessToken:   "valid-token",
		PhoneNumberID: "1495408460319290",
		WABAID:        "bad-waba",
		GraphVersion:  "v27.0",
		BaseURL:       okServer.URL,
	}).CheckHealth(t.Context()); err == nil {
		t.Fatal("expected invalid WABAID error")
	}

	// Partial failure: phone check succeeds, template fetch fails, PhoneID preserved.
	failTemplates = true
	partial, err := NewClient(Config{
		AccessToken:   "valid-token",
		PhoneNumberID: "1495408460319290",
		WABAID:        "1668240228122324",
		GraphVersion:  "v27.0",
		BaseURL:       okServer.URL,
	}).CheckHealth(t.Context())
	if err == nil || partial.PhoneID != "1495408460319290" || !strings.Contains(err.Error(), "whatsapp_business_management") {
		t.Fatalf("expected partial CheckHealth error preserving PhoneID, got partial=%+v err=%v", partial, err)
	}

	expiredServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"Error validating access token: Session has expired","code":190,"error_subcode":463}}`))
	}))
	defer expiredServer.Close()

	_, err = NewClient(Config{
		AccessToken:   "expired-token",
		PhoneNumberID: "1495408460319290",
		WABAID:        "1668240228122324",
		GraphVersion:  "v27.0",
		BaseURL:       expiredServer.URL,
	}).CheckHealth(t.Context())
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != 190 || apiErr.Subcode != 463 || !strings.Contains(err.Error(), "code 190/463") {
		t.Fatalf("expected 190/463 APIError, got %v", err)
	}
	if strings.Contains(err.Error(), "expired-token") {
		t.Fatal("health error leaked access token")
	}
}

func TestWebhookSignatureAndParsing(t *testing.T) {
	secret := "app-secret-123"
	payload := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{
			"id": "waba-1",
			"changes": [
				{
					"field": "messages",
					"value": {
						"statuses": [{
							"id": "wamid.abc",
							"status": "delivered",
							"recipient_id": "628123456789",
							"pricing": {"category": "marketing_lite"},
							"conversation": {"origin": {"type": "marketing_lite"}}
						}],
						"messages": [{
							"id": "wamid.in1",
							"from": "628123456789",
							"type": "text",
							"text": {"body": "berhenti!"}
						}]
					}
				},
				{
					"field": "template_category_update",
					"value": {
						"message_template_name": "order_paid",
						"message_template_language": "id",
						"previous_category": "UTILITY",
						"new_category": "MARKETING"
					}
				},
				{
					"field": "template_category_update",
					"value": {
						"message_template_name": "order_pickup",
						"message_template_language": "id",
						"new_category": "UTILITY",
						"correct_category": "MARKETING",
						"category_update_timestamp": 1760711433
					}
				}
			]
		}]
	}`)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !VerifyWebhookSignature(secret, payload, sig) {
		t.Fatal("expected valid signature to pass")
	}
	if VerifyWebhookSignature(secret, payload, "sha256=deadbeef") {
		t.Fatal("expected invalid signature to fail")
	}

	events, err := ParseWebhook(payload)
	if err != nil {
		t.Fatalf("parse webhook failed: %v", err)
	}
	if len(events) != 4 {
		t.Fatalf("expected 4 events, got %d: %+v", len(events), events)
	}
	if events[0].Kind != WebhookEventStatus || events[0].Status != "delivered" || events[0].PricingCategory != "marketing_lite" {
		t.Fatalf("unexpected status event: %+v", events[0])
	}
	if events[1].Kind != WebhookEventOptOut || events[1].RecipientPhone != "628123456789" || events[1].OptOutKeyword != "BERHENTI" {
		t.Fatalf("unexpected opt-out event: %+v", events[1])
	}
	if events[2].Kind != WebhookEventTemplateCategory || events[2].PreviousCategory != "utility" || events[2].NewCategory != "marketing" {
		t.Fatalf("unexpected completed reclassification: %+v", events[2])
	}
	if events[3].Kind != WebhookEventTemplateCategory || events[3].NewCategory != "utility" || events[3].PendingCategory != "marketing" || events[3].PendingChangeAt != 1760711433 {
		t.Fatalf("unexpected scheduled warning: %+v", events[3])
	}
}
