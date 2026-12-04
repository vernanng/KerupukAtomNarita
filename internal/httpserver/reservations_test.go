package httpserver

import (
	"context"
	"errors"
	"example.com/go-web-app/internal/sqlite"
	"path/filepath"
	"testing"
)

func TestCartReservations(t *testing.T) {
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
	exec("INSERT INTO accounts(id,phone) VALUES(1,'628000000001'),(2,'628000000002')")
	exec("UPDATE online_stock SET kg=3 WHERE variant='bulat'")
	quote := func(key, cart string, kg int) {
		exec("INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at) VALUES(?,1,?,'pickup','',?,0,?,1000)", key, cart, kg*80000, kg)
	}
	quote("mix", "bulat=2&lonjong=1", 3)
	ctx := context.Background()
	_, err = reserveQuote(ctx, s, 1, "mix", 1000)
	var short *shortStock
	if !errors.As(err, &short) || len(short.Names) != 1 || short.Names[0] != "Panjang" {
		t.Fatal(err, short)
	}
	num("SELECT kg FROM online_stock WHERE variant='bulat'", 3)
	num("SELECT COUNT(*) FROM orders", 0)
	quote("a", "bulat=2", 2)
	quote("b", "bulat=2", 2)
	if _, err = reserveQuote(ctx, s, 2, "a", 1100); err == nil {
		t.Fatal("foreign quote")
	}
	type outcome struct {
		key string
		id  int64
		err error
	}
	rows := make(chan outcome, 2)
	for _, key := range []string{"a", "b"} {
		go func(k string) { id, err := reserveQuote(ctx, s, 1, k, 1100); rows <- outcome{k, id, err} }(key)
	}
	a, b := <-rows, <-rows
	if a.err != nil {
		a, b = b, a
	}
	if a.err != nil || !errors.As(b.err, &short) {
		t.Fatal(a, b)
	}
	id, err := reserveQuote(ctx, s, 1, a.key, 1150)
	if err != nil || id != a.id {
		t.Fatal(id, err)
	}
	num("SELECT kg FROM online_stock WHERE variant='bulat'", 1)
	num("SELECT total FROM orders", 160000)
	num("SELECT expires_at-created_at FROM orders", 900)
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
	num("SELECT COUNT(*) FROM orders WHERE status='expired'", 1)
	if _, err = reserveQuote(ctx, s, 1, b.key, 2000); err != nil {
		t.Fatal(err)
	}
	exec("UPDATE orders SET status='paid' WHERE status='pending'")
	if err = s.ExpireOrders(ctx, 4000); err != nil {
		t.Fatal(err)
	}
	num("SELECT kg FROM online_stock WHERE variant='bulat'", 1)
}
