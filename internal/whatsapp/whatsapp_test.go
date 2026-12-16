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
	if len(events) != 5 {
		t.Fatalf("expected 5 events, got %d: %+v", len(events), events)
	}
	if events[0].Kind != WebhookEventStatus || events[0].Status != "delivered" || events[0].PricingCategory != "marketing_lite" {
		t.Fatalf("unexpected status event: %+v", events[0])
	}
	if events[1].Kind != WebhookEventInboundMessage || events[1].RecipientPhone != "628123456789" || events[1].MessageType != "text" || events[1].MessageBody != "berhenti!" {
		t.Fatalf("unexpected inbound message event: %+v", events[1])
	}
	if events[2].Kind != WebhookEventOptOut || events[2].RecipientPhone != "628123456789" || events[2].OptOutKeyword != "BERHENTI" {
		t.Fatalf("unexpected opt-out event: %+v", events[2])
	}
	if events[3].Kind != WebhookEventTemplateCategory || events[3].PreviousCategory != "utility" || events[3].NewCategory != "marketing" {
		t.Fatalf("unexpected completed reclassification: %+v", events[3])
	}
	if events[4].Kind != WebhookEventTemplateCategory || events[4].NewCategory != "utility" || events[4].PendingCategory != "marketing" || events[4].PendingChangeAt != 1760711433 {
		t.Fatalf("unexpected scheduled warning: %+v", events[4])
	}
}

func TestParseWebhookRichInboundMessages(t *testing.T) {
	payload := []byte(`{
		"object": "whatsapp_business_account",
		"entry": [{
			"id": "waba-1",
			"changes": [{
				"field": "messages",
				"value": {
					"metadata": {"phone_number_id": "1495408460319290"},
					"contacts": [{"wa_id": "628123456789", "profile": {"name": "Ibu Siti"}}],
					"messages": [
						{"id": "wamid.txt", "from": "628123456789", "timestamp": "1760711400", "type": "text", "text": {"body": "Apakah stok bulat ready?"}},
						{"id": "wamid.img", "from": "628123456789", "timestamp": "1760711405", "type": "image", "image": {"id": "media-img-1", "caption": "Bukti transfer"}},
						{"id": "wamid.doc", "from": "628123456789", "timestamp": "1760711410", "type": "document", "document": {"id": "media-doc-1", "filename": "invoice.pdf", "caption": "PO Grosir"}},
						{"id": "wamid.loc", "from": "628123456789", "timestamp": "1760711415", "type": "location", "location": {"name": "Pelabuhan Moro", "address": "Kepulauan Riau"}},
						{"id": "wamid.btn", "from": "628123456789", "timestamp": "1760711420", "type": "button", "button": {"text": "Pesan sekarang"}}
					]
				}
			}]
		}]
	}`)
	events, err := ParseWebhook(payload)
	if err != nil {
		t.Fatalf("ParseWebhook failed: %v", err)
	}
	if len(events) != 5 {
		t.Fatalf("expected 5 inbound events, got %d", len(events))
	}
	if events[0].PhoneNumberID != "1495408460319290" || events[0].ContactName != "Ibu Siti" || events[0].Timestamp != 1760711400 || events[0].MessageBody != "Apakah stok bulat ready?" {
		t.Fatalf("unexpected text event: %+v", events[0])
	}
	if events[1].MediaID != "media-img-1" || events[1].MessageBody != "[Image] Bukti transfer" {
		t.Fatalf("unexpected image event: %+v", events[1])
	}
	if events[2].MediaID != "media-doc-1" || events[2].MessageBody != "[Document: invoice.pdf] PO Grosir" {
		t.Fatalf("unexpected document event: %+v", events[2])
	}
	if events[3].MessageBody != "[Location: Pelabuhan Moro, Kepulauan Riau]" {
		t.Fatalf("unexpected location event: %+v", events[3])
	}
	if events[4].MessageType != "button" || events[4].MessageBody != "Pesan sekarang" {
		t.Fatalf("unexpected button event: %+v", events[4])
	}
}

func TestSendTextAndMarkRead(t *testing.T) {
	var paths []string
	var bodies []map[string]any
	var failNext bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		bodies = append(bodies, body)
		w.Header().Set("Content-Type", "application/json")
		if failNext {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"Re-engagement message","code":131047,"error_user_msg":"More than 24 hours have passed since the customer last replied."}}`))
			return
		}
		if body["status"] == "read" {
			_, _ = w.Write([]byte(`{"success":true}`))
			return
		}
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.out.99"}]}`))
	}))
	defer server.Close()

	client := NewClient(Config{
		AccessToken:   "secret-inbox-token",
		PhoneNumberID: "1495408460319290",
		GraphVersion:  "v27.0",
		BaseURL:       server.URL,
	})

	res, err := client.SendText(t.Context(), TextRequest{To: "0812-3456-7890", Body: "Halo, stok Bulat tersedia."})
	if err != nil {
		t.Fatalf("SendText failed: %v", err)
	}
	if res.MessageID != "wamid.out.99" || res.Endpoint != EndpointMessages || paths[0] != "/v27.0/1495408460319290/messages" {
		t.Fatalf("unexpected SendText result: %+v path=%v", res, paths)
	}
	if bodies[0]["to"] != "6281234567890" || bodies[0]["type"] != "text" {
		t.Fatalf("unexpected SendText payload: %+v", bodies[0])
	}
	textMap, _ := bodies[0]["text"].(map[string]any)
	if textMap["body"] != "Halo, stok Bulat tersedia." || textMap["preview_url"] != false {
		t.Fatalf("unexpected text object: %+v", textMap)
	}

	if err := client.MarkRead(t.Context(), "wamid.in.1"); err != nil {
		t.Fatalf("MarkRead failed: %v", err)
	}
	if bodies[1]["status"] != "read" || bodies[1]["message_id"] != "wamid.in.1" {
		t.Fatalf("unexpected MarkRead payload: %+v", bodies[1])
	}

	if _, err := client.SendText(t.Context(), TextRequest{To: "081234567890", Body: "   "}); err == nil {
		t.Fatal("expected error for blank body")
	}
	if _, err := client.SendText(t.Context(), TextRequest{To: "081234567890", Body: strings.Repeat("a", MaxTextBodyRunes+1)}); err == nil {
		t.Fatal("expected error for oversized body")
	}

	failNext = true
	_, err = client.SendText(t.Context(), TextRequest{To: "081234567890", Body: "Test error"})
	if err == nil || !strings.Contains(err.Error(), "131047") || strings.Contains(err.Error(), "secret-inbox-token") {
		t.Fatalf("unexpected error formatting: %v", err)
	}
}

func TestDownloadMediaAndURLValidation(t *testing.T) {
	if err := validateMediaDownloadURL("https://lookaside.fbsbx.com/whatsapp_business/attachments/?mid=123", DefaultGraphBaseURL); err != nil {
		t.Fatalf("expected trusted Meta media host to pass: %v", err)
	}
	for _, bad := range []string{
		"http://lookaside.fbsbx.com/a",
		"https://evil.example.com/a",
		"https://169.254.169.254/latest/meta-data",
		"https://user:pass@lookaside.fbsbx.com/a",
	} {
		if err := validateMediaDownloadURL(bad, DefaultGraphBaseURL); err == nil {
			t.Fatalf("expected untrusted media URL %q to fail", bad)
		}
	}

	var oversize bool
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret-media-token" {
			t.Fatalf("missing bearer header on %s", r.URL.Path)
		}
		switch r.URL.Path {
		case "/v27.0/media-ok":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"url":"` + server.URL + `/bin/ok","mime_type":"image/jpeg"}`))
		case "/bin/ok":
			w.Header().Set("Content-Type", "image/jpeg")
			if oversize {
				_, _ = w.Write(make([]byte, MaxMediaDownloadBytes+10))
				return
			}
			_, _ = w.Write([]byte("jpeg-binary-data"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := NewClient(Config{
		AccessToken:   "secret-media-token",
		PhoneNumberID: "1495408460319290",
		GraphVersion:  "v27.0",
		BaseURL:       server.URL,
	})
	file, err := client.DownloadMedia(t.Context(), "media-ok")
	if err != nil {
		t.Fatalf("DownloadMedia failed: %v", err)
	}
	if file.ContentType != "image/jpeg" || string(file.Data) != "jpeg-binary-data" {
		t.Fatalf("unexpected media file: ct=%q len=%d", file.ContentType, len(file.Data))
	}

	oversize = true
	if _, err := client.DownloadMedia(t.Context(), "media-ok"); err == nil || !strings.Contains(err.Error(), "10 MB") {
		t.Fatalf("expected oversize error, got %v", err)
	}
	if _, err := client.DownloadMedia(t.Context(), "../bad"); err == nil {
		t.Fatal("expected invalid media ID rejection")
	}
}

func TestUploadMediaSendMediaLocationAndQuoteReply(t *testing.T) {
	var paths []string
	var uploadContentType string
	var uploadFieldProduct, uploadFieldType, uploadFilename string
	var uploadedBytes []byte
	var messageBodies []map[string]any

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v27.0/1495408460319290/media" {
			uploadContentType = r.Header.Get("Content-Type")
			mr, err := r.MultipartReader()
			if err != nil {
				t.Fatalf("MultipartReader: %v", err)
			}
			for {
				part, err := mr.NextPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatalf("NextPart: %v", err)
				}
				data, _ := io.ReadAll(part)
				switch part.FormName() {
				case "messaging_product":
					uploadFieldProduct = string(data)
				case "type":
					uploadFieldType = string(data)
				case "file":
					uploadFilename = part.FileName()
					uploadedBytes = data
				}
			}
			_, _ = w.Write([]byte(`{"id":"media-up-777"}`))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		messageBodies = append(messageBodies, body)
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.out.media.1"}]}`))
	}))
	defer server.Close()

	client := NewClient(Config{
		AccessToken:   "secret-inbox-token",
		PhoneNumberID: "1495408460319290",
		GraphVersion:  "v27.0",
		BaseURL:       server.URL,
	})

	mediaID, err := client.UploadMedia(t.Context(), "../invoice file?.png", "image/png", []byte("png-bytes"))
	if err != nil {
		t.Fatalf("UploadMedia failed: %v", err)
	}
	if mediaID != "media-up-777" || !strings.HasPrefix(uploadContentType, "multipart/form-data") ||
		uploadFieldProduct != "whatsapp" || uploadFieldType != "image/png" ||
		uploadFilename != "invoice_file.png" || string(uploadedBytes) != "png-bytes" {
		t.Fatalf("unexpected upload request: id=%q ct=%q prod=%q type=%q file=%q data=%q",
			mediaID, uploadContentType, uploadFieldProduct, uploadFieldType, uploadFilename, string(uploadedBytes))
	}

	if _, err := client.UploadMedia(t.Context(), "bad.svg", "image/svg+xml", []byte("<svg/>")); err == nil {
		t.Fatal("expected SVG upload to fail")
	}
	if _, err := client.UploadMedia(t.Context(), "huge.png", "image/png", make([]byte, MaxImageUploadBytes+1)); err == nil {
		t.Fatal("expected >5MB image upload to fail")
	}

	if _, err := client.SendMedia(t.Context(), MediaSendRequest{
		To:               "081234567890",
		MediaType:        "document",
		MediaID:          mediaID,
		Caption:          "Struk pesanan #101",
		Filename:         "struk-101.pdf",
		ReplyToMessageID: "wamid.in.55",
	}); err != nil {
		t.Fatalf("SendMedia failed: %v", err)
	}
	if _, err := client.SendText(t.Context(), TextRequest{
		To:               "081234567890",
		Body:             "Balasan terutip",
		ReplyToMessageID: "wamid.in.55",
	}); err != nil {
		t.Fatalf("SendText with reply failed: %v", err)
	}
	if _, err := client.SendLocation(t.Context(), LocationRequest{
		To:        "081234567890",
		Latitude:  0.752988,
		Longitude: 103.709734,
		Name:      "Kerupuk Atom Narita",
		Address:   "Jl. Jend. Sudirman, Moro",
	}); err != nil {
		t.Fatalf("SendLocation failed: %v", err)
	}
	if _, err := client.SendLocation(t.Context(), LocationRequest{
		To:        "081234567890",
		Latitude:  95,
		Longitude: 103.7,
		Name:      "Bad",
		Address:   "Bad",
	}); err == nil {
		t.Fatal("expected out-of-range latitude error")
	}

	if len(messageBodies) != 3 {
		t.Fatalf("expected 3 message requests, got %d", len(messageBodies))
	}
	docObj, _ := messageBodies[0]["document"].(map[string]any)
	ctxObj, _ := messageBodies[0]["context"].(map[string]any)
	if messageBodies[0]["type"] != "document" || docObj["id"] != "media-up-777" || docObj["filename"] != "struk-101.pdf" || ctxObj["message_id"] != "wamid.in.55" {
		t.Fatalf("unexpected document+context payload: %+v", messageBodies[0])
	}
	textCtx, _ := messageBodies[1]["context"].(map[string]any)
	if textCtx["message_id"] != "wamid.in.55" {
		t.Fatalf("expected text quote context, got %+v", messageBodies[1])
	}
	locObj, _ := messageBodies[2]["location"].(map[string]any)
	if messageBodies[2]["type"] != "location" || locObj["name"] != "Kerupuk Atom Narita" || locObj["latitude"] != 0.752988 {
		t.Fatalf("unexpected location payload: %+v", messageBodies[2])
	}

	// Verify ParseWebhook preserves context.id and document filename.
	events, err := ParseWebhook([]byte(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"1495408460319290"},"messages":[{"id":"wamid.in.q1","from":"6281234567890","timestamp":"1760711500","type":"document","context":{"id":"wamid.out.1"},"document":{"id":"doc-99","filename":"katalog.pdf","caption":"Cek"}}]}}]}]}`))
	if err != nil || len(events) != 1 || events[0].ReplyToProviderID != "wamid.out.1" || events[0].MediaFilename != "katalog.pdf" {
		t.Fatalf("expected quote & document metadata from webhook, got %+v (%v)", events, err)
	}
}
