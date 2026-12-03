package httpserver

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestFulfillmentTransitions(t *testing.T) {
	store, h := staffFixture(t)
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
		for i := 0; i < 2; i++ {
			if res := staffRequest(h, "POST", path, "a", form); res.Code != 303 {
				t.Fatal(res.Code, res.Body.String())
			}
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
