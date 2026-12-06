package httpserver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func resolutionForm(action, date string) *http.Request {
	values := url.Values{"action": {action}, "date": {date}}
	r := httptest.NewRequest("POST", "/orders/1/resolution", strings.NewReader(values.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestReplacementStock(t *testing.T) {
	store, _ := authFixture(t, nil)
	if _, err := store.Exec(`INSERT INTO accounts(id,role) VALUES(1,'customer');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'batam','Batam Kota',1600000,40000,1640000,20,1000,1900,'late-stock','late_paid');
		INSERT INTO order_lines VALUES(1,'bulat',20,80000);`); err != nil {
		t.Fatal(err)
	}
	p := orderResolution{store: store}
	v := resolution{ID: 1, Today: "2026-12-04"}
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
	if err := p.store.QueryRow("SELECT kg,(SELECT status FROM orders WHERE id=1) FROM online_stock WHERE variant='bulat'").Scan(&kg, &status); err != nil || kg != 5 || status != "paid" {
		t.Fatalf("replacement stock=%d order=%s err=%v", kg, status, err)
	}
}

func TestHistoricalRefundRemainsReadOnly(t *testing.T) {
	store, browser := authFixture(t, nil)
	staff := browser()
	legacySession(t, store, staff, 2, "staff")
	if _, err := store.Exec(`INSERT INTO accounts(id,role) VALUES(1,'customer');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',80000,0,80000,1,1000,1900,'late-order','late_paid');
		INSERT INTO payment_resolutions(order_id,choice,refund_state,refund_id,provider_reference,submitted_at)
		VALUES(1,'refund','FAILED','rfd-first','refund-order-test',123);`); err != nil {
		t.Fatal(err)
	}
	const path = "/orders/1/resolution"
	page := staff.request(http.MethodGet, path, nil)
	accessCode(t, page, http.StatusOK, "Pengembalian dana gagal.")
	if strings.Contains(page.Body.String(), `value="reconcile"`) {
		t.Fatal("staff still see the historical refund check")
	}
	accessCode(t, staff.request(http.MethodPost, path, url.Values{"action": {"reconcile"}}), http.StatusConflict, "Hubungi toko")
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
