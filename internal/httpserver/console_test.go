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
	c := readConsole(context.Background(), db, false)
	if !c.OrdersReady || len(c.Orders) != 0 || len(c.Stock) != len(products) {
		t.Fatalf("unexpected empty state: %+v", c)
	}
	if _, err = db.Exec("ALTER TABLE online_stock RENAME TO unavailable_stock"); err != nil {
		t.Fatal(err)
	}
	if c := readConsole(context.Background(), db, false); !c.OrdersReady || c.Stock != nil {
		t.Fatal("failed lookup reported ready")
	}
}

func TestConsoleStoreOrders(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	accessExec(t, store, `INSERT INTO accounts(id) VALUES(102);
 INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
 (41,102,'pickup','',400000,0,400000,5,1000,0,'a','pickup_unpaid','at_pickup'),
 (42,102,'pickup','',400000,0,400000,5,1000,1900,'b','paid','online'),
 (43,102,'moro','Moro',400000,0,400000,5,1000,1900,'c','paid','online'),
 (44,102,'pickup','',400000,0,400000,5,unixepoch(),unixepoch()+900,'d','pending','online');
 INSERT INTO order_lines(order_id,variant,kg,unit_price) SELECT id,'bulat',5,80000 FROM orders;
 INSERT INTO order_alerts(order_id,kind) VALUES(41,'pickup_ready'),(42,'pickup_ready'),(43,'dispatched')`)
	check := func(count int, empty bool) {
		t.Helper()
		body := owner.request("GET", "/admin", nil).Body.String()
		if strings.Count(body, `href="/admin/orders?pesanan=`) != count || strings.Contains(body, "You’re all caught up.") != empty {
			t.Fatalf("expected %d actionable orders, caught up=%t", count, empty)
		}
	}
	check(2, false)
	page := owner.request("GET", "/admin", nil)
	accessCode(t, page, 200, `href="/admin/orders?pesanan=41#pesanan-41"`)
	accessCode(t, page, 200, "Unpaid · pay at pickup")
	accessCode(t, page, 200, "Rp 400.000")
	accessCode(t, page, 200, `href="/admin/stok">Edit stock`)
	accessCode(t, owner.request("GET", "/admin/orders?pesanan=41", nil), 200, `id="pesanan-41"`)
	if c := readConsole(context.Background(), store, true); !c.OrdersReady || len(c.Orders) != 3 || c.Orders[0].ID != 41 || c.Orders[2].ID != 44 {
		t.Fatalf("including pending: %+v", c)
	}
	accessExec(t, store, "INSERT INTO order_pickup_collections(order_id,staff_id) VALUES(42,102)")
	check(1, false)
	accessExec(t, store, "UPDATE orders SET status='cancelled' WHERE id=41")
	check(0, true)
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
	for _, report := range []string{`href="/admin/buku`, "Financial ledger", "Journal and balances", "Tax review"} {
		if strings.Contains(body, report) {
			t.Errorf("admin dashboard exposes accounting entry %q", report)
		}
	}
	_, menu, found := strings.Cut(body, `<ul id="site-menu" class="site-menu" popover>`)
	menu, _, closed := strings.Cut(menu, "</ul>")
	if !found || !closed || !strings.Contains(body, "owner-masthead") {
		t.Fatal("missing owner menu")
	}
	if !strings.Contains(menu, `href="/admin/delivery">Moro delivery policy</a>`) || !strings.Contains(body, `href="/admin/orders">Prepare orders`) {
		t.Fatal("Moro policy and order queue must have distinct labels and destinations")
	}
	if strings.Count(menu, "href=") != 4 || strings.Count(menu, "action=") != 1 {
		t.Fatal("expected only four admin links and the sign-out action")
	}
	for _, target := range []string{"/admin/orders", "/admin/delivery", "/admin/stok", "/admin/akses", "/keluar"} {
		_, menu, found = strings.Cut(menu, `="`+target+`"`)
		if !found {
			t.Errorf("missing or out-of-order owner menu destination %s", target)
		}
	}
	accessExec(t, store, "ALTER TABLE online_stock RENAME TO unavailable_stock")
	page = owner.request("GET", "/admin", nil)
	accessCode(t, page, 200, "You’re all caught up.")
	accessExec(t, store, "ALTER TABLE orders RENAME TO unavailable_orders")
	page = owner.request("GET", "/admin", nil)
	for _, text := range []string{"The work queue is unavailable.", "Online stock is unavailable."} {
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
