package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
)

// This fixture computes signatures independently using the published Non-SNAP
// request-target and digest format. Its merchant and key are disposable.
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

func TestDokuSandboxWorkedExample(t *testing.T) {
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "worked-example.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	unix := time.Now().Unix()
	example := time.Date(2025, 8, 18, 10, 0, 0, 0, buku.WIB)
	exec(`INSERT INTO accounts(id,phone,role) VALUES(1,'62811111111','customer'),(2,'62822222222','staff'),(3,'62833333333','customer');
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','fixture-owner',3);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(1,1,'pickup','counter','collected',3,300000);
		INSERT INTO bon_lines VALUES(1,'bulat',3,100000);
		UPDATE online_stock SET kg=10 WHERE variant='bulat';
		UPDATE online_stock SET kg=0 WHERE variant='panjang';`)
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES
		(1,1,'pickup','',80000,0,80000,1,?,?,'main'),
		(2,1,'pickup','',80000,0,80000,1,?,?,'late')`, unix, unix+600, unix, unix+600)
	exec("INSERT INTO order_lines VALUES(1,'bulat',1,80000),(2,'panjang',1,80000)")
	secret, err := doku.NewReference()
	if err != nil {
		t.Fatal(err)
	}
	const merchant = "fixture-merchant"
	const sandboxLink = "https://sandbox.doku.com/checkout-link-v2/fixture"
	var creations int
	type attempt struct {
		doku.Order
		id string
	}
	attempts := map[string]attempt{}
	p := &dokuPayments{store: s, origin: "https://fixture.example.test", ready: true, client: doku.Client{Merchant: merchant, Secret: secret}}
	p.client.Transport = xenditTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api-sandbox.doku.com" || r.URL.Scheme != "https" {
			t.Fatal("checkout attempted a non-sandbox endpoint")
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
					Return string `json:"callback_url"`
				} `json:"order"`
			}
			if err := json.Unmarshal(input, &req); err != nil {
				t.Fatal(err)
			}
			attempts[req.Order.Return] = attempt{req.Order.Order, id}
			creations++
			raw, _ = json.Marshal(map[string]any{"response": map[string]any{"order": req.Order.Order, "payment": map[string]string{"url": sandboxLink}}})
			signed = raw
		case "GET":
			if r.Header.Get("Signature") != fixtureDokuSign(secret, merchant, id, stamp, r.URL.Path, nil, false) {
				t.Fatal("invalid status signature")
			}
			a := attempts[p.origin+"/orders/1"]
			if r.URL.Path != "/orders/v1/status/"+a.Reference {
				t.Fatal(r.URL.Path)
			}
			raw = dokuTestEvent(a.Reference, a.id, "SUCCESS", "", 80000, "IDR", example)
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
	action := func(b *authBrowser, name string, f url.Values, code int) {
		t.Helper()
		if f == nil {
			f = url.Values{}
		}
		f.Set("form_token", ledgerFormToken(b.cookies[sessionCookie].Value))
		check(b, "POST", dokuReviewPath+"/"+name, f, code, "")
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
	for _, path := range []string{"/orders/1/pay", "/orders/1/pay", "/bon/1/bayar", "/orders/2/pay"} {
		res := check(customer, "POST", path, url.Values{"amount": {"100000"}}, 303, "")
		if res.Header().Get("Location") != sandboxLink {
			t.Fatal("checkout did not redirect to sandbox")
		}
	}
	if creations != 3 {
		t.Fatalf("created %d links", creations)
	}
	order, bon, late := attempts[p.origin+"/orders/1"], attempts[p.origin+"/bon/1"], attempts[p.origin+"/orders/2"]
	if order.Amount != 80000 || bon.Amount != 100000 || late.Amount != 80000 || order.Currency != "IDR" {
		t.Fatal("incorrect immutable checkout amounts")
	}
	check(customer, "GET", "/orders/1?status=SUCCESS", nil, 200, "Menunggu pembayaran")
	status(1, "pending")
	notify := func(a attempt, id, merchantID, state, typ, currency string, amount int64, at time.Time, bad bool) {
		t.Helper()
		body := dokuTestEvent(a.Reference, a.id, state, typ, amount, currency, at)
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
	check(staff, "POST", "/staf/bon/1/cicilan", url.Values{"channel": {"cash"}, "amount": {"210000"}, "key": {"cash-conflict"}}, 409, "")
	check(customer, "GET", dokuReviewPath, nil, 403, "")
	check(staff, "GET", dokuReviewPath+"?status=amount_mismatch", nil, 200, "Nominal berbeda")
	check(staff, "GET", dokuReviewPath+"?status=unmatched", nil, 200, "missing-invoice")
	action(staff, "post", nil, 403)
	action(staff, "review", nil, 403)
	action(staff, "verify", nil, 404)
	action(staff, "evidence", url.Values{"reference": {order.Reference}, "note": {"Fixture amount dispute"}}, 303)
	action(owner, "review", url.Values{"id": {"1"}, "note": {"Evidence reviewed independently"}}, 303)
	exec("UPDATE doku_attempts SET created_at=? WHERE reference=?", unix-61, order.Reference)
	action(staff, "recheck", url.Values{"reference": {order.Reference}}, 303)
	status(1, "paid")
	// A currency-less notification may arrive before the signed Checkout response.
	exec("UPDATE doku_attempts SET checkout_url='' WHERE reference=?", bon.Reference)
	notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
	number(300000, "SELECT due FROM bon_balances WHERE id=1")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE outcome='currency_unconfirmed'")
	exec("UPDATE doku_attempts SET checkout_url=? WHERE reference=?", sandboxLink, bon.Reference)
	for i := 0; i < 2; i++ {
		notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
		notify(order, "order-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	}
	notify(bon, "old-failed", merchant, "FAILED", "", "IDR", 100000, example.Add(-time.Minute), false)
	notify(order, "delayed-pending", merchant, "PENDING", "", "IDR", 80000, example.Add(-time.Minute), false)
	number(200000, "SELECT due FROM bon_balances WHERE id=1")
	number(1, "SELECT COUNT(*) FROM bon_receipts WHERE pickup_id=1 AND channel='doku'")
	number(1, "SELECT COUNT(*) FROM moro_paid_weights WHERE order_id=1")
	number(1, "SELECT COUNT(*) FROM order_alerts WHERE order_id=1 AND kind='paid'")
	number(10, "SELECT kg FROM online_stock WHERE variant='bulat'")
	check(customer, "GET", "/bon/1", nil, 200, "Rp 200.000")
	check(staff, "GET", "/staff/orders", nil, 200, order.Reference)
	check(customer, "POST", "/webhooks/xendit", nil, 404, "")
	check(customer, "POST", "/webhooks/xendit/refund", nil, 404, "")

	fee, zero := int64(3000), int64(0)
	batch := buku.DokuBatch{Reference: "fixture-payout", Day: "2025-08-19", Source: "Simulated settlement, worked example", EvidenceKind: "fixture", Items: []buku.DokuItem{
		{Reference: order.Reference, ProviderReference: order.id, Kind: "payment", Amount: 80000, Fee: &fee},
		{Reference: bon.Reference, ProviderReference: bon.id, Kind: "payment", Amount: 100000, Fee: &zero},
	}}
	importBatch := func(v buku.DokuBatch) {
		t.Helper()
		raw, _ := json.Marshal(v)
		action(owner, "import", url.Values{"evidence": {string(raw)}}, 303)
	}
	incomplete := batch
	incomplete.Items = append([]buku.DokuItem(nil), batch.Items...)
	incomplete.Items[0].Fee = nil
	importBatch(incomplete)
	check(owner, "GET", dokuReviewPath, nil, 200, "Belum diketahui")
	bank := url.Values{"reference": {"fixture-bank"}, "payout": {batch.Reference}, "day": {"2025-08-20"}, "amount": {"177000"}, "source": {"Simulated later-day bank credit"}, "evidence_kind": {"fixture"}}
	action(owner, "bank", bank, 303)
	before, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, batch.Reference)
	if err != nil || len(before) != 1 || before[0].Fees.Valid || before[0].Expected.Valid || before[0].Variance.Valid || !before[0].Actual.Valid {
		t.Fatalf("unexpected incomplete evidence: %v, %v", before, err)
	}
	batch.Source = "Simulated fee supplement, worked example"
	importBatch(batch)
	importBatch(incomplete)
	for i := 0; i < 2; i++ {
		importBatch(batch)
		action(owner, "bank", bank, 303)
		for _, j := range []struct{ kind, ref string }{{"payment", bon.id}, {"payment", order.id}, {"fee", batch.Reference}, {"payout", batch.Reference}} {
			action(owner, "post", url.Values{"kind": {j.kind}, "reference": {j.ref}, "note": {"Reviewed fixture"}}, 303)
		}
	}
	payouts, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, batch.Reference)
	if err != nil || len(payouts) != 1 {
		t.Fatalf("payout %v, %v", payouts, err)
	}
	b := payouts[0]
	if !b.Ready || b.Gross != 180000 || b.Refunds != 0 || b.Fees.Int64 != 3000 || b.Expected.Int64 != 177000 || b.Actual.Int64 != 177000 || !b.Variance.Valid || b.Variance.Int64 != 0 {
		t.Fatalf("unexpected payout evidence %+v", b)
	}
	number(4, "SELECT COUNT(*) FROM buku_journals")
	number(2, "SELECT COUNT(*) FROM doku_payout_imports")
	number(0, "SELECT SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines")
	number(1, "SELECT COUNT(*) FROM doku_bank_credits")
	number(2, "SELECT COUNT(*) FROM doku_payout_items")
	number(0, "SELECT SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines WHERE account='clearing'")
	number(100000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='receivables' AND side='K'")
	number(80000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='sales' AND side='K'")
	number(177000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='bank' AND side='D'")
	number(3000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='expense' AND side='D'")
	for _, value := range []string{"Rp 180.000", "Rp 3.000", "Rp 177.000", "Simulated later-day bank credit", "Bukti bank simulasi"} {
		check(owner, "GET", dokuReviewPath+"?batch=fixture-payout", nil, 200, value)
	}

	duplicate := batch
	duplicate.Reference = "fixture-duplicate"
	importBatch(duplicate)
	number(2, "SELECT COUNT(*) FROM doku_reconciliation_conflicts")
	number(1, "SELECT COUNT(*) FROM doku_payouts")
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
	refund := attempt{late.Order, "fixture-full-refund"}
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, example.Add(time.Hour), false)
	status(2, "late_paid")
	check(customer, "POST", "/orders/2/resolution", url.Values{"action": {"refund"}}, 303, "")
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, example.Add(time.Hour), false)
	notify(refund, "late-refund", merchant, "REFUNDED", "FULL_REFUND", "IDR", 80000, example.Add(time.Hour), false)
	status(2, "refunded")
	number(1, "SELECT COUNT(*) FROM doku_activity WHERE kind='refund'")
	number(4, "SELECT COUNT(*) FROM buku_journals")
	action(owner, "post", url.Values{"kind": {"refund"}, "reference": {refund.id}, "note": {"Reviewed refund fixture"}}, 303)
	number(5, "SELECT COUNT(*) FROM buku_journals")
	number(80000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='sales' AND side='D'")
	reverse := func(b *authBrowser, code int) {
		check(b, "POST", "/staf/buku/jurnal/balik", url.Values{
			"id": {"5"}, "day": {"2025-08-21"}, "note": {"Audit reversal fixture"},
			"dari": {"2025-08-18"}, "sampai": {"2025-08-21"}, "form_token": {ledgerFormToken(b.cookies[sessionCookie].Value)},
		}, code, "")
	}
	reverse(staff, 403)
	reverse(owner, 303)
	reverse(owner, 409)
	number(1, "SELECT COUNT(*) FROM buku_journals WHERE reverses=5")
	t.Log("worked example: Bon due 200000; gross 180000, fees 3000, expected and bank 177000, variance 0; four journals after replay, five after the separate refund; late order did not allocate stock")
}

func dokuTestEvent(invoice, original, status, typ string, amount int64, currency string, when time.Time) []byte {
	order := map[string]any{"invoice_number": invoice, "amount": amount}
	if currency != "" {
		order["currency"] = currency
	}
	raw, _ := json.Marshal(map[string]any{"order": order, "channel": map[string]string{"id": "VIRTUAL_ACCOUNT_DOKU"},
		"transaction": map[string]string{"original_request_id": original, "status": status, "type": typ, "date": when.UTC().Format(time.RFC3339)}})
	return raw
}

func TestDokuRejectsProductionConfiguration(t *testing.T) {
	t.Setenv("NARITA_DOKU_MODE", "production")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("production mode accepted")
	}
	t.Setenv("NARITA_DOKU_MODE", "sandbox")
	t.Setenv("DOKU_API_BASE_URL", "https://api.doku.com")
	if _, err := configuredDoku(nil); err == nil {
		t.Fatal("production endpoint accepted")
	}
	for _, raw := range []string{"https://checkout.doku.com/checkout-link-v2/pay", "https://sandbox.doku.com.evil.test/checkout-link-v2/pay",
		"https://sandbox.doku.com@evil.test/checkout-link-v2/pay", "https://sandbox.doku.com/other/pay"} {
		if doku.CheckoutURL(raw) {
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
