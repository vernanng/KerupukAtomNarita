package doku

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func signTest(secret, client, id, header, stamp, path string, body []byte) string {
	parts := []string{"Client-Id:" + client, "Request-Id:" + id, header + ":" + stamp, "Request-Target:" + path}
	if body != nil {
		digest := sha256.Sum256(body)
		parts = append(parts, "Digest:"+base64.StdEncoding.EncodeToString(digest[:]))
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strings.Join(parts, "\n")))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestCheckoutPayloadAndVerification(t *testing.T) {
	const merchant, secret = "MCH-TEST-1", "SK-TEST-SECRET"
	const checkoutLink = "https://sandbox.doku.com/checkout-link-v2/tok123"
	order := Order{Reference: "N001122", Amount: 205000, Currency: "IDR"}

	var captured map[string]any
	client := Client{
		Merchant: merchant,
		Secret:   secret,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rawReq, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
			if r.Header.Get("Signature") != signTest(secret, merchant, id, "Request-Timestamp", stamp, r.URL.Path, rawReq) {
				t.Fatalf("invalid request signature")
			}
			if err := json.Unmarshal(rawReq, &captured); err != nil {
				t.Fatal(err)
			}
			rawResp, _ := json.Marshal(map[string]any{
				"response": map[string]any{
					"order":   order,
					"payment": map[string]string{"url": checkoutLink},
				},
			})
			h := make(http.Header)
			h.Set("Client-Id", merchant)
			h.Set("Request-Id", id)
			h.Set("Response-Timestamp", stamp)
			h.Set("Signature", signTest(secret, merchant, id, "Response-Timestamp", stamp, r.URL.Path, rawResp))
			return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(rawResp))}, nil
		}),
	}

	gotURL, err := client.Checkout(context.Background(), order, "req-1", "https://example.test/return", 15, CheckoutDetails{
		LineItems: []LineItem{
			{ID: "bulat", Name: "Kerupuk Atom Narita Bulat 1 kg", Price: 80000, Quantity: 2, SKU: "51578262388793", Category: "food-and-beverage"},
			{ID: "shipping-kantor_pos", Name: "Ongkos Kirim Kantor Pos Kepulauan Riau", Price: 45000, Quantity: 1, SKU: "SHIPPING-KANTOR-POS", Category: "shipping"},
		},
		Customer: &Customer{
			ID:      "acct-7",
			Name:    "Budi   Santoso\n",
			Email:   "budi@example.com",
			Phone:   "+62 (812) 3456-7890",
			Address: "Jl. Merdeka No. 1\nKel. Moro\nKepulauan Riau",
			Country: "id",
		},
	})
	if err != nil {
		t.Fatalf("Checkout failed: %v", err)
	}
	if gotURL != checkoutLink {
		t.Fatalf("got URL %q, want %q", gotURL, checkoutLink)
	}
	if _, hasCollect := captured["collect_customer"]; hasCollect {
		t.Fatalf("collect_customer must never be sent: %#v", captured)
	}

	orderBody := captured["order"].(map[string]any)
	items := orderBody["line_items"].([]any)
	if len(items) != 2 {
		t.Fatalf("got %d line items, want 2", len(items))
	}
	item0 := items[0].(map[string]any)
	if item0["name"] != "Kerupuk Atom Narita Bulat 1 kg" || item0["price"] != float64(80000) || item0["quantity"] != float64(2) || item0["sku"] != "51578262388793" {
		t.Fatalf("unexpected first line item: %#v", item0)
	}

	cust := captured["customer"].(map[string]any)
	if cust["id"] != "acct-7" || cust["name"] != "Budi Santoso" || cust["email"] != "budi@example.com" ||
		cust["phone"] != "6281234567890" || cust["address"] != "Jl. Merdeka No. 1, Kel. Moro, Kepulauan Riau" || cust["country"] != "ID" {
		t.Fatalf("unexpected customer payload: %#v", cust)
	}
}

func TestCheckoutRejectsMismatchedEchoedOrder(t *testing.T) {
	const merchant, secret = "MCH-TEST-1", "SK-TEST-SECRET"
	client := Client{
		Merchant: merchant,
		Secret:   secret,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
			rawResp, _ := json.Marshal(map[string]any{
				"response": map[string]any{
					"order":   Order{Reference: "N001122", Amount: 99999, Currency: "IDR"},
					"payment": map[string]string{"url": "https://sandbox.doku.com/checkout-link-v2/tok123"},
				},
			})
			h := make(http.Header)
			h.Set("Client-Id", merchant)
			h.Set("Request-Id", id)
			h.Set("Response-Timestamp", stamp)
			h.Set("Signature", signTest(secret, merchant, id, "Response-Timestamp", stamp, r.URL.Path, rawResp))
			return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(rawResp))}, nil
		}),
	}
	if _, err := client.Checkout(context.Background(), Order{Reference: "N001122", Amount: 80000, Currency: "IDR"}, "req-2", "https://example.test/return", 15, CheckoutDetails{}); err == nil {
		t.Fatal("expected error for mismatched response amount")
	}
}

func TestSanitizeLineItems(t *testing.T) {
	if got := sanitizeLineItems(80000, nil); got != nil {
		t.Fatalf("expected nil for empty items, got %#v", got)
	}
	// Sum mismatch
	if got := sanitizeLineItems(80000, []LineItem{{Name: "Bulat", Price: 40000, Quantity: 1}}); got != nil {
		t.Fatalf("expected nil for sum mismatch, got %#v", got)
	}
	// Invalid price or quantity or empty name
	for _, bad := range [][]LineItem{
		{{Name: " \n\t ", Price: 80000, Quantity: 1}},
		{{Name: "Bulat", Price: 0, Quantity: 1}},
		{{Name: "Bulat", Price: 8, Quantity: 10000}},
		{{Name: "Bulat", Price: 999999999999, Quantity: 2}},
	} {
		if got := sanitizeLineItems(bad[0].Price*Amount(bad[0].Quantity), bad); got != nil {
			t.Fatalf("expected nil for invalid line item %#v, got %#v", bad, got)
		}
	}
	// Long UTF-8 name truncation stays valid UTF-8 and <= 255 runes
	longName := strings.Repeat("é", 260)
	got := sanitizeLineItems(80000, []LineItem{{ID: "bulat", Name: longName + "\x00", Price: 80000, Quantity: 1}})
	if len(got) != 1 {
		t.Fatalf("expected 1 sanitized item, got %#v", got)
	}
	if !utf8.ValidString(got[0].Name) || utf8.RuneCountInString(got[0].Name) != 255 {
		t.Fatalf("expected 255 valid runes, got %d valid=%v", utf8.RuneCountInString(got[0].Name), utf8.ValidString(got[0].Name))
	}
}

func TestSanitizeCustomer(t *testing.T) {
	if got := sanitizeCustomer(nil); got != nil {
		t.Fatalf("expected nil for nil customer")
	}
	// Only ID and Country without actual buyer info -> omitted completely
	if got := sanitizeCustomer(&Customer{ID: "acct-1", Country: "ID"}); got != nil {
		t.Fatalf("expected nil when only ID/Country set, got %#v", got)
	}
	// Invalid email and invalid phone stripped; customer without email or phone omitted.
	if got := sanitizeCustomer(&Customer{
		ID:      "acct-2",
		Name:    "Dewi\t\x00Pelanggan",
		Email:   "not-an-email",
		Phone:   "abc",
		Address: "Jl. Mawar No. 1",
		Country: "ID",
	}); got != nil {
		t.Fatalf("expected nil when neither email nor phone is valid, got %#v", got)
	}

	// Valid phone with invalid email and country keeps customer with cleaned fields.
	got := sanitizeCustomer(&Customer{
		ID:      "acct-2",
		Name:    "Dewi\t\x00Pelanggan",
		Email:   "not-an-email",
		Phone:   "628123456789",
		Address: "\n  \r\n",
		Country: "IDN", // 3 letters rejected
	})
	if got == nil {
		t.Fatal("expected non-nil customer when phone is valid")
	}
	if got.Name != "Dewi Pelanggan" || got.Email != "" || got.Phone != "628123456789" || got.Address != "" || got.Country != "" {
		t.Fatalf("unexpected sanitized customer: %#v", got)
	}

	// Display-name email rejected; clean UTF-8 truncation on long name/address
	longUTF8 := strings.Repeat("ü", 300)
	got2 := sanitizeCustomer(&Customer{
		Name:    longUTF8,
		Email:   "Budi <budi@example.com>",
		Phone:   "+62 812-3456-7890",
		Address: "Line 1\r\n\r\nLine 2\n" + longUTF8,
		Country: "id",
	})
	if got2 == nil {
		t.Fatal("expected non-nil customer")
	}
	if got2.Email != "" {
		t.Fatalf("expected display-name email to be omitted, got %q", got2.Email)
	}
	if got2.Phone != "6281234567890" || got2.Country != "ID" {
		t.Fatalf("unexpected phone/country: %#v", got2)
	}
	if !utf8.ValidString(got2.Name) || utf8.RuneCountInString(got2.Name) != 70 {
		t.Fatalf("expected 70 valid runes for name, got %d", utf8.RuneCountInString(got2.Name))
	}
	if !utf8.ValidString(got2.Address) || utf8.RuneCountInString(got2.Address) != 255 {
		t.Fatalf("expected 255 valid runes for address, got %d", utf8.RuneCountInString(got2.Address))
	}
}

func TestCheckoutInvalidSignatureStopsRetry(t *testing.T) {
	calls := 0
	client := Client{Merchant: "MCH-test", Secret: "test", Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"invalid_signature","message":"Invalid Header Signature"}}`))}, nil
	})}
	link, err := client.Checkout(context.Background(), Order{"N7", 60000, "IDR"}, "req7", "https://example.test/return", 15,
		CheckoutDetails{Customer: &Customer{Phone: "628123456789"}})
	if calls != 1 || link != "" || err != errInvalidSignature {
		t.Fatalf("calls=%d link=%q error=%v", calls, link, err)
	}
}

func TestCheckoutFallsBackToMinimalPayloadOnHTTP400(t *testing.T) {
	const merchant, secret = "MCH-TEST-1", "SK-TEST-SECRET"
	const checkoutLink = "https://sandbox.doku.com/checkout-link-v2/fallback123"
	order := Order{Reference: "N40011", Amount: 80000, Currency: "IDR"}

	var attempts []map[string]any
	var requestIDs []string
	client := Client{
		Merchant: merchant,
		Secret:   secret,
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rawReq, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
			if r.Header.Get("Signature") != signTest(secret, merchant, id, "Request-Timestamp", stamp, r.URL.Path, rawReq) {
				t.Fatalf("invalid signature on attempt %d", len(attempts)+1)
			}
			var payload map[string]any
			if err := json.Unmarshal(rawReq, &payload); err != nil {
				t.Fatal(err)
			}
			attempts = append(attempts, payload)
			requestIDs = append(requestIDs, id)
			if len(attempts) == 1 {
				return &http.Response{
					StatusCode: http.StatusBadRequest,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"invalid field"}}`)),
				}, nil
			}
			rawResp, _ := json.Marshal(map[string]any{
				"response": map[string]any{
					"order":   order,
					"payment": map[string]string{"url": checkoutLink},
				},
			})
			h := make(http.Header)
			h.Set("Client-Id", merchant)
			h.Set("Request-Id", id)
			h.Set("Response-Timestamp", stamp)
			h.Set("Signature", signTest(secret, merchant, id, "Response-Timestamp", stamp, r.URL.Path, rawResp))
			return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(rawResp))}, nil
		}),
	}

	gotURL, err := client.Checkout(context.Background(), order, "req-400", "https://example.test/return", 15, CheckoutDetails{
		LineItems: []LineItem{{ID: "bulat", Name: "Kerupuk Atom Narita Bulat 1 kg", Price: 80000, Quantity: 1}},
		Customer:  &Customer{ID: "acct-1", Name: "Budi", Phone: "628123456789", Country: "ID"},
	})
	if err != nil {
		t.Fatalf("expected fallback to succeed, got %v", err)
	}
	if gotURL != checkoutLink {
		t.Fatalf("got URL %q, want %q", gotURL, checkoutLink)
	}
	if len(attempts) != 2 {
		t.Fatalf("got %d attempts, want 2", len(attempts))
	}
	if requestIDs[0] != "req-400" || requestIDs[1] != "req-400" {
		t.Fatalf("expected identical Request-Id across retry, got %v", requestIDs)
	}
	if _, ok := attempts[0]["customer"]; !ok {
		t.Fatalf("first attempt should include customer")
	}
	if _, ok := attempts[1]["customer"]; ok {
		t.Fatalf("fallback attempt must omit customer: %#v", attempts[1])
	}
	if _, ok := attempts[1]["order"].(map[string]any)["line_items"]; ok {
		t.Fatalf("fallback attempt must omit line_items: %#v", attempts[1])
	}
}

func TestCheckoutDoesNotRetryOnHTTP500(t *testing.T) {
	calls := 0
	client := Client{
		Merchant: "MCH-TEST-1",
		Secret:   "SK-TEST-SECRET",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			calls++
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader("server error")),
			}, nil
		}),
	}
	_, err := client.Checkout(context.Background(), Order{Reference: "N50011", Amount: 80000, Currency: "IDR"}, "req-500", "https://example.test/return", 15, CheckoutDetails{
		LineItems: []LineItem{{ID: "bulat", Name: "Kerupuk Atom Narita Bulat 1 kg", Price: 80000, Quantity: 1}},
		Customer:  &Customer{ID: "acct-1", Name: "Budi", Phone: "628123456789", Country: "ID"},
	})
	if err == nil {
		t.Fatal("expected error on HTTP 500")
	}
	if calls != 1 {
		t.Fatalf("expected 1 attempt on HTTP 500, got %d", calls)
	}
}
