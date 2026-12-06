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
		path := fmt.Sprintf("/staff/orders/%d/fulfill", tc.id)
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
		anchor := fmt.Sprintf("/staff/orders#pesanan-%d", tc.id)
		expectRedirect(t, staffRequest(h, "POST", path, "a", form), anchor)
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
