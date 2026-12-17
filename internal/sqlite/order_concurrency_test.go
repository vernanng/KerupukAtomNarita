package sqlite

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

// Start callers together on the same Store, as HTTP handlers do. Do not assume
// which caller acquires the store's single connection first.
func compete(calls ...func()) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, call := range calls {
		wg.Go(func() {
			<-start
			call()
		})
	}
	close(start)
	wg.Wait()
}

func TestCompetingReservations(t *testing.T) {
	for _, tc := range []struct {
		name        string
		secondBuyer int64
		secondKey   string
	}{
		{"same quote", 1, "first"},
		{"last pack", 2, "second"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Open(filepath.Join(t.TempDir(), "checkout.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			_, err = s.Exec(`INSERT INTO accounts(id) VALUES(1),(2);
                UPDATE online_stock SET grams=500, kg=0 WHERE variant='bulat';
                INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,total_grams,created_at,contact_phone)
                VALUES('first',1,'bulat-500g=1','pickup','',60000,0,1,500,1000,'62811111001'),
                      ('second',2,'bulat-500g=1','pickup','',60000,0,1,500,1000,'62811111002')`)
			if err != nil {
				t.Fatal(err)
			}
			var ids [2]int64
			var errs [2]error
			reserve := func(i int, buyer int64, key string) {
				req := ReservationRequest{Key: key, AccountID: sql.NullInt64{Int64: buyer, Valid: true}, Now: 1100}
				ids[i], errs[i] = s.ReserveQuote(t.Context(), req, func(q ReservationQuote) ([]ReservationLine, string, error) {
					return []ReservationLine{{Variant: "bulat", PackGrams: 500, Quantity: 1, UnitPrice: 60000}}, q.ContactPhone, nil
				})
			}
			compete(func() { reserve(0, 1, "first") }, func() { reserve(1, tc.secondBuyer, tc.secondKey) })
			if tc.secondBuyer == 1 {
				if ids[0] == 0 || ids[0] != ids[1] || errs[0] != nil || errs[1] != nil {
					t.Fatalf("retry: ids=%v errors=%v", ids, errs)
				}
			} else {
				winner := 0
				if errs[0] != nil {
					winner = 1
				}
				var shortage *StockShortage
				if ids[winner] == 0 || errs[winner] != nil || ids[1-winner] != 0 || !errors.As(errs[1-winner], &shortage) || !slices.Equal(shortage.Variants, []string{"bulat"}) {
					t.Fatalf("last pack: ids=%v errors=%v", ids, errs)
				}
			}
			requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM orders")
			requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM order_lines")
			requireReservationValue(t, s, 1, `SELECT COUNT(*) FROM order_lines l JOIN orders o ON o.id=l.order_id
                WHERE o.total=60000 AND o.subtotal=60000 AND o.shipping_fee=0 AND o.total_grams=500 AND o.total_kg=1
                AND l.variant='bulat' AND l.pack_grams=500 AND l.quantity=1 AND l.unit_price=60000`)
			requireReservationValue(t, s, 0, "SELECT grams FROM online_stock WHERE variant='bulat'")
			if err := s.ExpireOrders(t.Context(), 2000); err != nil {
				t.Fatal(err)
			}
			if err := s.ExpireOrders(t.Context(), 2001); err != nil {
				t.Fatal(err)
			}
			requireReservationValue(t, s, 500, "SELECT grams FROM online_stock WHERE variant='bulat'")
		})
	}
}

func TestCompetingPaymentAndExpiry(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "payment.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	// The pending order already holds 1.5 kg. Exactly 500 g should remain
	// after either paying directly or releasing and reacquiring the hold.
	now := time.Now().Unix()
	_, err = s.Exec(`INSERT INTO accounts(id) VALUES(1);
        UPDATE online_stock SET grams=500,kg=0 WHERE variant='bulat';
        INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,total_grams,created_at,expires_at,request_key)
        VALUES(1,1,'pickup','',180000,0,180000,2,1500,unixepoch(),unixepoch()+900,'mixed');`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Exec(`INSERT INTO order_lines(order_id,variant,kg,unit_price,pack_grams,quantity)
        VALUES(1,'bulat',1,120000,1000,1),(1,'bulat',0,60000,500,1);
        INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency)
        VALUES('mixed','mixed-request',1,180000,'IDR')`)
	if err != nil {
		t.Fatal(err)
	}
	var event doku.Event
	event.Order = doku.Order{Reference: "mixed", Amount: 180000, Currency: "IDR"}
	event.Transaction.Status = "SUCCESS"
	event.Transaction.OriginalRequest = "mixed-request"
	event.Transaction.Date = time.Unix(now, 0).UTC().Format(time.RFC3339)
	event.Channel.ID = "VIRTUAL_ACCOUNT_DOKU"
	record := func(source string) error {
		return s.RecordDokuEvent(t.Context(), event, source, "request-"+source, "digest-"+source)
	}
	var notify, status, expire error
	compete(func() { notify = record("notification") }, func() { status = record("status") }, func() { expire = s.ExpireOrders(t.Context(), now+1800) })
	if err := errors.Join(notify, status, expire); err != nil {
		t.Fatal(err)
	}
	checkPaid := func() {
		t.Helper()
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM orders WHERE status='paid'")
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM doku_attempts WHERE state='paid'")
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM doku_activity")
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM doku_activity WHERE kind='payment' AND amount=180000 AND provider_reference='mixed-request'")
		requireReservationValue(t, s, 2, "SELECT COUNT(*) FROM doku_events")
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM doku_events WHERE outcome='verified'")
		requireReservationValue(t, s, 1, "SELECT COUNT(*) FROM doku_events WHERE outcome='duplicate'")
		requireReservationValue(t, s, 500, "SELECT grams FROM online_stock WHERE variant='bulat'")
	}
	checkPaid()
	if err := record("notification"); err != nil {
		t.Fatal(err)
	}
	if err := s.ExpireOrders(t.Context(), now+1801); err != nil {
		t.Fatal(err)
	}
	checkPaid()
}
