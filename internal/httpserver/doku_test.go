package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

// This fixture computes signatures independently using the published Non-SNAP
// request-target and digest format. Its merchant and key are disposable.
type dokuFixtureTransport func(*http.Request) (*http.Response, error)

func (f dokuFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func configureDokuCheckoutFixture(t *testing.T) {
	t.Helper()
	t.Setenv("NARITA_DOKU_MODE", "sandbox")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "fixture-merchant")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "fixture-secret")
	t.Setenv("DOKU_SANDBOX_RETURN_ORIGIN", "http://127.0.0.1:8080")
}

func fixtureDokuSign(secret, merchant, id, clock, target string, raw []byte, response bool) string {
	direction := "Request-Timestamp"
	if response {
		direction = "Response-Timestamp"
	}
	input := fmt.Sprintf("Client-Id:%s\nRequest-Id:%s\n%s:%s\nRequest-Target:%s", merchant, id, direction, clock, target)
	if raw != nil {
		digest := sha256.Sum256(raw)
		input += "\nDigest:" + base64.StdEncoding.EncodeToString(digest[:])
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(input))
	return "HMACSHA256=" + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestDokuSandboxWorkedExample(t *testing.T) { testDokuWorkedExample(t, false) }
func TestDokuProductionOffline(t *testing.T)    { testDokuWorkedExample(t, true) }

func testDokuWorkedExample(t *testing.T, production bool) {
	s := fixtureStore(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	unix := time.Now().Unix()
	example := time.Date(2025, 8, 18, 10, 0, 0, 0, time.FixedZone("WIB", 7*3600))
	exec(`INSERT INTO accounts(id,phone,role) VALUES(1,'62811111111','customer'),(2,'62822222222','staff'),(3,'62833333333','customer');
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','fixture-owner',3);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(1,1,'pickup','counter','requested',3,300000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=1;
		UPDATE bon_pickups SET state='collected' WHERE id=1;
		INSERT INTO bon_lines VALUES(1,'bulat',3,100000);
		UPDATE online_stock SET kg=10 WHERE variant='bulat';
		UPDATE online_stock SET kg=0 WHERE variant='panjang';`)
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES
		(1,1,'pickup','',80000,0,80000,1,?,?,'main'),
		(2,1,'pickup','',80000,0,80000,1,?,?,'late')`, unix, unix+600, unix, unix+600)
	exec("INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',1,80000),(2,'panjang',1,80000)")
	exec("UPDATE buku_bon_handover SET happened_at=?,known_by=? WHERE pickup_id=1", example.Add(-24*time.Hour).Unix(), example.Add(-24*time.Hour).Unix())
	secret, err := doku.NewReference()
	if err != nil {
		t.Fatal(err)
	}
	const merchant = "fixture-merchant"
	link := "https://staging.doku.com/checkout-link-v2/fixture"
	apiHost := "api-sandbox.doku.com"
	if production {
		link = "https://checkout.doku.com/checkout-link-v2/fixture"
		apiHost = "api.doku.com"
	}
	var creations, statusChecks int
	type attempt struct {
		doku.Order
		id string
	}
	attempts := map[string]attempt{}
	var doubleClick func()
	var wrongStatusInvoice bool
	p := &dokuPayments{store: s, origin: "https://fixture.example.test", ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	orderAttempt := func(orderID int64) attempt {
		t.Helper()
		var ref, reqID string
		if err := s.QueryRow("SELECT reference,request_id FROM doku_attempts WHERE order_id=?", orderID).Scan(&ref, &reqID); err != nil {
			t.Fatal(err)
		}
		key := fmt.Sprintf("%s/orders/%d/terima-kasih/%s", p.origin, orderID, dokuReturnToken(secret, orderID, ref, reqID))
		a, ok := attempts[key]
		if !ok {
			t.Fatalf("missing DOKU attempt for order %d return URL %s", orderID, key)
		}
		return a
	}
	p.client.Production = production
	p.client.Transport = dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != apiHost || r.URL.Scheme != "https" {
			t.Fatal("unexpected provider endpoint")
		}
		id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
		var raw, signed []byte
		switch r.Method {
		case "POST":
			if r.URL.Path != "/checkout/v1/payment" {
				t.Fatal(r.URL.Path)
			}
			input, _ := io.ReadAll(r.Body)
			if r.Header.Get("Signature") != fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, input, false) {
				t.Fatal("invalid Checkout request signature")
			}
			var req struct {
				Order struct {
					doku.Order
					Return       string `json:"callback_url"`
					ResultReturn string `json:"callback_url_result"`
					AutoRedirect *bool  `json:"auto_redirect"`
				} `json:"order"`
			}
			if err := json.Unmarshal(input, &req); err != nil {
				t.Fatal(err)
			}
			if req.Order.AutoRedirect == nil || *req.Order.AutoRedirect || req.Order.ResultReturn != req.Order.Return {
				t.Fatal("Checkout must keep the hosted result and return to the same Narita payment")
			}
			// The provider must be able to see the committed claim before it replies.
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			var claimed int
			if err := s.QueryRowContext(ctx, "SELECT COUNT(*) FROM doku_attempts WHERE reference=? AND request_id=? AND creating_at IS NOT NULL AND checkout_url=''", req.Order.Reference, id).Scan(&claimed); err != nil || claimed != 1 {
				t.Fatalf("provider saw %d committed claims: %v", claimed, err)
			}
			if doubleClick != nil {
				click := doubleClick
				doubleClick = nil
				click()
			}
			attempts[req.Order.Return] = attempt{req.Order.Order, id}
			creations++
			raw, _ = json.Marshal(map[string]any{"response": map[string]any{"order": req.Order.Order, "payment": map[string]string{"url": link}}})
			signed = raw
		case "GET":
			statusChecks++
			if r.Header.Get("Signature") != fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, nil, false) {
				t.Fatal("invalid status signature")
			}
			ref, ok := strings.CutPrefix(r.URL.Path, "/orders/v1/status/")
			var receipt attempt
			for _, a := range attempts {
				if a.Reference == ref {
					receipt = a
				}
			}
			if !ok || receipt.Reference == "" {
				t.Fatal(r.URL.Path)
			}
			if wrongStatusInvoice {
				receipt = orderAttempt(2)
			}
			raw = dokuTestEvent(receipt.Reference, receipt.id, "SUCCESS", "", int64(receipt.Amount), "", "VIRTUAL_ACCOUNT_DOKU", example)
		default:
			t.Fatal(r.Method)
		}
		h := make(http.Header)
		h.Set("Client-Id", merchant)
		h.Set("Request-Id", id)
		h.Set("Response-Timestamp", stamp)
		h.Set("Signature", fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, signed, true))
		return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	})
	handler, err := serverWithDoku(s, nil, "", p)
	if err != nil {
		t.Fatal(err)
	}
	browser := func(id int64) *authBrowser {
		cookie, err := doku.NewReference()
		if err != nil {
			t.Fatal(err)
		}
		cookie += cookie + cookie[:8]
		exec("INSERT INTO sessions VALUES(?,?,?)", hash(cookie), id, unix+3600)
		if id == 3 {
			exec("INSERT INTO managed_access_sessions VALUES(?,?)", hash(cookie), unix)
		}
		return &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{sessionCookie: {Name: sessionCookie, Value: cookie}}}
	}
	customer, staff, owner := browser(1), browser(2), browser(3)
	check := func(b *authBrowser, method, path string, form url.Values, code int, want string) *httptest.ResponseRecorder {
		t.Helper()
		r := b.request(method, path, form)
		accessCode(t, r, code, want)
		return r
	}
	number := func(want int64, q string, args ...any) {
		t.Helper()
		var n int64
		if err := s.QueryRow(q, args...).Scan(&n); err != nil || n != want {
			t.Fatalf("persisted %s = %d, want %d, %v", q, n, want, err)
		}
	}
	status := func(id int64, want string) {
		t.Helper()
		var got string
		if err := s.QueryRow("SELECT status FROM orders WHERE id=?", id).Scan(&got); err != nil || got != want {
			t.Fatalf("order %d: %s, want %s (%v)", id, got, want, err)
		}
	}
	check(customer, "GET", "/bon/1", nil, 200, `method="post" action="/bon/1/bayar" target="_top" hx-boost="false"`)
	doubleClick = func() { check(customer, "POST", "/orders/1/pay", nil, 409, "") }
	for _, path := range []string{"/orders/1/pay", "/orders/1/pay", "/bon/1/bayar", "/bon/1/bayar", "/orders/2/pay"} {
		res := check(customer, "POST", path, url.Values{"amount": {"100000"}}, 303, "")
		if res.Header().Get("Location") != link {
			t.Fatal("checkout redirect did not match the selected environment")
		}
	}
	if creations != 3 {
		t.Fatalf("created %d links", creations)
	}
	order, bon, late := orderAttempt(1), attempts[p.origin+"/bon/1"], orderAttempt(2)
	if order.Amount != 80000 || bon.Amount != 100000 || late.Amount != 80000 || order.Currency != "IDR" {
		t.Fatal("incorrect immutable checkout amounts")
	}
	check(customer, "GET", "/orders/1?status=SUCCESS", nil, 200, "Menunggu pembayaran")
	status(1, "pending")
	notify := func(a attempt, id, merchantID, state, typ, currency string, amount int64, at time.Time, bad bool) {
		t.Helper()
		channel := "VIRTUAL_ACCOUNT_DOKU"
		if a.Reference == late.Reference {
			channel = "CREDIT_CARD"
		}
		body := dokuTestEvent(a.Reference, a.id, state, typ, amount, currency, channel, at)
		req := httptest.NewRequest("POST", testOrigin+doku.NotificationPath, bytes.NewReader(body))
		req.Header.Set("Client-Id", merchantID)
		req.Header.Set("Request-Id", id)
		req.Header.Set("Request-Timestamp", at.UTC().Format(time.RFC3339))
		signature := fixtureDokuSign(secret, merchantID, id, at.UTC().Format(time.RFC3339), doku.NotificationPath, body, false)
		if bad {
			signature += "bad"
		}
		req.Header.Set("Signature", signature)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		want := 200
		if bad || merchantID != merchant {
			want = 401
		}
		accessCode(t, rec, want, "")
	}
	notify(order, "bad-signature", merchant, "SUCCESS", "", "IDR", 80000, example, true)
	notify(order, "wrong-merchant", "second-merchant", "SUCCESS", "", "IDR", 80000, example, false)
	notify(order, "amount-mismatch", merchant, "SUCCESS", "", "IDR", 80001, example, false)
	notify(order, "currency-mismatch", merchant, "SUCCESS", "", "USD", 80000, example, false)
	notify(attempt{doku.Order{Reference: order.Reference}, "wrong-ref"}, "reference-mismatch", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(attempt{doku.Order{Reference: "missing-invoice"}, "not-found"}, "unmatched", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	status(1, "pending")
	number(300000, "SELECT due FROM bon_balances WHERE id=1")
	check(owner, "POST", "/admin/bon/1/cicilan", url.Values{"channel": {"cash"}, "amount": {"210000"}, "key": {"cash-conflict"}}, 409, "")
	check(customer, "GET", "/admin/buku/doku", nil, 403, "")
	check(owner, "GET", "/admin/buku/doku", nil, 404, "")
	exec("UPDATE doku_attempts SET created_at=?", unix-61)
	wrongStatusInvoice = true
	if err := p.recheck(context.Background(), order.Reference); err == nil {
		t.Fatal("expected recheck error for mismatched status invoice")
	}
	status(1, "pending")
	status(2, "pending")
	number(0, "SELECT COUNT(*) FROM doku_activity")
	wrongStatusInvoice = false
	exec("UPDATE doku_attempts SET checked_at=NULL WHERE reference=?", order.Reference)
	if err := p.recheck(context.Background(), order.Reference); err != nil {
		t.Fatalf("recheck order: %v", err)
	}
	status(1, "paid")
	// Checkout has returned a signed IDR link. It cannot prove the currency
	// of this currency-less notification, even when the latter is replayed.
	notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
	notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
	number(300000, "SELECT due FROM bon_balances WHERE id=1")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE outcome='currency_unconfirmed'")
	check(staff, "POST", "/bon/1/periksa", nil, 404, "")
	check(owner, "POST", "/bon/1/periksa", nil, 303, "")
	notify(order, "order-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(bon, "bon-confirmed", merchant, "SUCCESS", "", "IDR", 100000, example, false)
	notify(bon, "old-failed", merchant, "FAILED", "", "IDR", 100000, example.Add(-time.Minute), false)
	notify(order, "delayed-pending", merchant, "PENDING", "", "IDR", 80000, example.Add(-time.Minute), false)
	number(200000, "SELECT due FROM bon_balances WHERE id=1")
	number(1, "SELECT COUNT(*) FROM bon_receipts WHERE pickup_id=1 AND channel='doku'")
	number(1, "SELECT COUNT(*) FROM moro_paid_weights WHERE order_id=1")
	number(1, "SELECT COUNT(*) FROM order_alerts WHERE order_id=1 AND kind='paid'")
	number(10, "SELECT kg FROM online_stock WHERE variant='bulat'")
	check(customer, "GET", "/bon/1", nil, 200, "Rp 200.000")
	check(owner, "GET", "/admin/orders", nil, 200, order.Reference)

	if production {
		page := check(customer, "GET", "/orders/1", nil, 200, "Lunas")
		if strings.Contains(page.Body.String(), "DOKU Sandbox") {
			t.Fatal("production receipt labeled Sandbox")
		}
		if _, err := serverWithDoku(s, nil, "", &dokuPayments{store: s}); err == nil {
			t.Fatal("accepted sandbox on a production database")
		}
		return
	}

	// Replay notifications to confirm idempotency.
	notify(order, "order-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(bon, "bon-confirmed", merchant, "SUCCESS", "", "IDR", 100000, example, false)
	number(2, "SELECT COUNT(*) FROM doku_activity")
	number(1, "SELECT COUNT(*) FROM bon_receipts")
	number(200000, "SELECT due FROM bon_balances WHERE id=1")
	number(10, "SELECT kg FROM online_stock WHERE variant='bulat'")

	exec("UPDATE orders SET expires_at=? WHERE id=2", unix-1)
	if err = s.ExpireOrders(context.Background(), unix); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE online_stock SET kg=0 WHERE variant='panjang'")
	status(2, "expired")
	notify(late, "late-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(late, "late-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	status(2, "late_paid")
	number(0, "SELECT kg FROM online_stock WHERE variant='panjang'")

	// The same request ID now carries a valid payment for a different order.
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(3,1,'pickup','',80000,0,80000,1,?,?,'refund-payout-offset')`, unix, unix+600)
	exec("INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(3,'bulat',1,80000); UPDATE online_stock SET kg=kg-1 WHERE variant='bulat'")
	check(customer, "POST", "/orders/3/pay", nil, 303, "")
	offset := orderAttempt(3)
	notify(offset, "late-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(offset, "late-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	status(2, "late_paid")
	status(3, "pending")
	number(1, "SELECT COUNT(*) FROM doku_attempts WHERE reference=? AND state='paid'", late.Reference)
	number(1, "SELECT COUNT(*) FROM doku_attempts WHERE reference=? AND state='pending'", offset.Reference)
	number(1, "SELECT COUNT(*) FROM doku_activity WHERE reference=? AND kind='payment' AND provider_reference=? AND amount=80000", late.Reference, late.id)
	number(0, "SELECT COUNT(*) FROM doku_activity WHERE reference=?", offset.Reference)
	number(0, "SELECT COUNT(*) FROM order_alerts WHERE order_id=3 AND kind='paid'")
	number(9, "SELECT kg FROM online_stock WHERE variant='bulat'")
	number(0, "SELECT kg FROM online_stock WHERE variant='panjang'")
	number(2, "SELECT COUNT(*) FROM doku_events WHERE source='notification' AND request_id='late-success'")
	number(1, `SELECT COUNT(*) FROM doku_events original JOIN doku_events conflicting
		ON conflicting.source=original.source AND conflicting.request_id=original.request_id
		WHERE original.source='notification' AND original.request_id='late-success'
		  AND original.digest<>conflicting.digest AND original.reference=? AND conflicting.reference=original.reference
		  AND original.outcome='verified' AND original.provider_reference=?
		  AND conflicting.outcome='request_conflict' AND conflicting.provider_reference=?`, late.Reference, late.id, offset.id)

	refund := attempt{late.Order, "fixture-full-refund"}
	refundTime := example.Add(time.Hour)
	refundSum := sha256.Sum256(dokuTestEvent(late.Reference, refund.id, "REFUNDED", "FULL_REFUND", 80000, "IDR", "CREDIT_CARD", refundTime))
	refundDigest := hex.EncodeToString(refundSum[:])
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, refundTime, false)
	status(2, "late_paid")
	number(0, "SELECT COUNT(*) FROM doku_activity WHERE kind='refund'")
	var refundEventID int64
	if err := s.QueryRow(`SELECT id FROM doku_events WHERE source='notification' AND request_id='late-refund'
		AND digest=? AND reference=? AND outcome='refund_unconfirmed'`, refundDigest, late.Reference).Scan(&refundEventID); err != nil {
		t.Fatalf("read unconfirmed refund event: %v", err)
	}
	check(customer, "POST", "/orders/2/resolution", url.Values{"action": {"refund"}}, 303, "")
	check(customer, "GET", "/orders/2", nil, 200, "Tunggu konfirmasi dari Narita")
	resPage := check(owner, "GET", "/orders/2/resolution", nil, 200, "Check refund with DOKU")
	if !strings.Contains(resPage.Body.String(), "Submit a full refund for this transaction through the eligible") ||
		strings.Contains(resPage.Body.String(), "Ajukan pengembalian penuh") {
		t.Fatalf("staff resolution page leaked Indonesian refund instructions: %s", resPage.Body.String())
	}
	beforeRefundCheck := statusChecks
	check(owner, "POST", "/orders/2/resolution", url.Values{"action": {"reconcile"}}, 303, "")
	if statusChecks != beforeRefundCheck+1 {
		t.Fatal("DOKU refund check did not query the provider")
	}
	status(2, "late_paid")
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, refundTime, false)
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, refundTime, false)
	status(2, "refunded")
	check(customer, "GET", "/orders/2", nil, 200, "Pengembalian dana tercatat")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE source='notification' AND request_id='late-refund'")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE id=? AND digest=? AND outcome='verified'", refundEventID, refundDigest)
	number(1, "SELECT COUNT(*) FROM doku_activity WHERE kind='refund' AND reference=? AND provider_reference=? AND amount=80000", late.Reference, refund.id)
	number(1, "SELECT COUNT(*) FROM doku_attempts WHERE reference=? AND state='refunded'", late.Reference)
	number(1, "SELECT COUNT(*) FROM payment_resolutions WHERE order_id=2 AND choice='refund' AND refund_state='SUCCEEDED' AND provider_reference=?", refund.id)

	exec(`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(2,1,'staff-methods','counter','requested',1,80000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(2,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=2;
		UPDATE bon_pickups SET state='collected' WHERE id=2`)
	check(owner, "POST", "/admin/bon/2/cicilan", url.Values{"channel": {"cash"}, "amount": {"20000"}, "key": {"fixture-cash"}}, 303, "")
	check(owner, "POST", "/admin/bon/2/cicilan", url.Values{"channel": {"transfer"}, "amount": {"30000"}, "key": {"fixture-transfer"}}, 303, "")
	number(30000, "SELECT due FROM bon_balances WHERE id=2")
	number(2, "SELECT COUNT(DISTINCT channel) FROM bon_receipts WHERE pickup_id=2 AND channel IN ('cash','transfer')")

	t.Log("worked example: Bon due 200000; order 1 paid; order 2 late-paid and refunded; late order did not allocate stock.")
}

func dokuTestEvent(invoice, original, status, typ string, amount int64, currency, channel string, when time.Time) []byte {
	order := map[string]any{"invoice_number": invoice, "amount": amount}
	if currency != "" {
		order["currency"] = currency
	}
	raw, _ := json.Marshal(map[string]any{"order": order, "service": map[string]string{"id": "VIRTUAL_ACCOUNT"}, "channel": map[string]string{"id": channel},
		"transaction": map[string]string{"original_request_id": original, "status": status, "type": typ, "date": when.UTC().Format(time.RFC3339)}})
	return raw
}

func TestDokuRejectsIncompleteAndMixedConfiguration(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "production")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("production mode accepted without credentials and callbacks")
	}
	t.Setenv("NARITA_DOKU_MODE", "sandbox")
	t.Setenv("DOKU_API_BASE_URL", "https://api.doku.com")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("production endpoint accepted")
	}
	for _, raw := range []string{"https://checkout.doku.com/checkout-link-v2/pay", "https://sandbox.doku.com.evil.test/checkout-link-v2/pay",
		"https://sandbox.doku.com@evil.test/checkout-link-v2/pay", "https://sandbox.doku.com/other/pay"} {
		if (doku.Client{}).CheckoutURL(raw) {
			t.Errorf("unsafe Checkout URL accepted: %s", raw)
		}
	}
	t.Setenv("DOKU_API_BASE_URL", "")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "")
	t.Setenv("DOKU_SANDBOX_RETURN_ORIGIN", "")
	p, err := configuredDoku(nil)
	if err != nil || p.ready || p.client.Configured() {
		t.Fatalf("preview without credentials did not fail closed: %v", err)
	}
}

func TestPrivateSandboxStatusOnly(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "sandbox")
	t.Setenv("DOKU_API_BASE_URL", "")
	t.Setenv("DOKU_SANDBOX_CALLBACK_READY", "")
	t.Setenv("DOKU_SANDBOX_PRIVATE_INQUIRY", "")
	t.Setenv("DOKU_SANDBOX_CLIENT_ID", "fixture")
	t.Setenv("DOKU_SANDBOX_SECRET_KEY", "fixture")
	t.Setenv("DOKU_SANDBOX_RETURN_ORIGIN", "http://127.0.0.1:18088")
	p, err := configuredDoku(nil)
	if err != nil || !p.ready {
		t.Fatal("loopback status-only rehearsal unavailable", err)
	}
	t.Setenv("DOKU_SANDBOX_RETURN_ORIGIN", "https://merchant.example.test")
	p, err = configuredDoku(nil)
	if err != nil || p.ready {
		t.Fatal("HTTPS checkout enabled without a payment confirmation path", err)
	}
	t.Setenv("DOKU_SANDBOX_PRIVATE_INQUIRY", "true")
	p, err = configuredDoku(nil)
	if err != nil || !p.ready {
		t.Fatal("private HTTPS status-only checkout unavailable", err)
	}
	mux := http.NewServeMux()
	p.register(mux, nil)
	r := httptest.NewRecorder()
	mux.ServeHTTP(r, httptest.NewRequest("POST", "/webhooks/doku", nil))
	if r.Code != http.StatusNotFound {
		t.Fatalf("private inquiry registered a notification handler: HTTP %d", r.Code)
	}
	t.Setenv("DOKU_SANDBOX_CALLBACK_READY", "true")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("allowed conflicting private inquiry and callback settings")
	}
	t.Setenv("DOKU_SANDBOX_CALLBACK_READY", "")
	t.Setenv("DOKU_SANDBOX_RETURN_ORIGIN", "http://merchant.example.test")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("accepted insecure external return origin")
	}
}

func TestDokuProductionSettingsAndLinks(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "production")
	t.Setenv("DOKU_PRODUCTION_CLIENT_ID", "offline-merchant")
	t.Setenv("DOKU_PRODUCTION_SECRET_KEY", "offline-secret")
	t.Setenv("NARITA_PUBLIC_URL", "https://merchant.example.test")
	t.Setenv("DOKU_PRODUCTION_CALLBACK_READY", "true")
	p, err := configuredDoku(nil)
	if err != nil || !p.ready || !p.client.Production || p.privateInquiry {
		t.Fatalf("production configuration: %v", err)
	}
	for _, tc := range []struct{ key, value string }{
		{"NARITA_PUBLIC_URL", "https://127.0.0.1"}, {"NARITA_PUBLIC_URL", "http://merchant.example.test"},
		{"DOKU_PRODUCTION_CLIENT_ID", ""}, {"DOKU_PRODUCTION_CALLBACK_READY", "false"},
		{"DOKU_SANDBOX_CLIENT_ID", "sandbox-merchant"}, {"DOKU_API_BASE_URL", "https://api-sandbox.doku.com"},
	} {
		t.Run(tc.key+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := configuredDoku(nil); err == nil {
				t.Fatal("invalid production configuration accepted")
			}
		})
	}
	for _, link := range []string{"https://sandbox.doku.com/checkout-link-v2/abc", "https://staging.doku.com/checkout-link-v2/abc", "https://jokul.doku.com.example.test/checkout/link/abc", "https://jokul.doku.com/checkout/link/../other", "https://jokul.doku.com/checkout/link/abc?next=elsewhere", "https://jokul.doku.com:8443/checkout/link/abc", "https://jokul.doku.com/checkout/link/%2fabc"} {
		if p.client.CheckoutURL(link) {
			t.Errorf("accepted unexpected production link %q", link)
		}
	}
	for _, link := range []string{"https://jokul.doku.com/checkout/link/fixture", "https://checkout.doku.com/checkout-link-v2/fixture"} {
		if !p.client.CheckoutURL(link) || (doku.Client{}).CheckoutURL(link) {
			t.Errorf("expected production-only checkout link %q", link)
		}
	}
	for _, link := range []string{"https://checkout.doku.com/checkout/link/abc", "https://checkout.doku.com.example.test/checkout-link-v2/abc", "https://checkout.doku.com/checkout-link-v2/abc?next=elsewhere"} {
		if p.client.CheckoutURL(link) {
			t.Errorf("accepted unexpected checkout link %q", link)
		}
	}
}

func TestOrderStatusAndDokuErrorUX(t *testing.T) {
	s := fixtureStore(t)
	unix := time.Now().Unix()
	if _, err := s.Exec(`
		INSERT INTO accounts(id,phone,role) VALUES(1,'62811111111','customer'),(2,'62822222222','customer'),(3,'62833333333','customer');
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','fixture-owner',3);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(1,1,'pickup','counter','requested',2,160000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=1;
		UPDATE bon_pickups SET state='collected' WHERE id=1;
		INSERT INTO bon_lines VALUES(1,'bulat',2,80000);
	`); err != nil {
		t.Fatal(err)
	}
	guestToken, err := token()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(`INSERT INTO orders(id,account_id,guest_browser_hash,guest_name,contact_phone,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
		(1,1,NULL,NULL,NULL,'pickup','',80000,0,80000,1,?,?,'signed-pending','pending','online'),
		(2,NULL,?,'Tamu Narita','628111111111','pickup','',80000,0,80000,1,?,?,'guest-pickup','pickup_unpaid','at_pickup')`, unix, unix+600, hash(guestToken), unix, unix+600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Exec(`INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',1,80000),(2,'bulat',1,80000)`); err != nil {
		t.Fatal(err)
	}
	p := &dokuPayments{
		store:  s,
		origin: "https://fixture.example.test",
		ready:  true,
		client: doku.Client{
			Merchant: "fixture-merchant",
			Secret:   "fixture-secret",
			Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"error":{"code":"invalid_signature","message":"provider-only"}}`))}, nil
			}),
		},
	}
	handler, err := serverWithDoku(s, nil, "", p)
	if err != nil {
		t.Fatal(err)
	}
	newBrowser := func(id int64) *authBrowser {
		b := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
		if id > 0 {
			cookie, err := token()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(cookie), id, unix+3600); err != nil {
				t.Fatal(err)
			}
			b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: cookie}
		}
		return b
	}
	reqHTML := func(b *authBrowser, method, path string, form url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, testOrigin+path, strings.NewReader(form.Encode()))
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		for _, cookie := range b.cookies {
			req.AddCookie(cookie)
		}
		if method == http.MethodPost {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", testOrigin)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	anon := newBrowser(0)
	customer := newBrowser(1)
	emptyCustomer := newBrowser(2)
	guest := newBrowser(0)
	guest.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guestToken}

	// Unauthenticated GET /orders/{id} redirects to /masuk?next=...
	expectRedirect(t, anon.request(http.MethodGet, "/orders/1", nil), "/masuk?next=%2Forders%2F1")
	expectRedirect(t, anon.request(http.MethodGet, "/orders/1?pembayaran=gagal", nil), "/masuk?next=%2Forders%2F1%3Fpembayaran%3Dgagal")

	// Guest order page UX, header section, status badge, actions, and footer.
	guestOrder := guest.request(http.MethodGet, "/orders/2", nil)
	accessCode(t, guestOrder, http.StatusOK, `<a class="checkout-home-link" href="/">‹ Kembali ke toko</a><p>Pesanan tamu</p>`)
	guestBody := guestOrder.Body.String()
	for _, want := range []string{
		`href="/pesan" aria-current="location">Pesan</a>`,
		`href="/masuk?next=%2Forders%2F2">Masuk</a>`,
		`<span class="badge" data-status="pickup_unpaid">`,
		`<strong>Bayar saat ambil</strong>`,
		`<div class="order-actions">`,
		`href="/#produk">Belanja lagi</a>`,
		`<footer class="design">`,
		`href="/policies/contact-information"`,
	} {
		if !strings.Contains(guestBody, want) {
			t.Errorf("guest /orders/2 missing %q", want)
		}
	}
	for _, unwanted := range []string{"5 dari 5 · Pembayaran", `aria-current="location">Masuk</a>`} {
		if strings.Contains(guestBody, unwanted) {
			t.Errorf("guest /orders/2 unexpectedly contained %q", unwanted)
		}
	}

	// Signed-in order list empty vs populated states.
	emptyList := emptyCustomer.request(http.MethodGet, "/orders", nil)
	accessCode(t, emptyList, http.StatusOK, `<strong>Belum ada pesanan.</strong>`)
	accessCode(t, emptyList, http.StatusOK, `<footer class="dashboard-footer">`)
	populatedList := customer.request(http.MethodGet, "/orders", nil)
	accessCode(t, populatedList, http.StatusOK, `<span class="desk-pill du-badge" data-status="pending">`)
	accessCode(t, populatedList, http.StatusOK, `<footer class="dashboard-footer">`)
	if strings.Contains(populatedList.Body.String(), "Belum ada pesanan.") || strings.Contains(populatedList.Body.String(), "Pesan produk") {
		t.Fatalf("populated /orders rendered empty state or retired copy")
	}

	// Missing order POST /orders/999/pay returns Indonesian 404 without Bon wording.
	missingPay := customer.request(http.MethodPost, "/orders/999/pay", nil)
	accessCode(t, missingPay, http.StatusNotFound, "Halaman tidak ditemukan.")
	if strings.Contains(missingPay.Body.String(), "Bon") {
		t.Fatalf("missing order payment leaked Bon wording: %s", missingPay.Body.String())
	}

	// Order DOKU Checkout failure (HTML vs non-HTML) and 60s pending retry.
	expectRedirect(t, reqHTML(customer, http.MethodPost, "/orders/1/pay", nil), "/orders/1?pembayaran=gagal")
	failedOrder := customer.request(http.MethodGet, "/orders/1?pembayaran=gagal", nil)
	accessCode(t, failedOrder, http.StatusOK, dokuLinkFailure)
	if strings.Contains(failedOrder.Body.String(), "provider-only") || strings.Contains(failedOrder.Body.String(), "invalid_signature") {
		t.Fatal("provider rejection leaked to shopper")
	}
	var pending bool
	if err := s.QueryRow(`SELECT o.status='pending' AND a.state='pending' AND a.checkout_url=''
		FROM orders o JOIN doku_attempts a ON a.order_id=o.id WHERE o.id=1`).Scan(&pending); err != nil || !pending {
		t.Fatalf("expected unpaid order without link, pending=%v err=%v", pending, err)
	}
	accessCode(t, failedOrder, http.StatusOK, `<a class="checkout-home-link" href="/orders">‹ Semua pesanan saya</a>`)
	if strings.Contains(failedOrder.Body.String(), "Waktu pembayaran") || strings.Contains(failedOrder.Body.String(), "Belum diketahui") {
		t.Fatalf("pending order payment details should not display unknown payment time")
	}
	expectRedirect(t, reqHTML(customer, http.MethodPost, "/orders/1/pay", nil), "/orders/1?pembayaran=menunggu")
	accessCode(t, customer.request(http.MethodGet, "/orders/1?pembayaran=menunggu", nil), http.StatusOK, dokuPaymentPending)
	accessCode(t, customer.request(http.MethodPost, "/orders/1/pay", nil), http.StatusConflict, "")

	// Bon DOKU Checkout failure (HTML vs non-HTML) and 60s pending retry.
	bonForm := url.Values{"amount": {"80000"}}
	expectRedirect(t, reqHTML(customer, http.MethodPost, "/bon/1/bayar", bonForm), "/bon/1?pembayaran=gagal")
	accessCode(t, customer.request(http.MethodGet, "/bon/1?pembayaran=gagal", nil), http.StatusOK, `<p role="alert">`+dokuBonLinkFailure+`</p>`)
	expectRedirect(t, reqHTML(customer, http.MethodPost, "/bon/1/bayar", bonForm), "/bon/1?pembayaran=menunggu")
	accessCode(t, customer.request(http.MethodGet, "/bon/1?pembayaran=menunggu", nil), http.StatusOK, `<p role="alert">`+dokuPaymentPending+`</p>`)
	accessCode(t, customer.request(http.MethodPost, "/bon/1/bayar", bonForm), http.StatusConflict, "")
	if _, err := s.Exec("UPDATE doku_attempts SET creating_at=? WHERE pickup_id=1", unix-120); err != nil {
		t.Fatal(err)
	}
	accessCode(t, customer.request(http.MethodPost, "/bon/1/bayar", bonForm), http.StatusBadGateway, dokuBonLinkFailure)
}

func TestDokuCallbackThankYouAndStatusCheck(t *testing.T) {
	s := fixtureStore(t)
	unix := time.Now().Unix()
	guestToken, err := token()
	if err != nil {
		t.Fatal(err)
	}
	const secretAddress = "Jalan Rahasia Pelanggan No. 88 Batam"
	const secretPhone = "6281199887766"
	for _, stmt := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO accounts(id,phone,role,customer_name) VALUES(1,'62811111111','customer','Budi'),(2,'62822222222','customer','Siti')`, nil},
		{`INSERT INTO orders(id,account_id,guest_browser_hash,guest_name,contact_phone,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
			(1,1,NULL,NULL,?,'batam',?,1600000,40000,1640000,20,?,?,'acct-order','pending','online'),
			(2,NULL,?,'Tamu Rahasia',?,'pickup','',80000,0,80000,1,?,?,'guest-order','pending','online')`,
			[]any{secretPhone, secretAddress, unix, unix + 900, hash(guestToken), secretPhone, unix, unix + 900}},
		{`INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',20,80000),(2,'bulat',1,80000)`, nil},
	} {
		if _, err := s.Exec(stmt.q, stmt.args...); err != nil {
			t.Fatal(err)
		}
	}
	const merchant, secret = "fixture-merchant", "fixture-return-secret"
	const payURL = "https://sandbox.doku.com/checkout-link-v2/return-fixture"
	var statusCalls int
	var statusMode string
	dokuStatusClock := time.Now().UTC()
	p := &dokuPayments{
		store:  s,
		origin: testOrigin,
		ready:  true,
		client: doku.Client{
			Merchant: merchant,
			Secret:   secret,
			Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
				id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
				var raw, signed []byte
				switch r.Method {
				case http.MethodPost:
					var req struct {
						Order struct {
							doku.Order
							Return string `json:"callback_url"`
							Result string `json:"callback_url_result"`
						} `json:"order"`
					}
					input, _ := io.ReadAll(r.Body)
					if err := json.Unmarshal(input, &req); err != nil {
						t.Fatal(err)
					}
					raw, _ = json.Marshal(map[string]any{"response": map[string]any{"order": req.Order.Order, "payment": map[string]string{"url": payURL}}})
					signed = raw
				case http.MethodGet:
					statusCalls++
					if statusMode == "error" {
						return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("bad gateway"))}, nil
					}
					ref := strings.TrimPrefix(r.URL.Path, "/orders/v1/status/")
					var reqID string
					var amt int64
					if err := s.QueryRow("SELECT request_id, amount FROM doku_attempts WHERE reference=?", ref).Scan(&reqID, &amt); err != nil {
						t.Fatal(err)
					}
					txState := "PENDING"
					if statusMode == "success" {
						txState = "SUCCESS"
					}
					raw = dokuTestEvent(ref, reqID, txState, "", amt, "IDR", "VIRTUAL_ACCOUNT_DOKU", dokuStatusClock)
				default:
					t.Fatal(r.Method)
				}
				h := make(http.Header)
				h.Set("Client-Id", merchant)
				h.Set("Request-Id", id)
				h.Set("Response-Timestamp", stamp)
				h.Set("Signature", fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, signed, true))
				return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			}),
		},
	}
	handler, err := serverWithDoku(s, nil, "", p)
	if err != nil {
		t.Fatal(err)
	}
	makeBrowser := func(accountID int64, guest string) *authBrowser {
		b := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
		if accountID > 0 {
			cookie, err := token()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(cookie), accountID, unix+3600); err != nil {
				t.Fatal(err)
			}
			b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: cookie}
		}
		if guest != "" {
			b.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guest}
		}
		return b
	}
	anon := makeBrowser(0, "")
	owner := makeBrowser(1, "")
	other := makeBrowser(2, "")
	guest := makeBrowser(0, guestToken)

	expectRedirect(t, owner.request(http.MethodPost, "/orders/1/pay", nil), payURL)
	expectRedirect(t, guest.request(http.MethodPost, "/orders/2/pay", nil), payURL)

	var ref1, req1, ref2, req2 string
	if err := s.QueryRow("SELECT reference, request_id FROM doku_attempts WHERE order_id=1").Scan(&ref1, &req1); err != nil {
		t.Fatal(err)
	}
	if err := s.QueryRow("SELECT reference, request_id FROM doku_attempts WHERE order_id=2").Scan(&ref2, &req2); err != nil {
		t.Fatal(err)
	}
	tok1 := dokuReturnToken(secret, 1, ref1, req1)
	tok2 := dokuReturnToken(secret, 2, ref2, req2)
	return1 := fmt.Sprintf("/orders/1/terima-kasih/%s", tok1)
	return2 := fmt.Sprintf("/orders/2/terima-kasih/%s", tok2)

	// Invalid, tampered, and mismatched tokens return 404 (never /masuk redirect).
	for _, badPath := range []string{
		fmt.Sprintf("/orders/1/terima-kasih/%s", tok2),
		fmt.Sprintf("/orders/1/terima-kasih/%s", strings.Repeat("a", 32)),
		"/orders/1/terima-kasih/short",
		fmt.Sprintf("/orders/99/terima-kasih/%s", tok1),
	} {
		accessCode(t, anon.request(http.MethodGet, badPath, nil), http.StatusNotFound, "")
		accessCode(t, anon.request(http.MethodPost, badPath+"/periksa", nil), http.StatusNotFound, "")
	}

	// Direct unauthenticated /orders/{id} still redirects to /masuk and renders calm guidance note.
	expectRedirect(t, anon.request(http.MethodGet, "/orders/1", nil), "/masuk?next=%2Forders%2F1")
	loginPage := anon.request(http.MethodGet, "/masuk?next=%2Forders%2F1", nil)
	accessCode(t, loginPage, http.StatusOK, "Masuk untuk melihat rincian pesanan Anda.")

	// Cookie-less DOKU return renders Thank-You confirmation with PII redacted and ?status=SUCCESS spoof ignored.
	res1 := anon.request(http.MethodGet, return1+"?status=SUCCESS", nil)
	accessCode(t, res1, http.StatusOK, "Terima kasih! Pesanan #1 telah kami terima.")
	if res1.Header().Get("Cache-Control") != "no-store" || res1.Header().Get("Referrer-Policy") != "same-origin" {
		t.Fatalf("unexpected headers on return view: %v", res1.Header())
	}
	body1 := res1.Body.String()
	for _, want := range []string{
		`<meta name="robots" content="noindex, nofollow">`,
		ref1,
		"Rp 1.640.000",
		fmt.Sprintf(`action="%s/periksa"`, return1),
		"Periksa status pembayaran</button>",
		`href="/masuk?next=%2Forders%2F1">Masuk ke akun</a>`,
	} {
		if !strings.Contains(body1, want) {
			t.Errorf("cookie-less account return missing %q", want)
		}
	}
	for _, forbidden := range []string{secretAddress, secretPhone, "Budi", `action="/orders/1/pay"`} {
		if strings.Contains(body1, forbidden) {
			t.Errorf("cookie-less account return leaked %q", forbidden)
		}
	}
	var st1 string
	if err := s.QueryRow("SELECT status FROM orders WHERE id=1").Scan(&st1); err != nil || st1 != "pending" {
		t.Fatalf("spoofed query modified order 1 status: %q %v", st1, err)
	}

	// Cookie-less guest DOKU return does not prompt for login/password.
	res2 := anon.request(http.MethodGet, return2, nil)
	accessCode(t, res2, http.StatusOK, "Terima kasih! Pesanan #2 telah kami terima.")
	body2 := res2.Body.String()
	for _, want := range []string{
		ref2,
		"Rp 80.000",
		"buka kembali dari peramban yang Anda gunakan saat memesan",
		fmt.Sprintf(`action="%s/periksa"`, return2),
	} {
		if !strings.Contains(body2, want) {
			t.Errorf("cookie-less guest return missing %q", want)
		}
	}
	for _, forbidden := range []string{"Tamu Rahasia", secretPhone, `Masuk ke akun`, `type="password"`} {
		if strings.Contains(body2, forbidden) {
			t.Errorf("cookie-less guest return unexpectedly contained %q", forbidden)
		}
	}

	// Different signed-in user sees redacted return view without owner's address, while direct GET /orders/1 stays 404.
	accessCode(t, other.request(http.MethodGet, "/orders/1", nil), http.StatusNotFound, "")
	otherReturn := other.request(http.MethodGet, return1, nil)
	accessCode(t, otherReturn, http.StatusOK, "Terima kasih! Pesanan #1 telah kami terima.")
	if strings.Contains(otherReturn.Body.String(), secretAddress) {
		t.Fatal("different signed-in user saw owner's address on return URL")
	}

	// Owning browser visiting return URL redirects to /orders/{id}?terima_kasih=1 with full details.
	ownerRedirect := owner.request(http.MethodGet, return1, nil)
	expectRedirect(t, ownerRedirect, "/orders/1?terima_kasih=1")
	if ownerRedirect.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("owner redirect missing no-referrer policy: %v", ownerRedirect.Header())
	}
	ownerThankYou := owner.request(http.MethodGet, "/orders/1?terima_kasih=1", nil)
	accessCode(t, ownerThankYou, http.StatusOK, "Terima kasih! Pesanan #1 telah kami terima.")
	accessCode(t, ownerThankYou, http.StatusOK, secretAddress)
	accessCode(t, ownerThankYou, http.StatusOK, `action="/orders/1/pay"`)
	accessCode(t, ownerThankYou, http.StatusOK, `action="/orders/1/periksa"`)

	expectRedirect(t, guest.request(http.MethodGet, return2, nil), "/orders/2?terima_kasih=1")

	// Status check: error -> cooldown -> pending -> success (via cookie-less return and owning browser).
	statusMode = "error"
	expectRedirect(t, anon.request(http.MethodPost, return1+"/periksa", nil), return1+"?periksa=gagal")
	accessCode(t, anon.request(http.MethodGet, return1+"?periksa=gagal", nil), http.StatusOK, "Status pembayaran belum dapat diperiksa dari DOKU.")
	// Within 15s cooldown: returns periksa=tunggu without hitting DOKU again.
	beforeCalls := statusCalls
	expectRedirect(t, anon.request(http.MethodPost, return1+"/periksa", nil), return1+"?periksa=tunggu")
	if statusCalls != beforeCalls {
		t.Fatalf("cooldown check queried DOKU %d -> %d", beforeCalls, statusCalls)
	}
	accessCode(t, anon.request(http.MethodGet, return1+"?periksa=tunggu", nil), http.StatusOK, "Tunggu sebentar sebelum memeriksa status pembayaran lagi.")

	// Clear cooldown, test pending response, then success.
	if _, err := s.Exec("UPDATE doku_attempts SET checked_at=? WHERE order_id=1", unix-20); err != nil {
		t.Fatal(err)
	}
	statusMode = "pending"
	expectRedirect(t, owner.request(http.MethodPost, "/orders/1/periksa", url.Values{"terima_kasih": {"1"}}), "/orders/1?periksa=menunggu&terima_kasih=1")
	accessCode(t, owner.request(http.MethodGet, "/orders/1?terima_kasih=1&periksa=menunggu", nil), http.StatusOK, "Pembayaran masih menunggu konfirmasi dari DOKU.")

	if _, err := s.Exec("UPDATE doku_attempts SET checked_at=? WHERE order_id=1", unix-20); err != nil {
		t.Fatal(err)
	}
	statusMode = "success"
	expectRedirect(t, anon.request(http.MethodPost, return1+"/periksa", nil), return1)
	paidReturn := anon.request(http.MethodGet, return1, nil)
	accessCode(t, paidReturn, http.StatusOK, "Terima kasih atas pesanan Anda!")
	accessCode(t, paidReturn, http.StatusOK, "Lunas")
	if strings.Contains(paidReturn.Body.String(), "Periksa status pembayaran") {
		t.Fatal("paid order still renders status check button")
	}

	var orderState, attemptState string
	var activityCount int
	if err := s.QueryRow(`SELECT o.status, a.state, (SELECT COUNT(*) FROM doku_activity WHERE reference=a.reference AND kind='payment')
		FROM orders o JOIN doku_attempts a ON a.order_id=o.id WHERE o.id=1`).Scan(&orderState, &attemptState, &activityCount); err != nil {
		t.Fatal(err)
	}
	if orderState != "paid" || attemptState != "paid" || activityCount != 1 {
		t.Fatalf("unexpected persisted state after verified status check: order=%s attempt=%s activity=%d", orderState, attemptState, activityCount)
	}
	// Stock expiry must not enable another payment or hide a still-open inquiry.
	if _, err := s.Exec("UPDATE orders SET expires_at=unixepoch()-1 WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		browser *authBrowser
		path    string
	}{{guest, "/orders/2"}, {anon, return2}} {
		res := tc.browser.request(http.MethodGet, tc.path, nil)
		accessCode(t, res, http.StatusOK, `action="`+tc.path+`/periksa"`)
		if strings.Contains(res.Body.String(), `action="/orders/2/pay"`) || strings.Contains(res.Body.String(), "Stok disisihkan sampai") || strings.Contains(res.Body.String(), "melanjutkan pembayaran") {
			t.Fatal("expired order still offers payment or promises a stock hold")
		}
		if tc.browser == anon && (strings.Contains(res.Body.String(), secretPhone) || strings.Contains(res.Body.String(), "Tamu Rahasia")) {
			t.Fatal("expired return exposed guest details")
		}
	}
	statusMode = "pending"
	expectRedirect(t, guest.request(http.MethodPost, "/orders/2/periksa", nil), "/orders/2?periksa=menunggu")
	accessCode(t, guest.request(http.MethodGet, "/orders/2?periksa=menunggu", nil), http.StatusOK, "Pembayaran masih menunggu konfirmasi dari DOKU.")
	beforeCalls = statusCalls
	expectRedirect(t, anon.request(http.MethodPost, return2+"/periksa", nil), return2+"?periksa=tunggu")
	if statusCalls != beforeCalls {
		t.Fatal("expired check bypassed cooldown")
	}
	accessCode(t, anon.request(http.MethodGet, return2+"?periksa=tunggu", nil), http.StatusOK, "Tunggu sebentar sebelum memeriksa status pembayaran lagi.")
	if _, err := s.Exec("UPDATE doku_attempts SET checked_at=NULL WHERE order_id=2"); err != nil {
		t.Fatal(err)
	}
	statusMode = "error"
	expectRedirect(t, anon.request(http.MethodPost, return2+"/periksa", nil), return2+"?periksa=gagal")
	accessCode(t, anon.request(http.MethodGet, return2+"?periksa=gagal", nil), http.StatusOK, "Status pembayaran belum dapat diperiksa dari DOKU.")
	p.ready = false
	unavailable := anon.request(http.MethodGet, return2, nil)
	accessCode(t, unavailable, http.StatusOK, "Waktu pembayaran habis")
	if strings.Contains(unavailable.Body.String(), `action="`+return2+`/periksa"`) {
		t.Fatal("unavailable provider still offers a status check")
	}
	p.ready = true
	if _, err := s.Exec("UPDATE doku_attempts SET state='expired' WHERE order_id=2"); err != nil {
		t.Fatal(err)
	}
	for _, res := range []*httptest.ResponseRecorder{guest.request(http.MethodGet, "/orders/2", nil), anon.request(http.MethodGet, return2, nil)} {
		accessCode(t, res, http.StatusOK, "Waktu pembayaran habis")
		if strings.Contains(res.Body.String(), "/periksa") || strings.Contains(res.Body.String(), `action="/orders/2/pay"`) {
			t.Fatal("terminal attempt still has payment controls")
		}
	}
}

func TestDokuCheckoutCustomerAndLineItems(t *testing.T) {
	s := fixtureStore(t)
	unix := time.Now().Unix()
	guestToken, err := token()
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO accounts(id,phone,role,customer_name) VALUES
			(1,NULL,'customer','Dewi Pelanggan'),
			(2,'62822222222','customer',''),
			(3,'62833333333','customer','Pemilik')`, nil},
		{`INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','fixture-owner',3)`, nil},
		{`INSERT INTO registration_contacts(account_id,whatsapp) VALUES(1,'+628111111111')`, nil},
		{`INSERT INTO email_credentials(email,account_id,password_hash) VALUES('dewi@example.com',1,x'01')`, nil},
		{`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(1,1,'bon-1','counter','requested',3,240000)`, nil},
		{`INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,3)`, nil},
		{`UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=1`, nil},
		{`UPDATE bon_pickups SET state='collected' WHERE id=1`, nil},
		{`INSERT INTO bon_lines VALUES(1,'bulat',3,80000)`, nil},
		{`INSERT INTO orders(id,account_id,guest_browser_hash,guest_name,contact_phone,method,address,shipping_province,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
			(1,1,NULL,'','+628111111111','kantor_pos',?,'kepulauan_riau',240000,35000,275000,3,?,?,'acct-pos','pending','online'),
			(2,NULL,?,'Tamu Rahasia','081234567890','pickup','','',80000,0,80000,1,?,?,'guest-pickup','pending','online'),
			(3,2,NULL,NULL,NULL,'pickup','','',80000,0,80000,1,?,?,'legacy-acct','pending','online'),
			(4,1,NULL,'','+628111111111','kantor_pos','Jl. Sudirman No. 1, Jakarta Pusat, DKI Jakarta 10220','dki_jakarta',80000,20000,100000,1,?,?,'acct-jkt','pending','online')`,
			[]any{"Jl. Melati No. 10\nKec. Lubuk Baja, Kota Batam", unix, unix + 900, hash(guestToken), unix, unix + 900, unix, unix + 900, unix, unix + 900}},
		{`INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES
			(1,'bulat',2,80000),
			(1,'warna-warni-panjang',1,80000),
			(2,'bulat',1,80000),
			(3,'panjang',1,80000),
			(4,'bulat',1,80000)`, nil},
	} {
		if _, err := s.Exec(stmt.q, stmt.args...); err != nil {
			t.Fatalf("exec %q: %v", stmt.q, err)
		}
	}

	const merchant, secret = "fixture-merchant", "fixture-details-secret"
	const payURL = "https://sandbox.doku.com/checkout-link-v2/details-fixture"
	captured := map[string]map[string]any{}
	p := &dokuPayments{
		store:  s,
		origin: testOrigin,
		ready:  true,
		client: doku.Client{
			Merchant: merchant,
			Secret:   secret,
			Transport: dokuFixtureTransport(func(r *http.Request) (*http.Response, error) {
				id, stamp := r.Header.Get("Request-Id"), r.Header.Get("Request-Timestamp")
				input, _ := io.ReadAll(r.Body)
				var payload map[string]any
				if err := json.Unmarshal(input, &payload); err != nil {
					t.Fatal(err)
				}
				orderMap := payload["order"].(map[string]any)
				cb := orderMap["callback_url"].(string)
				captured[cb] = payload
				var echoed doku.Order
				orderBytes, _ := json.Marshal(orderMap)
				if err := json.Unmarshal(orderBytes, &echoed); err != nil {
					t.Fatal(err)
				}
				raw, _ := json.Marshal(map[string]any{"response": map[string]any{"order": echoed, "payment": map[string]string{"url": payURL}}})
				h := make(http.Header)
				h.Set("Client-Id", merchant)
				h.Set("Request-Id", id)
				h.Set("Response-Timestamp", stamp)
				h.Set("Signature", fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, raw, true))
				return &http.Response{StatusCode: http.StatusOK, Header: h, Body: io.NopCloser(bytes.NewReader(raw))}, nil
			}),
		},
	}
	handler, err := serverWithDoku(s, nil, "", p)
	if err != nil {
		t.Fatal(err)
	}
	makeBrowser := func(accountID int64, guest string) *authBrowser {
		b := &authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{}}
		if accountID > 0 {
			cookie, err := token()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(cookie), accountID, unix+3600); err != nil {
				t.Fatal(err)
			}
			b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: cookie}
		}
		if guest != "" {
			b.cookies[guestCheckoutCookie] = &http.Cookie{Name: guestCheckoutCookie, Value: guest}
		}
		return b
	}

	acct1 := makeBrowser(1, "")
	acct2 := makeBrowser(2, "")
	guest := makeBrowser(0, guestToken)

	expectRedirect(t, acct1.request(http.MethodPost, "/orders/1/pay", nil), payURL)
	expectRedirect(t, guest.request(http.MethodPost, "/orders/2/pay", nil), payURL)
	expectRedirect(t, acct2.request(http.MethodPost, "/orders/3/pay", nil), payURL)
	expectRedirect(t, acct1.request(http.MethodPost, "/orders/4/pay", nil), payURL)
	expectRedirect(t, acct1.request(http.MethodPost, "/bon/1/bayar", url.Values{"amount": {"100000"}}), payURL)

	payloadForOrder := func(orderID int64) map[string]any {
		t.Helper()
		var ref, reqID string
		if err := s.QueryRow("SELECT reference, request_id FROM doku_attempts WHERE order_id=?", orderID).Scan(&ref, &reqID); err != nil {
			t.Fatal(err)
		}
		cb := fmt.Sprintf("%s/orders/%d/terima-kasih/%s", testOrigin, orderID, dokuReturnToken(secret, orderID, ref, reqID))
		got, ok := captured[cb]
		if !ok {
			t.Fatalf("missing captured payload for order %d (%s)", orderID, cb)
		}
		return got
	}

	// 1. Account order with Kantor Pos shipping and multiple items.
	p1 := payloadForOrder(1)
	if _, hasCollect := p1["collect_customer"]; hasCollect {
		t.Fatalf("collect_customer must not be set on order 1")
	}
	o1 := p1["order"].(map[string]any)
	items1 := o1["line_items"].([]any)
	if len(items1) != 3 {
		t.Fatalf("order 1 line_items len = %d, want 3: %#v", len(items1), items1)
	}
	var sum1 int64
	for _, rawItem := range items1 {
		it := rawItem.(map[string]any)
		sum1 += int64(it["price"].(float64)) * int64(it["quantity"].(float64))
	}
	if sum1 != 275000 {
		t.Fatalf("order 1 line_items sum = %d, want 275000", sum1)
	}
	if items1[0].(map[string]any)["name"] != "Kerupuk Atom Narita Bulat 1 kg" ||
		items1[1].(map[string]any)["name"] != "Kerupuk Atom Narita Warna Warni Panjang 1 kg" ||
		items1[2].(map[string]any)["name"] != "Ongkos Kirim Kantor Pos Kepulauan Riau" {
		t.Fatalf("unexpected order 1 item names: %#v", items1)
	}
	c1 := p1["customer"].(map[string]any)
	if c1["id"] != "acct-1" || c1["name"] != "Dewi Pelanggan" || c1["email"] != "dewi@example.com" ||
		c1["phone"] != "628111111111" || c1["address"] != "Jl. Melati No. 10, Kec. Lubuk Baja, Kota Batam, Kepulauan Riau" || c1["country"] != "ID" {
		t.Fatalf("unexpected order 1 customer: %#v", c1)
	}

	// 2. Guest pickup order: normalized 628... phone, guest_name, no email/address.
	p2 := payloadForOrder(2)
	o2 := p2["order"].(map[string]any)
	if len(o2["line_items"].([]any)) != 1 {
		t.Fatalf("order 2 line_items len = %d, want 1", len(o2["line_items"].([]any)))
	}
	c2 := p2["customer"].(map[string]any)
	if c2["id"] != "guest-order-2" || c2["name"] != "Tamu Rahasia" || c2["phone"] != "6281234567890" || c2["country"] != "ID" {
		t.Fatalf("unexpected order 2 customer: %#v", c2)
	}
	if _, ok := c2["email"]; ok {
		t.Fatalf("guest order should omit email: %#v", c2)
	}
	if _, ok := c2["address"]; ok {
		t.Fatalf("pickup order should omit address: %#v", c2)
	}

	// 3. Legacy phone-only account with blank name and no email.
	p3 := payloadForOrder(3)
	c3 := p3["customer"].(map[string]any)
	if c3["id"] != "acct-2" || c3["phone"] != "62822222222" || c3["country"] != "ID" {
		t.Fatalf("unexpected order 3 customer: %#v", c3)
	}
	if _, ok := c3["name"]; ok {
		t.Fatalf("blank account name should be omitted: %#v", c3)
	}
	if _, ok := c3["email"]; ok {
		t.Fatalf("missing email should be omitted: %#v", c3)
	}

	// 4. Bon installment payment.
	pBon, ok := captured[testOrigin+"/bon/1"]
	if !ok {
		t.Fatalf("missing captured payload for bon 1")
	}
	oBon := pBon["order"].(map[string]any)
	bonItems := oBon["line_items"].([]any)
	if len(bonItems) != 1 {
		t.Fatalf("bon line_items len = %d, want 1", len(bonItems))
	}
	b0 := bonItems[0].(map[string]any)
	if b0["name"] != "Cicilan Bon Narita 1" || b0["price"] != float64(100000) || b0["quantity"] != float64(1) {
		t.Fatalf("unexpected bon line item: %#v", b0)
	}
	cBon := pBon["customer"].(map[string]any)
	if cBon["id"] != "acct-1" || cBon["name"] != "Dewi Pelanggan" || cBon["email"] != "dewi@example.com" || cBon["phone"] != "628111111111" {
		t.Fatalf("unexpected bon customer: %#v", cBon)
	}
	if _, ok := cBon["address"]; ok {
		t.Fatalf("bon checkout should omit address: %#v", cBon)
	}

	// 5. Order with dki_jakarta province code resolves to DKI Jakarta without duplicating it in address.
	p4 := payloadForOrder(4)
	o4 := p4["order"].(map[string]any)
	items4 := o4["line_items"].([]any)
	if items4[1].(map[string]any)["name"] != "Ongkos Kirim Kantor Pos DKI Jakarta" {
		t.Fatalf("unexpected order 4 shipping item: %#v", items4[1])
	}
	c4 := p4["customer"].(map[string]any)
	if c4["address"] != "Jl. Sudirman No. 1, Jakarta Pusat, DKI Jakarta 10220" {
		t.Fatalf("unexpected order 4 address (must not duplicate DKI Jakarta): %#v", c4)
	}

	// 6. End-to-end Quick Pay Kantor Pos submission (mixed 1 kg + 500 g = 1.5 kg, billed 2 kg -> ReserveQuote -> DOKU Checkout).
	if _, err := s.Exec("UPDATE online_stock SET kg=20, grams=20000"); err != nil {
		t.Fatal(err)
	}
	startRes := guest.request(http.MethodGet, "/pesan/cepat/start", nil)
	accessCode(t, startRes, http.StatusOK, "")
	var started struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(startRes.Body.Bytes(), &started); err != nil || started.Key == "" {
		t.Fatalf("startQuickOrder decode: %v (%q)", err, startRes.Body.String())
	}
	shippingFee, ok := kantorPosShippingFeeGrams("dki_jakarta", 1500)
	if !ok {
		t.Fatal("missing kantorPosShippingFeeGrams for dki_jakarta")
	}
	totalAmt := pricePerKg + pricePer500g + shippingFee
	quickForm := url.Values{
		"intent":         {"place"},
		"key":            {started.Key},
		"bulat":          {"1"},
		"bulat-500g":     {"1"},
		"method":         {"kantor_pos"},
		"province":       {"dki_jakarta"},
		"city":           {"Jakarta Selatan"},
		"postal_code":    {"12190"},
		"address":        {"Jl. Gatot Subroto Kav. 10"},
		"locality":       {"Kuningan Timur, Setiabudi"},
		"guest_name":     {"Siti Pembeli"},
		"contact_phone":  {"081311223344"},
		"payment_method": {"online"},
		"total":          {fmt.Sprintf("%d", totalAmt)},
	}
	expectRedirect(t, guest.request(http.MethodPost, "/pesan/cepat", quickForm), payURL)
	var quickOrderID int64
	if err := s.QueryRow("SELECT MAX(id) FROM orders").Scan(&quickOrderID); err != nil {
		t.Fatal(err)
	}
	pQuick := payloadForOrder(quickOrderID)
	oQuick := pQuick["order"].(map[string]any)
	quickItems := oQuick["line_items"].([]any)
	if len(quickItems) != 3 {
		t.Fatalf("unexpected mixed quick order line_items len=%d: %#v", len(quickItems), quickItems)
	}
	var quickSum int64
	for _, rawItem := range quickItems {
		it := rawItem.(map[string]any)
		quickSum += int64(it["price"].(float64)) * int64(it["quantity"].(float64))
	}
	if quickSum != totalAmt {
		t.Fatalf("mixed quick order line_items sum = %d, want %d: %#v", quickSum, totalAmt, quickItems)
	}
	it500 := quickItems[0].(map[string]any)
	it1kg := quickItems[1].(map[string]any)
	itShip := quickItems[2].(map[string]any)
	if it500["id"] != "bulat-500g" || it500["sku"] != "bulat-500g" || it500["name"] != "Kerupuk Atom Narita Bulat 500 g" || it500["price"] != float64(pricePer500g) || it500["quantity"] != float64(1) ||
		it1kg["id"] != "bulat" || it1kg["sku"] != products[0].ShopifyVariant || it1kg["name"] != "Kerupuk Atom Narita Bulat 1 kg" || it1kg["price"] != float64(pricePerKg) || it1kg["quantity"] != float64(1) ||
		itShip["name"] != "Ongkos Kirim Kantor Pos DKI Jakarta" || itShip["price"] != float64(shippingFee) || itShip["quantity"] != float64(1) {
		t.Fatalf("unexpected mixed quick order line_items: %#v", quickItems)
	}
	cQuick := pQuick["customer"].(map[string]any)
	if cQuick["name"] != "Siti Pembeli" || cQuick["phone"] != "6281311223344" ||
		cQuick["address"] != "Jl. Gatot Subroto Kav. 10, Kuningan Timur, Setiabudi, Jakarta Selatan 12190, DKI Jakarta" ||
		cQuick["country"] != "ID" {
		t.Fatalf("unexpected quick order customer: %#v", cQuick)
	}
}
