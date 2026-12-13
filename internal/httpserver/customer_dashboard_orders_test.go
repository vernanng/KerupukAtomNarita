package httpserver

import (
	"net/http/httptest"
	"slices"
	"testing"
)

func TestCustomerDashboardOrders(t *testing.T) {
	store, _ := authFixture(t, nil)
	accessExec(t, store, `INSERT INTO accounts(id) VALUES (91),(92);
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,status,payment_method) VALUES
		(11,91,'pickup','',80000,0,80000,1,1000,1900,'a','pickup_unpaid','at_pickup'),
		(12,91,'pickup','',80000,0,80000,1,1000,unixepoch()+900,'b','pending','online'),
		(13,91,'pickup','',240000,0,240000,3,1000,1900,'c','pickup_unpaid','at_pickup'),
		(14,91,'pickup','',80000,0,80000,1,1000,unixepoch()+900,'d','pending','online'),
		(15,91,'pickup','',80000,0,80000,1,1000,1900,'e','pending','online'),
		(16,91,'pickup','',80000,0,80000,1,1000,1900,'f','paid','online'),
		(17,91,'pickup','',80000,0,80000,1,1000,1900,'g','cancelled','online'),
		(18,92,'pickup','',80000,0,80000,1,1000,unixepoch()+900,'h','pending','online');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES (13,'bulat',1,80000),(13,'warna-warna-bulat',2,80000);`)

	r := httptest.NewRequest("GET", "/masuk", nil)
	for _, tc := range []struct {
		filter string
		ids    []int64
	}{
		{"", []int64{17, 16, 15}},
		{"unpaid", []int64{14, 13, 12}},
	} {
		t.Run(tc.filter, func(t *testing.T) {
			orders, err := customerDashboardOrders(r, store, 91, tc.filter)
			if err != nil {
				t.Fatal(err)
			}
			ids := make([]int64, 0, len(orders))
			for _, order := range orders {
				ids = append(ids, order.ID)
			}
			if !slices.Equal(ids, tc.ids) {
				t.Fatalf("orders = %v, want %v", ids, tc.ids)
			}
			if tc.filter == "unpaid" {
				if got := orders[1].Items; got != "Bulat 1 kg · Warna Warni Bulat 2 kg" {
					t.Errorf("item summary = %q", got)
				}
				if orders[0].Items != "" || orders[0].Status != "pending" || orders[1].Status != "pickup_unpaid" {
					t.Errorf("unexpected unpaid orders: %+v", orders)
				}
			} else if orders[2].Status != "expired" {
				t.Errorf("elapsed payment window displays as %q", orders[2].Status)
			}
		})
	}

	var status string
	if err := store.QueryRow("SELECT status FROM orders WHERE id=15").Scan(&status); err != nil || status != "pending" {
		t.Fatalf("elapsed order persisted as %q, error = %v", status, err)
	}

	accessExec(t, store, "ALTER TABLE order_lines RENAME TO unavailable_order_lines")
	if _, err := customerDashboardOrders(r, store, 91, "unpaid"); err == nil {
		t.Error("expected error if order lines are unavailable")
	}
}
