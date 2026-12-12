package db

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
)

func TestAccountMigrationPreservesReferencesWithForeignKeysEnabled(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "older.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("PRAGMA foreign_keys=ON; CREATE TABLE schema_migrations(name TEXT PRIMARY KEY)")
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := f.Name()
		if name < "002_" || name >= "012_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role) VALUES(14,'62811111114','owner'),(20,'62811111120','customer');
		INSERT INTO sessions VALUES(x'01',14,2000000000);
		INSERT INTO moro_delivery_eligibility VALUES(20);
		INSERT INTO delivery_quotes VALUES
			('older-quote',20,'bulat=2&lonjong=1','pickup','',240000,0,3,1000),
			('other-quote',20,'longjong=20&warna-warni-panjang=1','batam','Batam',1680000,50000,21,2000);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
			VALUES(25,20,'pickup','',240000,0,240000,3,1000,2000,'older-order');
		INSERT INTO order_lines VALUES(25,'bulat',2,80000),(25,'lonjong',1,80000);
		UPDATE orders SET status='paid' WHERE id=25;
		INSERT INTO bon_limits VALUES(20,4,0,14);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total,approved_by)
			VALUES(33,20,'older-bon','counter','collected',2,160000,14),
			      (34,20,'older-held','online','reserved',1,80000,NULL),
			      (35,20,'older-request','counter','requested',1,80000,NULL);
		INSERT INTO bon_lines VALUES(33,'longjong',2,80000),(34,'bulat',1,80000),(35,'bulat',1,80000);
		INSERT INTO bon_receipts(id,pickup_id,amount,channel,reference,staff_id)
			VALUES(39,33,80000,'cash','partial-payment',14);
		UPDATE online_stock SET kg=CASE variant WHEN 'bulat' THEN 9 WHEN 'lonjong' THEN 4 ELSE 2 END`)
	for i := 0; i < 2; i++ {
		if err := Migrate(conn); err != nil {
			t.Fatal(err)
		}
	}
	var enabled bool
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil || !enabled {
		t.Fatal("foreign-key enforcement was not restored")
	}
	var role, phone string
	var total, kg, limit int
	err = conn.QueryRow(`SELECT owner.role,customer.phone,o.total,w.kg,b.limit_kg
		FROM sessions s JOIN accounts owner ON owner.id=s.account_id
		JOIN bon_limits b ON b.approved_by=owner.id
		JOIN accounts customer ON customer.id=b.account_id
		JOIN orders o ON o.account_id=customer.id
		JOIN moro_paid_weights w ON w.order_id=o.id
		JOIN delivery_quotes q ON q.account_id=customer.id AND q.id='older-quote'
		JOIN order_alerts a ON a.order_id=o.id AND a.kind='paid'
		WHERE s.token_hash=x'01' AND o.id=25 AND customer.id=20`).Scan(&role, &phone, &total, &kg, &limit)
	if err != nil || role != "owner" || phone != "62811111120" || total != 240000 || kg != 3 || limit != 4 {
		t.Fatal("migration changed legacy account or business records", err)
	}
	for _, query := range []string{
		`SELECT count(*) FROM online_stock WHERE variant IN ('lonjong','longjong')`,
		`SELECT count(*) FROM order_lines WHERE variant IN ('lonjong','longjong')`,
		`SELECT count(*) FROM bon_lines WHERE variant IN ('lonjong','longjong')`,
		`SELECT count(*) FROM delivery_quotes WHERE cart LIKE '%lonjong=%' OR cart LIKE '%longjong=%'`,
	} {
		var count int
		if err := conn.QueryRow(query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s: got %d, want zero (%v)", query, count, err)
		}
	}
	for _, query := range []string{
		`SELECT count(*) FROM order_lines WHERE order_id=25 AND variant='panjang' AND kg=1 AND unit_price=80000`,
		`SELECT count(*) FROM bon_lines l JOIN bon_balances b ON b.id=l.pickup_id JOIN bon_receipts r ON r.pickup_id=b.id
			WHERE l.pickup_id=33 AND l.variant='panjang' AND l.kg=2 AND l.unit_price=80000 AND b.account_id=20
			AND b.request_key='older-bon' AND b.kg=2 AND b.total=2*80000 AND b.due=80000 AND r.id=39`,
		`SELECT count(*) FROM delivery_quotes WHERE id='older-quote' AND account_id=20 AND cart='bulat=2&panjang=1'
			AND method='pickup' AND address='' AND subtotal=3*80000 AND shipping_fee=0 AND total_kg=3 AND created_at=1000`,
		`SELECT count(*) FROM delivery_quotes WHERE id='other-quote' AND account_id=20 AND cart='panjang=20&warna-warni-panjang=1'
			AND method='batam' AND address='Batam' AND subtotal=21*80000 AND shipping_fee=50000 AND total_kg=21 AND created_at=2000`,
	} {
		var count int
		if err := conn.QueryRow(query).Scan(&count); err != nil || count != 1 {
			t.Fatalf("%s: got %d, want one (%v)", query, count, err)
		}
	}
	for variant, want := range map[string]int{"bulat": 9, "panjang": 4, "warna-warni-panjang": 2, "warna-warna-bulat": 0} {
		if err := conn.QueryRow("SELECT kg FROM online_stock WHERE variant=?", variant).Scan(&kg); err != nil || kg != want {
			t.Fatalf("upgraded stock for %s = %d, want %d: %v", variant, kg, want, err)
		}
	}
	_, err = conn.Exec("INSERT INTO schema_migrations(name) VALUES (?) ON CONFLICT DO NOTHING", "002_shop.sql")
	if err == nil || !strings.Contains(err.Error(), "Start a release with migration 021") {
		t.Fatalf("previous migrator write should fail, got %v", err)
	}
	exec("UPDATE online_stock SET kg=7 WHERE variant='warna-warna-bulat'")
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	if err := conn.QueryRow("SELECT kg FROM online_stock WHERE variant='warna-warna-bulat'").Scan(&kg); err != nil || kg != 7 {
		t.Fatalf("repeat migration changed the new variant's stock: %d, %v", kg, err)
	}
	exec("INSERT INTO accounts DEFAULT VALUES")
	exec("INSERT INTO accounts DEFAULT VALUES")
	var count int
	if err := conn.QueryRow("SELECT count(*) FROM accounts WHERE phone IS NULL AND role='customer'").Scan(&count); err != nil || count != 2 {
		t.Fatal("migration did not support multiple accounts without a legacy phone")
	}
	var name string
	if err := conn.QueryRow("SELECT customer_name FROM accounts WHERE id=20").Scan(&name); err != nil || name != "" {
		t.Fatalf("migration changed legacy customer name to %q: %v", name, err)
	}
	for _, bypass := range []string{
		`INSERT INTO bon_pickups(account_id,request_key,source,state,kg,total) VALUES(20,'bad','online','reserved',1,80000)`,
		`UPDATE bon_pickups SET state='reserved',approved_by=14 WHERE id=35`,
		`UPDATE bon_pickups SET state='collected' WHERE id=35`,
		`INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(35,20)`,
	} {
		if _, err := conn.Exec(bypass); err == nil {
			t.Fatalf("migration accepted %s", bypass)
		}
	}
	exec("UPDATE bon_pickups SET state='collected' WHERE id=34")
	if err := conn.QueryRow("SELECT due FROM bon_balances WHERE id=34 AND state='collected' AND approved_by IS NULL").Scan(&total); err != nil || total != 80000 {
		t.Fatalf("legacy reservation did not retain handover: %d (%v)", total, err)
	}
	for _, table := range []string{
		"whatsapp_templates", "whatsapp_marketing_consents", "quote_whatsapp_consents",
		"whatsapp_campaigns", "whatsapp_messages", "whatsapp_webhook_events",
	} {
		var exists bool
		if err := conn.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name=?)", table).Scan(&exists); err != nil || !exists {
			t.Fatalf("missing upgraded WhatsApp table %s (%v)", table, err)
		}
	}
	exec(`INSERT INTO account_recovery_requests(method,identifier,password_hash,receipt_hash,expires_at)
		VALUES('facebook','fb-sub-1',NULL,x'02',2000000000);
		INSERT INTO facebook_identities(subject,account_id,linked_at) VALUES('fb-sub-2',20,1000)`)
	if _, err := conn.Exec(`INSERT INTO facebook_identities(subject,account_id,linked_at) VALUES('fb-bad',9999,1000)`); err == nil {
		t.Fatal("expected foreign-key rejection on facebook_identities")
	}
}

func TestMigration034PreservesRecoverySequenceFloor(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre034.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("PRAGMA foreign_keys=ON; CREATE TABLE schema_migrations(name TEXT PRIMARY KEY)")
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := f.Name()
		if name < "002_" || name >= "034_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role,customer_name) VALUES(41,'62811111041','customer','Lama');
		INSERT INTO google_identities(subject,account_id,linked_at,recovery_request_id) VALUES('g-41',41,1000,42)`)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	res, err := conn.Exec(`INSERT INTO account_recovery_requests(method,identifier,password_hash,receipt_hash,expires_at)
		VALUES('facebook','fb-41',NULL,x'03',2000000000)`)
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil || id <= 42 {
		t.Fatalf("new recovery request id=%d collided with or dropped below prior approved id 42 (%v)", id, err)
	}
}

func TestMetaCAPIMigrationPreservesForeignKeys(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre_meta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := conn.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("PRAGMA foreign_keys=ON; CREATE TABLE schema_migrations(name TEXT PRIMARY KEY)")
	files, err := migrations.ReadDir("migrations")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		name := f.Name()
		if name < "002_" || name >= "036_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role,customer_name) VALUES(51,'62811111051','customer','Siti');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
			VALUES(101,51,'pickup','',80000,0,80000,1,1000,2000,'pre-meta-order');
		INSERT INTO order_lines VALUES(101,'bulat',1,80000);`)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	var fkTable string
	err = conn.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&fkTable)
	if err != sql.ErrNoRows {
		t.Fatalf("unexpected foreign key violation in %s: %v", fkTable, err)
	}
	exec(`INSERT INTO meta_order_attribution(order_id,fbp,fbc,client_user_agent,client_ip_address)
		VALUES(101,'fb.1.1768000000000.999','','UA','203.0.113.10')`)
	exec(`INSERT INTO meta_capi_events(event_name,event_id,order_id,status,http_status,events_received,fbtrace_id)
		VALUES('Purchase','evt-101',101,'sent',200,1,'trace-101')`)
	if _, err := conn.Exec(`INSERT INTO meta_order_attribution(order_id,fbp) VALUES(9999,'fb.1.1768000000000.1')`); err == nil {
		t.Fatal("expected foreign key failure for missing order_id in meta_order_attribution")
	}
}

func TestImportPaymentHolds(t *testing.T) {
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tx, err := conn.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	_, err = tx.Exec(`CREATE TABLE schema_migrations(name TEXT PRIMARY KEY);
		INSERT INTO schema_migrations VALUES('007_former.sql');
		CREATE TABLE former_attempts(order_id INTEGER, payment_id TEXT);
		INSERT INTO former_attempts VALUES(1,NULL),(2,'paid');
		CREATE TABLE bon_payment_attempts(pickup_id INTEGER, amount INTEGER, state TEXT);
		INSERT INTO bon_payment_attempts VALUES(3,12000,'open'),(4,10000,'creating'),(5,9000,'paid'),(6,8000,'expired');
		CREATE TABLE order_payment_holds(order_id INTEGER);
		CREATE TABLE bon_payment_holds(pickup_id INTEGER,amount INTEGER);`)
	if err != nil {
		t.Fatal(err)
	}
	if err := importPaymentHolds(tx); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := tx.QueryRow(`SELECT
		(SELECT COUNT(*)=1 AND MIN(order_id)=1 FROM order_payment_holds) AND
		(SELECT COUNT(*)=2 AND SUM(amount)=22000 FROM bon_payment_holds WHERE
			(pickup_id,amount) IN ((3,12000),(4,10000))) AND
		(SELECT COUNT(*)=2 FROM bon_payment_holds)`).Scan(&ok); err != nil || !ok {
		t.Fatalf("unexpected imported holds: %v", err)
	}
}
