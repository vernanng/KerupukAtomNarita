package httpserver

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestEveryNewBonWaitsForOwnerApproval(t *testing.T) {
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
	const cart = "/pesan/keranjang?bulat=2"
	t.Setenv("NARITA_BON_REQUESTS_ENABLED", "")
	for _, page := range []string{customer.request("GET", cart, nil).Body.String(), customer.request("GET", "/bon", nil).Body.String(), staff.request("GET", "/admin/bon?pelanggan=1", nil).Body.String()} {
		if strings.Contains(page, `formaction="/bon"`) || strings.Contains(page, "Catat permintaan pengambilan") {
			t.Fatal("closed Bon form is still visible")
		}
	}
	accessCode(t, customer.request("POST", "/bon", url.Values{"bulat": {"2"}, "key": {"closed-online"}}), 403, "Pengajuan bon baru ditutup")
	accessCode(t, owner.request("POST", "/admin/bon", url.Values{"customer": {"1"}, "bulat": {"2"}, "key": {"closed-counter"}}), 403, "New Bon requests are closed")
	t.Setenv("NARITA_BON_REQUESTS_ENABLED", "true")
	accessCode(t, customer.request("GET", cart, nil), 200, `formaction="/bon"`)
	accessCode(t, customer.request("GET", "/bon?bulat=2", nil), 200, `name="bulat" value="2"`)
	accessCode(t, stranger.request("POST", "/bon", url.Values{"bulat": {"2"}, "key": {"ineligible"}}), 403, "")
	accessCode(t, customer.request("POST", "/bon", url.Values{"bulat": {"2"}, "key": {"forged"}, "customer": {"4"}}), 400, "")
	checkBon := func(id int, state string, kg, due, stock, approvals int) {
		t.Helper()
		var gotState string
		var account, total, gotDue, gotStock, gotApprovals int
		err := store.QueryRow(`SELECT state,account_id,total,due,(SELECT kg FROM online_stock WHERE variant='bulat'),
			(SELECT count(*) FROM bon_pickup_approvals WHERE pickup_id=? AND owner_id=3) FROM bon_balances WHERE id=?`, id, id).
			Scan(&gotState, &account, &total, &gotDue, &gotStock, &gotApprovals)
		if err != nil || gotState != state || account != 1 || total != kg*80_000 || gotDue != due || gotStock != stock || gotApprovals != approvals {
			t.Fatalf("Bon %d: state=%s account=%d total=%d due=%d stock=%d approvals=%d error=%v", id, gotState, account, total, gotDue, gotStock, gotApprovals, err)
		}
	}
	for _, tc := range []struct {
		actor  *authBrowser
		path   string
		form   url.Values
		id, kg int
	}{
		{customer, "/bon", url.Values{"bulat": {"2"}, "key": {"online"}}, 1, 2},
		{owner, "/admin/bon", url.Values{"customer": {"1"}, "bulat": {"3"}, "key": {"counter"}}, 2, 3},
	} {
		id := tc.id
		path := fmt.Sprintf("/bon/%d", id)
		manage := "/admin" + path
		t.Setenv("NARITA_BON_REQUESTS_ENABLED", "true")
		expectRedirect(t, tc.actor.request("POST", tc.path, tc.form), path)
		expectRedirect(t, tc.actor.request("POST", tc.path, tc.form), path)
		stock := 10
		t.Setenv("NARITA_BON_REQUESTS_ENABLED", "")
		if id == 2 {
			stock -= 2
		}
		checkBon(id, "requested", tc.kg, 0, stock, 0)
		accessCode(t, customer.request("GET", path, nil), 200, "Menunggu izin pemilik")
		accessCode(t, stranger.request("GET", path, nil), 404, "")
		accessCode(t, owner.request("GET", path, nil), 200, "Narita account #1 · Dewi Pelanggan")
		staffPage := staff.request("GET", path, nil).Body.String()
		for _, hidden := range []string{"Dewi Pelanggan", "/setujui", "/serahkan"} {
			if strings.Contains(staffPage, hidden) {
				t.Fatalf("pending page exposed %q to staff", hidden)
			}
		}
		approve := url.Values{"mode": {"once"}}
		handover := url.Values{"paid": {"50000"}, "channel": {"cash"}}
		accessCode(t, staff.request("POST", manage+"/setujui", approve), http.StatusForbidden, "")
		accessCode(t, customer.request("POST", manage+"/setujui", approve), http.StatusForbidden, "")
		accessCode(t, owner.request("POST", manage+"/serahkan", handover), http.StatusConflict, "")
		expectRedirect(t, owner.request("POST", manage+"/setujui", approve), path)
		expectRedirect(t, owner.request("POST", manage+"/setujui", approve), path)
		checkBon(id, "reserved", tc.kg, 0, 8, 1)
		expectRedirect(t, owner.request("POST", manage+"/serahkan", handover), path)
		checkBon(id, "collected", tc.kg, tc.kg*80_000-50_000, 8, 1)
	}
	accessCode(t, owner.request("GET", "/admin/bon", nil), 200, "Narita account #1 · Dewi Pelanggan")
}
