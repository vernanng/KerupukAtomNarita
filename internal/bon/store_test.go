package bon

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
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
func order(t *testing.T, s Store, actor, account int64, source, key string, kg int64) int64 {
	t.Helper()
	id, err := s.Create(ctx, actor, account, source, key, []Line{{"bulat", kg, 80000}})
	must(t, err)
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
	if l.LimitKg-l.UsedKg != capacity || p.Due != balance || units != stock || p.State != state {
		t.Fatalf("capacity=%d, balance=%d, stock=%d, state=%s, expected %d/%d/%d/%s", l.LimitKg-l.UsedKg, p.Due, units, p.State, capacity, balance, stock, state)
	}
}

func TestPickupPaymentsAndCapacity(t *testing.T) {
	s := testStore(t)
	must(t, s.SetLimit(ctx, 1, 3, 40))
	id := order(t, s, 3, 3, "online", "checkout", 30)
	if other := order(t, s, 3, 3, "online", "checkout", 30); other != id {
		t.Fatal("double submit")
	}
	check(t, s, id, 40, 0, 100, "requested")
	rejects(t, s.Handover(ctx, 2, id, 1000000, "cash"), ErrState)
	rejects(t, s.Approve(ctx, 2, id, nil), ErrPermission)
	must(t, s.Approve(ctx, 1, id, nil))
	must(t, s.Approve(ctx, 1, id, nil))
	check(t, s, id, 10, 0, 70, "reserved")
	must(t, s.Handover(ctx, 2, id, 1000000, "cash"))
	must(t, s.Handover(ctx, 2, id, 1000000, "cash"))
	check(t, s, id, 10, 1400000, 70, "collected")
	must(t, s.RecordPayment(ctx, 2, id, 500000, "transfer", "receipt1"))
	must(t, s.RecordPayment(ctx, 2, id, 500000, "transfer", "receipt1"))
	check(t, s, id, 10, 900000, 70, "collected")
	a, err := s.StartAttempt(ctx, 3, id, 500000, "bon-attempt")
	must(t, err)
	must(t, s.PublishAttempt(ctx, a.Reference, "ps-id", "https://checkout.xendit.co/test"))
	rejects(t, s.RecordPayment(ctx, 2, id, 500000, "cash", "receipt2"), ErrAmount)
	rejects(t, s.ConfirmAttempt(ctx, a.Reference, "ps-wrong", "p1", 500000), ErrInvalid)
	rejects(t, s.ConfirmAttempt(ctx, a.Reference, "ps-id", "p1", 1), ErrInvalid)
	must(t, s.ConfirmAttempt(ctx, a.Reference, "ps-id", "p1", 500000))
	must(t, s.ConfirmAttempt(ctx, a.Reference, "ps-id", "p1", 500000))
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
func TestLimitsAndCounterApprovals(t *testing.T) {
	s := testStore(t)
	must(t, s.SetLimit(ctx, 1, 3, 40))
	must(t, s.SetLimit(ctx, 1, 4, 15))
	prior := order(t, s, 3, 3, "online", "pending", 30)
	must(t, s.Approve(ctx, 1, prior, nil))
	counter := order(t, s, 2, 3, "counter", "counter", 15)
	check(t, s, counter, 10, 0, 70, "requested")
	rejects(t, s.Approve(ctx, 2, counter, nil), ErrPermission)
	must(t, s.Approve(ctx, 1, counter, nil))
	check(t, s, counter, -5, 0, 70, "reserved")
	must(t, s.Cancel(ctx, 2, counter))
	must(t, s.Cancel(ctx, 2, counter))
	check(t, s, prior, 10, 0, 70, "reserved")
	another := order(t, s, 2, 3, "counter", "again", 15)
	check(t, s, another, 10, 0, 70, "requested")
	limit := int64(45)
	must(t, s.Approve(ctx, 1, another, &limit))
	check(t, s, another, 0, 0, 70, "reserved")
	must(t, s.Cancel(ctx, 2, prior))
	must(t, s.Cancel(ctx, 2, prior))
	check(t, s, another, 30, 0, 100, "reserved")
	must(t, s.Handover(ctx, 2, another, 0, "cash"))
	check(t, s, another, 30, 1200000, 100, "collected")
	other := order(t, s, 4, 4, "online", "other", 20)
	check(t, s, other, 15, 0, 100, "requested")
	rejects(t, s.Handover(ctx, 4, other, 0, "cash"), ErrPermission)
	rejects(t, s.SetLimit(ctx, 2, 4, 50), ErrPermission)
	_, err := s.Create(ctx, 3, 4, "online", "forged", []Line{{"bulat", 1, 80000}})
	rejects(t, err, ErrPermission)
}
func TestStockRollbackAndConcurrentCredit(t *testing.T) {
	s := testStore(t)
	must(t, s.SetLimit(ctx, 1, 3, 40))
	short, err := s.Create(ctx, 3, 3, "online", "short", []Line{{"bulat", 2, 80000}, {"panjang", 5, 80000}})
	must(t, err)
	rejects(t, s.Approve(ctx, 1, short, nil), ErrStock)
	check(t, s, short, 40, 0, 100, "requested")
	var proof int
	must(t, s.DB.QueryRow("SELECT count(*) FROM bon_pickup_approvals WHERE pickup_id=?", short).Scan(&proof))
	if proof != 0 {
		t.Fatal("failed stock allocation left an approval")
	}
	var wg sync.WaitGroup
	type result struct {
		id  int64
		err error
	}
	ch := make(chan result, 2)
	for _, key := range []string{"window-a", "window-b"} {
		wg.Add(1)
		go func(k string) {
			defer wg.Done()
			id, err := s.Create(ctx, 3, 3, "online", k, []Line{{"bulat", 60, 80000}})
			ch <- result{id, err}
		}(key)
	}
	wg.Wait()
	close(ch)
	ids := make([]int64, 0, 2)
	for r := range ch {
		must(t, r.err)
		check(t, s, r.id, 40, 0, 100, "requested")
		ids = append(ids, r.id)
	}
	approvals := make(chan error, 2)
	for _, id := range ids {
		go func() { approvals <- s.Approve(ctx, 1, id, nil) }()
	}
	var successes int
	for range ids {
		if err := <-approvals; err == nil {
			successes++
		} else {
			rejects(t, err, ErrStock)
		}
	}
	if successes != 1 {
		t.Fatalf("%d approvals succeeded with stock for one", successes)
	}
	for _, id := range ids {
		p, err := s.Pickup(ctx, id)
		must(t, err)
		check(t, s, id, -20, 0, 40, p.State)
	}
}

func TestOneTimeAccountAllowance(t *testing.T) {
	s := testStore(t)
	_, err := s.Create(ctx, 3, 3, "online", "without", []Line{{"bulat", 5, 80000}})
	rejects(t, err, ErrPermission)
	must(t, s.AllowOnce(ctx, 1, 3, 5))
	first := order(t, s, 3, 3, "online", "granted", 5)
	check(t, s, first, 0, 0, 100, "requested")
	limit, err := s.Limit(ctx, 3)
	must(t, err)
	if limit.OnceKg != 5 {
		t.Fatal("submitting a request used the allowance")
	}
	must(t, s.Approve(ctx, 1, first, nil))
	check(t, s, first, -5, 0, 95, "reserved")
	must(t, s.Cancel(ctx, 2, first))
	check(t, s, first, 0, 0, 100, "cancelled")
	_, err = s.Create(ctx, 3, 3, "online", "again", []Line{{"bulat", 5, 80000}})
	rejects(t, err, ErrPermission)
	must(t, s.AllowOnce(ctx, 1, 3, 5))
	second := order(t, s, 3, 3, "online", "second", 5)
	must(t, s.Approve(ctx, 1, second, nil))
	must(t, s.Handover(ctx, 2, second, 0, "cash"))
	must(t, s.AllowOnce(ctx, 1, 3, 2))
	third := order(t, s, 3, 3, "online", "third", 2)
	check(t, s, third, -5, 0, 95, "requested")
	must(t, s.Approve(ctx, 1, third, nil))
	check(t, s, third, -7, 0, 93, "reserved")
}

func TestMixedPaidWeightsUnlockOnlyOnSettlement(t *testing.T) {
	s := testStore(t)
	for _, account := range []int64{3, 4} {
		must(t, s.SetLimit(ctx, 1, account, 10))
		id := order(t, s, 2, account, "counter", "pickup", 4)
		must(t, s.Approve(ctx, 1, id, nil))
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

func TestUnclaimedOvernightAndNoDuplicateRelease(t *testing.T) {
	s := testStore(t)
	must(t, s.SetLimit(ctx, 1, 3, 40))
	id := order(t, s, 3, 3, "online", "overnight", 30)
	must(t, s.Approve(ctx, 1, id, nil))
	_, err := s.DB.Exec("UPDATE bon_pickups SET created_at=unixepoch()-86400 WHERE id=?", id)
	must(t, err)
	check(t, s, id, 10, 0, 70, "reserved")
	must(t, s.Cancel(ctx, 2, id))
	must(t, s.Cancel(ctx, 2, id))
	check(t, s, id, 40, 0, 100, "cancelled")
}

func TestPanjangBonKeepsOneStockAllocation(t *testing.T) {
	s := testStore(t)
	must(t, s.SetLimit(ctx, 1, 3, 1))
	id, err := s.Create(ctx, 3, 3, "online", "panjang", []Line{{"panjang", 2, 80000}})
	must(t, err)
	_, err = s.Create(ctx, 3, 3, "online", "duplicates", []Line{{"panjang", 1, 80000}, {"panjang", 1, 80000}})
	rejects(t, err, ErrInvalid)
	for _, retired := range []string{"lonjong", "longjong"} {
		_, err = s.Create(ctx, 3, 3, "online", "retired", []Line{{"bulat", 1, 80000}, {retired, 1, 80000}})
		rejects(t, err, ErrInvalid)
	}

	newLimit := int64(2)
	must(t, s.Approve(ctx, 1, id, &newLimit))
	var stock int64
	must(t, s.DB.QueryRow("SELECT kg FROM online_stock WHERE variant='panjang'").Scan(&stock))
	p, err := s.Pickup(ctx, id)
	must(t, err)
	if p.State != "reserved" || p.Total != 2*80000 || stock != 4-2 || len(p.Lines) != 1 || p.Lines[0].Variant != "panjang" {
		t.Fatalf("Panjang pickup %+v with %d kg left", p, stock)
	}
	must(t, s.Cancel(ctx, 2, id))
	must(t, s.Cancel(ctx, 2, id))
	must(t, s.DB.QueryRow("SELECT kg FROM online_stock WHERE variant='panjang'").Scan(&stock))
	if stock != 4 {
		t.Fatalf("cancelled Panjang pickup left %d kg, want 4", stock)
	}
}
