package sqlite

import (
	"path/filepath"
	"testing"
)

func TestAllocateLatePaidStock(t *testing.T) {
	type allocationState struct {
		bulat, panjang, warnaBulat, warnaPanjang int
		order, choice, hold                      string
	}
	for _, tc := range []struct {
		name         string
		panjang      int
		choice       string
		wantReserved bool
		wantState    allocationState
	}{
		{"retry deducts once after releasing an expired hold", 7, "wait", true, allocationState{4, 5, 10, 12, "paid", "wait", "expired"}},
		{"short second line preserves all stock and the wait choice", 1, "wait", false, allocationState{2, 1, 10, 12, "late_paid", "wait", "pending"}},
		{"refund choice blocks allocation", 7, "refund", false, allocationState{2, 7, 10, 12, "late_paid", "refund", "pending"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, err := Open(filepath.Join(t.TempDir(), "paid-stock.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if _, err := store.Exec(`INSERT INTO accounts(id) VALUES(1);
				UPDATE online_stock SET kg=CASE variant
					WHEN 'bulat' THEN 2 WHEN 'warna-warna-bulat' THEN 10 WHEN 'warna-warni-panjang' THEN 12 ELSE kg END;
				INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
				VALUES(1,1,'pickup','',400000,0,400000,5,1000,1900,'late','late_paid'),
				      (2,1,'pickup','',400000,0,400000,5,2000,2900,'held','pending');
				INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',3,80000),(1,'panjang',2,80000),(2,'bulat',5,80000);`); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Exec("UPDATE online_stock SET kg=? WHERE variant='panjang'", tc.panjang); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Exec("INSERT INTO payment_resolutions(order_id,offered_date,choice) VALUES(1,'2026-12-08',?)", tc.choice); err != nil {
				t.Fatal(err)
			}
			checkState := func() {
				t.Helper()
				var got allocationState
				err := store.QueryRow(`SELECT (SELECT kg FROM online_stock WHERE variant='bulat'),
					(SELECT kg FROM online_stock WHERE variant='panjang'),
					(SELECT kg FROM online_stock WHERE variant='warna-warna-bulat'),
					(SELECT kg FROM online_stock WHERE variant='warna-warni-panjang'),
					(SELECT status FROM orders WHERE id=1),
					(SELECT choice FROM payment_resolutions WHERE order_id=1),
					(SELECT status FROM orders WHERE id=2)`).
					Scan(&got.bulat, &got.panjang, &got.warnaBulat, &got.warnaPanjang, &got.order, &got.choice, &got.hold)
				if err != nil || got != tc.wantState {
					t.Fatalf("saved state %+v, error %v; want %+v", got, err, tc.wantState)
				}
			}
			if reserved, err := store.AllocateLatePaidStock(t.Context(), 1, 2900); err != nil || reserved != tc.wantReserved {
				t.Fatalf("allocation returned %t, error %v; want %t", reserved, err, tc.wantReserved)
			}
			checkState()
			if reserved, err := store.AllocateLatePaidStock(t.Context(), 1, 2901); err != nil || reserved {
				t.Fatalf("retry returned %t, error %v; want false", reserved, err)
			}
			checkState()
		})
	}
}

func TestAllocateLatePaidMixedPackStock(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "paid-mixed.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Exec(`INSERT INTO accounts(id) VALUES(1);
		UPDATE online_stock SET grams=1500, kg=1 WHERE variant='bulat';
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,total_grams,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',180000,0,180000,2,1500,1000,1900,'late','late_paid');
		INSERT INTO order_lines(order_id,variant,kg,unit_price,pack_grams,quantity)
		VALUES(1,'bulat',1,120000,1000,1),(1,'bulat',0,60000,500,1);
		INSERT INTO payment_resolutions(order_id,offered_date,choice) VALUES(1,'2026-12-08','wait');`); err != nil {
		t.Fatal(err)
	}
	reserved, err := store.AllocateLatePaidStock(t.Context(), 1, 2900)
	if err != nil || !reserved {
		t.Fatalf("mixed allocation returned %t, err=%v; want true", reserved, err)
	}
	var grams, kg int64
	if err := store.QueryRow("SELECT grams, kg FROM online_stock WHERE variant='bulat'").Scan(&grams, &kg); err != nil || grams != 0 || kg != 0 {
		t.Fatalf("stock after mixed allocation = (%d g, %d kg), err=%v", grams, kg, err)
	}
}
