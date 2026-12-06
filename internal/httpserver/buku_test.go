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
	verifyResponse(staff.request("GET", "/masuk", nil), 200, `href="/staf/buku"`)
	if strings.Contains(customer.request("GET", "/masuk", nil).Body.String(), "/staf/buku") {
		t.Fatal("customer account offered staff accounting")
	}
	for _, page := range []string{"", "/bon", "/kas", "/xendit", "/hpp"} {
		verifyResponse(guest.request("GET", bukuPath+page+span, nil), 303)
		verifyResponse(customer.request("GET", bukuPath+page+span, nil), 403)
	}
	for _, write := range []string{"/kas/count", "/kas/bank", "/xendit/event", "/xendit/allocate", "/hpp/batch", "/hpp/sale"} {
		verifyResponse(guest.request("POST", bukuPath+write, nil), 401)
		verifyResponse(customer.request("POST", bukuPath+write, nil), 403)
	}
	verifyResponse(owner.request("GET", bukuPath+"/hpp"+span, nil), 200, "Belum ada data batch", "Belum diketahui")
	verifyResponse(staff.request("GET", bukuPath+"/bon?dari=2025-02-14&sampai=2025-02-13", nil), 400, "rentang WIB")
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
		(2,30000,'transfer','handover:2',1,?),(2,15000,'xendit','bon-payment',NULL,?),
		(2,7000,'cash','manual:tomorrow',1,?)`, start-500, start, start, end-1, end)
	verifyResponse(staff.request("GET", bukuPath+"/bon"+span, nil), 200,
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
	verifyResponse(staff.request("GET", bukuPath+"/bon"+span, nil), 200,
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
	post(staff, "/kas/count", "opening=1&counted=2", 409, "sudah tercatat", `value="2"`)
	post(staff, "/kas/count", "opening=&counted=2", 400, "isi Modal awal")
	for _, values := range []string{
		"reference=cash-sale&kind=sale&amount=40000", "reference=extra&kind=in&amount=5000",
		"reference=supplies&kind=out&amount=8000", "reference=deposit-1&kind=deposit&amount=10000",
	} {
		post(staff, "/kas/cash", values, 303)
	}
	post(staff, "/kas/bank", "reference=bank-cash&kind=cash&amount=10000&day=2025-02-15", 303)
	post(staff, "/kas/bank-link", "reference=bank-cash&counterpart=deposit-1&link_source=Slip+setoran", 303)
	post(staff, "/kas/bank", "reference=bank-bon&kind=bon&counterpart=handover%3A2&amount=29000", 303)
	post(staff, "/kas/bank", "reference=bank-duplicate&kind=bon&counterpart=handover%3A2&amount=30000", 409)
	post(staff, "/kas/bank", "reference=bank-orphan&kind=bon&amount=18000", 303)
	verifyResponse(staff.request("GET", bukuPath+"/kas"+span, nil), 200,
		"<dt>Penerimaan tunai tercatat</dt><dd>Rp 60.000</dd>",
		"<dt>Saldo kas menurut catatan</dt><dd>Rp 97.000</dd>", "<dt>Uang fisik dihitung</dt><dd>Rp 95.000</dd>",
		"Selisih −Rp 2.000", "Nominal berbeda", "−Rp 1.000", "Pasangan belum ditemukan", "2025-02-15 · bank-cash", "Slip setoran")
	verifyResponse(staff.request("GET", bukuPath+"/kas?dari=2025-02-15&sampai=2025-02-15", nil), 200,
		"Hitung fisik belum dicatat", "<dt>Saldo kas menurut catatan</dt><dd>Belum diketahui</dd>", "Rp 7.000")

	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
		VALUES(1,2,'pickup','',200000,0,200000,1,?,?,'provider'),
		(2,2,'pickup','',25000,0,25000,1,?,?,'refund'),
		(3,2,'pickup','',60000,0,60000,1,?,?,'older')`, start-700, end, start-180000, start-500, start-180000, start-500)
	exec(`INSERT INTO xendit_attempts(order_id,reference,created_at,payment_id) VALUES
		(1,'order-1',?,'checkout-paid'),(2,'order-2',?,'checkout-old'),(3,'order-3',?,'checkout-no-date')`, start-700, start-180000, start-180000)
	exec("INSERT INTO buku_order_events VALUES(1,'payment',?),(2,'payment',?)", start+1, start-90000)
	exec(`INSERT INTO payment_resolutions(order_id,choice,refund_state,refund_id) VALUES(2,'refund','SUCCEEDED','checkout-refund')`)
	exec("UPDATE orders SET status='refunded' WHERE id=2")
	exec("UPDATE buku_order_events SET happened_at=? WHERE order_id=2 AND kind='refund'", start+500)
	verifyResponse(staff.request("GET", bukuPath+"/xendit"+span, nil), 200,
		"checkout-no-date", "<dt>Biaya dengan bukti Xendit</dt><dd>Belum diketahui</dd>")
	for _, values := range []string{
		"reference=checkout-paid&kind=payment&amount=200000&fee=5000",
		"reference=bon-payment&kind=payment&amount=15000&fee=500",
		"reference=checkout-refund&kind=refund&payment=checkout-old&amount=25000&fee=-500",
		"reference=provider-only&kind=payment&amount=30000&fee=1000",
		"reference=checkout-no-date&kind=payment&amount=61000&fee=1000&day=2025-02-13",
	} {
		post(staff, "/xendit/event", values, 303)
	}
	post(staff, "/xendit/event", "reference=unverified&kind=payment&amount=30000", 400, "isi Biaya aktual")
	post(staff, "/xendit/payout", "reference=po-matched&amount=170500", 303)
	post(staff, "/xendit/payout", "reference=po-exception&amount=29001", 303)
	post(staff, "/xendit/payout", "reference=po-no-bank&amount=10000", 303)
	for _, ref := range []string{"checkout-paid", "checkout-refund"} {
		post(staff, "/xendit/allocate", "reference="+ref+"&payout=po-matched", 303)
	}
	post(staff, "/xendit/allocate", "reference=provider-only&payout=po-exception", 303)
	post(staff, "/xendit/allocate", "reference=provider-only&payout=po-matched", 409)
	post(staff, "/xendit/pending", "reference=bon-payment&amount=14500", 303)
	post(staff, "/xendit/pending", "reference=checkout-no-date&amount=59999", 303)
	post(staff, "/xendit/bank", "reference=bank-payout&kind=xendit&counterpart=po-matched&amount=170500", 303)
	post(staff, "/xendit/bank", "reference=bank-wrong&kind=xendit&counterpart=po-exception&amount=28000", 303)
	post(staff, "/xendit/bank", "reference=bank-unpaired&kind=xendit&amount=3000", 303)
	verifyResponse(staff.request("GET", bukuPath+"/xendit"+span, nil), 200,
		"<dt>Pembayaran bruto tercatat</dt><dd>Rp 245.000</dd>",
		"<dt>Pengembalian dana tercatat</dt><dd>Rp 25.000</dd>",
		"<dt>Biaya dengan bukti Xendit</dt><dd>Rp 6.000</dd>",
		"<dt>Saldo bersih tertunda dengan bukti per 2025-02-14</dt><dd>Rp 14.500</dd>",
		"<dt>Pencairan menurut Xendit</dt><dd>Rp 209.501</dd>",
		"<dt>Kredit bank tercatat</dt><dd>Rp 201.500</dd>",
		"<dt>Kredit bank cocok dengan rincian pencairan</dt><dd>Rp 170.500</dd>",
		"Rincian tidak cocok dengan pencairan", "Selisih bank − pencairan", "Tidak ditemukan di Narita",
		"Bukti berbeda dari catatan Narita", "berbeda dari bersih Rp 60.000", "Bukti pencairan belum ada", "Rincian pencairan belum ditautkan")

	costs := "&ingredients=30000&oil=10000&packaging=5000&labour=20000&other=5000"
	post(staff, "/hpp/batch", "reference=batch-1&name=Bulat&grams=3500"+costs, 303)
	post(staff, "/hpp/batch", "reference=unsold&name=Titip&grams=2000"+costs, 303)
	post(staff, "/hpp/batch", "reference=incomplete&name=Bulat&grams=3500&ingredients=30000&oil=10000&packaging=5000&labour=20000", 400, "isi Biaya lain")
	post(staff, "/hpp/sale", "reference=invoice-a&batch=batch-1&grams=120&amount=10000", 303)
	post(staff, "/hpp/sale", "reference=invoice-b&batch=batch-1&grams=1880&amount=50000", 303)
	post(staff, "/hpp/sale", "reference=invoice-a&batch=batch-1&grams=120&amount=10000", 409)
	post(staff, "/hpp/sale", "reference=oversold&batch=batch-1&grams=1501&amount=60000", 409, "berat melebihi")
	post(staff, "/hpp/sale", "reference=before&batch=batch-1&grams=1&amount=100&day=2025-02-13", 409)
	post(staff, "/hpp/sale", "reference=later&batch=batch-1&grams=100&amount=9000&day=2025-02-15", 303)
	verifyResponse(staff.request("GET", bukuPath+"/hpp"+span, nil), 200,
		"<dt>HPP per kg</dt><dd>Rp 20.000</dd>", "<dt>Harga jual aktual rata-rata per kg</dt><dd>Rp 30.000</dd>",
		"<dt>HPP barang terjual tercatat</dt><dd>Rp 40.000</dd>", "<dt>Laba kotor tercatat</dt><dd>Rp 20.000</dd>",
		"<dt>Margin kotor tercatat</dt><dd>33,33%</dd>", "<dt>Harga jual aktual per kg</dt><dd>Belum diketahui</dd>")

	for _, check := range []struct {
		query string
		want  int64
	}{
		{"SELECT opening+counted FROM buku_cash_closes WHERE staff_id=3", 145000},
		{"SELECT COUNT(*) FROM buku_bank_entries WHERE kind='bon'", 2},
		{"SELECT linked_by FROM buku_bank_entries WHERE reference='bank-cash'", 1},
		{"SELECT SUM(gross) FROM buku_xendit_events WHERE day='2025-02-14' AND kind='payment'", 245000},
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
