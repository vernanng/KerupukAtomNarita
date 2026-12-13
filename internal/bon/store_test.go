package bon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

var ctx = context.Background()

func testStore(t *testing.T) Store {
	t.Helper()
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	_, err = store.Exec(`INSERT INTO accounts(id,phone,role) VALUES(1,'62001','owner'),(2,'62002','staff'),(3,'62003','customer'),(4,'62004','customer');
	UPDATE online_stock SET kg=CASE variant WHEN 'bulat' THEN 100 WHEN 'panjang' THEN 4 ELSE 0 END;`)
	if err != nil {
		t.Fatal(err)
	}
	return Store{DB: store.DB}
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func rejects(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("error %v, want %v", err, want)
	}
}
func historicalReservation(t *testing.T, s Store, account int64, source, variant string, kg int64) int64 {
	t.Helper()
	res, err := s.DB.Exec(`INSERT INTO bon_pickups(account_id,request_key,source,state,kg,total,created_at)
		VALUES(?,'historic',?,'requested',?,?*80000,unixepoch()-86400)`, account, source, kg, kg)
	must(t, err)
	id, err := res.LastInsertId()
	must(t, err)
	_, err = s.DB.Exec(`INSERT INTO bon_lines(pickup_id,variant,kg,unit_price) VALUES(?,?,?,80000)`, id, variant, kg)
	must(t, err)
	_, err = s.DB.Exec(`INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(?,1)`, id)
	must(t, err)
	_, err = s.DB.Exec(`UPDATE bon_pickups SET state='reserved',approved_by=1 WHERE id=?`, id)
	must(t, err)
	if source == "online" {
		_, err = s.DB.Exec(`UPDATE online_stock SET kg=kg-? WHERE variant=?`, kg, variant)
		must(t, err)
	}
	return id
}
func check(t *testing.T, s Store, id, capacity, balance, stock int64, state string) {
	t.Helper()
	p, err := s.Pickup(ctx, id)
	must(t, err)
	l, err := s.Limit(ctx, p.AccountID)
	must(t, err)
	var units int64
	must(t, s.DB.QueryRow("SELECT kg FROM online_stock WHERE variant='bulat'").Scan(&units))
	if l.LimitKg-l.UsedKg != capacity || l.Balance != balance || p.Due != balance || units != stock || p.State != state {
		t.Fatalf("capacity=%d, account balance=%d, pickup due=%d, stock=%d, state=%s, expected %d/%d/%d/%d/%s",
			l.LimitKg-l.UsedKg, l.Balance, p.Due, units, p.State, capacity, balance, balance, stock, state)
	}
}

func TestHistoricalPickupPaymentsAndBalance(t *testing.T) {
	s := testStore(t)
	_, err := s.DB.Exec(`INSERT INTO bon_limits(account_id,limit_kg,once_kg,approved_by) VALUES(3,40,5,1)`)
	must(t, err)
	id := historicalReservation(t, s, 3, "online", "bulat", 30)
	limit, err := s.Limit(ctx, 3)
	must(t, err)
	if limit.OnceKg != 5 {
		t.Fatalf("historical allowance = %d, want 5", limit.OnceKg)
	}
	rejects(t, s.Handover(ctx, 4, id, 1000000, "cash"), ErrPermission)
	rejects(t, s.Handover(ctx, 2, id, 2400001, "cash"), ErrAmount)
	check(t, s, id, 10, 0, 70, "reserved")
	must(t, s.Handover(ctx, 2, id, 1000000, "cash"))
	must(t, s.Handover(ctx, 2, id, 1000000, "cash"))
	check(t, s, id, 10, 1400000, 70, "collected")
	must(t, s.RecordPayment(ctx, 2, id, 500000, "transfer", "receipt1"))
	must(t, s.RecordPayment(ctx, 2, id, 500000, "transfer", "receipt1"))
	check(t, s, id, 10, 900000, 70, "collected")
	_, err = s.DB.Exec(`INSERT INTO bon_payment_holds(pickup_id,amount) VALUES(?,500000)`, id)
	must(t, err)
	pending, err := s.HistoricalPaymentPending(ctx, id)
	must(t, err)
	if !pending {
		t.Fatal("historical payment hold was ignored")
	}
	rejects(t, s.RecordPayment(ctx, 2, id, 500000, "cash", "receipt2"), ErrAmount)
	_, err = s.DB.Exec("DELETE FROM bon_payment_holds WHERE pickup_id=?", id)
	must(t, err)
	_, err = s.DB.Exec("INSERT INTO bon_receipts(pickup_id,amount,channel,reference) VALUES(?,500000,'doku','p1')", id)
	must(t, err)
	check(t, s, id, 10, 400000, 70, "collected")
	must(t, s.RecordPayment(ctx, 2, id, 400000, "cash", "receipt2"))
	check(t, s, id, 40, 0, 70, "collected")
	rows, err := s.Receipts(ctx, id)
	must(t, err)
	if len(rows) != 4 || rows[2].StaffID.Valid || rows[2].Reference != "p1" || rows[1].StaffID.Int64 != 2 {
		t.Fatalf("receipts %+v", rows)
	}
	rejects(t, s.Cancel(ctx, 2, id), ErrState)
}
func TestMixedPaidWeightsUnlockOnlyOnSettlement(t *testing.T) {
	s := testStore(t)
	for _, account := range []int64{3, 4} {
		id := historicalReservation(t, s, account, "counter", "bulat", 4)
		must(t, s.Handover(ctx, 2, id, 319999, "cash"))
		prepaid := func() {
			_, err := s.DB.Exec(`INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
				VALUES(?,?,'pickup','',480000,0,480000,6,1,2,'paid-fixture')`, account, account)
			must(t, err)
			_, err = s.DB.Exec("INSERT INTO moro_paid_weights VALUES(?,?,6)", account, account)
			must(t, err)
		}
		unlock := func(want int) {
			var eligible int
			must(t, s.DB.QueryRow("SELECT COUNT(*) FROM moro_delivery_eligibility WHERE account_id=?", account).Scan(&eligible))
			if eligible != want {
				t.Fatalf("account %d eligible=%d, want %d", account, eligible, want)
			}
		}
		if account == 3 {
			prepaid()
		}
		unlock(0)
		must(t, s.RecordPayment(ctx, 2, id, 1, "cash", fmt.Sprint(account)))
		if account == 4 {
			unlock(0)
			prepaid()
		}
		unlock(1)
	}
}

func TestHistoricalCancellationRestoresExactStockOnce(t *testing.T) {
	s := testStore(t)
	_, err := s.DB.Exec("UPDATE online_stock SET grams=4500 WHERE variant='panjang'")
	must(t, err)
	id := historicalReservation(t, s, 3, "online", "panjang", 2)
	check := func(wantState string, wantGrams int64) {
		t.Helper()
		pickup, err := s.Pickup(ctx, id)
		must(t, err)
		var grams int64
		must(t, s.DB.QueryRow("SELECT grams FROM online_stock WHERE variant='panjang'").Scan(&grams))
		if pickup.State != wantState || pickup.Total != 160000 || grams != wantGrams ||
			len(pickup.Lines) != 1 || pickup.Lines[0].Variant != "panjang" {
			t.Fatalf("historical pickup %+v with %d g left", pickup, grams)
		}
	}
	check("reserved", 2500)
	must(t, s.Cancel(ctx, 2, id))
	must(t, s.Cancel(ctx, 2, id))
	check("cancelled", 4500)
}
