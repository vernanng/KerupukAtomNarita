package httpserver

import (
	"example.com/go-web-app/internal/sqlite"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func staffFixture(t *testing.T) (*sqlite.Store, http.Handler) {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "staff.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	_, err = store.Exec(`INSERT INTO accounts(id,phone,role) VALUES(101,'628123456780','staff'),(102,'628123456781','customer');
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
		if code := staffRequest(h, "GET", "/staff/orders", s, nil).Code; code != 403 {
			t.Fatalf("non-staff access: %d", code)
		}
	}
	if _, err := store.Exec("UPDATE orders SET status='paid' WHERE id=41; UPDATE order_alerts SET state='unknown' WHERE order_id=41 AND kind='paid'"); err != nil {
		t.Fatal(err)
	}
	w := staffRequest(h, "GET", "/staff/orders", "a", nil)
	for _, want := range []string{"Pesanan #41", "Bulat · 2 kg", "Antar ke alamat di Batam", "1.730.000", "628123456781", "belum terkonfirmasi"} {
		if w.Code != 200 || !strings.Contains(w.Body.String(), want) {
			t.Fatalf("missing %s: %s", want, w.Body.String())
		}
	}
	if strings.Count(w.Body.String(), "Pesanan #41") != 1 {
		t.Fatal("duplicate preparation entry")
	}
}
