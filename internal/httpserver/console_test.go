package httpserver

import (
	"context"
	"example.com/go-web-app/internal/sqlite"
	"path/filepath"
	"strings"
	"testing"
)

func TestConsoleReadStates(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sample.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	c := readConsole(context.Background(), db)
	if !c.Ready || c.Orders != 0 || c.Bon != 0 || c.Delivery != 0 {
		t.Fatalf("unexpected empty state: %+v", c)
	}
	if _, err = db.Exec("ALTER TABLE bon_pickups RENAME TO unavailable_pickups"); err != nil {
		t.Fatal(err)
	}
	if c := readConsole(context.Background(), db); c.Ready {
		t.Fatal("failed lookup reported ready")
	}
}

func TestConsolePendingBon(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "console.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`INSERT INTO accounts(id,customer_name) VALUES(1,'Ibu Sari');
 INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total,created_at) VALUES
 (1,1,'a','online','requested',1,80000,3),
 (2,1,'b','online','requested',2,160000,2),
 (3,1,'c','online','requested',1,80000,1),
 (4,1,'d','online','requested',1,80000,4),
 (5,1,'e','online','requested',1,80000,1); UPDATE bon_pickups SET state='cancelled' WHERE id=3`)
	if err != nil {
		t.Fatal(err)
	}
	c := readConsole(context.Background(), db)
	if !c.Ready || c.Bon != 4 || len(c.Requests) != 3 {
		t.Fatalf("queue: %+v", c)
	}
	for i, id := range []int64{5, 2, 1} {
		if c.Requests[i].ID != id || c.Requests[i].Name != "Ibu Sari" {
			t.Fatalf("unexpected request: %+v", c.Requests[i])
		}
	}
}

func TestOwnerConsoleLanguage(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	expectRedirect(t, owner.request("GET", "/masuk?notice=session", nil), "/admin?notice=session")
	page := owner.request("GET", "/admin?notice=session", nil)
	if page.Header().Get("Content-Language") != "en" {
		t.Fatal("owner language header")
	}
	for _, text := range []string{`<html lang="en">`, `class="wordmark" href="/admin"`, "Admin Console", "Needs attention", "You’re all caught up.", "Your session changed.", "Owner access", "Skip to main content", "Sign out"} {
		if !strings.Contains(page.Body.String(), text) {
			t.Errorf("missing %q", text)
		}
	}
	body := page.Body.String()
	_, menu, found := strings.Cut(body, `<ul id="site-menu" class="site-menu" popover>`)
	menu, _, closed := strings.Cut(menu, "</ul>")
	if !found || !closed || !strings.Contains(body, "owner-masthead") {
		t.Fatal("missing owner menu")
	}
	if !strings.Contains(menu, `href="/staff/delivery">Moro delivery policy</a>`) || !strings.Contains(body, `href="/staff/orders">Moro deliveries <b>`) {
		t.Fatal("Moro policy and delivery queue must have distinct labels and destinations")
	}
	if strings.Count(menu, "href=") != 8 || strings.Count(menu, "action=") != 1 {
		t.Fatal("expected only eight admin links and the sign-out action")
	}
	for _, target := range []string{"/staff/orders", "/staf/bon", "/staff/delivery", "/staf/stok", "/staf/buku", "/staf/buku/jurnal", "/staf/buku/pajak", "/staf/akses", "/keluar"} {
		_, menu, found = strings.Cut(menu, `="`+target+`"`)
		if !found {
			t.Errorf("missing or out-of-order owner menu destination %s", target)
		}
	}
	accessExec(t, store, "ALTER TABLE bon_pickups RENAME TO unavailable_pickups")
	page = owner.request("GET", "/admin", nil)
	for _, text := range []string{"The work queue is unavailable.", "The summary is unavailable."} {
		if !strings.Contains(page.Body.String(), text) {
			t.Errorf("missing %q", text)
		}
	}
	expectRedirect(t, browser().request("GET", "/admin", nil), "/masuk?next=%2Fadmin")
	customer := browser()
	legacySession(t, store, customer, 82, "customer")
	accessCode(t, customer.request("GET", "/admin", nil), 403, "")
	guest := browser().request("GET", "/masuk", nil)
	if guest.Header().Get("Content-Language") != "id" || !strings.Contains(guest.Body.String(), "Masuk ke Narita") {
		t.Fatal("guest sign-in language changed")
	}
}
