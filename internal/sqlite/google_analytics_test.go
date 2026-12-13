package sqlite

import (
	"path/filepath"
	"slices"
	"testing"

	"example.com/go-web-app/db"
)

func TestGoogleAnalyticsAttributionAndSingleClaim(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "ga.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	if _, err := store.Exec(`
		INSERT INTO accounts(id) VALUES(1);
		INSERT INTO delivery_quotes(id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,payment_method)
		VALUES('q-1',1,'bulat=2','pickup','',160000,0,2,unixepoch(),'online'),
		      ('q-unpaid',1,'bulat=1','pickup','',80000,0,1,unixepoch(),'at_pickup');
		INSERT INTO orders(id,account_id,request_key,method,address,subtotal,shipping_fee,total_kg,total,status,created_at,expires_at,payment_method)
		VALUES(10,1,'q-1','pickup','',160000,0,2,160000,'pending',unixepoch(),unixepoch()+900,'online'),
		      (11,1,'q-unpaid','pickup','',80000,0,1,80000,'pickup_unpaid',unixepoch(),unixepoch()+900,'at_pickup');
		INSERT INTO order_lines(order_id,variant,kg,unit_price)
		VALUES(10,'bulat',2,80000),(11,'bulat',1,80000);
		INSERT INTO doku_attempts(reference,request_id,order_id,amount,currency,checkout_url)
		VALUES('ref-10','req-10',10,160000,'IDR','https://staging.doku.com/checkout-link-v2/10');
	`); err != nil {
		t.Fatal(err)
	}

	ctx := t.Context()
	if err := store.SaveQuoteGoogleAnalytics(ctx, "q-1", "111.222", 1734000000); err != nil {
		t.Fatal(err)
	}
	if err := store.AttachOrderGoogleAnalytics(ctx, 10, "q-1"); err != nil {
		t.Fatal(err)
	}
	// Unconsented quote produces no row.
	if err := store.AttachOrderGoogleAnalytics(ctx, 11, "q-unpaid"); err != nil {
		t.Fatal(err)
	}

	if got, err := store.OrderIDForDokuReference(ctx, "ref-10"); err != nil || got != 10 {
		t.Fatalf("OrderIDForDokuReference=%d err=%v, want 10", got, err)
	}
	if got, err := store.OrderIDForDokuReference(ctx, "missing"); err != nil || got != 0 {
		t.Fatalf("OrderIDForDokuReference missing=%d err=%v, want 0", got, err)
	}

	// Pending order must not be claimed.
	if claim, err := store.ClaimOrderGooglePurchase(ctx, 10, 100); err != nil || claim != nil {
		t.Fatalf("pending order claimed: %+v err=%v", claim, err)
	}
	if claimed, err := store.ClaimOrderGoogleAdsPurchase(ctx, 10); err != nil || claimed {
		t.Fatalf("pending order claimed for Ads conversion: %v %v", claimed, err)
	}

	// Mark paid and claim once.
	if _, err := store.Exec(`UPDATE orders SET status='paid' WHERE id=10`); err != nil {
		t.Fatal(err)
	}
	claim, err := store.ClaimOrderGooglePurchase(ctx, 10, 100)
	if err != nil || claim == nil {
		t.Fatalf("paid order not claimed: %+v err=%v", claim, err)
	}
	if claim.OrderID != 10 || claim.ClientID != "111.222" || claim.SessionID != 1734000000 ||
		claim.Subtotal != 160000 || claim.ShippingFee != 0 || len(claim.Lines) != 1 || claim.Lines[0].Kg != 2 || claim.Lines[0].PackGrams != 1000 || claim.Lines[0].Quantity != 2 {
		t.Fatalf("unexpected claimed order: %+v", claim)
	}

	// Second claim must return nil (single-fire deduplication).
	if second, err := store.ClaimOrderGooglePurchase(ctx, 10, 100); err != nil || second != nil {
		t.Fatalf("duplicate claim succeeded: %+v err=%v", second, err)
	}

	// The interrupted first send becomes claimable only after the lease.
	if ids, err := store.DueGooglePurchases(ctx, 159, 8); err != nil || len(ids) != 0 {
		t.Fatalf("active lease returned %v, %v", ids, err)
	}
	if ids, err := store.DueGooglePurchases(ctx, 160, 8); err != nil || len(ids) != 1 || ids[0] != 10 {
		t.Fatalf("expired lease returned %v, %v", ids, err)
	}
	retry, err := store.ClaimOrderGooglePurchase(ctx, 10, 160)
	if err != nil || retry == nil || retry.PurchaseAttempt != 2 || retry.ClientID != claim.ClientID {
		t.Fatalf("unexpected retry claim: %+v err=%v", retry, err)
	}
	// A stale sender must not overwrite a newer lease.
	if err := store.RecordOrderGooglePurchaseStatus(ctx, 10, 1, "sent", 161); err != nil {
		t.Fatal(err)
	}
	var status string
	if err := store.QueryRow("SELECT last_status FROM order_google_analytics WHERE order_id=10").Scan(&status); err != nil || status != "sending" {
		t.Fatalf("stale outcome changed status to %q: %v", status, err)
	}
	if err := store.RecordOrderGooglePurchaseStatus(ctx, 10, 2, "failed:network", 163); err != nil {
		t.Fatal(err)
	}
	var oldClaimable bool
	if err := store.QueryRow("SELECT purchase_sent_at=0 FROM order_google_analytics WHERE order_id=10").Scan(&oldClaimable); err != nil || oldClaimable {
		t.Fatalf("previous binary could claim a retry: %t, %v", oldClaimable, err)
	}
	if ids, err := store.DueGooglePurchases(ctx, 192, 8); err != nil || len(ids) != 0 {
		t.Fatalf("retry before backoff returned %v, %v", ids, err)
	}
	for i, now := range []int64{193, 253} {
		got, err := store.ClaimOrderGooglePurchase(ctx, 10, now)
		if err != nil || got == nil || got.PurchaseAttempt != i+3 {
			t.Fatalf("unexpected retry %d: %+v err=%v", i+3, got, err)
		}
		if err := store.RecordOrderGooglePurchaseStatus(ctx, 10, i+3, "failed:network", now); err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := store.DueGooglePurchases(ctx, 500, 8); err != nil || len(ids) != 0 {
		t.Fatalf("exhausted retry returned %v, %v", ids, err)
	}
	// Mark the successful delivery path independently of the exhausted attempts.
	if _, err := store.Exec("UPDATE order_google_analytics SET last_status='',purchase_attempts=0,purchase_sent_at=0 WHERE order_id=10"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.ClaimOrderGooglePurchase(ctx, 10, 501); err != nil || got == nil {
		t.Fatalf("new attempt: %+v, %v", got, err)
	}
	if err := store.RecordOrderGooglePurchaseStatus(ctx, 10, 1, "sent", 502); err != nil {
		t.Fatal(err)
	}
	if claimed, err := store.ClaimOrderGoogleAdsPurchase(ctx, 10); err != nil || !claimed {
		t.Fatalf("paid order should be claimed for Ads conversion: %v %v", claimed, err)
	}
	if claimed, err := store.ClaimOrderGoogleAdsPurchase(ctx, 10); err != nil || claimed {
		t.Fatalf("Ads conversion should only be claimed once: %v %v", claimed, err)
	}

	stats, logs, err := store.GoogleAnalyticsOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if stats.TrackedOrders != 1 || stats.PurchasesSent != 1 || stats.PurchasesPending != 0 || stats.PurchasesFailed != 0 || len(logs) != 1 || logs[0].Status != "sent" {
		t.Fatalf("unexpected overview stats=%+v logs=%+v", stats, logs)
	}
}

func TestGooglePurchaseUpgradePreservesOldClaimMarkers(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "ga-upgrade.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	// Restore the GA4 table layout and statuses from before migration 044.
	if _, err := store.Exec(`
		ALTER TABLE order_google_analytics DROP COLUMN purchase_attempts;
		ALTER TABLE order_google_analytics DROP COLUMN purchase_due_at;
		DELETE FROM schema_migrations WHERE name='044_google_purchase_retries.sql';
		INSERT INTO accounts(id) VALUES(1);
		INSERT INTO orders(id,account_id,request_key,method,address,subtotal,shipping_fee,total_kg,total,status,created_at,expires_at,payment_method)
		VALUES(1,1,'q-1','pickup','',120000,0,1,120000,'paid',100,200,'online'),
		      (2,1,'q-2','pickup','',120000,0,1,120000,'paid',100,200,'online'),
		      (3,1,'q-3','pickup','',120000,0,1,120000,'paid',100,200,'online'),
		      (4,1,'q-4','pickup','',120000,0,1,120000,'paid',100,200,'online'),
		      (5,1,'q-5','pickup','',120000,0,1,120000,'paid',100,200,'online');
		INSERT INTO order_google_analytics(order_id,ga_client_id,purchase_sent_at,last_status)
		VALUES(1,'111.222',0,''),(2,'111.222',151,'failed:queue_full'),
		      (3,'111.222',152,'sending'),(4,'111.222',153,'failed:http_400'),
		      (5,'111.222',154,'sent');
	`); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(store.DB); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if due, err := store.DueGooglePurchases(ctx, 200, 8); err != nil || !slices.Equal(due, []int64{1, 2}) {
		t.Fatalf("eligible after upgrade = %v, err=%v", due, err)
	}
	// Replaying the previous sender's claim predicate must keep uncertain and terminal rows closed.
	for _, id := range []int64{3, 4, 5} {
		res, err := store.Exec("UPDATE order_google_analytics SET last_status='sending' WHERE order_id=? AND purchase_sent_at=0", id)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 0 {
			t.Fatalf("previous sender could claim order %d: rows=%d, err=%v", id, n, err)
		}
	}
	_, logs, err := store.GoogleAnalyticsOverview(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range logs {
		if row.OrderID == 3 && row.Status != "failed:unconfirmed" ||
			row.OrderID == 5 && row.PurchaseSentAt != 154 ||
			row.OrderID != 5 && row.PurchaseSentAt != 0 {
			t.Fatalf("unexpected overview row: %+v", row)
		}
	}
}
