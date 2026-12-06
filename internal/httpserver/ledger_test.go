package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLedgerEvidenceToJournalAndTax(t *testing.T) {
	google := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, google.googleProvider, fixtureOwner)
	guest, owner, staff, otherStaff, customer, oldOwner := browser(), browser(), browser(), browser(), browser(), browser()
	expectRedirect(t, accessGoogle(owner, google, "signin", "ledger-owner", fixtureOwner, "", true), "/masuk")
	ownerID := wantRole(t, owner, store, "owner")
	now := time.Now().Add(time.Hour).Unix()
	accessExec(t, store, "INSERT INTO accounts(id,role) VALUES(101,'staff'),(102,'staff'),(103,'customer'),(104,'owner')")
	for id, b := range map[int64]*authBrowser{101: staff, 102: otherStaff, 103: customer, 104: oldOwner} {
		token := fmt.Sprintf("%064d", id)
		accessExec(t, store, "INSERT INTO sessions VALUES(?,?,?)", hash(token), id, now)
		b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: token}
	}
	const jan = "?dari=2025-01-01&sampai=2025-01-31"
	const feb = "?dari=2025-02-01&sampai=2025-02-28"
	const march = "?dari=2025-03-01&sampai=2025-03-31"
	get := func(b *authBrowser, path, span string, code int, want string) string {
		t.Helper()
		res := b.request("GET", bukuPath+"/"+path+span, nil)
		accessCode(t, res, code, want)
		return res.Body.String()
	}
	submit := func(b *authBrowser, path, input, token string, code int, want string) {
		t.Helper()
		form, err := url.ParseQuery(input)
		if err != nil {
			t.Fatal(err)
		}
		form.Set("dari", "2025-01-01")
		form.Set("sampai", "2025-03-31")
		form.Set("form_token", token)
		accessCode(t, b.request("POST", bukuPath+"/"+path, form), code, want)
	}
	for _, path := range []string{"bukti", "jurnal", "pajak"} {
		get(guest, path, "", 303, "")
		get(customer, path, "", 403, "")
	}
	for _, b := range []*authBrowser{staff, oldOwner} {
		for _, path := range []string{"jurnal", "pajak"} {
			get(b, path, jan, 403, "terverifikasi")
		}
		for _, path := range []string{"bukti/jurnal", "bukti/kembalikan", "jurnal/balik", "pajak/tinjau"} {
			submit(b, path, "", "", 403, "terverifikasi")
		}
	}
	staffCookie := staff.cookies[sessionCookie].Value
	staffToken := ledgerFormToken(staffCookie)
	ownerToken := ledgerFormToken(owner.cookies[sessionCookie].Value)
	otherToken := ledgerFormToken(otherStaff.cookies[sessionCookie].Value)
	accessCode(t, owner.request("GET", accessPath, nil), 200, "/staf/buku/pajak")
	if body := get(staff, "bukti", jan, 200, "Pengajuan saya"); strings.Contains(body, "/staf/buku/jurnal") {
		t.Fatal("staff sees owner navigation")
	}
	submit(guest, "bukti/bukti", "", "", 401, "")
	submit(customer, "bukti/bukti", "", "", 403, "")
	submit(staff, "bukti/bukti", "", ownerToken, 403, "Buka kembali")
	submit(staff, "bukti/bukti", "day=2025-01-15&reference=DOC-1&amount=100000&origin=document", staffToken, 400, "lokasi dokumen")

	accessExec(t, store, "INSERT INTO buku_cash_movements(reference,day,kind,amount,source,staff_id) VALUES('KAS-71','2025-01-15','sale',100000,'Arsip kas 71',101)")
	accessExec(t, store, "INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total,created_at) VALUES(7,103,'old','counter','requested',1,100000,1)")
	accessExec(t, store, "INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(7,?)", ownerID)
	accessExec(t, store, "UPDATE bon_pickups SET state='reserved',approved_by=? WHERE id=7", ownerID)
	accessExec(t, store, "UPDATE bon_pickups SET state='collected' WHERE id=7; UPDATE buku_bon_handover SET happened_at=NULL,known_by=2 WHERE pickup_id=7")
	submit(staff, "bukti/bukti", "day=2025-01-15&reference=BON-7&amount=100000&origin=bon&origin_reference=7&source=arsip", staffToken, 400, "tanggal sumber belum terbukti")
	cashDoc := "day=2025-01-15&reference=DOC-1&amount=100000&origin=cash&origin_reference=KAS-71&source=Arsip+Narita+71"
	submit(staff, "bukti/bukti", strings.Replace(cashDoc, "100000", "99999", 1), staffToken, 400, "harus sama")
	submit(staff, "bukti/bukti", cashDoc, staffToken, 303, "")
	submit(staff, "bukti/bukti", strings.Replace(cashDoc, "DOC-1", "doc-1", 1), staffToken, 409, "sudah diajukan")
	submit(staff, "bukti/bukti", strings.Replace(cashDoc, "DOC-1", "DOC-2", 1), staffToken, 409, "sudah diajukan")
	get(staff, "bukti", jan, 200, "Menunggu pemeriksaan")
	get(owner, "bukti", jan, 200, "Arsip kas 71")
	if body := get(otherStaff, "bukti", jan, 200, "Belum ada pengajuan"); strings.Contains(body, "DOC-1") {
		t.Fatal("staff sees another person's submission")
	}
	get(owner, "pajak", jan, 200, "Belum ada omzet bruto yang ditelaah")

	post := "id=1&day=2025-01-15&note=Bukti+diperiksa&account1=cash&side1=D&amount1=100000&account2=sales&side2=K&amount2=120000&account3=expense&side3=D&amount3=20000"
	submit(owner, "bukti/jurnal", strings.Replace(post, "20000&", "19999&", 1), ownerToken, 400, "debit dan kredit harus sama")
	var count int
	if err := store.QueryRow("SELECT COUNT(*) FROM buku_journals").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid journal left %d records: %v", count, err)
	}
	submit(owner, "bukti/jurnal", post, ownerToken, 303, "")
	submit(owner, "bukti/jurnal", post, ownerToken, 409, "sudah diproses")
	get(staff, "bukti", jan, 200, "Dijurnal")
	get(owner, "jurnal", jan, 200, "Rp 120.000")
	var debit, credit, cash, expense int64
	if err := store.QueryRow(`SELECT SUM(amount) FILTER (WHERE side='D'),SUM(amount) FILTER (WHERE side='K'),
		SUM(amount) FILTER (WHERE account='cash'),SUM(amount) FILTER (WHERE account='expense')
		FROM buku_journal_lines`).Scan(&debit, &credit, &cash, &expense); err != nil ||
		debit != 120000 || credit != 120000 || cash != 100000 || expense != 20000 {
		t.Fatalf("stored journal D=%d K=%d cash=%d expense=%d err=%v", debit, credit, cash, expense, err)
	}
	get(owner, "jurnal", feb, 200, "<dt>Saldo awal</dt><dd>Rp 120.000 K</dd>")
	submit(owner, "bukti/kembalikan", "id=1&note=Kesalahan", ownerToken, 409, "jurnal aktif")

	annotation := "id=1&version=0&category=gross&fiscal_day=2025-02-01&gross=125000&note=Faktur+sebelum+potongan"
	submit(owner, "pajak/tinjau", strings.Replace(annotation, "gross=125000", "gross=", 1), ownerToken, 400, "Isi omzet bruto")
	submit(owner, "pajak/tinjau", annotation, ownerToken, 303, "")
	get(owner, "pajak", feb, 200, "<dt>Omzet bruto dari bukti ditelaah</dt><dd>Rp 125.000</dd>")
	get(owner, "pajak", jan, 200, "<dt>Omzet bruto dari bukti ditelaah</dt><dd>Belum ada omzet")
	submit(owner, "pajak/tinjau", annotation, ownerToken, 409, "telaah sudah berubah")
	submit(owner, "pajak/tinjau", strings.ReplaceAll(strings.Replace(annotation, "version=0", "version=1", 1), "125000", "130000"), ownerToken, 303, "")
	get(owner, "pajak", feb, 200, "Rp 130.000")
	submit(owner, "jurnal/balik", "id=1&day=2025-01-14&note=Koreksi", ownerToken, 409, "mendahului")
	submit(owner, "jurnal/balik", "id=1&day=2025-03-01&note=Koreksi", ownerToken, 303, "")
	submit(owner, "jurnal/balik", "id=1&day=2025-03-01&note=Koreksi", ownerToken, 409, "sudah dibalik")
	submit(owner, "bukti/jurnal", post, ownerToken, 409, "mendahului")
	get(owner, "pajak", feb, 200, "dikeluarkan dari jumlah omzet")
	get(owner, "pajak", march, 200, "Pembalik jurnal #1")
	get(owner, "jurnal", march, 200, "<dt>Jumlah saldo akhir D</dt><dd>Rp 0</dd>")
	var mismatch, reverser int64
	if err := store.QueryRow(`SELECT COUNT(*) FILTER (WHERE l.amount<>r.amount OR l.side=r.side),
		MAX(j.actor_id) FROM buku_journal_lines l JOIN buku_journal_lines r ON r.account=l.account
		JOIN buku_journals j ON j.id=r.journal_id AND j.reverses=l.journal_id`).Scan(&mismatch, &reverser); err != nil || mismatch != 0 || reverser != ownerID {
		t.Fatalf("stored reversal mismatches=%d actor=%d err=%v", mismatch, reverser, err)
	}
	submit(owner, "bukti/kembalikan", "id=1&note=Lengkapi+dokumen", ownerToken, 303, "")
	get(staff, "bukti", jan, 200, "Lengkapi dokumen")
	replacement := strings.Replace(cashDoc, "DOC-1", "DOC-1-R1", 1) + "&replaces=1"
	submit(otherStaff, "bukti/bukti", replacement, otherToken, 409, "belum dapat diganti")
	submit(staff, "bukti/bukti", replacement, staffToken, 303, "")
	get(staff, "bukti", jan, 200, "Menggantikan bukti")
	get(owner, "pajak", jan, 200, "<dt>Bukti belum dijurnal</dt><dd>1</dd>")

	accessExec(t, store, "DELETE FROM managed_access_sessions WHERE token_hash=?", hash(owner.cookies[sessionCookie].Value))
	submit(owner, "bukti/jurnal", strings.Replace(post, "id=1", "id=2", 1), ownerToken, 403, "")
	get(owner, "pajak", jan, 403, "")
	accessExec(t, store, "DELETE FROM sessions WHERE token_hash=?", hash(staffCookie))
	submit(staff, "bukti/bukti", "id="+strconv.Itoa(2), staffToken, 401, "")
}
