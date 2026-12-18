package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestReplacementStock(t *testing.T) {
	store, browser := authFixture(t, nil)
	customer, staff, formerStaff := browser(), browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, formerStaff, 3, "staff")
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)
	if _, err := store.Exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'batam','Batam Kota',1600000,40000,1640000,20,1000,1900,'late-stock','late_paid');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',20,80000);
		INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency,state)
		VALUES('late-stock-invoice','late-stock-request',1,1640000,'IDR','paid');
		INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
		VALUES('late-stock-invoice','payment','late-stock-request',1640000,'VIRTUAL_ACCOUNT_DOKU',2000,'status');`); err != nil {
		t.Fatal(err)
	}
	const path = "/orders/1/resolution"
	const conflict = "Periksa kembali pilihan, tanggal, dan ketersediaan stok."
	// The form was loaded before midnight WIB, but the write happens after midnight.
	stale := resolution{ID: 1, Staff: true, Today: "2000-01-01"}
	request := httptest.NewRequest(http.MethodPost, path, nil)
	request.PostForm = url.Values{"action": {"offer"}, "date": {stale.Today}}
	if err := (orderResolution{store: store}).applyResolution(request, stale); err != errResolutionConflict {
		t.Fatalf("expired staff offer: %v", err)
	}
	offered := time.Now().UTC().AddDate(0, 0, 2)
	day := offered.Format(time.DateOnly)
	offer := url.Values{"action": {"offer"}, "date": {day}}
	allocate := url.Values{"action": {"allocate"}}
	accessCode(t, browser().request(http.MethodGet, path, nil), http.StatusUnauthorized, "Masuk untuk melihat pesanan.")
	customerPage := customer.request(http.MethodGet, path, nil)
	accessCode(t, customerPage, http.StatusOK, `class="design sheet commerce-sheet"`)
	accessCode(t, customerPage, http.StatusOK, `<footer class="design">`)
	staffPage := staff.request(http.MethodGet, path, nil)
	accessCode(t, staffPage, http.StatusOK, `class="sheet"`)
	if strings.Contains(staffPage.Body.String(), "commerce-sheet") || strings.Contains(staffPage.Body.String(), `<footer class="design">`) {
		t.Fatal("staff resolution page used customer commerce layout or footer")
	}
	accessCode(t, customer.request(http.MethodPost, path, offer), http.StatusConflict, conflict)
	accessCode(t, formerStaff.request(http.MethodGet, path, nil), 404, "")
	accessCode(t, formerStaff.request(http.MethodPost, path, offer), 404, "")
	if _, err := store.Exec("INSERT INTO payment_resolutions(order_id,offered_date) VALUES(1,'2000-01-01')"); err != nil {
		t.Fatal(err)
	}
	expired := customer.request(http.MethodGet, path, nil)
	accessCode(t, expired, http.StatusOK, `value="refund"`)
	if strings.Contains(expired.Body.String(), `value="wait"`) || strings.Contains(expired.Body.String(), "2000-01-01") {
		t.Fatal("expired restock offer still presented to buyer")
	}
	accessCode(t, customer.request(http.MethodPost, path, url.Values{"action": {"wait"}, "date": {"2000-01-01"}}), http.StatusConflict, conflict)
	expectRedirect(t, staff.request(http.MethodPost, path, offer), path)
	accessCode(t, customer.request(http.MethodGet, path, nil), http.StatusOK, `value="wait"`)
	accessCode(t, staff.request(http.MethodPost, path, allocate), http.StatusConflict, "Check the selected action, date and stock availability.")
	accessCode(t, customer.request(http.MethodPost, path, url.Values{"action": {"wait"}, "date": {offered.AddDate(0, 0, 1).Format(time.DateOnly)}}), http.StatusConflict, conflict)
	expectRedirect(t, customer.request(http.MethodPost, path, url.Values{"action": {"wait"}, "date": {day}}), path)
	accessCode(t, staff.request(http.MethodGet, path, nil), http.StatusOK, "Allocate replacement stock")
	checkPaymentFollowUp(t, customer, "late_paid", "awaiting_stock", "Anda memilih menunggu stok pengganti")
	accessCode(t, customer.request(http.MethodPost, path, allocate), http.StatusConflict, conflict)
	accessCode(t, staff.request(http.MethodPost, path, allocate), http.StatusConflict, "Check the selected action, date and stock availability.")
	if _, err := store.Exec("UPDATE online_stock SET kg=45 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	expectRedirect(t, staff.request(http.MethodPost, path, allocate), path)
	expectRedirect(t, staff.request(http.MethodPost, path, allocate), path)
	accessCode(t, staff.request(http.MethodGet, path, nil), http.StatusOK, "Replacement stock is reserved")
	checkPaymentFollowUp(t, customer, "paid", "", "Pembayaran sudah terverifikasi")
	var kg int
	var status string
	if err := store.QueryRow("SELECT kg,(SELECT status FROM orders WHERE id=1) FROM online_stock WHERE variant='bulat'").Scan(&kg, &status); err != nil || kg != 25 || status != "paid" {
		t.Fatalf("replacement stock=%d order=%s err=%v", kg, status, err)
	}
}

func TestHistoricalRefundRemainsReadOnly(t *testing.T) {
	store, browser := authFixture(t, nil)
	staff := browser()
	legacySession(t, store, staff, 2, "owner")
	grantOwnerFixture(t, store, 2, staff.cookies[sessionCookie].Value)
	customer := browser()
	legacySession(t, store, customer, 1, "customer")
	if _, err := store.Exec(`
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',80000,0,80000,1,1000,1900,'late-order','late_paid');
		INSERT INTO payment_resolutions(order_id,choice,refund_state,refund_id,provider_reference,submitted_at)
		VALUES(1,'refund','FAILED','rfd-first','refund-order-test',123);`); err != nil {
		t.Fatal(err)
	}
	const path = "/orders/1/resolution"
	checkPaymentFollowUp(t, customer, "late_paid", "refund_failed", "Pengembalian dana gagal")
	// Redacted return links do not establish ownership.
	req, err := http.NewRequest("GET", testOrigin+"/orders/1", nil)
	if err != nil {
		t.Fatal(err)
	}
	limited, err := loadOrderSummary(req, store, 1, true, false, nil)
	if err != nil || limited.PaymentFollowUp != "" {
		t.Fatal("refund choice on limited receipt", err)
	}
	iosOrderRequest(t, customer.handler, "GET", "/orders/1", "", map[string]string{"Authorization": "Bearer " + staff.cookies[sessionCookie].Value}, 404, nil)
	page := staff.request(http.MethodGet, path, nil)
	accessCode(t, page, http.StatusOK, "The refund failed")
	if strings.Contains(page.Body.String(), `value="reconcile"`) {
		t.Fatal("staff still see the historical refund check")
	}
	accessCode(t, staff.request(http.MethodPost, path, url.Values{"action": {"reconcile"}}), http.StatusConflict, "Review the order")
	var ref, refundID, state, status string
	var submitted int
	if err := store.QueryRow(`SELECT r.provider_reference,r.refund_id,r.refund_state,r.submitted_at,o.status
		FROM payment_resolutions r JOIN orders o ON o.id=r.order_id WHERE o.id=1`).Scan(&ref, &refundID, &state, &submitted, &status); err != nil {
		t.Fatal(err)
	}
	if ref != "refund-order-test" || refundID != "rfd-first" || state != "FAILED" || submitted != 123 || status != "late_paid" {
		t.Fatalf("refund record changed: %s %s %s %d %s", ref, refundID, state, submitted, status)
	}
}

func checkPaymentFollowUp(t *testing.T, customer *authBrowser, status, followUp, message string) {
	t.Helper()
	page := customer.request("GET", "/orders/1", nil)
	accessCode(t, page, 200, message)
	if strings.Contains(page.Body.String(), `action="/orders/1/pay"`) {
		t.Fatal("unexpected payment action")
	}
	headers := map[string]string{"Authorization": "Bearer " + customer.cookies[sessionCookie].Value}
	var receipt iosOrder
	iosOrderRequest(t, customer.handler, "GET", "/orders/1", "", headers, 200, &receipt)
	var list struct {
		Orders []iosOrder `json:"orders"`
	}
	iosOrderRequest(t, customer.handler, "GET", "/orders", "", headers, 200, &list)
	if len(list.Orders) != 1 {
		t.Fatal("expected one order")
	}
	for _, order := range []iosOrder{receipt, list.Orders[0]} {
		if order.Status != status || order.PaymentFollowUp != followUp || order.CanPay || order.CanCheckPayment {
			t.Errorf("status=%s follow-up=%s pay=%v check=%v", order.Status, order.PaymentFollowUp, order.CanPay, order.CanCheckPayment)
		}
	}
}
