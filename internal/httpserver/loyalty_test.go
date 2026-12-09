package httpserver

import (
	"example.com/go-web-app/internal/sqlite"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMoroEligibility(t *testing.T) {
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "eligibility.db"))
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
	exec("INSERT INTO accounts(id,phone,role) VALUES(1,'628111111111','customer'),(2,'628111111112','owner'),(3,'628111111113','staff'),(4,'628111111114','customer')")
	exec("INSERT INTO orders(account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES(1,'pickup','',640000,0,640000,8,1,901,'a'),(1,'pickup','',160000,0,160000,2,1,901,'b')")
	assertEligible := func(account int64, want bool) {
		t.Helper()
		var eligible bool
		err := s.QueryRow("SELECT EXISTS(SELECT 1 FROM moro_delivery_eligibility WHERE account_id=?)", account).Scan(&eligible)
		if err != nil || eligible != want {
			t.Fatal(account, eligible, err, want)
		}
	}
	exec("UPDATE orders SET status='late_paid' WHERE request_key='a'")
	exec("UPDATE orders SET status='paid' WHERE request_key='a'")
	assertEligible(1, false)
	exec("UPDATE orders SET status='paid' WHERE request_key='b'")
	assertEligible(1, true)
	exec("UPDATE orders SET status='refunded' WHERE request_key='b'")
	assertEligible(1, true)
	var kg int
	var method string
	if err = s.QueryRow("SELECT SUM(kg) FROM moro_paid_weights").Scan(&kg); err != nil || kg != 10 {
		t.Fatal(kg, err)
	}
	if err = s.QueryRow("SELECT method FROM orders WHERE request_key='b'").Scan(&method); err != nil || method != "pickup" {
		t.Fatal(method, err)
	}
	h, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	cookies := map[int]string{}
	for _, id := range []int{1, 2, 3} {
		key, err := token()
		if err != nil {
			t.Fatal(err)
		}
		exec("INSERT INTO sessions VALUES(?,?,?)", hash(key), id, time.Now().Unix()+900)
		cookies[id] = key
	}
	grantOwnerFixture(t, s, 2, cookies[2])
	exec("INSERT INTO moro_delivery_delegates VALUES(3)")
	post := func(id int, action, phone string, want int) {
		t.Helper()
		v := url.Values{"action": {action}, "phone": {phone}}
		r := httptest.NewRequest("POST", "/admin/delivery", strings.NewReader(v.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookies[id]})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%v %s: %v %s", id, action, w.Code, w.Body.String())
		}
	}
	post(1, "approve", "628111111114", 403)
	post(3, "approve", "628111111114", 403)
	assertEligible(4, false)
	post(2, "grant", "628111111113", 410)
	post(2, "approve", "628111111114", 410)
	assertEligible(4, false)

	r := httptest.NewRequest("GET", "/admin/delivery", nil)
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookies[2]})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	accessCode(t, w, http.StatusOK, "Pengantaran di Kecamatan Moro sudah dihentikan untuk pesanan baru.")
	if strings.Contains(w.Body.String(), "di atas 5 kg") {
		t.Fatal("staff guidance still offers delivery by cart weight")
	}
}
