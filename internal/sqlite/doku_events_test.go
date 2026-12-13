package sqlite

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/go-web-app/internal/doku"
)

func TestDokuVAExpirationReleasesBonAttempt(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "bon-expiration.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Exec(`INSERT INTO accounts(id) VALUES(1),(2);
		INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,'owner@example.test','fixture-owner',2);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total)
		VALUES(1,1,'expiry-pickup','counter','requested',3,300000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(1,2);
		UPDATE bon_pickups SET state='reserved',approved_by=2 WHERE id=1;
		UPDATE bon_pickups SET state='collected' WHERE id=1;
		INSERT INTO doku_attempts(reference,request_id,pickup_id,amount,currency,checkout_url)
		VALUES('expiring','first-request',1,100000,'IDR','https://staging.doku.com/checkout-link-v2/fixture');`); err != nil {
		t.Fatal(err)
	}
	var event doku.Event
	event.Order = doku.Order{Reference: "expiring", Amount: 100000}
	event.Service.ID = "VIRTUAL_ACCOUNT"
	event.Channel.ID = "VIRTUAL_ACCOUNT_DOKU"
	event.Transaction.Status = "EXPIRED"
	event.Transaction.OriginalRequest = "first-request"
	checkState := func(want string) {
		t.Helper()
		var state string
		var due, receipts, activity int
		err := s.QueryRow(`SELECT a.state,b.due,(SELECT COUNT(*) FROM bon_receipts),
			(SELECT COUNT(*) FROM doku_activity)
			FROM doku_attempts a JOIN bon_balances b ON b.id=a.pickup_id WHERE a.reference='expiring'`).
			Scan(&state, &due, &receipts, &activity)
		if err != nil || state != want || due != 300000 || receipts != 0 || activity != 0 {
			t.Fatalf("state=%s due=%d receipts=%d activity=%d error=%v; want %s, 300000, 0, 0", state, due, receipts, activity, err, want)
		}
	}
	record := func(e doku.Event, source, request string) {
		t.Helper()
		if err := s.RecordDokuEvent(t.Context(), e, source, request, request); err != nil {
			t.Fatal(err)
		}
	}
	record(event, "notification", "expiry-notification")
	wrongAmount := event
	wrongAmount.Order.Amount++
	record(wrongAmount, "status", "wrong-amount")
	wrongRef := event
	wrongRef.Transaction.OriginalRequest = "another-request"
	record(wrongRef, "status", "wrong-reference")
	wrongCurrency := event
	wrongCurrency.Order.Currency = "USD"
	record(wrongCurrency, "status", "wrong-currency")
	wrongChannel := event
	wrongChannel.Channel.ID = "VIRTUAL_ACCOUNT_BCA"
	record(wrongChannel, "status", "wrong-channel")
	failed := event
	failed.Transaction.Status = "FAILED"
	record(failed, "status", "non-terminal-failure")
	checkState("pending")

	record(event, "status", "expiry-inquiry")
	record(event, "status", "expiry-inquiry")
	checkState("expired")
	retry, err := s.ClaimDokuAttempt(t.Context(), sql.NullInt64{Int64: 1, Valid: true}, nil, 1, 100000, true, 1000)
	if err != nil || retry.Ref == event.Order.Reference || retry.RequestID == event.Transaction.OriginalRequest {
		t.Fatalf("new attempt after verified expiry: %+v, %v", retry, err)
	}
	record(event, "status", "another-expiry-inquiry")
	checkState("expired")
	var retryState string
	if err := s.QueryRow("SELECT state FROM doku_attempts WHERE reference=?", retry.Ref).Scan(&retryState); err != nil || retryState != "pending" {
		t.Fatalf("replacement attempt state=%q error=%v; want pending", retryState, err)
	}
}

func TestDokuLatePaidStockRollback(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "doku-late-paid.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := store.Exec(`INSERT INTO accounts(id) VALUES(1);
		UPDATE online_stock SET kg=11 WHERE variant='bulat';
		UPDATE online_stock SET kg=7 WHERE variant='panjang';
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',400000,0,400000,5,1000,1900,'doku-late','expired');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',3,80000),(1,'panjang',2,80000);
		INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency)
		VALUES('late-fixture','late-request',1,400000,'IDR');
		CREATE TRIGGER fail_event_log BEFORE INSERT ON doku_events
		WHEN NEW.outcome='verified'
			AND (SELECT kg FROM online_stock WHERE variant='bulat')=8
			AND (SELECT kg FROM online_stock WHERE variant='panjang')=5
			AND (SELECT status FROM orders WHERE id=1)='paid'
			AND (SELECT state FROM doku_attempts WHERE reference='late-fixture')='paid'
		BEGIN SELECT RAISE(ABORT,'simulated event log failure'); END;`); err != nil {
		t.Fatal(err)
	}
	type paymentState struct {
		bulat, panjang, activity, events, alerts, paidWeights int
		order, attempt                                        string
	}
	checkState := func(want paymentState) {
		t.Helper()
		var got paymentState
		err := store.QueryRow(`SELECT (SELECT kg FROM online_stock WHERE variant='bulat'),
			(SELECT kg FROM online_stock WHERE variant='panjang'),
			(SELECT COUNT(*) FROM doku_activity), (SELECT COUNT(*) FROM doku_events),
			(SELECT COUNT(*) FROM order_alerts WHERE order_id=1 AND kind='paid'),
			(SELECT COUNT(*) FROM moro_paid_weights WHERE order_id=1),
			o.status, a.state FROM orders o JOIN doku_attempts a ON a.order_id=o.id WHERE o.id=1`).
			Scan(&got.bulat, &got.panjang, &got.activity, &got.events, &got.alerts, &got.paidWeights, &got.order, &got.attempt)
		if err != nil || got != want {
			t.Fatalf("saved state %+v, error %v; want %+v", got, err, want)
		}
	}
	var event doku.Event
	event.Order = doku.Order{Reference: "late-fixture", Amount: 400000, Currency: "IDR"}
	event.Transaction.Status = "SUCCESS"
	event.Transaction.OriginalRequest = "late-request"
	event.Transaction.Date = time.Unix(2000, 0).UTC().Format(time.RFC3339)
	event.Channel.ID = "VIRTUAL_ACCOUNT_DOKU"
	record := func() error {
		return store.RecordDokuEvent(t.Context(), event, "notification", "fixture-notification", "fixture-digest")
	}
	if err := record(); err == nil || !strings.Contains(err.Error(), "simulated event log failure") {
		t.Fatalf("expected a failure after stock allocation, got %v", err)
	}
	checkState(paymentState{bulat: 11, panjang: 7, order: "expired", attempt: "pending"})
	if _, err := store.Exec("DROP TRIGGER fail_event_log"); err != nil {
		t.Fatal(err)
	}
	if err := record(); err != nil {
		t.Fatal(err)
	}
	paid := paymentState{bulat: 8, panjang: 5, activity: 1, events: 1, alerts: 1, paidWeights: 1, order: "paid", attempt: "paid"}
	checkState(paid)
	if err := record(); err != nil {
		t.Fatal(err)
	}
	checkState(paid)
}
