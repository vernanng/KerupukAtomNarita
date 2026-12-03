package httpserver

import (
	"html/template"
	"net/http"

	"example.com/go-web-app/internal/sqlite"
)

type prepLine struct {
	Variant string
	Kg      int64
}
type prepOrder struct {
	ID, Total                             int64
	Method, Address, Phone, Alert, Status string
	Lines                                 []prepLine
}

func staffOrderAccess(w http.ResponseWriter, r *http.Request, store *sqlite.Store) bool {
	_, role, ok := currentAccount(store, r)
	if !ok || (role != "owner" && role != "staff") {
		http.Error(w, "Akses staf diperlukan.", http.StatusForbidden)
		return false
	}
	w.Header().Set("Cache-Control", "no-store")
	return true
}

func registerStaffOrders(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	mux.HandleFunc("GET /staff/orders", func(w http.ResponseWriter, r *http.Request) {
		if !staffOrderAccess(w, r, store) {
			return
		}
		rows, err := store.QueryContext(r.Context(), `SELECT o.id,o.total,o.method,o.address,a.phone,COALESCE(q.state,''),o.status,l.variant,l.kg
   FROM orders o JOIN accounts a ON a.id=o.account_id JOIN order_lines l ON l.order_id=o.id
   LEFT JOIN order_alerts q ON q.order_id=o.id AND q.kind='paid'
   WHERE o.status IN ('paid','late_paid') ORDER BY o.id DESC,l.variant`)
		if err != nil {
			http.Error(w, "Daftar pesanan belum tersedia.", 500)
			return
		}
		defer rows.Close()
		orders := []prepOrder{}
		for rows.Next() {
			var o prepOrder
			var l prepLine
			if err := rows.Scan(&o.ID, &o.Total, &o.Method, &o.Address, &o.Phone, &o.Alert, &o.Status, &l.Variant, &l.Kg); err != nil {
				http.Error(w, "Pesanan gagal dibaca.", 500)
				return
			}
			if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
				orders = append(orders, o)
			}
			latest := &orders[len(orders)-1]
			latest.Lines = append(latest.Lines, l)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "Pesanan gagal dibaca.", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "staff-orders", orders)
	})
}
