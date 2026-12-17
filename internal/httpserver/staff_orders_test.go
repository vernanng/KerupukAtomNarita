package httpserver

import (
	"example.com/go-web-app/internal/sqlite"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func staffFixture(t *testing.T) (*sqlite.Store, http.Handler) {
	t.Helper()
	store := fixtureStore(t)
	_, err := store.Exec(`INSERT INTO accounts(id,phone,role) VALUES(101,'628123456780','staff'),(102,'628123456781','customer');
 INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES
 (41,102,'pickup','',160000,0,160000,2,1000,1900,'a'),
 (42,102,'moro','Moro',240000,0,240000,3,1000,1900,'b'),
 (43,102,'batam','Batam',1680000,50000,1730000,21,1000,1900,'c');
 INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(41,'bulat',2,80000),(42,'panjang',3,80000),(43,'bulat',21,80000);
 UPDATE orders SET status='paid' WHERE id IN(41,42,43);`)
	if err != nil {
		t.Fatal(err)
	}
	for i, id := range []int64{101, 102} {
		_, err = store.Exec("INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,unixepoch()+300)", hash(strings.Repeat([]string{"a", "b"}[i], 64)), id)
		if err != nil {
			t.Fatal(err)
		}
	}
	grantOwnerFixture(t, store, 101, strings.Repeat("a", 64))
	h, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	return store, h
}

func staffRequest(h http.Handler, method, path, session string, form url.Values) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	if form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if session != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: strings.Repeat(session, 64)})
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestStaffPreparationList(t *testing.T) {
	store, h := staffFixture(t)
	for _, s := range []string{"", "b"} {
		if code := staffRequest(h, "GET", "/admin/orders", s, nil).Code; code != 403 && !(s == "" && code == 303) {
			t.Fatalf("non-staff access: %d", code)
		}
	}
	if _, err := store.Exec("UPDATE orders SET status='paid' WHERE id=41; UPDATE order_alerts SET state='unknown' WHERE order_id=41 AND kind='paid'"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(41,'warna-warna-bulat',1,80000);"); err != nil {
		t.Fatal(err)
	}
	w := staffRequest(h, "GET", "/admin/orders", "a", nil)
	for _, want := range []string{"Order #41", "Bulat · 2 kg", "Warna Warni Bulat · 1 kg", "etalase-warna-warni-bulat.webp", "Delivery to a Batam address", "1.730.000", "628123456781", "unconfirmed"} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("missing %s: %s", want, w.Body.String())
		}
	}
	if strings.Count(w.Body.String(), "Order #41") != 1 {
		t.Fatal("duplicate preparation entry")
	}
}

func TestStaffOrderPages(t *testing.T) {
	store, h := staffFixture(t)
	_, err := store.Exec(`WITH RECURSIVE ids(id) AS (SELECT 100 UNION ALL SELECT id+1 FROM ids WHERE id<160)
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key)
		SELECT id,102,'batam','Synthetic',160000,40000,200000,2,1000,2000,
		CASE WHEN id=100 THEN 'pending' WHEN id=101 THEN 'late_paid' ELSE 'paid' END,'staff-page-'||id FROM ids;
		INSERT INTO order_lines(order_id,variant,kg,unit_price) SELECT id,'bulat',1,80000 FROM orders WHERE id>=100;
		INSERT INTO order_lines(order_id,variant,kg,unit_price) SELECT id,'panjang',1,80000 FROM orders WHERE id>=100;
		INSERT INTO order_alerts(order_id,kind) SELECT id,'dispatched' FROM orders WHERE id BETWEEN 148 AND 160;`)
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, count int, want, omit []string) {
		t.Helper()
		res := staffRequest(h, "GET", path, "a", nil)
		body := res.Body.String()
		if res.Code != 200 || strings.Count(body, `class="ticket"`) != count {
			t.Fatalf("%s: HTTP %d, cards %d; want 200 and %d", path, res.Code, strings.Count(body, `class="ticket"`), count)
		}
		for _, value := range want {
			if !strings.Contains(body, value) {
				t.Errorf("%s missing %q", path, value)
			}
		}
		for _, value := range omit {
			if strings.Contains(body, value) {
				t.Errorf("%s unexpectedly shows %q", path, value)
			}
		}
	}
	get("/admin/orders", 25, []string{`id="pesanan-147"`, `id="pesanan-123"`, `?sebelum=123`, "Bulat · 1 kg", "Panjang · 1 kg"}, []string{`id="pesanan-148"`, `id="pesanan-122"`})
	get("/admin/orders?sebelum=123", 25, []string{`id="pesanan-122"`, `id="pesanan-101"`, `?sesudah=122`, "Resolve payment"}, []string{`id="pesanan-123"`, `id="pesanan-100"`, "Older orders"})
	get("/admin/orders?sesudah=122", 25, []string{`id="pesanan-147"`, `id="pesanan-123"`, `?sebelum=123`}, []string{`id="pesanan-122"`, "Newer orders"})
	get("/admin/orders?riwayat=1", 25, []string{`id="pesanan-160"`, `id="pesanan-136"`, `?riwayat=1&amp;sebelum=136`, "Dispatched"}, []string{`id="pesanan-135"`})
	get("/admin/orders?pesanan=160", 1, []string{`id="pesanan-160"`, "Dispatched"}, []string{`id="pesanan-159"`})
	for _, path := range []string{"/admin/orders?sebelum=abc", "/admin/orders?sebelum=123&sesudah=122", "/admin/orders?pesanan=160&pesanan=159"} {
		if got := staffRequest(h, "GET", path, "a", nil).Code; got != 400 {
			t.Errorf("%s: HTTP %d, want 400", path, got)
		}
	}
	if got := staffRequest(h, "GET", "/admin/orders?pesanan=160", "b", nil).Code; got != 403 {
		t.Errorf("direct order exposed to non-staff: HTTP %d", got)
	}
	if got := staffRequest(h, "GET", "/admin/orders?pesanan=100", "a", nil).Code; got != 404 {
		t.Errorf("pending online order is visible outside sandbox: HTTP %d", got)
	}
	sandbox, err := serverWithDoku(store, nil, "", &dokuPayments{store: store})
	if err != nil {
		t.Fatal(err)
	}
	res := staffRequest(sandbox, "GET", "/admin/orders?sebelum=123", "a", nil)
	if res.Code != 200 || !strings.Contains(res.Body.String(), `id="pesanan-100"`) {
		t.Fatal("pending sandbox order is missing from actionable pages")
	}
}

func TestOwnerOnlyPaymentResolutionAndRefundLabels(t *testing.T) {
	store, h := staffFixture(t)
	accessExec(t, store, `INSERT INTO accounts(id,role) VALUES(103,'staff');
        UPDATE orders SET status='late_paid' WHERE id=41;
        INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency,state)
        VALUES('sale','pay-request',41,160000,'IDR','paid');
        INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
        VALUES('sale','payment','pay-request',160000,'VA',1000,'notification');`)
	accessExec(t, store, "INSERT INTO sessions VALUES(?,103,unixepoch()+300)", hash(strings.Repeat("c", 64)))
	const ticket = "/admin/orders?pesanan=41"
	const link = "/orders/41/resolution"
	owner := staffRequest(h, "GET", ticket, "a", nil)
	accessCode(t, owner, 200, `href="`+link+`"`)
	accessCode(t, owner, 200, "Payment time")
	// The outer /admin/ guard admits verified owners only, even for a staff role.
	accessCode(t, staffRequest(h, "GET", ticket, "c", nil), http.StatusForbidden, "Verified owner access is required.")
	accessCode(t, staffRequest(h, "GET", link, "a", nil), http.StatusOK, "")
	accessCode(t, staffRequest(h, "GET", link, "c", nil), 404, "")
	accessCode(t, staffRequest(h, "GET", "/orders/41", "b", nil), 200, "Waktu pembayaran")
	accessExec(t, store, `UPDATE orders SET status='refunded' WHERE id=41;
        UPDATE doku_attempts SET state='refunded' WHERE order_id=41;
        INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
        VALUES('sale','refund','refund-request',160000,'VA',2000,'notification');`)
	refunded := staffRequest(h, "GET", "/orders/41", "b", nil)
	accessCode(t, refunded, 200, "Waktu pengembalian dana</dt><dd>"+wibPaymentTime(2000))
	enabled, err := serverWithDoku(store, nil, "", &dokuPayments{store: store, ready: true})
	if err != nil {
		t.Fatal(err)
	}
	accessCode(t, staffRequest(enabled, "GET", ticket, "a", nil), 200, "Refund time</dt><dd>"+adminPaymentTime(2000))
}
