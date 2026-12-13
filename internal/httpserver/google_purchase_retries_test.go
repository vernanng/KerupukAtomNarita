package httpserver

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestLatePaidGooglePurchaseRetriesWithSavedIdentity(t *testing.T) {
	store := fixtureStore(t)
	if _, err := store.Exec(`
		INSERT INTO accounts(id) VALUES(1);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status)
		VALUES(1,1,'pickup','',120000,0,120000,1,1000,1900,'late-purchase','late_paid');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(1,'bulat',1,120000);
		UPDATE online_stock SET grams=1500,kg=1 WHERE variant='bulat';
		INSERT INTO payment_resolutions(order_id,choice) VALUES(1,'wait');
		INSERT INTO order_google_analytics(order_id,ga_client_id) VALUES(1,'123.456');
	`); err != nil {
		t.Fatal(err)
	}
	received := make(chan map[string]any, 2)
	analytics := &storeAnalytics{
		store: store, slots: make(chan struct{}, 1), endpoint: "https://example.test/mp/collect",
		client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var payload map[string]any
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				return nil, err
			}
			received <- payload
			if len(received) == 1 {
				return nil, errors.New("test network failure")
			}
			return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
		})},
	}
	// Saturated capacity leaves a newly completed order claimable by the worker.
	analytics.slots <- struct{}{}
	action := orderResolution{store: store, analytics: analytics}
	req := httptest.NewRequest(http.MethodPost, "/orders/1/resolution?action=allocate", nil)
	req.PostForm = req.URL.Query()
	if err := action.applyResolution(req, resolution{ID: 1, Staff: true, Choice: "wait"}); err != nil {
		t.Fatal(err)
	}
	var grams, attempts int
	var status string
	if err := store.QueryRow(`SELECT s.grams,g.purchase_attempts,o.status FROM orders o
		JOIN order_google_analytics g ON g.order_id=o.id CROSS JOIN online_stock s WHERE o.id=1 AND s.variant='bulat'`).
		Scan(&grams, &attempts, &status); err != nil || grams != 500 || attempts != 0 || status != "paid" {
		t.Fatalf("after allocation grams=%d attempts=%d order=%q err=%v", grams, attempts, status, err)
	}
	<-analytics.slots
	analytics.sweepPurchases(t.Context())
	waitPurchaseStatus(t, store, 1, "retry:network")
	// Make the scheduled retry due without waiting for real time.
	if _, err := store.Exec("UPDATE order_google_analytics SET purchase_due_at=0 WHERE order_id=1"); err != nil {
		t.Fatal(err)
	}
	// Waiting on the sender's slot also ensures the failure has been fully recorded.
	analytics.slots <- struct{}{}
	<-analytics.slots
	go (&Storefront{analytics: analytics}).RunGooglePurchaseDelivery(t.Context())
	waitPurchaseStatus(t, store, 1, "sent")
	first, second := <-received, <-received
	params := first["events"].([]any)[0].(map[string]any)["params"].(map[string]any)
	if !reflect.DeepEqual(first, second) || first["client_id"] != "123.456" || params["transaction_id"] != "NARITA-1" {
		t.Fatalf("retry did not preserve the purchase identity: %v, %v", first, second)
	}
}
