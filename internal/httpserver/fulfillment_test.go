package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestFulfillmentTransitions(t *testing.T) {
	store, h := staffFixture(t)
	boosted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("HX-Request", "true")
		h.ServeHTTP(w, r)
	})
	for _, tc := range []struct {
		id     int
		action string
	}{{41, "pickup_ready"}, {42, "dispatched"}, {43, "dispatched"}} {
		path := fmt.Sprintf("/admin/orders/%d/fulfill", tc.id)
		form := url.Values{"action": {tc.action}}
		if res := staffRequest(h, "POST", path, "b", form); res.Code != 403 {
			t.Fatal(res.Code)
		}
		wrong := "pickup_ready"
		if tc.action == "pickup_ready" {
			wrong = "dispatched"
		}
		if res := staffRequest(h, "POST", path, "a", url.Values{"action": {wrong}}); res.Code != 409 {
			t.Fatal(res.Code)
		}
		anchor := fmt.Sprintf("/admin/orders?pesanan=%d#pesanan-%d", tc.id, tc.id)
		expectRedirect(t, staffRequest(h, "POST", path, "a", form), anchor)
		popup := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("Narita-Fragment", "order-ticket")
			boosted.ServeHTTP(w, r)
		})
		expectRedirect(t, staffRequest(popup, "POST", path, "a", form), anchor)
		res := staffRequest(boosted, "POST", path, "a", form)
		var destination map[string]string
		if err := json.Unmarshal([]byte(res.Header().Get("HX-Location")), &destination); res.Code != http.StatusNoContent ||
			err != nil || destination["path"] != anchor || destination["push"] != anchor || destination["select"] != "#narita-page" {
			t.Fatalf("boosted redirect: HTTP %d, destination %v, error %v", res.Code, destination, err)
		}
		label := "Dikirim"
		if tc.action == "pickup_ready" {
			label = "Siap diambil"
		}
		page := staffRequest(h, "GET", fmt.Sprintf("/orders/%d", tc.id), "b", nil)
		if page.Code != 200 || !strings.Contains(page.Body.String(), label) {
			t.Fatal(page.Code, page.Body.String())
		}
		var count int
		if err := store.QueryRow("SELECT COUNT(*) FROM order_alerts WHERE order_id=? AND kind=? AND state='pending'", tc.id, tc.action).Scan(&count); err != nil || count != 1 {
			t.Fatal(count, err)
		}
	}
}

func TestPrepaidPickupCollection(t *testing.T) {
	store, h := staffFixture(t)
	if _, err := store.Exec(`UPDATE online_stock SET kg=8 WHERE variant='bulat';`); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Exec("INSERT INTO sessions VALUES(?,101,unixepoch()+300)", hash(strings.Repeat("c", 64))); err != nil {
		t.Fatal(err)
	}
	grantOwnerFixture(t, store, 101, strings.Repeat("c", 64))
	const path = "/admin/orders/41/fulfill"
	collect := url.Values{"action": {"pickup_collected"}}
	if got := staffRequest(h, "POST", path, "b", collect).Code; got != 403 {
		t.Fatalf("customer collected: HTTP %d", got)
	}
	for _, invalid := range []string{path, "/admin/orders/42/fulfill"} {
		if got := staffRequest(h, "POST", invalid, "a", collect).Code; got != 409 {
			t.Fatalf("unready or delivery collection: HTTP %d", got)
		}
	}
	expectRedirect(t, staffRequest(h, "POST", path, "a", url.Values{"action": {"pickup_ready"}}), "/admin/orders?pesanan=41#pesanan-41")
	ready := staffRequest(h, "GET", "/admin/orders", "a", nil)
	if ready.Code != 200 || !strings.Contains(ready.Body.String(), "Record pickup") {
		t.Fatal("ready prepaid order has no collection action")
	}
	expectRedirect(t, staffRequest(h, "POST", path, "a", collect), "/admin/orders?pesanan=41#pesanan-41")
	boosted := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("HX-Request", "true")
		h.ServeHTTP(w, r)
	})
	if got := staffRequest(boosted, "POST", path, "c", collect).Code; got != 204 {
		t.Fatalf("repeat collection: HTTP %d", got)
	}
	for _, page := range []struct{ path, session string }{{"/admin/orders?pesanan=41", "a"}, {"/admin/orders?riwayat=1", "a"}, {"/orders/41", "b"}} {
		res := staffRequest(h, "GET", page.path, page.session, nil)
		label := "Sudah diambil"
		if strings.HasPrefix(page.path, "/admin/") {
			label = "Picked up"
		}
		if res.Code != 200 || !strings.Contains(res.Body.String(), label) || strings.Contains(res.Body.String(), "Record pickup") {
			t.Fatalf("%s did not show the collected result", page.path)
		}
	}
	var records, staff, stock, paidWeight, total, receipts, journals int
	err := store.QueryRow(`SELECT (SELECT COUNT(*) FROM order_pickup_collections),
		(SELECT staff_id FROM order_pickup_collections WHERE order_id=41 AND created_at>0),
		(SELECT kg FROM online_stock WHERE variant='bulat'),
		(SELECT kg FROM moro_paid_weights WHERE order_id=41),
		(SELECT total FROM orders WHERE id=41 AND status='paid'),
		(SELECT COUNT(*) FROM bon_receipts), (SELECT COUNT(*) FROM buku_journals)`).
		Scan(&records, &staff, &stock, &paidWeight, &total, &receipts, &journals)
	if err != nil || records != 1 || staff != 101 || stock != 8 || paidWeight != 2 || total != 160000 || receipts != 0 || journals != 0 {
		t.Fatalf("collection state records=%d staff=%d stock=%d weight=%d paid=%d receipts=%d journals=%d error=%v",
			records, staff, stock, paidWeight, total, receipts, journals, err)
	}
}
