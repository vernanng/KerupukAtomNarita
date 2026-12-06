package httpserver

import (
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"strconv"

	"example.com/go-web-app/internal/sqlite"
)

type prepLine struct {
	Variant string
	Kg      int64
}
type prepOrder struct {
	ID, Total, AccountID                                              int64
	GuestName, CustomerName                                           string
	Method, Address, Phone, Alert, Status, Fulfillment, CustomerAlert string
	Lines                                                             []prepLine
	Payment                                                           paymentDetails
	Sandbox                                                           bool
}

func staffOrderRole(w http.ResponseWriter, r *http.Request, store *sqlite.Store) string {
	_, role, ok := currentAccount(store, r)
	if !ok || (role != "owner" && role != "staff") {
		http.Error(w, "Akses staf diperlukan.", http.StatusForbidden)
		return ""
	}
	w.Header().Set("Cache-Control", "no-store")
	return role
}

func registerStaffOrders(mux *http.ServeMux, store *sqlite.Store, views *template.Template, sandbox bool) {
	mux.HandleFunc("POST /staff/orders/{id}/fulfill", func(w http.ResponseWriter, r *http.Request) {
		if staffOrderRole(w, r, store) == "" {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pageNotFound(w)
			return
		}
		var method, status string
		err = store.QueryRowContext(r.Context(), "SELECT method,status FROM orders WHERE id=?", id).Scan(&method, &status)
		if errors.Is(err, sql.ErrNoRows) {
			pageNotFound(w)
			return
		}
		if err != nil {
			http.Error(w, "Pesanan gagal dibaca.", 500)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		action := r.PostFormValue("action")
		valid := (method == "pickup" && action == "pickup_ready") || ((method == "moro" || method == "batam") && action == "dispatched")
		if status != "paid" || !valid {
			http.Error(w, "Perubahan tidak sesuai dengan pesanan.", http.StatusConflict)
			return
		}
		_, err = store.ExecContext(r.Context(), `INSERT INTO order_alerts(order_id,kind)
 SELECT id,? FROM orders WHERE id=? AND status='paid' AND method=?
 ON CONFLICT(order_id,kind) DO NOTHING`, action, id, method)
		if err != nil {
			http.Error(w, "Status belum tersimpan.", 500)
			return
		}
		redirectPage(w, r, "/staff/orders#pesanan-"+strconv.FormatInt(id, 10))
	})
	mux.HandleFunc("GET /staff/orders", func(w http.ResponseWriter, r *http.Request) {
		role := staffOrderRole(w, r, store)
		if role == "" {
			return
		}
		rows, err := store.QueryContext(r.Context(), `SELECT o.id,o.total,COALESCE(o.account_id,0),COALESCE(o.guest_name,''),CASE WHEN ? THEN COALESCE(a.customer_name,'') ELSE '' END,o.method,o.address,COALESCE(o.contact_phone,a.phone,''),COALESCE(q.state,''),o.status,COALESCE(f.kind,''),COALESCE(f.state,''),l.variant,l.kg
   FROM orders o LEFT JOIN accounts a ON a.id=o.account_id JOIN order_lines l ON l.order_id=o.id
   LEFT JOIN order_alerts q ON q.order_id=o.id AND q.kind='paid'
   LEFT JOIN order_alerts f ON f.order_id=o.id AND f.kind IN ('pickup_ready','dispatched')
   WHERE o.status IN ('paid','late_paid') OR (? AND (o.status='pending' OR EXISTS (SELECT 1 FROM doku_attempts d WHERE d.order_id=o.id))) ORDER BY o.id DESC,l.variant`, role == "owner", sandbox)
		if err != nil {
			http.Error(w, "Daftar pesanan belum tersedia.", 500)
			return
		}
		defer rows.Close()
		orders := []prepOrder{}
		for rows.Next() {
			o := prepOrder{Sandbox: sandbox}
			var l prepLine
			if err := rows.Scan(&o.ID, &o.Total, &o.AccountID, &o.GuestName, &o.CustomerName, &o.Method, &o.Address, &o.Phone, &o.Alert, &o.Status, &o.Fulfillment, &o.CustomerAlert, &l.Variant, &l.Kg); err != nil {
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
		rows.Close()
		for i := range orders {
			orders[i].Payment, err = orderPaymentDetails(r.Context(), store, orders[i].ID)
			if err != nil {
				http.Error(w, "Rincian pembayaran belum tersedia.", 500)
				return
			}
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "staff-orders", orders)
	})
}
