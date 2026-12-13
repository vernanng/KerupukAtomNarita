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

func stockForm(previous, desired [4]string) url.Values {
	form := make(url.Values)
	for i, variant := range [...]string{"bulat", "panjang", "warna-warni-panjang", "warna-warni-bulat"} {
		form.Set(variant, desired[i])
		form.Set("previous-"+variant, previous[i])
	}
	return form
}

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
	sessions := make(map[string]string)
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

	grantOwnerFixture(t, s, 2, sessions["owner"])
	call := func(role, method, path, origin string, values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, testOrigin+path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Origin", origin)
		if signed := sessions[role]; signed != "" {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: signed})
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	post := func(role string, values url.Values) *httptest.ResponseRecorder {
		return call(role, http.MethodPost, stockPath, testOrigin, values)
	}
	checkStockGrams := func(want [4]int) {
		t.Helper()
		reopened, err := sqlite.OpenExisting(path)
		if err != nil {
			t.Fatal(err)
		}
		defer reopened.Close()
		for i, key := range [...]string{"bulat", "panjang", "warna-warni-panjang", "warna-warna-bulat"} {
			var kg, grams int
			if err := reopened.QueryRow("SELECT kg, grams FROM online_stock WHERE variant=?", key).Scan(&kg, &grams); err != nil || grams != want[i] || kg != want[i]/1000 {
				t.Fatalf("persisted %s = %d g (%d kg), want %d g (%v)", key, grams, kg, want[i], err)
			}
		}
	}
	checkStock := func(want [4]int) {
		t.Helper()
		checkStockGrams([4]int{want[0] * 1000, want[1] * 1000, want[2] * 1000, want[3] * 1000})
	}

	zero := [4]string{"0", "0", "0", "0"}
	first := [4]string{"10", "8", "6", "4"}
	for _, role := range []string{"customer", "staff"} {
		accessCode(t, call(role, http.MethodGet, stockPath, "", nil), 403, "")
		accessCode(t, post(role, stockForm(zero, first)), 403, "")
	}
	accessCode(t, call("staff", http.MethodPost, stockPath, "https://unrelated.invalid", stockForm(zero, first)), 403, "")
	checkStock([4]int{})

	expectRedirect(t, post("owner", stockForm(zero, first)), stockSavedPath)
	checkStock([4]int{10, 8, 6, 4})
	savedPage := call("owner", http.MethodGet, stockSavedPath, "", nil)
	accessCode(t, savedPage, 200, `role="status">Online stock saved.`)
	accessCode(t, savedPage, 200, `<output data-stock-total>28</output> kg`)
	accessCode(t, savedPage, 200, `data-stock-badge data-status="low-stock">Low stock`)

	for name, breakForm := range map[string]func(url.Values){
		"missing quantity":   func(f url.Values) { f.Del("warna-warni-bulat") },
		"duplicate":          func(f url.Values) { f.Add("warna-warni-bulat", "5") },
		"missing baseline":   func(f url.Values) { f.Del("previous-warna-warni-bulat") },
		"duplicate baseline": func(f url.Values) { f.Add("previous-warna-warni-bulat", "4") },
		"invalid baseline":   func(f url.Values) { f.Set("previous-warna-warni-bulat", "-1") },
		"retired slug": func(f url.Values) {
			f.Del("panjang")
			f.Set("lonjong", "3")
		},
		"unknown field": func(f url.Values) { f.Set("unrecognized", "0") },
	} {
		t.Run(name, func(t *testing.T) {
			form := stockForm(first, [4]string{"12", "8", "6", "5"})
			breakForm(form)
			accessCode(t, post("owner", form), 400, "The stock form is incomplete")
			checkStock([4]int{10, 8, 6, 4})
		})
	}
	accessCode(t, post("owner", url.Values{"variant": {"bulat"}, "previous": {"10"}, "kg": {"12"}}), 400, "The stock form is incomplete")
	accessCode(t, call("owner", http.MethodPost, stockPath+"?bulat=12", testOrigin, stockForm(first, first)), 400, "The stock form is incomplete")
	for _, invalid := range []string{"", "-1", "1.3", "4294967296"} {
		rec := post("owner", stockForm(first, [4]string{"12", "8", "6", invalid}))
		accessCode(t, rec, 400, `aria-invalid="true" aria-describedby="stock-error-warna-warni-bulat"`)
		if !strings.Contains(rec.Body.String(), `value="12"`) || rec.Header().Get("HX-Push-Url") != "false" {
			t.Fatal("validation response lost a valid edit or updated history")
		}
		checkStock([4]int{10, 8, 6, 4})
	}

	// Two staff submissions share the same snapshot. The second edited row
	// conflicts for the loser, so its earlier update must also be rolled back.
	start := make(chan struct{})
	type attempt struct {
		amounts [4]int
		status  int
	}
	results := make(chan attempt, 2)
	go func() {
		<-start
		w := post("owner", stockForm(first, [4]string{"11", "8", "6", "7"}))
		results <- attempt{amounts: [4]int{11, 8, 6, 7}, status: w.Code}
	}()
	go func() {
		<-start
		w := post("owner", stockForm(first, [4]string{"10", "9", "6", "5"}))
		results <- attempt{amounts: [4]int{10, 9, 6, 5}, status: w.Code}
	}()
	close(start)
	winner, loser := <-results, <-results
	if loser.status == http.StatusSeeOther {
		winner, loser = loser, winner
	}
	if winner.status != http.StatusSeeOther || loser.status != http.StatusConflict {
		t.Fatalf("concurrent saves returned %d and %d", winner.status, loser.status)
	}
	checkStock(winner.amounts)
	expectRedirect(t, post("owner", stockForm(first, first)), stockSavedPath)
	checkStock(winner.amounts)

	halfStepBase := [4]string{"11", "8", "6", "7"}
	if winner.amounts[0] == 10 {
		halfStepBase = [4]string{"10", "9", "6", "5"}
	}
	expectRedirect(t, post("owner", stockForm(halfStepBase, [4]string{"9.5", "8", "6", "7"})), stockSavedPath)
	checkStockGrams([4]int{9500, 8000, 6000, 7000})
	halfPage := call("owner", http.MethodGet, stockSavedPath, "", nil)
	accessCode(t, halfPage, 200, `<output data-stock-total>30.5</output> kg`)
	accessCode(t, halfPage, 200, `value="9.5"`)
}
