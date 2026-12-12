package httpserver

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAdminToolsRequireVerifiedOwner(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner, guest, staff, shopper, legacyOwner := browser(), browser(), browser(), browser(), browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	legacySession(t, store, staff, 40, "staff")
	legacySession(t, store, shopper, 41, "customer")
	legacySession(t, store, legacyOwner, 42, "owner")
	for path, title := range map[string]string{
		"/admin/orders":   "Store orders",
		"/admin/stok":     "Online stock",
		"/admin/whatsapp": "WhatsApp API",
		"/admin/meta":     "Meta Conversions API",
		"/admin/delivery": "Moro delivery policy",
		"/admin/akses":    "Manage staff access",
	} {
		page := owner.request(http.MethodGet, path, nil)
		accessCode(t, page, 200, "<title>"+title+" · ")
		if page.Header().Get("Content-Language") != "en" || !strings.Contains(page.Body.String(), `<html lang="en">`) ||
			!strings.Contains(page.Body.String(), `class="wordmark" href="/admin"`) {
			t.Fatalf("%s is missing the English Admin Console layout", path)
		}
		expectRedirect(t, guest.request(http.MethodGet, path, nil), "/masuk?next="+url.QueryEscape(path))
		for _, visitor := range []*authBrowser{staff, shopper, legacyOwner} {
			accessCode(t, visitor.request(http.MethodGet, path, nil), 403, "Verified owner access is required")
		}
	}
	for _, path := range []string{"/admin/buku", "/admin/buku/jurnal", "/admin/buku/pajak", "/admin/buku/doku"} {
		accessCode(t, owner.request(http.MethodGet, path, nil), 404, "")
		expectRedirect(t, guest.request(http.MethodGet, path, nil), "/masuk?next="+url.QueryEscape(path))
		for _, visitor := range []*authBrowser{staff, shopper, legacyOwner} {
			accessCode(t, visitor.request(http.MethodGet, path, nil), 403, "Verified owner access is required")
		}
	}
	for _, path := range []string{"/staff", "/staff/orders", "/staf", "/staf/stok", "/staf/buku/kas"} {
		for _, visitor := range []*authBrowser{guest, staff, shopper, legacyOwner, owner} {
			accessCode(t, visitor.request(http.MethodGet, path, nil), 404, "")
			accessCode(t, visitor.request(http.MethodPost, path, nil), 404, "")
		}
	}
	zero := [4]string{"0", "0", "0", "0"}
	stock := stockForm(zero, [4]string{"25", "0", "0", "0"})
	for _, visitor := range []*authBrowser{staff, shopper, legacyOwner} {
		accessCode(t, visitor.request(http.MethodPost, "/admin/stok", stock), 403, "")
		accessCode(t, visitor.request(http.MethodPost, "/admin/orders/1/fulfill", url.Values{"action": {"pickup_ready"}}), 403, "")
		accessCode(t, visitor.request(http.MethodPost, "/admin/whatsapp/campaigns", url.Values{"template_name": {"promo"}}), 403, "")
		accessCode(t, visitor.request(http.MethodPost, "/admin/meta/test-event", url.Values{"event_name": {"PageView"}, "test_event_code": {"TEST1234"}}), 403, "")
		accessCode(t, visitor.request(http.MethodPost, "/admin/meta/retry-purchases", nil), 403, "")
		if body := visitor.request(http.MethodGet, "/masuk", nil).Body.String(); strings.Contains(body, `href="/admin/`) {
			t.Fatal("non-owner account exposes an admin tool")
		}
		accessCode(t, visitor.request(http.MethodGet, "/orders", nil), 200, "")
		accessCode(t, visitor.request(http.MethodGet, "/bon", nil), 404, "")
	}
	accessCode(t, guest.request(http.MethodPost, "/admin/stok", stock), 401, "")
	if kg, err := store.OnlineStock(t.Context()); err != nil || kg["bulat"] != 0 {
		t.Fatalf("denied writes changed stock: %v (%v)", kg, err)
	}
}
