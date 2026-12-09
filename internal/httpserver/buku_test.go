package httpserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/sqlite"
)

func TestBukuReportsFromPersistedEvidence(t *testing.T) {
	const from = "2025-02-14"
	const span = "?dari=" + from + "&sampai=" + from
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "buku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := s.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO accounts(id,role) VALUES(1,'staff'),(2,'customer'),(3,'owner'),(4,'customer')")
	h, err := newServer(s, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	browser := func(id int64) *authBrowser {
		t.Helper()
		b := &authBrowser{t: t, handler: h, cookies: map[string]*http.Cookie{}}
		if id != 0 {
			token := fmt.Sprintf("%064d", id)
			exec("INSERT INTO sessions VALUES(?,?,?)", hash(token), id, time.Now().Add(time.Hour).Unix())
			b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: token}
		}
		return b
	}
	guest, staff, customer, owner := browser(0), browser(1), browser(2), browser(3)
	verifyResponse := func(rec *httptest.ResponseRecorder, status int, want ...string) {
		t.Helper()
		if rec.Code != status {
			t.Fatalf("HTTP %d, expected %d: %.1200s", rec.Code, status, rec.Body.String())
		}
		for _, part := range want {
			if !strings.Contains(rec.Body.String(), part) {
				t.Errorf("HTTP %d: missing %q", rec.Code, part)
			}
		}
	}
	grantOwnerFixture(t, s, 3, owner.cookies[sessionCookie].Value)
	verifyResponse(staff.request("GET", bukuPath, nil), 403)
	if strings.Contains(customer.request("GET", "/masuk", nil).Body.String(), "/admin/buku") {
		t.Fatal("customer account offered staff accounting")
	}
	for _, page := range []string{"", "/bon", "/kas", "/hpp"} {
		verifyResponse(guest.request("GET", bukuPath+page+span, nil), 303)
		verifyResponse(customer.request("GET", bukuPath+page+span, nil), 403)
	}
	for _, write := range []string{"/kas/count", "/kas/bank", "/hpp/batch", "/hpp/sale"} {
		verifyResponse(guest.request("POST", bukuPath+write, nil), 401)
		verifyResponse(customer.request("POST", bukuPath+write, nil), 403)
	}
	verifyResponse(owner.request("GET", bukuPath+"/hpp"+span, nil), 200, "Belum ada data batch", "Belum diketahui")
	verifyResponse(owner.request("GET", bukuPath+"/bon?dari=2025-02-14&sampai=2025-02-13", nil), 400, "rentang WIB")
	req := httptest.NewRequest("POST", testOrigin+bukuPath+"/kas/count", nil)
	req.AddCookie(staff.cookies[sessionCookie])
	req.Header.Set("Origin", "https://unrelated.invalid")
	res := httptest.NewRecorder()
	h.ServeHTTP(res, req)
	verifyResponse(res, 403, "lintas situs")

	midnight, err := time.Parse(time.RFC3339, "2025-02-13T17:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	start := midnight.Unix()
	end := start + 86400
	exec(`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total,created_at)
		VALUES(1,2,'first','counter','requested',1,80000,?),(2,2,'second','counter','requested',1,100000,?)`, start-2000, start-600)
	exec(`INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,3),(2,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id IN (1,2)`)
	ledger := "UPDATE bon_pickups SET state='collected' WHERE id IN (1,2)"
	exec(ledger)
	exec("UPDATE buku_bon_handover SET happened_at=?,known_by=? WHERE pickup_id=1", start-1000, start-1000)
	exec("UPDATE buku_bon_handover SET happened_at=?,known_by=? WHERE pickup_id=2", start, start)
	exec(`INSERT INTO bon_receipts(pickup_id,amount,channel,reference,staff_id,created_at) VALUES
		(1,10000,'cash','manual:earlier',1,?),(1,20000,'cash','manual:today',1,?),
		(2,30000,'transfer','handover:2',1,?),(2,15000,'doku','bon-payment',NULL,?),
		(2,7000,'cash','manual:tomorrow',1,?)`, start-500, start, start, end-1, end)
	verifyResponse(owner.request("GET", bukuPath+"/bon"+span, nil), 200,
		"<dt>Saldo awal</dt><dd>Rp 70.000</dd>", "<dt>Barang diserahkan</dt><dd>Rp 100.000</dd>",
		"<dt>Pembayaran diterima</dt><dd>Rp 65.000</dd>", "<dt>Saldo akhir</dt><dd>Rp 105.000</dd>",
		"<dt>Sisa tagihan di Bon saya saat ini</dt><dd>Rp 98.000</dd>", "Akun Narita #2")
	verifyResponse(customer.request("GET", "/bon", nil), 200, "<dd>Rp 98.000</dd>")
	exec(`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total,created_at)
		VALUES(3,4,'legacy','counter','requested',1,40000,?),(4,4,'reserved','online','requested',1,90000,?)`, start-2, start)
	exec(`INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(3,3),(4,3);
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id IN (3,4);
		UPDATE bon_pickups SET state='collected' WHERE id=3`)
	exec("UPDATE buku_bon_handover SET happened_at=NULL,known_by=? WHERE pickup_id=3", end+5)
	verifyResponse(owner.request("GET", bukuPath+"/bon"+span, nil), 200,
		"<dt>Saldo akhir</dt><dd>Belum diketahui</dd>", "Tanggal serah terima lama tidak tercatat",
		"<dt>Sisa tagihan di Bon saya saat ini</dt><dd>Rp 138.000</dd>")

	post := func(b *authBrowser, path, values string, code int, want ...string) {
		t.Helper()
		form, err := url.ParseQuery(values)
		if err != nil {
			t.Fatal(err)
		}
		form.Set("dari", from)
		form.Set("sampai", from)
		if !form.Has("day") {
			form.Set("day", from)
		}
		form.Set("source", "Bukti fixture")
		response := b.request("POST", bukuPath+path, form)
		verifyResponse(response, code, want...)
		if code == 303 && !strings.Contains(response.Header().Get("Location"), "tersimpan=1") {
			t.Fatal("missing redirect to saved report")
		}
	}
	post(owner, "/kas/count", "opening=50000&counted=95000", 303)
	post(owner, "/kas/count", "opening=1&counted=2", 409, "sudah tercatat", `value="2"`)
	post(owner, "/kas/count", "opening=&counted=2", 400, "isi Modal awal")
	for _, values := range []string{
		"reference=cash-sale&kind=sale&amount=40000", "reference=extra&kind=in&amount=5000",
		"reference=supplies&kind=out&amount=8000", "reference=deposit-1&kind=deposit&amount=10000",
	} {
		post(owner, "/kas/cash", values, 303)
	}
	post(owner, "/kas/bank", "reference=bank-cash&kind=cash&amount=10000&day=2025-02-15", 303)
	post(owner, "/kas/bank-link", "reference=bank-cash&counterpart=deposit-1&link_source=Slip+setoran", 303)
	post(owner, "/kas/bank", "reference=bank-bon&kind=bon&counterpart=handover%3A2&amount=29000", 303)
	post(owner, "/kas/bank", "reference=bank-duplicate&kind=bon&counterpart=handover%3A2&amount=30000", 409)
	post(owner, "/kas/bank", "reference=bank-orphan&kind=bon&amount=18000", 303)
	verifyResponse(owner.request("GET", bukuPath+"/kas"+span, nil), 200,
		"<dt>Penerimaan tunai tercatat</dt><dd>Rp 60.000</dd>",
		"<dt>Saldo kas menurut catatan</dt><dd>Rp 97.000</dd>", "<dt>Uang fisik dihitung</dt><dd>Rp 95.000</dd>",
		"Selisih −Rp 2.000", "Nominal berbeda", "−Rp 1.000", "Pasangan belum ditemukan", "2025-02-15 · bank-cash", "Slip setoran")
	verifyResponse(owner.request("GET", bukuPath+"/kas?dari=2025-02-15&sampai=2025-02-15", nil), 200,
		"Hitung fisik belum dicatat", "<dt>Saldo kas menurut catatan</dt><dd>Belum diketahui</dd>", "Rp 7.000")

	costs := "&ingredients=30000&oil=10000&packaging=5000&labour=20000&other=5000"
	post(owner, "/hpp/batch", "reference=batch-1&name=Bulat&grams=3500"+costs, 303)
	post(owner, "/hpp/batch", "reference=unsold&name=Titip&grams=2000"+costs, 303)
	post(owner, "/hpp/batch", "reference=incomplete&name=Bulat&grams=3500&ingredients=30000&oil=10000&packaging=5000&labour=20000", 400, "isi Biaya lain")
	post(owner, "/hpp/sale", "reference=invoice-a&batch=batch-1&grams=120&amount=10000", 303)
	post(owner, "/hpp/sale", "reference=invoice-b&batch=batch-1&grams=1880&amount=50000", 303)
	post(owner, "/hpp/sale", "reference=invoice-a&batch=batch-1&grams=120&amount=10000", 409)
	post(owner, "/hpp/sale", "reference=oversold&batch=batch-1&grams=1501&amount=60000", 409, "berat melebihi")
	post(owner, "/hpp/sale", "reference=before&batch=batch-1&grams=1&amount=100&day=2025-02-13", 409)
	post(owner, "/hpp/sale", "reference=later&batch=batch-1&grams=100&amount=9000&day=2025-02-15", 303)
	verifyResponse(owner.request("GET", bukuPath+"/hpp"+span, nil), 200,
		"<dt>HPP per kg</dt><dd>Rp 20.000</dd>", "<dt>Harga jual aktual rata-rata per kg</dt><dd>Rp 30.000</dd>",
		"<dt>HPP barang terjual tercatat</dt><dd>Rp 40.000</dd>", "<dt>Laba kotor tercatat</dt><dd>Rp 20.000</dd>",
		"<dt>Margin kotor tercatat</dt><dd>33,33%</dd>", "<dt>Harga jual aktual per kg</dt><dd>Belum diketahui</dd>")

	for _, check := range []struct {
		query string
		want  int64
	}{
		{"SELECT opening+counted FROM buku_cash_closes WHERE staff_id=3", 145000},
		{"SELECT COUNT(*) FROM buku_bank_entries WHERE kind='bon'", 2},
		{"SELECT linked_by FROM buku_bank_entries WHERE reference='bank-cash'", 3},
		{"SELECT SUM(grams) FROM buku_batch_sales WHERE batch_reference='batch-1'", 2100},
		{"SELECT SUM(amount) FROM bon_receipts", 82000},
	} {
		var actual int64
		if err := s.QueryRow(check.query).Scan(&actual); err != nil || actual != check.want {
			t.Errorf("persisted %s: got %d, want %d (%v)", check.query, actual, check.want, err)
		}
	}
}

func TestBukuPeriodWIB(t *testing.T) {
	now, err := time.Parse(time.RFC3339, "2025-02-13T17:01:00Z")
	if err != nil {
		t.Fatal(err)
	}
	period, err := buku.ParsePeriod("", "", now)
	if err != nil || period.From() != "2025-02-14" || period.Through() != "2025-02-14" ||
		period.Start.UTC().Format(time.RFC3339) != "2025-02-13T17:00:00Z" ||
		period.End.UTC().Format(time.RFC3339) != "2025-02-14T17:00:00Z" {
		t.Fatalf("bad WIB range: %#v %v", period, err)
	}
}
