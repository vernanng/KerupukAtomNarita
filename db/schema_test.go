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
		if name < "002_" || name >= "037_" {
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

func TestMigration038KantorPosShipping(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre038.db"))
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
		if name < "002_" || name >= "038_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role) VALUES(1,'62811111001','customer');
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('pre038-quote',1,'bulat=2','pickup','',160000,0,2,1000,'62811111001','at_pickup');
		INSERT INTO quote_whatsapp_consents(quote_id,opted_in) VALUES('pre038-quote',1);
		INSERT INTO quote_google_analytics(quote_id,ga_client_id,ga_session_id) VALUES('pre038-quote','123.456',1);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(1,1,'pickup','',160000,0,160000,2,1000,0,'pickup_unpaid','pre038-quote','62811111001','at_pickup');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000);
		INSERT INTO order_google_analytics(order_id,ga_client_id,ga_session_id) VALUES(1,'123.456',1);`)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	var enabled bool
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil || !enabled {
		t.Fatal("foreign-key enforcement was not restored")
	}
	var table string
	if err := conn.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&table); err != sql.ErrNoRows {
		t.Fatalf("unexpected foreign key violation in %s (%v)", table, err)
	}
	var method, payment, gaClient string
	var optedIn bool
	if err := conn.QueryRow(`SELECT o.method, o.payment_method, qwc.opted_in, oga.ga_client_id
		FROM orders o
		JOIN quote_whatsapp_consents qwc ON qwc.quote_id=o.request_key
		JOIN order_google_analytics oga ON oga.order_id=o.id
		WHERE o.id=1`).Scan(&method, &payment, &optedIn, &gaClient); err != nil || method != "pickup" || payment != "at_pickup" || !optedIn || gaClient != "123.456" {
		t.Fatalf("preserved order check failed: %s %s %v %s (%v)", method, payment, optedIn, gaClient, err)
	}
	exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,shipping_province,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('kantor-pos-quote',1,'bulat=2','kantor_pos','Jl. Merdeka No. 1, Jakarta Pusat','dki_jakarta',160000,87300,2,2000,'62811111001','online');
		INSERT INTO orders(id,account_id,method,address,shipping_province,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(2,1,'kantor_pos','Jl. Merdeka No. 1, Jakarta Pusat','dki_jakarta',160000,87300,247300,2,2000,2900,'pending','kantor-pos-quote','62811111001','online');`)
	exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('legacy-quote',1,'bulat=1','pickup','',80000,0,1,3000,'62811111001','at_pickup');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(3,1,'pickup','',80000,0,80000,1,3000,0,'pickup_unpaid','legacy-quote','62811111001','at_pickup');`)
	var prov string
	if err := conn.QueryRow("SELECT shipping_province FROM orders WHERE id=3").Scan(&prov); err != nil || prov != "" {
		t.Fatalf("legacy insert shipping_province=%q, err=%v", prov, err)
	}
	if _, err := conn.Exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(4,1,'kantor_pos','Jl. Merdeka No. 1, Jakarta 10110',80000,43650,123650,1,3000,3900,'pending','kantor-pos-no-prov','62811111001','online')`); err == nil {
		t.Fatal("expected CHECK failure when inserting kantor_pos order without shipping_province")
	}
}

func TestMigration039WhatsAppInbox(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre039.db"))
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
		if name < "002_" || name >= "039_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role,customer_name) VALUES(1,'62811111001','owner','Owner');
		INSERT INTO whatsapp_messages(provider_message_id,phone,template_name,template_language,template_category,api_endpoint,status)
		VALUES('wamid.pre039','6281234567890','narita_order_paid','id','utility','messages','delivered');`)
	for i := 0; i < 2; i++ {
		if err := Migrate(conn); err != nil {
			t.Fatal(err)
		}
	}
	var enabled bool
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil || !enabled {
		t.Fatal("foreign-key enforcement was not restored")
	}
	var fkTable string
	if err := conn.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&fkTable); err != sql.ErrNoRows {
		t.Fatalf("unexpected foreign key violation in %s (%v)", fkTable, err)
	}
	exec(`INSERT INTO whatsapp_conversations(phone,profile_name,last_message_preview,last_message_direction,last_message_at,last_inbound_at,last_inbound_provider_id,unread_count)
		VALUES('6281234567890','Budi','Halo toko','inbound',1000,1000,'wamid.in.1',1);
		INSERT INTO whatsapp_inbox_messages(phone,provider_message_id,direction,message_type,body,status,sent_by)
		VALUES('6281234567890','wamid.in.1','inbound','text','Halo toko','received',NULL),
		      ('6281234567890','wamid.out.1','outbound','text','Halo kembali','accepted',1);
		INSERT INTO whatsapp_pending_statuses(provider_message_id,status,error_detail)
		VALUES('wamid.out.early','delivered','');`)
	if _, err := conn.Exec(`INSERT INTO whatsapp_inbox_messages(phone,direction,body,status) VALUES('628999999999','inbound','No convo','received')`); err == nil {
		t.Fatal("expected foreign key rejection for missing conversation phone")
	}
	if _, err := conn.Exec(`INSERT INTO whatsapp_inbox_messages(phone,direction,body,status,sent_by) VALUES('6281234567890','outbound','Bad staff','queued',9999)`); err == nil {
		t.Fatal("expected foreign key rejection for nonexistent sent_by account")
	}
}

func TestMigration040PricingAnd500gVariant(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre040.db"))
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
		if name < "002_" || name >= "040_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,phone,role) VALUES(1,'62811111001','customer');
		UPDATE online_stock SET kg=CASE variant WHEN 'bulat' THEN 12 WHEN 'panjang' THEN 5 ELSE 0 END;
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('pre040-quote',1,'bulat=2','pickup','',160000,0,2,1000,'62811111001','at_pickup');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(1,1,'pickup','',160000,0,160000,2,1000,0,'pickup_unpaid','pre040-quote','62811111001','at_pickup');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000);`)
	for i := 0; i < 2; i++ {
		if err := Migrate(conn); err != nil {
			t.Fatal(err)
		}
	}
	var table string
	if err := conn.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&table); err != sql.ErrNoRows {
		t.Fatalf("unexpected foreign key violation in %s (%v)", table, err)
	}
	var grams, kg int64
	if err := conn.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 12000 || kg != 12 {
		t.Fatalf("backfilled stock bulat = (%d g, %d kg), err=%v", grams, kg, err)
	}
	var quoteGrams, orderGrams int64
	if err := conn.QueryRow("SELECT total_grams FROM delivery_quotes WHERE id='pre040-quote'").Scan(&quoteGrams); err != nil || quoteGrams != 2000 {
		t.Fatalf("backfilled quote total_grams = %d, err=%v", quoteGrams, err)
	}
	if err := conn.QueryRow("SELECT total_grams FROM orders WHERE id=1").Scan(&orderGrams); err != nil || orderGrams != 2000 {
		t.Fatalf("backfilled order total_grams = %d, err=%v", orderGrams, err)
	}
	var packGrams, qty, lineKg, unitPrice int64
	if err := conn.QueryRow("SELECT pack_grams, quantity, kg, unit_price FROM order_lines WHERE order_id=1 AND variant='bulat'").Scan(&packGrams, &qty, &lineKg, &unitPrice); err != nil ||
		packGrams != 1000 || qty != 2 || lineKg != 2 || unitPrice != 80000 {
		t.Fatalf("migrated order line = (%d g, qty %d, kg %d, price %d), err=%v", packGrams, qty, lineKg, unitPrice, err)
	}

	// Verify 500 g + 1 kg lines on the same variety in one order and loyalty trigger compatibility.
	exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,total_grams,created_at,contact_phone,payment_method)
		VALUES('mix-quote',1,'bulat=1&bulat-500g=1','pickup','',180000,0,2,1500,2000,'62811111001','online');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,total_grams,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(2,1,'pickup','',180000,0,180000,2,1500,2000,2900,'pending','mix-quote','62811111001','online');
		INSERT INTO order_lines(order_id,variant,kg,unit_price,pack_grams,quantity)
		VALUES(2,'bulat',1,120000,1000,1),(2,'bulat',0,60000,500,1);
		UPDATE orders SET status='paid' WHERE id=2;`)
	var paidKg int64
	if err := conn.QueryRow("SELECT kg FROM moro_paid_weights WHERE order_id=2").Scan(&paidKg); err != nil || paidKg != 2 {
		t.Fatalf("moro_paid_weights for mixed order = %d, err=%v", paidKg, err)
	}

	// Verify legacy 4-column order_lines insert and legacy kg update triggers stay synchronized.
	exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone,payment_method)
		VALUES('legacy-after-upgrade',1,'panjang=1','pickup','',80000,0,1,3000,'62811111001','at_pickup');
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,status,request_key,contact_phone,payment_method)
		VALUES(3,1,'pickup','',80000,0,80000,1,3000,0,'pickup_unpaid','legacy-after-upgrade','62811111001','at_pickup');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(3,'panjang',1,80000);
		UPDATE online_stock SET kg=kg-1 WHERE variant='panjang' AND kg>=1;`)
	if err := conn.QueryRow("SELECT total_grams FROM delivery_quotes WHERE id='legacy-after-upgrade'").Scan(&quoteGrams); err != nil || quoteGrams != 1000 {
		t.Fatalf("legacy quote trigger total_grams = %d, err=%v", quoteGrams, err)
	}
	if err := conn.QueryRow("SELECT total_grams FROM orders WHERE id=3").Scan(&orderGrams); err != nil || orderGrams != 1000 {
		t.Fatalf("legacy order trigger total_grams = %d, err=%v", orderGrams, err)
	}
	if err := conn.QueryRow("SELECT pack_grams, quantity FROM order_lines WHERE order_id=3 AND variant='panjang'").Scan(&packGrams, &qty); err != nil || packGrams != 1000 || qty != 1 {
		t.Fatalf("legacy order_line trigger = (%d, %d), err=%v", packGrams, qty, err)
	}
	if err := conn.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='panjang'").Scan(&grams, &kg); err != nil || grams != 4000 || kg != 4 {
		t.Fatalf("legacy stock update trigger = (%d g, %d kg), err=%v", grams, kg, err)
	}
}

func TestMigration041IOSAccountsKeepsExistingIdentitiesAndRecoverySequence(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre041.db"))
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
		if name < "002_" || name >= "041_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO accounts(id,customer_name) VALUES(1,'Sari');
		INSERT INTO google_identities(subject,account_id,linked_at) VALUES('google-1',1,1000);
		INSERT INTO facebook_identities(subject,account_id,linked_at) VALUES('facebook-1',1,1000);
		INSERT INTO account_recovery_requests(id,method,identifier,receipt_hash,expires_at)
			VALUES(5,'facebook','old-facebook',x'01',2000),(71,'google','old-google',x'02',2000);
		DELETE FROM account_recovery_requests WHERE id=71;`)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	var oldGoogle, oldFacebook, oldRecovery string
	if err := conn.QueryRow(`SELECT (SELECT subject FROM google_identities WHERE account_id=1),
		(SELECT subject FROM facebook_identities WHERE account_id=1),
		(SELECT identifier FROM account_recovery_requests WHERE id=5)`).Scan(&oldGoogle, &oldFacebook, &oldRecovery); err != nil ||
		oldGoogle != "google-1" || oldFacebook != "facebook-1" || oldRecovery != "old-facebook" {
		t.Fatal("migration changed existing sign-in records", err)
	}
	var nextID int64
	if err := conn.QueryRow(`INSERT INTO account_recovery_requests(method,identifier,receipt_hash,expires_at)
		VALUES('apple','apple-1',x'03',2000) RETURNING id`).Scan(&nextID); err != nil || nextID != 72 {
		t.Fatalf("new recovery ID = %d, expected 72 after upgrade (%v)", nextID, err)
	}
}

func TestMigration042WhatsAppInboxTools(t *testing.T) {
	conn, err := sql.Open("sqlite3", filepath.Join(t.TempDir(), "pre042.db"))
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
		if name < "002_" || name >= "042_" {
			continue
		}
		schema, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(schema))
		exec("INSERT INTO schema_migrations VALUES(?)", name)
	}
	exec(`INSERT INTO whatsapp_conversations(phone,profile_name,last_message_preview,last_message_direction,last_message_at,last_inbound_at,last_inbound_provider_id,unread_count)
		VALUES('6281234567890','Sari','Halo','inbound',1000,1000,'wamid.pre042',1);
		INSERT INTO whatsapp_inbox_messages(phone,provider_message_id,direction,message_type,body,status)
		VALUES('6281234567890','wamid.pre042','inbound','text','Halo','received');`)
	for i := 0; i < 2; i++ {
		if err := Migrate(conn); err != nil {
			t.Fatal(err)
		}
	}
	var enabled bool
	if err := conn.QueryRow("PRAGMA foreign_keys").Scan(&enabled); err != nil || !enabled {
		t.Fatal("foreign-key enforcement was not restored")
	}
	var fkTable string
	if err := conn.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&fkTable); err != sql.ErrNoRows {
		t.Fatalf("unexpected foreign key violation in %s (%v)", fkTable, err)
	}
	var replyTo, mediaFilename string
	if err := conn.QueryRow(`SELECT reply_to_provider_id, media_filename FROM whatsapp_inbox_messages WHERE provider_message_id='wamid.pre042'`).Scan(&replyTo, &mediaFilename); err != nil || replyTo != "" || mediaFilename != "" {
		t.Fatalf("existing message defaults = (%q, %q), err=%v", replyTo, mediaFilename, err)
	}
	var starterCount int64
	if err := conn.QueryRow(`SELECT COUNT(*) FROM whatsapp_quick_replies`).Scan(&starterCount); err != nil || starterCount != 3 {
		t.Fatalf("expected 3 starter quick replies seeded once, got %d (%v)", starterCount, err)
	}
	exec(`INSERT INTO whatsapp_contacts(phone,display_name,tags,notes) VALUES('6281234567890','Ibu Sari','grosir, moro','Langganan kerupuk bulat')`)
}

func TestMigrationRejectsOrphanedHistoricalHold(t *testing.T) {
	conn, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Exec(`PRAGMA foreign_keys=ON;
        DROP TABLE order_payment_holds;
        DROP TABLE bon_payment_holds;
        DELETE FROM schema_migrations WHERE name='030_payment_holds.sql';
        INSERT INTO schema_migrations VALUES('007_former.sql');
        CREATE TABLE former_attempts(order_id INTEGER, payment_id TEXT);
        INSERT INTO former_attempts VALUES(991,NULL)`); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(conn); err == nil || !strings.Contains(err.Error(), "invalid foreign key in order_payment_holds") {
		t.Fatalf("expected orphaned hold rejection, got %v", err)
	}
	var restored bool
	if err := conn.QueryRow(`SELECT (SELECT foreign_keys FROM pragma_foreign_keys)
        AND NOT EXISTS(SELECT 1 FROM schema_migrations WHERE name='030_payment_holds.sql')
        AND NOT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='order_payment_holds')`).Scan(&restored); err != nil || !restored {
		t.Fatalf("migration rollback or foreign key restoration failed: %v", err)
	}
	if _, err := conn.Exec("UPDATE former_attempts SET payment_id='paid'"); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(conn); err != nil {
		t.Fatal(err)
	}
}
