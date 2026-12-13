package orderalerts

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

// This fixture isolates delivery behavior from unrelated order creation rules.
func TestPaidAlertSurvivesDeliveryFailure(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "alerts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Exec(`CREATE TABLE orders(id INTEGER PRIMARY KEY,account_id INTEGER,status TEXT,contact_phone TEXT);
 CREATE TABLE accounts(id INTEGER PRIMARY KEY,phone TEXT);
 INSERT INTO accounts VALUES(1,'62811222222'); INSERT INTO orders(id,account_id,status) VALUES(42,1,'pending');`)
	if err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile("../../db/migrations/009_staff_alerts.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	schema, err = os.ReadFile("../../db/migrations/032_prepaid_pickup_collections.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec("UPDATE orders SET status='late_paid' WHERE id=42; UPDATE orders SET status='paid' WHERE id=42; UPDATE orders SET status='paid' WHERE id=42"); err != nil {
		t.Fatal(err)
	}
	store := &sqlite.Store{DB: conn}
	t.Setenv("NARITA_STAFF_WHATSAPP", "628001234")
	t.Setenv("WHATSAPP_PAID_TEMPLATE", "paid_example")
	sends := 0
	fake := func(_ context.Context, d destination, id int64) error {
		sends++
		if id != 42 || d.phone != "628001234" {
			t.Fatalf("wrong destination %+v order %d", d, id)
		}
		return errors.New("delivery uncertain")
	}
	worked, err := deliver(context.Background(), store, fake)
	if !worked || err == nil {
		t.Fatal(worked, err)
	}
	worked, err = deliver(context.Background(), store, fake)
	if worked || err != nil || sends != 1 {
		t.Fatal(worked, err, sends)
	}
	var orderStatus, alertState string
	if err = conn.QueryRow("SELECT o.status,q.state FROM orders o JOIN order_alerts q ON q.order_id=o.id WHERE o.id=42").Scan(&orderStatus, &alertState); err != nil || orderStatus != "paid" || alertState != "unknown" {
		t.Fatal(orderStatus, alertState, err)
	}
	// An unconfigured staff template must not block either customer notice.
	t.Setenv("WHATSAPP_PAID_TEMPLATE", "")
	t.Setenv("WHATSAPP_PICKUP_TEMPLATE", "ready")
	t.Setenv("WHATSAPP_DISPATCH_TEMPLATE", "departed")
	_, err = conn.Exec("UPDATE order_alerts SET state='pending'; INSERT INTO order_alerts(order_id,kind) VALUES(42,'pickup_ready'),(42,'dispatched')")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for i := 0; i < 2; i++ {
		worked, err := deliver(context.Background(), store, func(_ context.Context, d destination, id int64) error {
			if d.phone != "62811222222" || id != 42 {
				t.Fatal(d, id)
			}
			got[d.template]++
			return nil
		})
		if !worked || err != nil {
			t.Fatal(worked, err)
		}
	}
	if got["ready"] != 1 || got["departed"] != 1 {
		t.Fatal(got)
	}
	if _, err := conn.Exec(`UPDATE order_alerts SET state='pending' WHERE kind='pickup_ready';
		INSERT INTO order_pickup_collections(order_id,staff_id) VALUES(42,1)`); err != nil {
		t.Fatal(err)
	}
	worked, err = deliver(context.Background(), store, func(_ context.Context, _ destination, _ int64) error {
		t.Fatal("pickup-ready notice sent after collection")
		return nil
	})
	if worked || err != nil {
		t.Fatal(worked, err)
	}
}

func TestAccountsWithoutLegacyPhonesDoNotBlockAlerts(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "contacts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, err = store.Exec(`INSERT INTO accounts(id) VALUES(1),(2);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
		VALUES(1,1,'pickup','',80000,0,80000,1,1000,2000,'paid','pickup',NULL),
			(2,2,'batam','Fixture address',1680000,50000,1730000,21,1000,2000,'paid','delivery','62811222222');
		INSERT INTO order_alerts(order_id,kind) VALUES(1,'pickup_ready'),(1,'paid'),(2,'dispatched')`)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NARITA_STAFF_WHATSAPP", "62811000000")
	t.Setenv("WHATSAPP_PAID_TEMPLATE", "paid")
	t.Setenv("WHATSAPP_PICKUP_TEMPLATE", "pickup")
	t.Setenv("WHATSAPP_DISPATCH_TEMPLATE", "dispatch")
	expected := map[string]string{"paid": "62811000000", "dispatch": "62811222222"}
	fake := func(_ context.Context, d destination, _ int64) error {
		if expected[d.template] != d.phone {
			t.Fatal("unexpected order alert recipient")
		}
		delete(expected, d.template)
		return nil
	}
	for i := 0; i < 2; i++ {
		worked, err := deliver(context.Background(), store, fake)
		if !worked || err != nil {
			t.Fatal("order alert did not reach the eligible recipient", err)
		}
	}
	worked, err := deliver(context.Background(), store, fake)
	if worked || err != nil || len(expected) != 0 {
		t.Fatal("missing contact blocked or generated an alert", err)
	}
}

func TestOrderAlertsRouteReclassifiedTemplatesToMarketingEndpoint(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[{"id":"wamid.route.` + strconvItoa(len(paths)) + `"}]}`))
	}))
	defer server.Close()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "routing.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, err = store.Exec(`INSERT INTO accounts(id) VALUES(1);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
		VALUES(10,1,'pickup','',80000,0,80000,1,1000,2000,'paid','req-10','62811222333');
		INSERT INTO order_alerts(order_id,kind) VALUES(10,'pickup_ready'),(10,'dispatched')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordTemplateCategoryUpdate(context.Background(), "pickup_reclassified", "id", "utility", "marketing", "", 0); err != nil {
		t.Fatal(err)
	}

	t.Setenv("WHATSAPP_API_BASE_URL", server.URL)
	t.Setenv("WHATSAPP_ACCESS_TOKEN", "test-token")
	t.Setenv("WHATSAPP_PHONE_NUMBER_ID", "99887766")
	t.Setenv("WHATSAPP_GRAPH_VERSION", "v27.0")
	t.Setenv("WHATSAPP_PICKUP_TEMPLATE", "pickup_reclassified")
	t.Setenv("WHATSAPP_DISPATCH_TEMPLATE", "dispatch_utility")

	send := sendOrderWhatsApp(store)
	for i := 0; i < 2; i++ {
		worked, err := deliver(context.Background(), store, send)
		if !worked || err != nil {
			t.Fatalf("deliver %d failed: worked=%t err=%v", i, worked, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(paths) != 2 || paths[0] != "/v27.0/99887766/messages" || paths[1] != "/v27.0/99887766/marketing_messages" {
		t.Fatalf("unexpected routed endpoints: %v", paths)
	}

	msgs, err := store.ListWhatsAppMessages(context.Background(), 10, false, 0)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("expected 2 audit messages, got %+v (err=%v)", msgs, err)
	}
	if msgs[0].APIEndpoint != "marketing_messages" || msgs[0].TemplateCategory != "marketing" || msgs[0].Status != "accepted" {
		t.Fatalf("unexpected reclassified audit message: %+v", msgs[0])
	}
	if msgs[1].APIEndpoint != "messages" || msgs[1].TemplateCategory != "utility" || msgs[1].Status != "accepted" {
		t.Fatalf("unexpected utility audit message: %+v", msgs[1])
	}
}

func TestOrderAlertsNormalizeStaffPhoneFormats(t *testing.T) {
	for _, raw := range []string{"+62 812-3456-7890", "0812-3456-7890"} {
		t.Setenv("NARITA_STAFF_WHATSAPP", raw)
		t.Setenv("WHATSAPP_PAID_TEMPLATE", "narita_order_paid")
		d := target("paid", "")
		if d.phone != "6281234567890" {
			t.Fatalf("target(%q) phone = %q, want 6281234567890", raw, d.phone)
		}
	}
}

func TestOrderAlertsInvalidPhoneDoesNotStallQueue(t *testing.T) {
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "invalid-phone.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	_, err = store.Exec(`INSERT INTO accounts(id) VALUES(1),(2);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone)
		VALUES(1,1,'pickup','',80000,0,80000,1,1000,2000,'paid','bad-phone','rusak'),
			(2,2,'pickup','',80000,0,80000,1,1000,2000,'paid','good-phone','0812-3456-7890');
		INSERT INTO order_alerts(order_id,kind) VALUES(1,'paid'),(1,'pickup_ready'),(2,'pickup_ready')`)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("NARITA_STAFF_WHATSAPP", "abc")
	t.Setenv("WHATSAPP_PAID_TEMPLATE", "narita_order_paid")
	t.Setenv("WHATSAPP_PICKUP_TEMPLATE", "narita_pickup_ready")

	var sent []string
	fake := func(_ context.Context, d destination, id int64) error {
		sent = append(sent, d.phone)
		if id != 2 || d.phone != "6281234567890" {
			t.Fatalf("unexpected delivery: order=%d dest=%+v", id, d)
		}
		return nil
	}

	worked, err := deliver(context.Background(), store, fake)
	if !worked || err == nil {
		t.Fatalf("expected invalid order 1 alert to advance queue with error, got worked=%t err=%v", worked, err)
	}
	var badState string
	if err := store.QueryRow("SELECT state FROM order_alerts WHERE order_id=1 AND kind='pickup_ready'").Scan(&badState); err != nil || badState != "unknown" {
		t.Fatalf("expected invalid customer phone alert to be marked unknown, got %q (err=%v)", badState, err)
	}

	worked, err = deliver(context.Background(), store, fake)
	if !worked || err != nil || len(sent) != 1 || sent[0] != "6281234567890" {
		t.Fatalf("expected order 2 alert to deliver after order 1 invalid phone, got worked=%t err=%v sent=%v", worked, err, sent)
	}
}

func strconvItoa(n int) string {
	if n == 1 {
		return "1"
	}
	return "2"
}
