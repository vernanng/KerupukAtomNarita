package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/buku"
)

func TestBukuTaxProfileHistoryAndAccess(t *testing.T) {
	google := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, newBrowser := authFixtureWithOwner(t, google.googleProvider, fixtureOwner)
	guest, owner := newBrowser(), newBrowser()
	expectRedirect(t, accessGoogle(owner, google, "signin", "profile-owner", fixtureOwner, "", true), "/admin")
	ownerID := wantRole(t, owner, store, "owner")
	ownerSession := owner.cookies[sessionCookie].Value
	formToken := ledgerFormToken(ownerSession)
	const path = bukuPath + "/pajak"
	const profilePath = path + "/" + buku.TaxProfileAction
	const period = "?dari=2025-01-01&sampai=2025-03-31"
	post := func(b *authBrowser, token, query string, code int, want string) {
		t.Helper()
		form, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		form.Set("form_token", token)
		form.Set("dari", "2025-01-01")
		form.Set("sampai", "2025-03-31")
		accessCode(t, b.request("POST", profilePath, form), code, want)
	}
	read := func(query string, wants ...string) string {
		t.Helper()
		res := owner.request("GET", path+query, nil)
		accessCode(t, res, 200, "Profil pajak Narita")
		_, section, ok := strings.Cut(res.Body.String(), `id="profil-pajak"`)
		if !ok || res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("profile section or no-store header missing")
		}
		recorded, _, ok := strings.Cut(section, "<summary>Atur profil pajak</summary>")
		if !ok {
			t.Fatal("profile editor missing")
		}
		for _, want := range wants {
			if !strings.Contains(recorded, want) {
				t.Errorf("profile for %s lacks %q", query, want)
			}
		}
		return recorded
	}
	const initial = "version=0&effective_on=2025-01-12&legal_form=cv&registered_on=2024-02-29&framework=emkm&framework_on=2025-01-01&tax_year_start=07"
	const next = "version=1&effective_on=2025-02-01&legal_form=limited_company&tax_year_start=01&pph_regime=general&pph_on=2025-02-01&pkp_status=pkp&pkp_on=2025-02-01"
	accessCode(t, guest.request("GET", path+period, nil), 303, "")
	post(guest, formToken, initial, 401, "")
	for i, role := range []string{"customer", "staff", "owner"} {
		b := newBrowser()
		id := 101 + i
		token := fmt.Sprintf("%064d", id)
		accessExec(t, store, "INSERT INTO accounts(id,role) VALUES(?,?)", id, role)
		accessExec(t, store, "INSERT INTO sessions VALUES(?,?,?)", hash(token), id, time.Now().Add(time.Hour).Unix())
		b.cookies[sessionCookie] = &http.Cookie{Name: sessionCookie, Value: token}
		accessCode(t, b.request("GET", path+period, nil), 403, "")
		post(b, ledgerFormToken(token), initial, 403, "")
	}
	read(period, "Belum ada profil")
	post(owner, "invalid", initial, 403, "Buka kembali")
	for _, invalid := range []string{
		"version=0", "version=0&effective_on=2099-02-01", "version=0&effective_on=2025-02-29",
		"version=0&effective_on=2025-2-01", "version=-1&effective_on=2025-02-01",
		"version=0&effective_on=2025-02-01&registered_on=2025-03-01",
		"version=0&effective_on=2025-02-01&pkp_status=pkp&pkp_on=2025-02-02",
		"version=0&effective_on=2025-02-01&pkp_on=2025-01-01",
		"version=0&effective_on=2025-02-01&framework_on=2025-01-01",
		"version=0&effective_on=2025-02-01&pph_on=2025-01-01",
		"version=0&effective_on=2025-02-01&legal_form=unsupported",
		"version=0&effective_on=2025-02-01&framework=unsupported",
		"version=0&effective_on=2025-02-01&tax_year_start=13",
		"version=0&effective_on=2025-02-01&pph_regime=unsupported",
		"version=0&effective_on=2025-02-01&pkp_status=unsupported",
	} {
		post(owner, formToken, invalid, 400, "role=\"alert\"")
	}
	var count int
	if err := store.QueryRow("SELECT COUNT(*) FROM buku_tax_profiles").Scan(&count); err != nil || count != 0 {
		t.Fatalf("invalid saves left %d rows: %v", count, err)
	}
	post(owner, formToken, initial, 303, "")
	post(owner, formToken, initial, 409, "Profil sudah berubah")
	post(owner, formToken, next, 303, "")
	post(owner, formToken, "version=2&effective_on=2025-01-20", 409, "mendahului")
	post(owner, formToken, "version=2&effective_on=2025-02-01&legal_form=limited_company&pkp_status=non_pkp&pkp_on=2025-02-01", 303, "")
	read(period, "2025-01-01 – 2025-01-11", "2025-01-12 – 2025-01-31", "2025-02-01 – 2025-03-31",
		"Perseroan terbatas (PT)", "Persekutuan komanditer (CV)", "Mulai 1 Juli", "Non-PKP", "Riwayat koreksi tanggal ini", "Ketentuan umum PPh")
	jan := read("?dari=2025-01-12&sampai=2025-01-31", "SAK EMKM", "2024-02-29", "Belum diketahui", "Persekutuan komanditer (CV)")
	if strings.Contains(jan, "Perseroan terbatas") || strings.Contains(jan, "Berlaku sejak 2025-02-01") {
		t.Fatal("later revision displayed as applicable to January")
	}
	read("?dari=2025-03-01&sampai=2025-03-31", "Berlaku sejak 2025-02-01", "<dt>Status PKP</dt><dd>Non-PKP</dd>")
	read("?dari=2025-01-11&sampai=2025-01-11", "Belum ada profil")
	accessCode(t, owner.request("GET", path+period+"&simulasi=1&bulan=2025-02&tahun_lalu=600000000&sebelum=490000000&bulan_ini=30000000&asumsi=ya", nil), 200, "Rp 100.000,000")
	var recordedOwner, preserved, unexpectedWrites int64
	if err := store.QueryRow(`SELECT COUNT(*),MIN(actor_id),
		SUM(effective_on='2025-01-12' AND legal_form='cv' AND registered_on='2024-02-29' AND pph_regime=''),
		(SELECT COUNT(*) FROM buku_journals) + (SELECT COUNT(*) FROM buku_tax_annotations) FROM buku_tax_profiles`).
		Scan(&count, &recordedOwner, &preserved, &unexpectedWrites); err != nil || count != 3 || recordedOwner != ownerID || preserved != 1 || unexpectedWrites != 0 {
		t.Fatalf("rows=%d actor=%d preserved=%d extra writes=%d err=%v", count, recordedOwner, preserved, unexpectedWrites, err)
	}
	accessExec(t, store, "DELETE FROM managed_access_sessions WHERE token_hash=?", hash(ownerSession))
	post(owner, formToken, initial, 403, "")
	accessCode(t, owner.request("GET", path+period, nil), 403, "")
}
