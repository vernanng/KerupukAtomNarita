package sqlite

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

func TestReserveQuote(t *testing.T) {
	request := ReservationRequest{
		Key:         "pickup-quote",
		AccountID:   sql.NullInt64{Int64: 1, Valid: true},
		Now:         100_000,
		OldestQuote: 13_600,
	}
	validate := func(ReservationQuote) ([]ReservationLine, string, error) {
		return []ReservationLine{
			{Variant: "bulat", Kg: 3, UnitPrice: 80_000},
			{Variant: "panjang", Kg: 2, UnitPrice: 80_000},
		}, "6281234567890", nil
	}

	t.Run("same buyer and quote deduct stock once", func(t *testing.T) {
		store := newReservationFixture(t, 7)
		order, err := store.ReserveQuote(t.Context(), request, validate)
		if err != nil || order == 0 {
			t.Fatalf("first reservation returned order %d, error %v", order, err)
		}
		retry := request
		retry.Now++
		retryID, err := store.ReserveQuote(t.Context(), retry, func(ReservationQuote) ([]ReservationLine, string, error) {
			t.Fatal("retry revalidated the saved quote")
			return nil, "", nil
		})
		if err != nil || retryID != order {
			t.Fatalf("retry returned order %d, error %v; want order %d", retryID, err, order)
		}

		requireReservationValue(t, store, 8, "SELECT kg FROM online_stock WHERE variant='bulat'")
		requireReservationValue(t, store, 5, "SELECT kg FROM online_stock WHERE variant='panjang'")
		requireReservationValue(t, store, 1, "SELECT count(*) FROM orders")
		requireReservationValue(t, store, 400_000, "SELECT total FROM orders WHERE id=?", order)
		requireReservationValue(t, store, 100_900, "SELECT expires_at FROM orders WHERE id=?", order)
		requireReservationValue(t, store, 2, "SELECT count(*) FROM order_lines")
		requireReservationValue(t, store, 3, "SELECT kg FROM order_lines WHERE order_id=? AND variant='bulat'", order)
		requireReservationValue(t, store, 2, "SELECT kg FROM order_lines WHERE order_id=? AND variant='panjang'", order)
	})

	t.Run("short second line rolls back first deduction", func(t *testing.T) {
		store := newReservationFixture(t, 1)
		var changesBefore int64
		if err := store.QueryRow("SELECT total_changes()").Scan(&changesBefore); err != nil {
			t.Fatal(err)
		}
		order, err := store.ReserveQuote(t.Context(), request, validate)
		var shortage *StockShortage
		if order != 0 || !errors.As(err, &shortage) || !slices.Equal(shortage.Variants, []string{"panjang"}) {
			t.Fatalf("short reservation returned order %d, shortage %+v, error %v; want only Panjang short", order, shortage, err)
		}

		// SQLite counts the first UPDATE even after its transaction rolls back.
		requireReservationValue(t, store, changesBefore+1, "SELECT total_changes()")
		requireReservationValue(t, store, 11, "SELECT kg FROM online_stock WHERE variant='bulat'")
		requireReservationValue(t, store, 1, "SELECT kg FROM online_stock WHERE variant='panjang'")
		requireReservationValue(t, store, 0, "SELECT count(*) FROM orders")
		requireReservationValue(t, store, 0, "SELECT count(*) FROM order_lines")
	})
}

func newReservationFixture(t *testing.T, panjangStock int64) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "checkout.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := store.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO accounts(id,phone) VALUES(1,'6281234567890')")
	exec("UPDATE online_stock SET kg=11 WHERE variant='bulat'")
	exec("UPDATE online_stock SET kg=? WHERE variant='panjang'", panjangStock)
	exec(`INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone)
		VALUES('pickup-quote',1,'bulat=3&panjang=2','pickup','',400000,0,5,99900,'6281234567890')`)
	return store
}

func TestReserveQuoteMixed500gAndExpiry(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "mixed-500g.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Exec(`INSERT INTO accounts(id,phone) VALUES(1,'6281234567890');
		UPDATE online_stock SET grams=1500, kg=1 WHERE variant='bulat';
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,total_grams,created_at,contact_phone)
		VALUES('q-mix',1,'bulat=1&bulat-500g=1','pickup','',180000,0,2,1500,99900,'6281234567890'),
		      ('q-over',1,'bulat=1&bulat-500g=2','pickup','',240000,0,2,2000,99900,'6281234567890');`); err != nil {
		t.Fatal(err)
	}

	// Ordering 1 kg + 2 x 500 g = 2 kg exceeds 1.5 kg shared stock.
	_, err = store.ReserveQuote(t.Context(), ReservationRequest{
		Key: "q-over", AccountID: sql.NullInt64{Int64: 1, Valid: true}, Now: 100_000, OldestQuote: 10_000,
	}, func(ReservationQuote) ([]ReservationLine, string, error) {
		return []ReservationLine{
			{Variant: "bulat", Kg: 1, PackGrams: 1000, Quantity: 1, UnitPrice: 120_000},
			{Variant: "bulat", Kg: 0, PackGrams: 500, Quantity: 2, UnitPrice: 60_000},
		}, "6281234567890", nil
	})
	var shortage *StockShortage
	if !errors.As(err, &shortage) || !slices.Equal(shortage.Variants, []string{"bulat"}) {
		t.Fatalf("expected bulat shortage, got %v", err)
	}
	requireReservationValue(t, store, 1500, "SELECT grams FROM online_stock WHERE variant='bulat'")

	// Ordering 1 kg + 1 x 500 g = 1.5 kg succeeds atomically.
	orderID, err := store.ReserveQuote(t.Context(), ReservationRequest{
		Key: "q-mix", AccountID: sql.NullInt64{Int64: 1, Valid: true}, Now: 100_000, OldestQuote: 10_000,
	}, func(ReservationQuote) ([]ReservationLine, string, error) {
		return []ReservationLine{
			{Variant: "bulat", Kg: 1, PackGrams: 1000, Quantity: 1, UnitPrice: 120_000},
			{Variant: "bulat", Kg: 0, PackGrams: 500, Quantity: 1, UnitPrice: 60_000},
		}, "6281234567890", nil
	})
	if err != nil || orderID == 0 {
		t.Fatalf("mixed reservation failed: id=%d err=%v", orderID, err)
	}
	requireReservationValue(t, store, 0, "SELECT grams FROM online_stock WHERE variant='bulat'")
	requireReservationValue(t, store, 0, "SELECT kg FROM online_stock WHERE variant='bulat'")
	requireReservationValue(t, store, 1500, "SELECT total_grams FROM orders WHERE id=?", orderID)
	requireReservationValue(t, store, 2, "SELECT count(*) FROM order_lines WHERE order_id=?", orderID)

	// Expiring the order returns exact 1500 g.
	if err := store.ExpireOrders(t.Context(), 100_901); err != nil {
		t.Fatal(err)
	}
	requireReservationValue(t, store, 1500, "SELECT grams FROM online_stock WHERE variant='bulat'")
	requireReservationValue(t, store, 1, "SELECT kg FROM online_stock WHERE variant='bulat'")
}

func requireReservationValue(t *testing.T, store *Store, want int64, query string, args ...any) {
	t.Helper()
	var got int64
	if err := store.QueryRow(query, args...).Scan(&got); err != nil || got != want {
		t.Fatalf("%s %v = %d, error %v; want %d", query, args, got, err, want)
	}
}
