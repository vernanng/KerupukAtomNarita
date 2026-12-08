package orderalerts

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"example.com/go-web-app/internal/sqlite"
	"os"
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
