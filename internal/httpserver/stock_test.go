package httpserver

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

func TestStaffStock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stock.db")
	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h, err := New(s)
	if err != nil {
		t.Fatal(err)
	}
	sessions := map[string]string{}
	for i, role := range []string{"customer", "owner", "staff"} {
		id := int64(i + 1)
		if _, err := s.Exec("INSERT INTO accounts(id,phone,role) VALUES(?,?,?)", id, role, role); err != nil {
			t.Fatal(err)
		}
		sessions[role], err = token()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Exec("INSERT INTO sessions VALUES(?,?,?)", hash(sessions[role]), id, time.Now().Add(time.Hour).Unix()); err != nil {
			t.Fatal(err)
		}
	}
	call := func(role, method string, values url.Values) (int, string) {
		r := httptest.NewRequest(method, "/staf/stok", strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if signed := sessions[role]; signed != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: signed})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	edit := func(role, key, old, value string) int {
		status, _ := call(role, "POST", url.Values{"variant": {key}, "previous": {old}, "kg": {value}})
		return status
	}
	for _, role := range []string{"", "customer"} {
		if status, _ := call(role, "GET", nil); status != 403 {
			t.Fatal(role, status)
		}
		if status := edit(role, "bulat", "0", "30"); status != 403 {
			t.Fatal(role, status)
		}
	}
	if status := edit("staff", "bulat", "0", "10"); status != 303 {
		t.Fatal(status)
	}
	if status := edit("owner", "panjang", "0", "2"); status != 303 {
		t.Fatal(status)
	}
	for _, retired := range []string{"lonjong", "longjong"} {
		if status := edit("staff", retired, "2", "3"); status != 400 {
			t.Fatal("retired stock form", retired, status)
		}
		status, _ := call("staff", "POST", url.Values{"variant": {"panjang"}, "previous": {"2"}, "kg": {"3"}, retired: {"1"}})
		if status != 400 {
			t.Fatal("retired stock parameter", retired, status)
		}
	}
	if status := edit("staff", "panjang", "2", "4"); status != 303 {
		t.Fatal("Panjang update", status)
	}
	if status := edit("staff", "panjang", "2", "10"); status != 409 {
		t.Fatal("stale Panjang update", status)
	}
	if status := edit("staff", "panjang", "4", "-1"); status != 400 {
		t.Fatal(status)
	}
	if status := edit("staff", "bulat", "0", "8"); status != 409 {
		t.Fatal("stale update", status)
	}
	if status, body := call("owner", "GET", nil); status != 200 || !strings.Contains(body, `value="10"`) || !strings.Contains(body, `id="stock-panjang"`) || !strings.Contains(body, `name="variant" value="panjang"`) || !strings.Contains(body, `value="4"`) {
		t.Fatal(status, body)
	}
	reopened, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var total int
	if err := reopened.QueryRow("SELECT sum(kg) FROM online_stock").Scan(&total); err != nil || total != 14 {
		t.Fatalf("persisted kg %d, %v", total, err)
	}
}
