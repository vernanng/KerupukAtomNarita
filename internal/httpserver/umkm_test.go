package httpserver

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestBukuUMKMMonthFromReviewedEvidence(t *testing.T) {
	google := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, google.googleProvider, fixtureOwner)
	guest, owner := browser(), browser()
	expectRedirect(t, accessGoogle(owner, google, "signin", "umkm-owner", fixtureOwner, "", true), "/admin")
	ownerID := wantRole(t, owner, store, "owner")
	ownerSession := owner.cookies[sessionCookie].Value
	const tax = bukuPath + "/pajak"
	const month = "2025-02"

	post := func(b *authBrowser, path string, v url.Values, status int, text string) {
		t.Helper()
		if !v.Has("form_token") && b.cookies[sessionCookie] != nil {
			v.Set("form_token", ledgerFormToken(b.cookies[sessionCookie].Value))
		}
		accessCode(t, b.request("POST", path, v), status, text)
	}
	fields := func(q string) url.Values {
		t.Helper()
		v, err := url.ParseQuery(q)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for i, role := range []string{"staff", "customer", "owner"} {
		signed := browser()
		id := i + 101
		token := fmt.Sprintf("%064d", id)
		accessExec(t, store, "INSERT INTO accounts(id,role) VALUES(?,?)", id, role)
		accessExec(t, store, "INSERT INTO sessions VALUES(?,?,?)", hash(token), id, time.Now().Add(time.Hour).Unix())
		signed.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: token}
		accessCode(t, signed.request("GET", tax+"?masa="+month, nil), 403, "")
		post(signed, tax+"/umkm", url.Values{}, 403, "")
		if role == "staff" {
			for _, q := range []string{
				"day=2025-01-10&reference=JAN-1&amount=490000000&origin=document&source=Jan",
				"day=2025-02-10&reference=FEB-1&amount=19000000&origin=document&source=Feb",
			} {
				post(owner, bukuPath+"/bukti/bukti", fields(q), 303, "")
			}
		}
	}
	accessCode(t, guest.request("GET", tax+"?masa="+month, nil), 303, "")
	post(guest, tax+"/umkm", url.Values{}, 401, "")
	accessCode(t, owner.request("GET", tax+"?masa=2025-13", nil), 400, "Pilih bulan WIB")
	get := func(m string, includes ...string) string {
		t.Helper()
		res := owner.request("GET", tax+"?masa="+m, nil)
		accessCode(t, res, 200, "Kerupuk Atom Narita adalah UMKM keluarga")
		body := res.Body.String()
		for _, phrase := range includes {
			if !strings.Contains(body, phrase) {
				t.Errorf("month %s missing %q", m, phrase)
			}
		}
		return body
	}
	amountForm := func(m, q string) url.Values {
		t.Helper()
		body := get(m)
		start := strings.Index(body, `action="/admin/buku/pajak/umkm#pph-umkm"`)
		if start < 0 {
			t.Fatal("monthly form missing")
		}
		form := strings.SplitN(body[start:], "</form>", 2)[0]
		v := fields(q)
		v.Set("masa", m)
		for _, name := range []string{"version", "evidence_version"} {
			match := regexp.MustCompile(`name="` + name + `" value="([^"]+)"`).FindStringSubmatch(form)
			if len(match) != 2 {
				t.Fatalf("missing form field %s", name)
			}
			v.Set(name, match[1])
		}
		return v
	}
	wantNoGross := func(body string) {
		t.Helper()
		if strings.Contains(body, "PPh Final bruto bulan ini (0,5%)") {
			t.Error("presented a calculation with unresolved inputs")
		}
	}

	wantNoGross(get(month, "Lengkapi bentuk hukum", "Belum ada profil", "2 bukti belum tuntas", "FEB-1"))
	post(owner, tax+"/umkm", amountForm(month, "form_token=bad"), 403, "Buka kembali")
	post(owner, tax+"/umkm", amountForm(month, "eligibility=eligible"), 400, "Isi rujukan arsip")
	post(owner, tax+"/umkm", amountForm(month, "outside_month=-1"), 400, "rupiah bulat")
	post(owner, tax+"/profil", fields("version=0&effective_on=2025-01-01&legal_form=individual&registered_on=2023-01-01&tax_year_start=01&pph_regime=final_turnover&pph_on=2023-01-01"), 303, "")
	post(owner, tax+"/umkm", amountForm(month, "eligibility=eligible&eligibility_ref=Arsip+fiskal"), 303, "")
	wantNoGross(get(month, "Konfirmasi kelengkapan", "Belum diketahui", "2 bukti belum tuntas"))

	journal := "note=Sesuai+bukti&account1=cash&side1=D&account2=sales&side2=K"
	post(owner, bukuPath+"/bukti/jurnal", fields(journal+"&id=1&day=2025-01-10&amount1=490000000&amount2=490000000"), 303, "")
	post(owner, bukuPath+"/bukti/jurnal", fields(journal+"&id=2&day=2025-02-10&amount1=19000000&amount2=19000000"), 303, "")
	wantNoGross(get(month, "Telaah jurnal", "2 bukti belum tuntas"))
	post(owner, tax+"/tinjau", fields("id=1&version=0&category=gross&fiscal_day=2025-01-10&gross=490000000&note=Bruto"), 303, "")
	post(owner, tax+"/tinjau", fields("id=2&version=0&category=gross&fiscal_day=2025-02-10&gross=20000000&note=Bruto+sebelum+diskon"), 303, "")

	const complete = "eligibility=eligible&eligibility_ref=Arsip+fiskal&complete=ya&turnover_ref=Rekonsiliasi"
	post(owner, tax+"/umkm", amountForm(month, complete+"&previous_year=4800000000&outside_month=5000000"), 303, "")
	wantNoGross(get(month, "Konfirmasi kelengkapan"))
	jan := amountForm("2025-01", complete+"&previous_year=4800000000&outside_before=0&outside_month=5000000")
	post(owner, tax+"/umkm", jan, 303, "")
	get("2025-01", "<dt>PPh Final bruto bulan ini (0,5%)</dt><dd>Rp 0,000</dd>")
	post(owner, tax+"/umkm", jan, 409, "Telaah, profil, atau bukti sudah berubah")

	const turnover = complete + "&previous_year=4800000000&outside_before=5000000&outside_month=5000000"
	low := strings.Replace(turnover, "outside_before=5000000", "outside_before=0", 1)
	post(owner, tax+"/umkm", amountForm(month, low), 303, "")
	wantNoGross(get(month, "lebih kecil dari telaah bulan sebelumnya"))
	post(owner, tax+"/umkm", amountForm(month, strings.Replace(turnover, "outside_before=5000000", "outside_before=6000000", 1)), 303, "")
	get(month, "Periksa omzet luar Buku kumulatif", "Omzet dari 1 bulan terhitung")
	post(owner, tax+"/umkm", amountForm(month, turnover), 303, "")
	// January was 490m + 5m, leaving 5m of the 500m band. February
	// was 20m + 5m, so 20m is taxed at 0.5% = 100,000 IDR.
	get(month, "<dt>Dasar pengenaan bulan ini</dt><dd>Rp 20.000.000</dd>", "Rp 100.000,000", "Belum diketahui. Lengkapi bukti")
	settled := turnover + "&withheld=30000&paid=40000&settlement_ref=Arsip+setor"
	post(owner, tax+"/umkm", amountForm(month, settled), 303, "")
	get(month, "<dt>Sisa setelah potong, pungut dan setor</dt><dd>Rp 30.000,000</dd>", "Riwayat telaah masa ini")
	get(month, "SPT Tahunan · PPh Final UMKM 2025", "Sisa setor Rp 30.000", "1 dari 12 bulan selesai", "Omzet dari 2 bulan terhitung", "Rp 520.000.000", "dipungut Rp 30.000 dan disetor sendiri Rp 40.000")
	var previous, before, outside, held, paid, actor int64
	var pkp string
	if err := store.QueryRow(`SELECT previous_year,outside_before,outside_month,withheld,paid,actor_id,
		(SELECT pkp_status FROM buku_tax_profiles WHERE id=1)
		FROM buku_umkm_month_reviews WHERE month=? ORDER BY id DESC LIMIT 1`, month).
		Scan(&previous, &before, &outside, &held, &paid, &actor, &pkp); err != nil ||
		previous != 4800000000 || before != 5_000_000 || outside != 5_000_000 || held != 30_000 ||
		paid != 40_000 || actor != ownerID || pkp != "" {
		t.Fatalf("persisted values previous=%d before=%d outside=%d withheld=%d paid=%d actor=%d PKP=%q err=%v",
			previous, before, outside, held, paid, actor, pkp, err)
	}
	var unknown sql.NullInt64
	if err := store.QueryRow("SELECT paid FROM buku_umkm_month_reviews WHERE month=? ORDER BY id LIMIT 1", month).Scan(&unknown); err != nil || unknown.Valid {
		t.Fatalf("missing payment input was converted to a value: %+v, %v", unknown, err)
	}

	post(owner, tax+"/profil", fields("version=1&effective_on=2025-03-01&legal_form=individual&registered_on=2023-01-01&tax_year_start=01&pph_regime=general&pph_on=2025-03-01"), 303, "")
	wantNoGross(get("2025-03", "Profil masa ini memakai rezim di luar"))
	get(month, "Rp 30.000,000")
	stale := amountForm(month, settled)
	post(owner, tax+"/tinjau", fields("id=2&version=2&category=gross&fiscal_day=2025-03-10&gross=20000000&note=Pindah+masa"), 303, "")
	wantNoGross(get(month, "Profil atau bukti berubah", "0 dari 12 bulan selesai"))
	post(owner, tax+"/umkm", stale, 409, "Telaah, profil, atau bukti sudah berubah")
	post(owner, bukuPath+"/jurnal/balik", fields("id=2&day=2025-03-12&note=Koreksi"), 303, "")
	wantNoGross(get(month, "1 bukti belum tuntas"))
	accessExec(t, store, "DELETE FROM managed_access_sessions WHERE token_hash=?", hash(ownerSession))
	post(owner, tax+"/umkm", url.Values{}, 403, "")
	accessCode(t, owner.request("GET", tax+"?masa="+month, nil), 403, "")
}
