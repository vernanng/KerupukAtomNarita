package sqlite

import (
	"path/filepath"
	"testing"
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
	if claim, err := store.ClaimOrderGooglePurchase(ctx, 10); err != nil || claim != nil {
		t.Fatalf("pending order claimed: %+v err=%v", claim, err)
	}
	if claimed, err := store.ClaimOrderGoogleAdsPurchase(ctx, 10); err != nil || claimed {
		t.Fatalf("pending order claimed for Ads conversion: %v %v", claimed, err)
	}

	// Mark paid and claim once.
	if _, err := store.Exec(`UPDATE orders SET status='paid' WHERE id=10`); err != nil {
		t.Fatal(err)
	}
	claim, err := store.ClaimOrderGooglePurchase(ctx, 10)
	if err != nil || claim == nil {
		t.Fatalf("paid order not claimed: %+v err=%v", claim, err)
	}
	if claim.OrderID != 10 || claim.ClientID != "111.222" || claim.SessionID != 1734000000 ||
		claim.Subtotal != 160000 || claim.ShippingFee != 0 || len(claim.Lines) != 1 || claim.Lines[0].Kg != 2 || claim.Lines[0].PackGrams != 1000 || claim.Lines[0].Quantity != 2 {
		t.Fatalf("unexpected claimed order: %+v", claim)
	}

	// Second claim must return nil (single-fire deduplication).
	if second, err := store.ClaimOrderGooglePurchase(ctx, 10); err != nil || second != nil {
		t.Fatalf("duplicate claim succeeded: %+v err=%v", second, err)
	}

	if err := store.RecordOrderGooglePurchaseStatus(ctx, 10, "sent"); err != nil {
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
