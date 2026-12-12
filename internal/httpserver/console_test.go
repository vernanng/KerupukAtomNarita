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
	if !c.OrdersReady || len(c.Orders) != 0 || len(c.Stock) != len(products) || c.SoldOutCount != len(products) || c.TotalStockKg != 0 || c.TotalActionable != 0 {
		t.Fatalf("unexpected empty state: %+v", c)
	}
	if _, err = db.Exec("ALTER TABLE online_stock RENAME TO unavailable_stock"); err != nil {
		t.Fatal(err)
	}
	if c := readConsole(context.Background(), db, false); !c.OrdersReady || c.Stock != nil || c.SoldOutCount != 0 || c.TotalStockKg != 0 {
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
	if strings.Count(menu, "href=") != 7 || strings.Count(menu, "action=") != 1 {
		t.Fatal("expected only seven admin links and the sign-out action")
	}
	for _, target := range []string{"/admin/orders", "/admin/delivery", "/admin/stok", "/admin/whatsapp", "/admin/meta", "/admin/google", "/admin/akses", "/keluar"} {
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

func TestConsoleDeliveryFilter(t *testing.T) {
	ctx := context.Background()
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sample.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	accessExec(t, db, `INSERT INTO accounts(id) VALUES(102);
 INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
 (41,102,'pickup','',400000,0,400000,5,1000,1900,'a','paid','online'),
 (42,102,'pickup','',400000,0,400000,5,1000,1900,'b','paid','online'),
 (43,102,'pickup','',400000,0,400000,5,1000,1900,'c','paid','online'),
 (44,102,'pickup','',400000,0,400000,5,1000,1900,'d','paid','online'),
 (45,102,'pickup','',400000,0,400000,5,1000,1900,'e','paid','online'),
 (46,102,'pickup','',400000,0,400000,5,1000,1900,'f','paid','online'),
 (47,102,'moro','Moro',400000,0,400000,5,1000,1900,'g','paid','online'),
 (48,102,'moro','Moro',400000,0,400000,5,1000,1900,'h','paid','online'),
 (49,102,'moro','Moro',400000,0,400000,5,1000,1900,'i','pending','online');
 INSERT INTO order_lines(order_id,variant,kg,unit_price) SELECT id,'bulat',5,80000 FROM orders WHERE id<>47;
 INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES (47,'panjang',3,80000),(47,'bulat',2,80000);
 INSERT INTO order_alerts(order_id,kind) VALUES(48,'dispatched')`)

	assertOrders := func(filter string, includePending bool, want ...int64) consoleView {
		t.Helper()
		got := readConsoleFor(ctx, db, includePending, filter)
		if !got.OrdersReady || len(got.Stock) != len(products) || len(got.Orders) != len(want) {
			t.Fatalf("filter %q, include pending %t: got %+v, want orders %v", filter, includePending, got, want)
		}
		for i, order := range got.Orders {
			if order.ID != want[i] || order.URL != staffOrderURL(want[i]) {
				t.Fatalf("filter %q, include pending %t: got %+v, want orders %v", filter, includePending, got.Orders, want)
			}
		}
		return got
	}
	assertOrders("", false, 41, 42, 43, 44, 45)
	assertOrders("pickup", false, 41, 42, 43, 44, 45)
	assertOrders("invalid", false, 41, 42, 43, 44, 45)
	shipping := assertOrders("shipping", false, 47)
	wantItems := productName("bulat") + " 2 kg · " + productName("panjang") + " 3 kg"
	if shipping.Orders[0].Items != wantItems {
		t.Errorf("got item summary %q, want %q", shipping.Orders[0].Items, wantItems)
	}
	assertOrders("shipping", true, 47, 49)
	accessExec(t, db, "UPDATE orders SET status='cancelled' WHERE id=47")
	assertOrders("shipping", false)
	accessExec(t, db, "ALTER TABLE orders RENAME TO unavailable_orders")
	got := readConsoleFor(ctx, db, false, "shipping")
	if got.OrdersReady || len(got.Orders) != 0 || len(got.Stock) != len(products) {
		t.Fatalf("failed queue read should keep stock available: %+v", got)
	}
}

func TestConsoleSummaryAndActiveNavigation(t *testing.T) {
	g := newMockGoogle(t, "https://mock-google.invalid/auth")
	store, browser := authFixtureWithOwner(t, g.googleProvider, fixtureOwner)
	owner := browser()
	expectRedirect(t, accessGoogle(owner, g, "signin", "owner-sub", fixtureOwner, "", true), "/admin")
	accessExec(t, store, `
		UPDATE online_stock SET kg=40 WHERE variant='bulat';
		UPDATE online_stock SET kg=4 WHERE variant='panjang';
		UPDATE online_stock SET kg=12 WHERE variant='warna-warni-panjang';
		INSERT INTO accounts(id,customer_name) VALUES(201,'Toko Sari');
		INSERT INTO orders(id,account_id,guest_browser_hash,guest_name,contact_phone,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
		(101,201,NULL,'',NULL,'pickup','',80000,0,80000,1,1000,0,'k1','pickup_unpaid','at_pickup'),
		(102,NULL,zeroblob(32),'Budi Tamu','628123456789','batam','Batam',1640000,40000,1680000,20,1000,1900,'k2','paid','online'),
		(103,201,NULL,'',NULL,'pickup','',160000,0,160000,2,1000,1900,'k3','paid','online');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(101,'bulat',1,80000),(102,'bulat',20,80000),(103,'panjang',2,80000);
		INSERT INTO order_alerts(order_id,kind) VALUES(101,'pickup_ready');`)

	c := readConsoleFor(t.Context(), store, false, "")
	if c.TotalActionable != 3 || c.PickupCount != 2 || c.ShippingCount != 1 || c.FilteredTotal != 3 ||
		c.TotalStockKg != 56 || c.LowStockCount != 1 || c.SoldOutCount != 1 {
		t.Fatalf("unexpected KPI summary: %+v", c)
	}
	if c.Orders[0].CustomerLabel != "Account #201 · Toko Sari" || c.Orders[0].Fulfillment != "pickup_ready" ||
		c.Orders[1].CustomerLabel != "Guest · Budi Tamu" {
		t.Fatalf("unexpected console customer/fulfillment metadata: %+v", c.Orders)
	}

	overview := owner.request("GET", "/admin", nil)
	for _, want := range []string{
		`56 kg`, `1 sold out`, `class="admin-kpis du-stats"`, `href="/admin/bon"><span>Store Bon`, `Account #201 · Toko Sari`, `Guest · Budi Tamu`, `Ready for pickup`,
		`aria-current="page">Narita.</a>`,
		`id="needs-attention"`, `id="order-popup"`, `data-order-popup="101"`,
		`href="/admin/orders"`, `href="/admin?view=pickup#needs-attention"`, `href="/admin?view=shipping#needs-attention"`,
	} {
		accessCode(t, overview, 200, want)
	}

	for path, current := range map[string]string{
		"/admin/orders":   `<a aria-current="page" href="/admin/orders">Prepare orders</a>`,
		"/admin/delivery": `<a aria-current="page" href="/admin/delivery">Moro delivery policy</a>`,
		"/admin/stok":     `<a aria-current="page" href="/admin/stok">Online stock</a>`,
		"/admin/akses":    `<a aria-current="page" href="/admin/akses">Owner access</a>`,
	} {
		res := owner.request("GET", path, nil)
		accessCode(t, res, 200, current)
		if strings.Contains(res.Body.String(), "/admin/buku/doku") {
			t.Errorf("%s exposed retired /admin/buku/doku link", path)
		}
	}
}
