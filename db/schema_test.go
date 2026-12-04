package db

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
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
		INSERT INTO delivery_quotes VALUES('older-quote',20,'bulat=3','pickup','',240000,0,3,1000);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
			VALUES(25,20,'pickup','',240000,0,240000,3,1000,2000,'older-order');
		INSERT INTO order_lines VALUES(25,'bulat',3,80000);
		UPDATE orders SET status='paid' WHERE id=25;
		INSERT INTO bon_limits VALUES(20,4,0,14)`)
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
		JOIN delivery_quotes q ON q.account_id=customer.id
		JOIN order_alerts a ON a.order_id=o.id AND a.kind='paid'
		WHERE s.token_hash=x'01' AND o.id=25 AND customer.id=20`).Scan(&role, &phone, &total, &kg, &limit)
	if err != nil || role != "owner" || phone != "62811111120" || total != 240000 || kg != 3 || limit != 4 {
		t.Fatal("migration changed legacy account or business records", err)
	}
	exec("INSERT INTO accounts DEFAULT VALUES")
	exec("INSERT INTO accounts DEFAULT VALUES")
	var count int
	if err := conn.QueryRow("SELECT count(*) FROM accounts WHERE phone IS NULL AND role='customer'").Scan(&count); err != nil || count != 2 {
		t.Fatal("migration did not support multiple accounts without a legacy phone")
	}
}
