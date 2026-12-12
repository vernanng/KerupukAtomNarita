package httpserver

import (
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/sqlite"
)

const fixtureAdmin = "admin@workspace.example"

var googleIntentButton = regexp.MustCompile(`name="intent" value="([^"]+)">Lanjutkan dengan Google`)

func sharedGoogle(t *testing.T, b *authBrowser, g *mockGoogle, subject, email, domain string, verified bool, destination string) {
	t.Helper()
	page := b.loginPage("/masuk")
	body := page.Body.String()
	buttons := googleIntentButton.FindAllStringSubmatch(body, -1)
	if page.Code != http.StatusOK || len(buttons) != 1 || strings.Contains(body, "Akses staf dan pemilik") {
		t.Fatal("expected one Google button and no staff disclosure")
	}
	callback := accessGoogle(b, g, buttons[0][1], subject, email, domain, verified)
	if callback.Header().Get("Location") == "/masuk/google/nama" {
		finishGoogleCustomer(t, b, callback, "/masuk")
		return
	}
	expectRedirect(t, callback, destination)
}

func TestExclusiveAdminSuppressesExistingAccess(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	path := filepath.Join(t.TempDir(), "access.sqlite")
	open := func(admin string) (*sqlite.Store, func() *authBrowser) {
		t.Helper()
		store, err := sqlite.OpenStorefront(path, admin)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
		ownerEmail := fixtureOwner
		if admin != "" {
			ownerEmail = admin
		}
		handler, err := serverWithDoku(store, g.googleProvider, ownerEmail, &dokuPayments{store: store})
		if err != nil {
			t.Fatal(err)
		}
		return store, func() *authBrowser {
			return &authBrowser{t: t, handler: handler, cookies: make(map[string]*http.Cookie)}
		}
	}
	legacy, oldBrowser := open("")
	owner, staff, legacyOwner, legacyStaff := oldBrowser(), oldBrowser(), oldBrowser(), oldBrowser()
	sharedGoogle(t, owner, g, "old-owner", fixtureOwner, "", true, adminPath)
	ownerID := wantRole(t, owner, legacy, "owner")
	accessCode(t, accessPost(owner, "kata-sandi", accessToken(t, owner), ownerPasswordForm(fixtureOwnerPassword)), 303, "")
	csrf := accessToken(t, owner)
	for _, address := range []string{fixtureStaff, "pending@workspace.example"} {
		accessCode(t, accessPost(owner, "tambah", csrf, url.Values{"email": {address}}), 303, "")
	}
	sharedGoogle(t, staff, g, "old-staff", fixtureStaff, "workspace.example", true, "/masuk")
	staffID := wantRole(t, staff, legacy, "staff")
	accessExec(t, legacy, "INSERT INTO moro_delivery_delegates VALUES(?)", staffID)
	legacySession(t, legacy, legacyOwner, 30, "owner")
	legacySession(t, legacy, legacyStaff, 31, "staff")
	legacy.Close()

	store, browser := open(fixtureAdmin)
	for _, old := range []*authBrowser{owner, staff, legacyOwner, legacyStaff} {
		b := browser()
		b.cookies[sessionCookie] = old.cookies[sessionCookie]
		wantRole(t, b, store, "customer")
		for _, path := range []string{accessPath, "/admin/buku", "/admin/stok", "/admin/whatsapp", "/admin/orders", "/admin/delivery", dokuReviewPath} {
			accessCode(t, b.request(http.MethodGet, path, nil), 403, "")
		}
		for _, path := range []string{"/admin/buku/jurnal/jurnal", "/admin/stok", "/admin/whatsapp/templates", "/admin/orders/1/fulfill", dokuReviewPath + "/import", accessPath + "/kata-sandi"} {
			accessCode(t, b.request(http.MethodPost, path, nil), 403, "")
		}
		accessCode(t, b.request(http.MethodGet, "/orders", nil), 200, "")
	}

	oldPassword := browser()
	expectRedirect(t, signInPassword(oldPassword, fixtureOwner, fixtureOwnerPassword), accessPath)
	wantRole(t, oldPassword, store, "customer")
	oldGoogle, pending, unverified, wrongDomain := browser(), browser(), browser(), browser()
	sharedGoogle(t, oldGoogle, g, "old-owner", fixtureOwner, "", true, "/masuk")
	if wantRole(t, oldGoogle, store, "customer") != ownerID {
		t.Fatal("old owner lost their account")
	}
	sharedGoogle(t, pending, g, "pending", "pending@workspace.example", "workspace.example", true, "/masuk")
	wantRole(t, pending, store, "customer")
	sharedGoogle(t, unverified, g, "new-admin", fixtureAdmin, "workspace.example", false, "/masuk")
	customerID := wantRole(t, unverified, store, "customer")
	sharedGoogle(t, wrongDomain, g, "new-admin", fixtureAdmin, "unrelated.example", true, "/masuk")
	wantRole(t, wrongDomain, store, "customer")

	admin := browser()
	sharedGoogle(t, admin, g, "new-admin", fixtureAdmin, "workspace.example", true, adminPath)
	adminID := wantRole(t, admin, store, "owner")
	if adminID != customerID || adminID == ownerID {
		t.Fatal("trusted admin should preserve the Google-only account ID")
	}
	wantRole(t, unverified, store, "")
	for _, path := range []string{accessPath, "/admin/buku", "/admin/buku/jurnal", "/admin/stok", "/admin/whatsapp", "/admin/orders", "/admin/delivery", dokuReviewPath} {
		accessCode(t, admin.request(http.MethodGet, path, nil), 200, "")
	}
	page := admin.request(http.MethodGet, accessPath, nil)
	if strings.Contains(page.Body.String(), "Add staff") {
		t.Fatal("sole admin was shown staff invite controls")
	}
	formToken := accessFormToken(admin.cookies[sessionCookie].Value)
	ledgerToken := ledgerFormToken(admin.cookies[sessionCookie].Value)
	accessCode(t, admin.request(http.MethodPost, "/admin/buku/bukti/bukti", url.Values{
		"form_token": {ledgerToken}, "day": {time.Now().In(buku.WIB).Format(buku.Date)},
		"reference": {"admin-evidence"}, "source": {"fixture"}, "amount": {"125000"}, "origin": {"document"},
	}), 303, "")
	var submittedBy int64
	if err := store.QueryRow("SELECT submitted_by FROM buku_documents WHERE reference='admin-evidence'").Scan(&submittedBy); err != nil || submittedBy != adminID {
		t.Fatal("admin evidence did not keep the verified actor", err)
	}
	accessCode(t, admin.request(http.MethodPost, dokuReviewPath+"/import", url.Values{"form_token": {ledgerToken}}), 400, "is invalid")
	accessCode(t, accessPost(admin, "tambah", formToken, url.Values{"email": {"extra@gmail.com"}}), 403, "")
	accessCode(t, accessPost(admin, "cabut", formToken, url.Values{"id": {"1"}, "kind": {"email"}}), 403, "")
	accessCode(t, admin.request(http.MethodPost, "/admin/delivery", url.Values{"action": {"grant"}, "account_id": {"31"}}), 410, "")
	accessCode(t, accessPost(admin, "kata-sandi", formToken, ownerPasswordForm(fixtureOwnerPassword)), 303, "")
	password := browser()
	expectRedirect(t, signInPassword(password, fixtureAdmin, fixtureOwnerPassword), accessPath)
	if wantRole(t, password, store, "owner") != adminID {
		t.Fatal("enrolled password did not use the verified account")
	}
	accessCode(t, accessPost(password, "kata-sandi", accessFormToken(password.cookies[sessionCookie].Value), ownerPasswordForm(fixtureOldPassword)), 403, "Sign in again")
	expectNotice(t, accessGoogle(browser(), g, "signin", "another-subject", fixtureAdmin, "workspace.example", true), "access-conflict")

	for query, want := range map[string]int{
		"SELECT count(*) FROM owner_access":                           1,
		"SELECT count(*) FROM staff_access":                           2,
		"SELECT count(*) FROM staff_access WHERE subject IS NOT NULL": 1,
		"SELECT count(*) FROM moro_delivery_delegates":                1,
	} {
		var count int
		if err := store.QueryRow(query).Scan(&count); err != nil || count != want {
			t.Fatalf("stored access records changed: count=%d, want=%d, error=%v", count, want, err)
		}
	}
	store.SetMaxIdleConns(0)
	wantRole(t, password, store, "owner")
	reverted, revertedBrowser := open("")
	b := revertedBrowser()
	b.cookies[sessionCookie] = password.cookies[sessionCookie]
	wantRole(t, b, reverted, "customer")
	b.cookies[sessionCookie] = owner.cookies[sessionCookie]
	wantRole(t, b, reverted, "owner")
}

func TestExclusiveAdminKeepsExistingBindingForSameMailbox(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	path := filepath.Join(t.TempDir(), "owner.sqlite")
	legacy, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer legacy.Close()
	handler, err := newServer(legacy, g.googleProvider, fixtureOwner)
	if err != nil {
		t.Fatal(err)
	}
	owner := &authBrowser{t: t, handler: handler, cookies: make(map[string]*http.Cookie)}
	sharedGoogle(t, owner, g, "same-owner", fixtureOwner, "", true, adminPath)
	id := wantRole(t, owner, legacy, "owner")
	accessCode(t, accessPost(owner, "kata-sandi", accessToken(t, owner), ownerPasswordForm(fixtureOwnerPassword)), 303, "")

	store, err := sqlite.OpenStorefront(path, fixtureOwner)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	owner.handler, err = newServer(store, g.googleProvider, fixtureOwner)
	if err != nil {
		t.Fatal(err)
	}
	if wantRole(t, owner, store, "owner") != id {
		t.Fatal("configured owner's existing session lost access")
	}
	owner.cookies = make(map[string]*http.Cookie)
	expectRedirect(t, signInPassword(owner, fixtureOwner, fixtureOwnerPassword), accessPath)
	if wantRole(t, owner, store, "owner") != id {
		t.Fatal("existing enrolled password lost its admin binding")
	}
}

func TestConfiguredAdminEmail(t *testing.T) {
	for _, test := range []struct {
		value, want string
		invalid     bool
	}{
		{"", "", false},
		{" ADMIN@WORKSPACE.EXAMPLE ", fixtureAdmin, false},
		{"malformed", "", true},
	} {
		t.Setenv("NARITA_ADMIN_EMAIL", test.value)
		email, err := ConfiguredAdminEmail()
		if email != test.want || (err != nil) != test.invalid {
			t.Fatal("unexpected admin environment validation")
		}
	}
}

func TestFirstAdminGoogleSignInSkipsCustomerName(t *testing.T) {
	store, err := sqlite.OpenStorefront(filepath.Join(t.TempDir(), "admin.sqlite"), fixtureAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	handler, err := newServer(store, g.googleProvider, store.AdminEmail())
	if err != nil {
		t.Fatal(err)
	}
	b := &authBrowser{t: t, handler: handler, cookies: make(map[string]*http.Cookie)}
	callback := accessGoogle(b, g, "signin", "first-owner", fixtureAdmin, "workspace.example", true)
	expectRedirect(t, callback, adminPath)
	wantRole(t, b, store, "owner")
	if b.cookies[googleRegistrationCookie] != nil || strings.Contains(b.request("GET", adminPath, nil).Body.String(), `name="customer_name"`) {
		t.Fatal("owner entered customer name completion")
	}
}
