package httpserver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMobileResolution(t *testing.T) {
	s, browser := authFixture(t, nil)
	customer, other := browser(), browser()
	legacySession(t, s, customer, 1, "customer")
	legacySession(t, s, other, 2, "customer")
	account := map[string]string{"Authorization": "Bearer " + customer.cookies[sessionCookie].Value}
	wrong := map[string]string{"Authorization": "Bearer " + other.cookies[sessionCookie].Value}
	secret := hash("synthetic guest")
	guest := map[string]string{"X-Order-Token": iosGuestOrderToken(2, secret)}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,guest_browser_hash,guest_name,contact_phone) VALUES
 (1,1,'batam','Batam Kota',80000,40000,120000,1,1000,1900,'one','late_paid',NULL,NULL,NULL),
 (2,NULL,'batam','Batam Kota',80000,40000,120000,1,1000,1900,'two','late_paid',?,'Test','081234567890')`, secret)
	mux := http.NewServeMux()
	registerIOSOrders(mux, s, nil, nil)
	const first = "/orders/1/resolution"
	const second = "/orders/2/resolution"
	const refund = `{"choice":"refund"}`
	const wait = `{"choice":"wait","date":"2099-01-02"}`
	call := func(path string, headers map[string]string, body string, status int) buyerResolution {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		var result buyerResolution
		iosOrderRequest(t, mux, method, path, body, headers, status, &result)
		return result
	}
	call(first, nil, "", 401)
	call(first, wrong, refund, 404)
	call(second, account, refund, 404)
	call(second, map[string]string{"X-Order-Token": iosGuestOrderToken(1, secret)}, refund, 404)
	call(first, account, refund, 409)
	exec(`INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency,state)
 VALUES('a','req1',1,120000,'IDR','paid'),('b','req2',2,120000,'IDR','paid');
 INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
 VALUES('a','payment','req1',120000,'VIRTUAL_ACCOUNT_DOKU',2000,'status'),('b','payment','req2',120000,'VIRTUAL_ACCOUNT_DOKU',2000,'status');
 INSERT INTO payment_resolutions(order_id,offered_date) VALUES(1,'2000-01-01')`)
	call(first, account, `{"choice":"allocate"}`, 409)
	call(first, account, `{"choice":"refund","staff":true}`, 400)
	call(first, account, `{"choice":"wait","date":"2000-01-01"}`, 409)
	// Simulate a request loaded on the offer day and submitted after midnight WIB.
	stale := resolution{ID: 1, buyer: checkoutBuyer{account: 1}}
	api := orderResolution{store: s}
	req := httptest.NewRequest("POST", first, nil)
	if err := api.loadResolution(req, &stale); err != nil {
		t.Fatal(err)
	}
	stale.Today = stale.OfferedDate
	if err := api.recordChoice(req, stale, "wait", stale.OfferedDate); !errors.Is(err, errResolutionConflict) {
		t.Fatalf("accepted expired offer using stale request date: %v", err)
	}
	exec("UPDATE payment_resolutions SET offered_date='2099-01-02'")
	call(first, account, `{"choice":"wait","date":"2099-01-03"}`, 409)
	if v := call(first, account, "", 200); v.WaitDate != "2099-01-02" || !v.CanRefund || v.ID != 1 {
		t.Fatal(v)
	}
	call(first, account, wait, 200)
	if v := call(first, account, wait, 200); v.CanRefund || v.WaitDate != "" || !strings.Contains(v.Message, "2099-01-02") {
		t.Fatal(v)
	}
	call(first, account, refund, 409)
	if v := call(second, guest, "", 200); !v.CanRefund || v.WaitDate != "" {
		t.Fatal(v)
	}
	call(second, guest, refund, 200)
	var state string
	if err := s.QueryRow("SELECT refund_state FROM payment_resolutions WHERE order_id=2").Scan(&state); err != nil || state != "REQUESTED" {
		t.Fatal(state, err)
	}
	exec("UPDATE payment_resolutions SET refund_state='FAILED' WHERE order_id=2")
	if v := call(second, guest, refund, 200); v.CanRefund || !strings.Contains(v.Message, "gagal") {
		t.Fatal(v)
	}
	exec("UPDATE orders SET status='refunded' WHERE id=2")
	call(second, guest, refund, 409)
	if v := call(second, guest, "", 200); v.CanRefund || !strings.Contains(v.Message, "dikonfirmasi") {
		t.Fatal(v)
	}

	// Two clients both saw the same valid offer. Exactly one write may win.
	exec("UPDATE payment_resolutions SET choice='' WHERE order_id=1")
	p := orderResolution{store: s}
	r := httptest.NewRequest("POST", first, nil)
	v := resolution{ID: 1, buyer: checkoutBuyer{account: 1}}
	if err := p.loadResolution(r, &v); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	go func() { results <- p.recordChoice(r, v, "wait", v.OfferedDate) }()
	go func() { results <- p.recordChoice(r, v, "refund", "") }()
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, errResolutionConflict)) || (b == nil && errors.Is(a, errResolutionConflict))) {
		t.Fatalf("racing decisions: %v, %v", a, b)
	}
}
