package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/xendit"
)

func lateFixture(t *testing.T) (*payments, resolution) {
	t.Helper()
	p, _ := paymentFixture(t)
	ctx := context.Background()
	for _, q := range []string{
		"UPDATE orders SET expires_at=1",
		"INSERT INTO xendit_attempts(order_id,reference,created_at,session_id) VALUES(1,'order-test',1,'ps-test')",
	} {
		if _, err := p.store.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.store.ExpireOrders(ctx, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	// Another existing order holds all 21 released kilograms.
	now := time.Now().Unix()
	if _, err := p.store.Exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(2,2,'pickup','',1680000,0,1680000,21,?,?,'second')`, now, now+900); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(2,'bulat',21,80000)",
		"UPDATE online_stock SET kg=0 WHERE variant='bulat'",
	} {
		if _, err := p.store.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.confirm(ctx, xendit.Session{Reference: "order-test", ID: "ps-test", PaymentID: "py-test", Amount: 1730000}); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := p.store.QueryRow("SELECT status FROM orders WHERE id=1").Scan(&status); err != nil || status != "late_paid" {
		t.Fatalf("late payment %s %v", status, err)
	}
	return p, resolution{ID: 1, AccountID: 1, Total: 1730000, Reference: "refund-order-test", PaymentID: "py-test", Today: "2026-12-04", Provider: "Xendit"}
}

func resolutionForm(action, date string) *http.Request {
	values := url.Values{"action": {action}, "date": {date}}
	r := httptest.NewRequest("POST", "/orders/1/resolution", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestReplacementStock(t *testing.T) {
	p, v := lateFixture(t)
	if err := p.applyResolution(resolutionForm("offer", "2026-12-08"), v); !errors.Is(err, errResolutionConflict) {
		t.Fatal("customer offered a date", err)
	}
	v.Staff = true
	if err := p.applyResolution(resolutionForm("offer", "2026-12-08"), v); err != nil {
		t.Fatal(err)
	}
	v.Staff = false
	if err := p.applyResolution(resolutionForm("wait", "2026-12-09"), v); !errors.Is(err, errResolutionConflict) {
		t.Fatal("wrong date accepted", err)
	}
	if err := p.applyResolution(resolutionForm("wait", "2026-12-08"), v); err != nil {
		t.Fatal(err)
	}
	v.Staff = true
	v.Choice = "wait"
	if err := p.applyResolution(resolutionForm("allocate", ""), v); !errors.Is(err, errResolutionConflict) {
		t.Fatal("missing stock accepted", err)
	}
	if _, err := p.store.Exec("UPDATE online_stock SET kg=25 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	if err := p.applyResolution(resolutionForm("allocate", ""), v); err != nil {
		t.Fatal(err)
	}
	if err := p.applyResolution(resolutionForm("allocate", ""), v); !errors.Is(err, errResolutionConflict) {
		t.Fatal("duplicate allocation", err)
	}
	var kg int
	var status string
	if err := p.store.QueryRow("SELECT kg,(SELECT status FROM orders WHERE id=1) FROM online_stock WHERE variant='bulat'").Scan(&kg, &status); err != nil || kg != 4 || status != "paid" {
		t.Fatalf("replacement stock=%d order=%s err=%v", kg, status, err)
	}
}

func TestFullRefund(t *testing.T) {
	p, v := lateFixture(t)
	refund := xendit.Refund{ID: "rfd-test", Reference: v.Reference, Amount: 1730000, PaymentID: v.PaymentID, Currency: "IDR", BusinessID: p.business, Status: "PENDING"}
	var postCount int
	p.client.HTTP = &http.Client{Transport: xenditTransport(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("api-version") != "2024-11-11" {
			t.Fatal("missing version")
		}
		if r.Method != http.MethodPost {
			t.Fatalf("unexpected Xendit request %s %s", r.Method, r.URL.Path)
		}
		postCount++
		var request xendit.Refund
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Amount != 21*80000+50000 || request.Reference != v.Reference || request.PaymentID != v.PaymentID {
			t.Fatalf("refund request %+v %v", request, err)
		}
		b, _ := json.Marshal(refund)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(b))}, nil
	})}
	if err := p.applyResolution(resolutionForm("refund", ""), v); err != nil {
		t.Fatal(err)
	}
	v.Choice = "refund"
	if err := p.applyResolution(resolutionForm("refund", ""), v); err != nil {
		t.Fatal(err)
	}
	v.Staff = true
	if err := p.applyResolution(resolutionForm("reconcile", ""), v); !errors.Is(err, errXenditRefundCheckRetired) {
		t.Fatalf("staff refund check: %v", err)
	}
	fire := func(data xendit.Refund, token string) int {
		payload, _ := json.Marshal(map[string]any{"event": "refund.succeeded", "business_id": p.business, "data": data})
		r := httptest.NewRequest("POST", "/webhooks/xendit/refund", bytes.NewReader(payload))
		r.Header.Set("x-callback-token", token)
		w := httptest.NewRecorder()
		p.refundWebhook(w, r)
		return w.Code
	}
	refund.Status = "SUCCEEDED"
	bad := refund
	bad.Amount -= 50000
	if fire(refund, "wrong") != 401 || fire(bad, p.token) != 422 {
		t.Fatal("invalid refund accepted")
	}
	for i := 0; i < 2; i++ {
		if code := fire(refund, p.token); code != 200 {
			t.Fatalf("verified refund HTTP %d", code)
		}
	}
	var status string
	if err := p.store.QueryRow("SELECT status FROM orders WHERE id=1").Scan(&status); err != nil || status != "refunded" || postCount != 1 {
		t.Fatalf("refund status=%s provider requests=%d err=%v", status, postCount, err)
	}
	// Refunding the first shopper must preserve their earned Moro status, the
	// second shopper's inventory and exactly one original staff notice.
	var eligible, held, alerts int
	if err := p.store.QueryRow(`SELECT
	 (SELECT COUNT(*) FROM moro_delivery_eligibility WHERE account_id=1),
	 (SELECT kg FROM order_lines WHERE order_id=(SELECT id FROM orders WHERE account_id=2)),
	 (SELECT COUNT(*) FROM order_alerts WHERE order_id=1 AND kind='paid')`).Scan(&eligible, &held, &alerts); err != nil || eligible != 1 || held != 21 || alerts != 1 {
		t.Fatalf("loyalty=%d other hold=%d staff notices=%d err=%v", eligible, held, alerts, err)
	}
}

func TestStaffXenditRefundCheckRetired(t *testing.T) {
	t.Setenv("XENDIT_SECRET_KEY", "")
	p, _ := lateFixture(t)
	if _, err := p.store.Exec(`INSERT INTO payment_resolutions(order_id,choice,refund_state,refund_id,provider_reference,submitted_at)
		VALUES(1,'refund','FAILED','rfd-first','refund-order-test',123);
		UPDATE accounts SET role='staff' WHERE id=2;`); err != nil {
		t.Fatal(err)
	}
	cookie := strings.Repeat("b", 64)
	if _, err := p.store.Exec("INSERT INTO sessions VALUES(?,2,?)", hash(cookie), time.Now().Add(time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	handler, err := serverWithDoku(p.store, nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	staff := authBrowser{t: t, handler: handler, cookies: map[string]*http.Cookie{sessionCookie: {Name: sessionCookie, Value: cookie}}}
	const path = "/orders/1/resolution"
	page := staff.request(http.MethodGet, path, nil)
	accessCode(t, page, http.StatusOK, "Pengembalian dana gagal.")
	if strings.Contains(page.Body.String(), `value="reconcile"`) {
		t.Fatal("staff still see the Xendit refund check")
	}
	accessCode(t, staff.request(http.MethodPost, path, url.Values{"action": {"reconcile"}}), http.StatusGone, "sudah dihentikan")
	var ref, refundID, state, status string
	var submitted int
	if err := p.store.QueryRow(`SELECT r.provider_reference,r.refund_id,r.refund_state,r.submitted_at,o.status
		FROM payment_resolutions r JOIN orders o ON o.id=r.order_id WHERE o.id=1`).Scan(&ref, &refundID, &state, &submitted, &status); err != nil {
		t.Fatal(err)
	}
	if ref != "refund-order-test" || refundID != "rfd-first" || state != "FAILED" || submitted != 123 || status != "late_paid" {
		t.Fatalf("refund record changed: %s %s %s %d %s", ref, refundID, state, submitted, status)
	}
}
