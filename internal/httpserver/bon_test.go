package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestRetiredBonBlocksIssuanceAndPreservesExistingRecords(t *testing.T) {
	store, browser := authFixture(t, nil)
	customer, staff, owner, stranger := browser(), browser(), browser(), browser()
	legacySession(t, store, customer, 1, "customer")
	legacySession(t, store, staff, 2, "staff")
	legacySession(t, store, owner, 3, "owner")
	grantOwnerFixture(t, store, 3, owner.cookies[sessionCookie].Value)
	legacySession(t, store, stranger, 4, "customer")
	accessExec(t, store, `UPDATE accounts SET customer_name='Dewi Pelanggan' WHERE id=1;
		UPDATE online_stock SET kg=10 WHERE variant='bulat';
		INSERT INTO bon_limits(account_id,limit_kg,once_kg,approved_by) VALUES(1,8,4,3)`)
	t.Setenv("NARITA_BON_REQUESTS_ENABLED", "true")
	for _, path := range []string{"/bon", "/admin/bon"} {
		accessCode(t, owner.request("GET", path, nil), 404, "")
	}
	accessExec(t, store, `INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total)
		VALUES(1,1,'pre-retirement','online','requested',2,160000);
		INSERT INTO bon_lines(pickup_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000)`)
	for _, tc := range []struct {
		visitor *authBrowser
		path    string
	}{
		{customer, "/masuk"}, {customer, "/pesan/keranjang?bulat=2"}, {owner, "/admin"}, {owner, "/admin/orders"},
	} {
		page := tc.visitor.request("GET", tc.path, nil)
		accessCode(t, page, 200, "</main>")
		if strings.Contains(page.Body.String(), "/bon") || strings.Contains(page.Body.String(), "Bon") {
			t.Errorf("retired feature visible on %s", tc.path)
		}
	}
	for _, path := range []string{"/bon", "/admin/bon", "/admin/bon/izin", "/admin/bon/1/setujui"} {
		for _, visitor := range []*authBrowser{owner, customer, staff} {
			res := visitor.request("POST", path, url.Values{"mode": {"once"}, "customer": {"1"}, "key": {"new"}, "bulat": {"1"}})
			if visitor != owner && strings.HasPrefix(path, "/admin/") && res.Code == http.StatusForbidden {
				continue
			}
			if res.Code != http.StatusNotFound && res.Code != http.StatusMethodNotAllowed {
				t.Errorf("POST %s returned %d", path, res.Code)
			}
		}
	}
	accessCode(t, stranger.request("GET", "/bon/1", nil), 404, "")
	customerBon := customer.request("GET", "/bon/1", nil)
	accessCode(t, customerBon, 200, "Pengajuan ditutup")
	for _, want := range []string{`class="design sheet commerce-sheet"`, `<a href="/masuk">‹ Akun Narita</a>`, `<a href="/bon">Bon saya</a>`, `<footer class="design">`} {
		if !strings.Contains(customerBon.Body.String(), want) {
			t.Fatalf("customer /bon/1 missing %q", want)
		}
	}
	bonList := customer.request("GET", "/bon", nil)
	accessCode(t, bonList, 200, `<a href="/masuk">‹ Akun Narita</a>`)
	for _, want := range []string{`class="design sheet commerce-sheet"`, `<footer class="design">`} {
		if !strings.Contains(bonList.Body.String(), want) {
			t.Fatalf("customer /bon missing %q", want)
		}
	}
	if strings.Contains(bonList.Body.String(), `<a href="/bon">Bon saya</a>`) {
		t.Fatal("customer /bon still renders self-link to /bon")
	}
	for _, path := range []string{"/bon/1", "/admin/bon?pelanggan=1"} {
		page := owner.request("GET", path, nil)
		accessCode(t, page, 200, "Dewi Pelanggan")
		if strings.Contains(page.Body.String(), "commerce-sheet") || strings.Contains(page.Body.String(), `<footer class="design">`) {
			t.Fatalf("owner %s used customer commerce layout or footer", path)
		}
		for _, retired := range []string{"/setujui", "/izin", `action="/admin/bon"`} {
			if strings.Contains(page.Body.String(), retired) {
				t.Errorf("%s exposes %s", path, retired)
			}
		}
	}
	check := func(state string, kg int) {
		t.Helper()
		var n, stock int
		var got string
		err := store.QueryRow("SELECT count(*),state,(SELECT kg FROM online_stock WHERE variant='bulat') FROM bon_pickups").Scan(&n, &got, &stock)
		if err != nil || n != 1 || got != state || stock != kg {
			t.Fatalf("count=%d state=%s stock=%d err=%v", n, got, stock, err)
		}
	}
	check("requested", 10)
	// Reconstruct a reservation made by the previous version.
	accessExec(t, store, `INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,3);
		UPDATE online_stock SET kg=8 WHERE variant='bulat';
		UPDATE bon_pickups SET state='reserved',approved_by=3 WHERE id=1`)
	check("reserved", 8)
	expectRedirect(t, owner.request("POST", "/admin/bon/1/batal", nil), "/bon/1")
	check("cancelled", 10)
	owner.request("POST", "/admin/bon/1/batal", nil)
	check("cancelled", 10)
}
