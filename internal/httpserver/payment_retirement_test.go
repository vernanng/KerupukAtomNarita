package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestHistoricalPaymentHolds(t *testing.T) {
	configureDokuCheckoutFixture(t)
	store, browser := authFixture(t, nil)
	customer, owner := browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, owner, 2, "owner")
	grantOwnerFixture(t, store, 2, owner.cookies[sessionCookie].Value)
	if _, err := store.Exec(`
		UPDATE online_stock SET kg=9 WHERE variant='bulat';
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(1,1,'pickup','',80000,0,80000,1,unixepoch(),unixepoch()+900,'old-order');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',1,80000);
		INSERT INTO order_payment_holds VALUES(1);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total)
		VALUES(1,1,'old-bon','counter','requested',2,160000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,2);
		UPDATE bon_pickups SET state='reserved',approved_by=2 WHERE id=1;
		UPDATE bon_pickups SET state='collected' WHERE id=1;
		INSERT INTO bon_receipts(pickup_id,amount,channel,reference)
		VALUES(1,20000,'doku','historical-receipt');
		INSERT INTO bon_payment_holds VALUES(1,100000);
	`); err != nil {
		t.Fatal(err)
	}

	noRetiredUI := func(b *authBrowser, path, visible, action string) {
		t.Helper()
		page := b.request("GET", path, nil)
		accessCode(t, page, http.StatusOK, visible)
		html := strings.ToLower(page.Body.String())
		if action != "" && strings.Contains(html, action) {
			t.Fatalf("retired control is visible at %s", path)
		}
	}
	accessCode(t, owner.request("GET", "/admin/buku", nil), http.StatusNotFound, "")
	checkPaymentFollowUp(t, customer, "pending", "contact_store", "Jangan bayar lagi")
	noRetiredUI(customer, "/orders/1", "memeriksa pembayaran sebelumnya", `action="/orders/1/pay"`)
	noRetiredUI(customer, "/bon/1", "Rp 140.000", `action="/bon/1/bayar"`)
	accessCode(t, customer.request("GET", "/bon/1", nil), http.StatusOK, "Hubungi toko untuk memeriksa cicilan sebelumnya.")
	accessCode(t, customer.request("POST", "/orders/1/pay", nil), http.StatusConflict, "")
	accessCode(t, customer.request("POST", "/bon/1/bayar", url.Values{"amount": {"140000"}}), http.StatusConflict, "")
	accessCode(t, owner.request("POST", "/admin/bon/1/cicilan", url.Values{
		"channel": {"cash"}, "amount": {"50000"}, "key": {"fixture-cash"},
	}), http.StatusConflict, "")

	for query, want := range map[string]int64{
		"SELECT COUNT(*) FROM doku_attempts":                0,
		"SELECT COUNT(*) FROM bon_payment_holds":            1,
		"SELECT due FROM bon_balances WHERE id=1":           140000,
		"SELECT kg FROM online_stock WHERE variant='bulat'": 9,
	} {
		var got int64
		if err := store.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %d, want %d (%v)", query, got, want, err)
		}
	}
}
