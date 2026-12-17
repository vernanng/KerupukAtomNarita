package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func execFixture(t *testing.T, s *sqlite.Store, query string, args ...any) {
	t.Helper()
	if _, err := s.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// Build historical databases with their actual migrations. Only upgrade the
// restored copy, never the source or the backup.
func recoveryFixture(t *testing.T, path, through string) {
	t.Helper()
	open := sqlite.OpenExisting
	if through == "current" {
		open = sqlite.Open
	}
	s, err := open(databaseURI(path, "rwc"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if through != "current" {
		execFixture(t, s, "CREATE TABLE schema_migrations(name TEXT PRIMARY KEY)")
		files, err := filepath.Glob("../../db/migrations/*.sql")
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			name := filepath.Base(file)
			version, _, _ := strings.Cut(name, "_")
			if version < "002" || version > through {
				continue
			}
			script, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			execFixture(t, s, string(script))
			execFixture(t, s, "INSERT INTO schema_migrations VALUES(?)", name)
		}
	}
	execFixture(t, s, `INSERT INTO accounts(id,role) VALUES(1,'customer'),(2,'owner');
        UPDATE online_stock SET kg=8 WHERE variant='bulat';
        INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
        VALUES(1,1,'pickup','',160000,0,160000,2,1000,1900,'original','paid');
        INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000);
        INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total)
        VALUES(7,1,'installment','counter','requested',3,240000);
        INSERT INTO bon_lines VALUES(7,'panjang',3,80000);
        INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(7,2);
        UPDATE bon_pickups SET state='reserved',approved_by=2 WHERE id=7;
        UPDATE bon_pickups SET state='collected' WHERE id=7;
        INSERT INTO doku_attempts(reference,request_id,order_id,pickup_id,amount,currency,state)
        VALUES('sale','sale-request',1,NULL,160000,'IDR','paid'),('bon','bon-request',NULL,7,80000,'IDR','paid');
        INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
        VALUES('sale','payment','sale-request',160000,'VA',1200,'notification'),('bon','payment','bon-request',80000,'VA',1300,'status');
        INSERT INTO bon_receipts(pickup_id,amount,channel,reference) VALUES(7,80000,'doku','bon');`)
	if through != "039" {
		execFixture(t, s, `UPDATE online_stock SET grams=6500,kg=6 WHERE variant='bulat';
            INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,total_grams,created_at,expires_at,request_key)
            VALUES(2,1,'pickup','',180000,0,180000,2,1500,1000,1900,'mixed');
            INSERT INTO order_lines(order_id,variant,kg,unit_price,quantity,pack_grams)
            VALUES(2,'bulat',1,120000,1,1000),(2,'bulat',0,60000,1,500);`)
	}
}

func checkReport(t *testing.T, path string, want ...string) {
	t.Helper()
	query, err := os.ReadFile("../../db/reconcile.sql")
	if err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.OpenExisting(databaseURI(path, "ro"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows, err := s.Query(string(query))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var entity, id, reason string
		if err := rows.Scan(&entity, &id, &reason); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s %s: %s", entity, id, reason))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("report: %v; want %v", got, want)
	}
}

func TestReconcileRestoredDatabase(t *testing.T) {
	for _, through := range []string{"039", "044", "current"} {
		t.Run(through, func(t *testing.T) {
			dir := t.TempDir()
			src, backup, path := filepath.Join(dir, "source.db"), filepath.Join(dir, "backup.db"), filepath.Join(dir, "restored.db")
			recoveryFixture(t, src, through)
			if err := snapshot(t.Context(), src, backup); err != nil {
				t.Fatal(err)
			}
			if err := snapshot(t.Context(), backup, path); err != nil {
				t.Fatal(err)
			}
			s, err := sqlite.Open(databaseURI(path, "rw"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			check := func(query string, want int) {
				t.Helper()
				var n int
				if err := s.QueryRow(query).Scan(&n); err != nil || n != want {
					t.Fatalf("%s: got %d, want %d: %v", query, n, want, err)
				}
			}
			check("SELECT COUNT(*) FROM pragma_foreign_key_check", 0)
			check("SELECT due FROM bon_balances WHERE id=7", 160000)
			check("SELECT COUNT(*) FROM doku_activity WHERE provider_reference IN ('sale-request','bon-request')", 2)
			check("SELECT quantity FROM order_lines WHERE order_id=1 AND unit_price=80000 AND pack_grams=1000", 2)
			checkReport(t, path)
			if through != "039" {
				check("SELECT grams FROM online_stock WHERE variant='bulat'", 6500)
				check("SELECT total FROM orders WHERE id=2 AND total_grams=1500", 180000)
				check("SELECT count(*) FROM order_lines WHERE order_id=2 AND quantity=1", 2)
				if err := s.ExpireOrders(t.Context(), 1900); err != nil {
					t.Fatal(err)
				}
			}
			check("SELECT grams FROM online_stock WHERE variant='bulat'", 8000)
			execFixture(t, s, "UPDATE orders SET total_grams=1500 WHERE id=1")
			checkReport(t, path, "order 1: lines or totals")
			execFixture(t, s, "UPDATE orders SET total_grams=2000 WHERE id=1")
			execFixture(t, s, "DELETE FROM online_stock WHERE variant='warna-warna-bulat'")
			checkReport(t, path, "stock warna-warna-bulat: missing stock row")
			execFixture(t, s, "INSERT INTO online_stock(variant) VALUES('warna-warna-bulat')")
			execFixture(t, s, "UPDATE orders SET payment_method='at_pickup' WHERE id=1")
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, "UPDATE orders SET payment_method='online' WHERE id=1")
			checkReport(t, path)

			execFixture(t, s, "UPDATE online_stock SET grams=8001 WHERE variant='bulat'")
			checkReport(t, path, "stock bulat: grams or legacy kg")
			execFixture(t, s, "UPDATE online_stock SET grams=8000 WHERE variant='bulat'")

			execFixture(t, s, "INSERT INTO online_stock(variant,kg,grams) VALUES('unknown',1,1000)")
			checkReport(t, path, "stock unknown: unknown stock key")
			execFixture(t, s, "DELETE FROM online_stock WHERE variant='unknown'")

			// Matching money and grams do not make a fractional pack count valid.
			execFixture(t, s, `UPDATE order_lines SET quantity=1.5,kg=1.5 WHERE order_id=1;
                UPDATE orders SET subtotal=120000,total=120000,total_grams=1500 WHERE id=1;
                UPDATE doku_activity SET amount=120000 WHERE reference='sale';
                UPDATE doku_attempts SET amount=120000 WHERE reference='sale'`)
			checkReport(t, path, "order 1: lines or totals")
			execFixture(t, s, `UPDATE order_lines SET quantity=2,kg=2 WHERE order_id=1;
                UPDATE orders SET subtotal=160000,total=160000,total_grams=2000 WHERE id=1;
                UPDATE doku_activity SET amount=160000 WHERE reference='sale';
                UPDATE doku_attempts SET amount=160000 WHERE reference='sale'`)
			checkReport(t, path)

			// Compare balances to original lines, not just the derived Bon view.
			execFixture(t, s, "UPDATE bon_pickups SET total=320000 WHERE id=7")
			check("SELECT due FROM bon_balances WHERE id=7", 240000)
			checkReport(t, path, "bon 7: lines or totals")
			execFixture(t, s, "UPDATE bon_pickups SET total=240000 WHERE id=7")

			execFixture(t, s, `INSERT INTO doku_attempts(reference,request_id,pickup_id,amount,currency)
                VALUES('pending','reserve',7,160001,'IDR')`)
			checkReport(t, path, "bon 7: DOKU installment")
			execFixture(t, s, "UPDATE doku_attempts SET amount=160000 WHERE reference='pending'")
			checkReport(t, path)
			execFixture(t, s, `DELETE FROM doku_attempts WHERE reference='pending';
                INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
                VALUES('bon','refund','invalid-refund',80000,'VA',1400,'notification')`)
			checkReport(t, path, "bon 7: DOKU installment")
			execFixture(t, s, "DELETE FROM doku_activity WHERE reference='bon' AND kind='refund'")

			execFixture(t, s, `INSERT INTO payment_resolutions(order_id,choice,refund_state) VALUES(1,'refund','REQUESTED')`)
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, "UPDATE orders SET status='late_paid' WHERE id=1")
			checkReport(t, path)
			execFixture(t, s, "DELETE FROM payment_resolutions WHERE order_id=1")

			// A refund needs both provider activity and the matching resolution.
			execFixture(t, s, `UPDATE orders SET status='refunded' WHERE id=1;
                UPDATE doku_attempts SET state='refunded' WHERE reference='sale';
                INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
                VALUES('sale','refund','refund-request',160000,'VA',1400,'notification');`)
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, `INSERT INTO payment_resolutions(order_id,choice,refund_state,provider_reference)
                VALUES(1,'refund','SUCCEEDED','wrong-request')`)
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, "UPDATE payment_resolutions SET provider_reference='refund-request' WHERE order_id=1")
			checkReport(t, path)

			execFixture(t, s, "UPDATE doku_activity SET happened_at=1199 WHERE kind='refund'")
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, "UPDATE doku_activity SET happened_at=1400, channel='CARD' WHERE kind='refund'")
			checkReport(t, path, "order 1: DOKU payment or refund")
			execFixture(t, s, "UPDATE doku_activity SET channel='VA' WHERE kind='refund'")
			checkReport(t, path)

			// Structurally valid data can still disagree across business records.
			execFixture(t, s, `UPDATE order_lines SET unit_price=1 WHERE order_id=1;
                UPDATE online_stock SET grams=500 WHERE variant='bulat';
                DELETE FROM doku_activity WHERE reference='sale';
                UPDATE bon_receipts SET amount=250000 WHERE pickup_id=7;`)
			check("SELECT COUNT(*) FROM pragma_foreign_key_check", 0)
			checkReport(t, path,
				"bon 7: DOKU installment",
				"bon 7: receipts exceed balance or precede collection",
				"order 1: DOKU payment or refund",
				"order 1: lines or totals",
				"stock bulat: grams or legacy kg",
			)
			execFixture(t, s, `DELETE FROM doku_activity WHERE reference='sale';
                DELETE FROM doku_attempts WHERE reference='sale'`)
			check("SELECT COUNT(*) FROM pragma_foreign_key_check", 0)
			missingLedger := []string{
				"bon 7: DOKU installment",
				"bon 7: receipts exceed balance or precede collection",
				"order 1: lines or totals",
				"order 1: missing refund attempt",
				"stock bulat: grams or legacy kg",
			}
			checkReport(t, path, missingLedger...)
			execFixture(t, s, "DELETE FROM payment_resolutions WHERE order_id=1")
			check("SELECT COUNT(*) FROM pragma_foreign_key_check", 0)
			checkReport(t, path, missingLedger...)
		})
	}
}
