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
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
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
	exec("INSERT INTO order_lines VALUES(1,'bulat',1,80000),(2,'panjang',1,80000)")
	exec("UPDATE buku_bon_handover SET happened_at=?,known_by=? WHERE pickup_id=1", example.Add(-24*time.Hour).Unix(), example.Add(-24*time.Hour).Unix())
	secret, err := doku.NewReference()
	if err != nil {
		t.Fatal(err)
	}
	const merchant = "fixture-merchant"
	link := "https://staging.doku.com/checkout-link-v2/fixture"
	apiHost := "api-sandbox.doku.com"
	if production {
		link = "https://jokul.doku.com/checkout/link/fixture"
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
	ledger := func(who *authBrowser, path string, form url.Values, code int) {
		t.Helper()
		form.Set("dari", "2025-08-17")
		form.Set("sampai", "2025-08-21")
		form.Set("form_token", ledgerFormToken(who.cookies[sessionCookie].Value))
		check(who, "POST", "/admin/buku/"+path, form, code, "")
	}
	ledger(owner, "bukti/bukti", url.Values{"reference": {"FIXTURE-OPENING-BON"}, "source": {"Simulated Bon handover evidence"},
		"day": {"2025-08-17"}, "amount": {"300000"}, "origin": {"bon"}, "origin_reference": {"1"}}, 303)
	ledger(owner, "bukti/jurnal", url.Values{"id": {"1"}, "day": {"2025-08-17"}, "note": {"Opening Bon receivable"},
		"account1": {"receivables"}, "side1": {"D"}, "amount1": {"300000"}, "account2": {"sales"}, "side2": {"K"}, "amount2": {"300000"}}, 303)
	number(300000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='receivables' AND side='D'")
	number(1, "SELECT COUNT(*) FROM buku_journals")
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
	check(customer, "GET", dokuReviewPath, nil, 403, "")
	check(owner, "GET", dokuReviewPath+"?status=amount_mismatch", nil, 200, "Amount mismatch")
	check(owner, "GET", dokuReviewPath+"?status=unmatched", nil, 200, "missing-invoice")
	action(staff, "post", nil, 403)
	action(staff, "review", nil, 403)
	action(staff, "verify", nil, 403)
	action(owner, "evidence", url.Values{"reference": {order.Reference}, "note": {"Fixture amount dispute"}}, 303)
	action(owner, "review", url.Values{"id": {"1"}, "note": {"Evidence reviewed independently"}}, 303)
	exec("UPDATE doku_attempts SET created_at=?", unix-61)
	wrongStatusInvoice = true
	action(owner, "recheck", url.Values{"reference": {order.Reference}}, 502)
	status(1, "pending")
	status(2, "pending")
	number(0, "SELECT COUNT(*) FROM doku_activity")
	wrongStatusInvoice = false
	exec("UPDATE doku_attempts SET checked_at=NULL WHERE reference=?", order.Reference)
	action(owner, "recheck", url.Values{"reference": {order.Reference}}, 303)
	status(1, "paid")
	// Checkout has returned a signed IDR link. It cannot prove the currency
	// of this currency-less notification, even when the latter is replayed.
	notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
	notify(bon, "bon-success", merchant, "SUCCESS", "", "", 100000, example, false)
	number(300000, "SELECT due FROM bon_balances WHERE id=1")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE outcome='currency_unconfirmed'")
	check(owner, "GET", dokuReviewPath+"?ref="+bon.Reference, nil, 200, "Currency unconfirmed")
	check(staff, "POST", "/bon/1/periksa", nil, 404, "")
	action(owner, "recheck", url.Values{"reference": {bon.Reference}}, 303)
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
		action(owner, "import", nil, 403)
		page := check(customer, "GET", "/orders/1", nil, 200, "Lunas")
		if strings.Contains(page.Body.String(), "DOKU Sandbox") {
			t.Fatal("production receipt labeled Sandbox")
		}
		if _, err := serverWithDoku(s, nil, "", &dokuPayments{store: s}); err == nil {
			t.Fatal("accepted sandbox on a production database")
		}
		return
	}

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
	check(owner, "GET", dokuReviewPath, nil, 200, "Unknown")
	check(owner, "GET", dokuReviewPath, nil, 200, "Awaiting evidence")
	runReconcile := func() {
		t.Helper()
		if err := buku.ReconcileDokuPayouts(context.Background(), s.DB, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	bank := url.Values{"reference": {"fixture-bank"}, "payout": {batch.Reference}, "day": {"2025-08-20"}, "amount": {"177001"}, "source": {batch.Source}, "evidence_kind": {"fixture"}}
	action(owner, "bank", bank, 409)
	bank.Set("source", "Simulated later-day bank credit")
	action(owner, "bank", bank, 303)
	runReconcile()
	number(0, "SELECT COUNT(*) FROM doku_journal_documents")
	before, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, batch.Reference)
	if err != nil || len(before) != 1 || before[0].Fees.Valid || before[0].Expected.Valid || before[0].Variance.Valid || !before[0].Actual.Valid {
		t.Fatalf("unexpected incomplete evidence: %v, %v", before, err)
	}
	batch.Source = "Simulated fee supplement, worked example"
	importBatch(batch)
	importBatch(incomplete)
	runReconcile()
	check(owner, "GET", dokuReviewPath+"?batch="+batch.Reference, nil, 200, "Payout discrepancy · Rp 1")
	number(0, "SELECT COUNT(*) FROM doku_journal_documents")
	action(owner, "post", url.Values{"kind": {"payout"}, "reference": {batch.Reference}, "note": {"Must not post a difference"}}, 409)
	bank.Set("amount", "177000")
	bank.Set("revision", "0")
	bank.Set("note", "Corrected transcription of an independently checked fixture bank credit")
	action(staff, "bank-correction", bank, 403)
	action(owner, "bank-correction", bank, 303)
	action(owner, "bank-correction", bank, 409)
	number(177001, "SELECT amount FROM doku_bank_credit_history WHERE payout='fixture-payout'")
	bank.Set("amount", "177001")
	action(owner, "bank", bank, 303)
	number(0, "SELECT COUNT(*) FROM doku_reconciliation_conflicts")
	bank.Set("amount", "177000")
	exec(`CREATE TRIGGER fixture_reject_bank_journal BEFORE INSERT ON buku_journals
		WHEN EXISTS(SELECT 1 FROM doku_journal_documents WHERE kind='payout' AND document_id=NEW.document_id)
		BEGIN SELECT RAISE(ABORT,'simulated journal failure'); END;`)
	if err := buku.ReconcileDokuPayouts(context.Background(), s.DB, time.Now()); err == nil {
		t.Fatal("expected simulated journal failure")
	}
	number(0, "SELECT COUNT(*) FROM doku_journal_documents")
	exec("DROP TRIGGER fixture_reject_bank_journal")
	runReconcile()
	number(2, "SELECT COUNT(*) FROM doku_journal_documents")
	number(2, "SELECT COUNT(*) FROM buku_journals WHERE note LIKE 'Rekonsiliasi otomatis DOKU%' AND actor_id=3")
	check(owner, "GET", dokuReviewPath+"?batch="+batch.Reference, nil, 200, "Reconciled")
	check(owner, "GET", dokuReviewPath+"?batch="+batch.Reference, nil, 200, "Bank credit correction history")
	bank.Set("revision", "1")
	action(owner, "bank-correction", bank, 409)
	postWorkedExample := func() {
		for _, j := range []struct{ kind, ref string }{{"payment", bon.id}, {"payment", order.id}, {"fee", batch.Reference}, {"payout", batch.Reference}} {
			action(owner, "post", url.Values{"kind": {j.kind}, "reference": {j.ref}, "note": {"Reviewed fixture"}}, 303)
		}
	}
	postWorkedExample()
	type snapshot struct {
		events, activity, receipts, paidWeight, collections, stock                               int64
		payouts, payoutItems, imports, bankRows, documents, journals, journalLines, salesCredits int64
		bonDue, receivables, sales, clearing, bank, expense, ledgerNet                           int64
		gross, refundTotal, fees, expectedNet, actual, variance                                  int64
	}
	readSnapshot := func() (v snapshot) {
		t.Helper()
		err := s.QueryRow(`SELECT (SELECT COUNT(*) FROM doku_events),(SELECT COUNT(*) FROM doku_activity),
			(SELECT COUNT(*) FROM bon_receipts),(SELECT COUNT(*) FROM moro_paid_weights),(SELECT COUNT(*) FROM order_alerts WHERE kind='paid'),
			(SELECT kg FROM online_stock WHERE variant='bulat'),
			(SELECT COUNT(*) FROM doku_payouts),(SELECT COUNT(*) FROM doku_payout_items),(SELECT COUNT(*) FROM doku_payout_imports),
			(SELECT COUNT(*) FROM doku_bank_credits),(SELECT COUNT(*) FROM buku_documents),(SELECT COUNT(*) FROM buku_journals),
			COUNT(*),COUNT(*) FILTER (WHERE account='sales' AND side='K'),
			(SELECT due FROM bon_balances WHERE id=1),
			SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FILTER(WHERE account='receivables'),
			SUM(CASE side WHEN 'K' THEN amount ELSE -amount END) FILTER(WHERE account='sales'),
			SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FILTER(WHERE account='clearing'),
			SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FILTER(WHERE account='bank'),
			SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FILTER(WHERE account='expense'),
			SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines`).
			Scan(&v.events, &v.activity, &v.receipts, &v.paidWeight, &v.collections, &v.stock,
				&v.payouts, &v.payoutItems, &v.imports, &v.bankRows, &v.documents, &v.journals, &v.journalLines, &v.salesCredits,
				&v.bonDue, &v.receivables, &v.sales, &v.clearing, &v.bank, &v.expense, &v.ledgerNet)
		if err != nil {
			t.Fatal(err)
		}
		payouts, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, batch.Reference)
		if err != nil || len(payouts) != 1 || !payouts[0].Ready {
			t.Fatalf("snapshot: settlement not fully reconciled: %+v, %v", payouts, err)
		}
		payout := payouts[0]
		v.gross, v.refundTotal, v.fees, v.expectedNet, v.actual, v.variance = payout.Gross, payout.Refunds, payout.Fees.Int64, payout.Expected.Int64, payout.Actual.Int64, payout.Variance.Int64

		return
	}
	beforeReplay := readSnapshot()
	want := snapshot{events: 11, activity: 2, receipts: 1, paidWeight: 1, collections: 1, stock: 10,
		payouts: 1, payoutItems: 2, imports: 2, bankRows: 1, documents: 5, journals: 5, journalLines: 10, salesCredits: 2,
		bonDue: 200000, receivables: 200000, sales: 380000, clearing: 0, bank: 177000, expense: 3000, ledgerNet: 0,
		gross: 180000, refundTotal: 0, fees: 3000, expectedNet: 177000, actual: 177000, variance: 0}
	if beforeReplay != want {
		t.Fatalf("before replay: got %+v, want %+v", beforeReplay, want)
	}
	notify(order, "order-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	notify(bon, "bon-confirmed", merchant, "SUCCESS", "", "IDR", 100000, example, false)
	importBatch(batch)
	importBatch(incomplete)
	action(owner, "bank", bank, 303)
	runReconcile()
	postWorkedExample()
	afterReplay := readSnapshot()
	if afterReplay != beforeReplay {
		t.Fatalf("replay changed persisted records from %+v to %+v", beforeReplay, afterReplay)
	}
	t.Logf("persisted before replay: %+v; after replay: %+v", beforeReplay, afterReplay)

	payouts, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, batch.Reference)
	if err != nil || len(payouts) != 1 {
		t.Fatalf("payout %v, %v", payouts, err)
	}
	b := payouts[0]
	if !b.Ready || b.Gross != 180000 || b.Refunds != 0 || b.Fees.Int64 != 3000 || b.Expected.Int64 != 177000 || b.Actual.Int64 != 177000 || !b.Variance.Valid || b.Variance.Int64 != 0 {
		t.Fatalf("unexpected payout evidence %+v", b)
	}
	number(5, "SELECT COUNT(*) FROM buku_journals")
	number(2, "SELECT COUNT(*) FROM doku_payout_imports")
	number(0, "SELECT COUNT(*) FROM (SELECT journal_id FROM buku_journal_lines GROUP BY journal_id HAVING SUM(CASE side WHEN 'D' THEN amount ELSE -amount END)<>0)")
	number(1, "SELECT COUNT(*) FROM doku_bank_credits")
	number(2, "SELECT COUNT(*) FROM doku_payout_items")
	number(0, "SELECT SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines WHERE account='clearing'")
	number(100000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='receivables' AND side='K'")
	number(380000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='sales' AND side='K'")
	number(177000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='bank' AND side='D'")
	number(3000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='expense' AND side='D'")
	for _, value := range []string{"Rp 180.000", "Rp 3.000", "Rp 177.000", "Simulated later-day bank credit", "Simulated bank evidence"} {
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

	// The same request ID now carries a valid payment for a different order.
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(3,1,'pickup','',80000,0,80000,1,?,?,'refund-payout-offset')`, unix, unix+600)
	exec("INSERT INTO order_lines VALUES(3,'bulat',1,80000); UPDATE online_stock SET kg=kg-1 WHERE variant='bulat'")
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
	number(1, "SELECT COUNT(*) FROM doku_events WHERE source='notification' AND request_id='late-refund'")
	number(1, "SELECT COUNT(*) FROM doku_events WHERE id=? AND digest=? AND outcome='verified'", refundEventID, refundDigest)
	number(1, "SELECT COUNT(*) FROM doku_activity WHERE kind='refund' AND reference=? AND provider_reference=? AND amount=80000", late.Reference, refund.id)
	number(1, "SELECT COUNT(*) FROM doku_attempts WHERE reference=? AND state='refunded'", late.Reference)
	number(1, "SELECT COUNT(*) FROM payment_resolutions WHERE order_id=2 AND choice='refund' AND refund_state='SUCCEEDED' AND provider_reference=?", refund.id)
	number(5, "SELECT COUNT(*) FROM buku_journals")
	post := func(kind, ref string) {
		t.Helper()
		action(owner, "post", url.Values{"kind": {kind}, "reference": {ref}, "note": {"Reviewed separate refund payout fixture"}}, 303)
	}
	post("payment", late.id)
	post("refund", refund.id)
	number(7, "SELECT COUNT(*) FROM buku_journals")
	number(80000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='sales' AND side='D'")

	// The provider deducted the refund from a batch containing two receipts.
	// The extra order is independent of the first worked example's balances.
	const refundBatch = "fixture-refund-payout"
	importBatch(buku.DokuBatch{Reference: refundBatch, Day: "2025-08-19", Source: "Simulated refund payout", EvidenceKind: "fixture", Items: []buku.DokuItem{
		{Reference: late.Reference, ProviderReference: late.id, Kind: "payment", Amount: 80000, Fee: &zero},
		{Reference: refund.Reference, ProviderReference: refund.id, Kind: "refund", Amount: 80000, Fee: &zero},
		{Reference: offset.Reference, ProviderReference: offset.id, Kind: "payment", Amount: 80000, Fee: &zero},
	}})
	action(owner, "bank", url.Values{"reference": {"fixture-refund-bank"}, "payout": {refundBatch}, "day": {"2025-08-20"},
		"amount": {"80000"}, "source": {"Simulated refund payout bank credit"}, "evidence_kind": {"fixture"}}, 303)
	runReconcile()
	number(0, "SELECT COUNT(*) FROM doku_journal_documents WHERE reference='fixture-refund-payout'")
	check(owner, "GET", dokuReviewPath+"?batch="+refundBatch, nil, 200, "Transaction evidence missing")
	notify(offset, "offset-success", merchant, "SUCCESS", "", "IDR", 80000, example, false)
	post("payment", offset.id)
	runReconcile()
	refundPayout, _, err := buku.ReadDokuPayouts(context.Background(), s.DB, refundBatch)
	if err != nil || len(refundPayout) != 1 || !refundPayout[0].Ready || refundPayout[0].Gross != 160000 ||
		refundPayout[0].Refunds != 80000 || refundPayout[0].Expected.Int64 != 80000 ||
		refundPayout[0].Actual.Int64 != 80000 || refundPayout[0].Variance.Int64 != 0 {
		t.Fatalf("refund payout did not reconcile: %+v, %v", refundPayout, err)
	}
	number(1, "SELECT COUNT(*) FROM doku_journal_documents WHERE kind='payout' AND reference='fixture-refund-payout'")
	number(0, "SELECT COUNT(*) FROM doku_journal_documents WHERE kind='fee' AND reference='fixture-refund-payout'")
	check(owner, "GET", dokuReviewPath+"?ref="+refund.id, nil, 200, refundBatch)
	check(owner, "GET", dokuReviewPath+"?batch="+refundBatch, nil, 200, "Simulated refund payout bank credit")
	number(9, "SELECT COUNT(*) FROM buku_journals")
	number(0, "SELECT SUM(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines WHERE account='clearing'")
	number(257000, "SELECT SUM(amount) FROM buku_journal_lines WHERE account='bank' AND side='D'")
	reverse := func(b *authBrowser, code int) {
		ledger(b, "jurnal/balik", url.Values{"id": {"7"}, "day": {"2025-08-21"}, "note": {"Audit reversal fixture"}}, code)
	}
	reverse(staff, 403)
	reverse(owner, 303)
	reverse(owner, 409)
	number(1, "SELECT COUNT(*) FROM buku_journals WHERE reverses=7")
	number(10, "SELECT COUNT(*) FROM buku_journals")
	ledger(owner, "jurnal/balik", url.Values{"id": {"9"}, "day": {"2025-08-21"}, "note": {"Payout reversal fixture"}}, 303)
	runReconcile()
	check(owner, "GET", dokuReviewPath+"?batch="+refundBatch, nil, 200, "Journal entry reversed")
	number(1, "SELECT COUNT(*) FROM buku_journals WHERE reverses=9")
	number(11, "SELECT COUNT(*) FROM buku_journals")

	exec(`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES(2,1,'staff-methods','counter','requested',1,80000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(2,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=2;
		UPDATE bon_pickups SET state='collected' WHERE id=2`)
	check(owner, "POST", "/admin/bon/2/cicilan", url.Values{"channel": {"cash"}, "amount": {"20000"}, "key": {"fixture-cash"}}, 303, "")
	check(owner, "POST", "/admin/bon/2/cicilan", url.Values{"channel": {"transfer"}, "amount": {"30000"}, "key": {"fixture-transfer"}}, 303, "")
	number(30000, "SELECT due FROM bon_balances WHERE id=2")
	number(2, "SELECT COUNT(DISTINCT channel) FROM bon_receipts WHERE pickup_id=2 AND channel IN ('cash','transfer')")

	t.Log("worked example: Bon due 200000; gross 180000, fees 3000, expected and bank 177000, variance 0; five journals including the opening receivable after replay. Separate refund batch: gross 160000, refund 80000, expected and bank 80000, variance 0. Late order did not allocate stock.")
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
	if (doku.Client{}).CheckoutURL("https://jokul.doku.com/checkout/link/fixture") {
		t.Fatal("sandbox accepted a production checkout link")
	}
}

func TestOrderStatusAndDokuErrorUX(t *testing.T) {
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "order-ux.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
	if _, err := s.Exec(`INSERT INTO order_lines VALUES(1,'bulat',1,80000),(2,'bulat',1,80000)`); err != nil {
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
				return &http.Response{StatusCode: http.StatusBadGateway, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("bad gateway"))}, nil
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
	accessCode(t, emptyList, http.StatusOK, `<li class="orders-empty"><p>Belum ada pesanan.</p><a class="button" href="/#produk">Pilih produk</a></li>`)
	accessCode(t, emptyList, http.StatusOK, `<footer class="design">`)
	populatedList := customer.request(http.MethodGet, "/orders", nil)
	accessCode(t, populatedList, http.StatusOK, `<span class="badge" data-status="pending">`)
	accessCode(t, populatedList, http.StatusOK, `<footer class="design">`)
	if strings.Contains(populatedList.Body.String(), "orders-empty") || strings.Contains(populatedList.Body.String(), "Pesan produk") {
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
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "doku-return.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
		{`INSERT INTO order_lines VALUES(1,'bulat',20,80000),(2,'bulat',1,80000)`, nil},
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
}
