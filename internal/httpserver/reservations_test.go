package httpserver

import (
	"context"
	"example.com/go-web-app/internal/sqlite"
	"path/filepath"
	"testing"
)

func TestExistingReservationExpiry(t *testing.T) {
	s, err := sqlite.Open(filepath.Join(t.TempDir(), "orders.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	num := func(q string, want int64) {
		t.Helper()
		var got int64
		if err := s.QueryRow(q).Scan(&got); err != nil || got != want {
			t.Fatalf("%s = %d, want %d (%v)", q, got, want, err)
		}
	}
	exec("INSERT INTO accounts(id,phone) VALUES(1,'628000000001')")
	exec("UPDATE online_stock SET kg=1 WHERE variant='bulat'")
	exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',160000,0,160000,2,1100,2000,'held','pending'),
		      (2,1,'pickup','',80000,0,80000,1,1100,2000,'paid','paid')`)
	exec("INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',2,80000),(2,'bulat',1,80000)")
	ctx := context.Background()
	if err = s.ExpireOrders(ctx, 1999); err != nil {
		t.Fatal(err)
	}
	num("SELECT kg FROM online_stock WHERE variant='bulat'", 1)
	for i := 0; i < 2; i++ {
		if err = s.ExpireOrders(ctx, 2000); err != nil {
			t.Fatal(err)
		}
	}
	num("SELECT kg FROM online_stock WHERE variant='bulat'", 3)
	num("SELECT COUNT(*) FROM orders WHERE status='expired' AND total=160000", 1)
	num("SELECT COUNT(*) FROM orders WHERE status='paid' AND total=80000", 1)
	num("SELECT COUNT(*) FROM order_lines", 2)
}
