package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

type shortStock struct {
	Names []string
	Cart  cart
}

func (s *shortStock) Error() string { return "stock unavailable" }

func reserveQuote(ctx context.Context, store *sqlite.Store, account int64, key string, now int64) (int64, error) {
	tx, err := store.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Acquire the write lock before checking stock or looking up an idempotency key.
	if err = sqlite.ReleaseExpiredOrders(ctx, tx, now); err != nil {
		return 0, err
	}
	var order int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM orders WHERE account_id=? AND request_key=?", account, key).Scan(&order)
	if err == nil {
		return order, tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var qs, method, address string
	var contact sql.NullString
	var subtotal, fee, kg int64
	err = tx.QueryRowContext(ctx, `SELECT cart,method,address,subtotal,shipping_fee,total_kg,contact_phone
        FROM delivery_quotes WHERE account_id=? AND id=? AND created_at>=?`, account, key, now-86400).Scan(&qs, &method, &address, &subtotal, &fee, &kg, &contact)
	if err != nil {
		return 0, err
	}
	values, err := url.ParseQuery(qs)
	if err != nil {
		return 0, err
	}
	c := readCart(values)
	if c.Error != "" || c.Total != subtotal || c.kilograms() != kg {
		return 0, errors.New("quote invalid")
	}
	shortage := shortStock{Cart: c}
	for _, line := range c.Lines {
		if line.Kg == 0 {
			continue
		}
		result, err := tx.ExecContext(ctx, "UPDATE online_stock SET kg=kg-? WHERE variant=? AND kg>=?", line.Kg, line.Key, line.Kg)
		if err != nil {
			return 0, err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		if affected == 0 {
			shortage.Names = append(shortage.Names, line.Name)
		}
	}
	if len(shortage.Names) > 0 {
		return 0, &shortage
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO orders(account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key,contact_phone)
        VALUES(?,?,?,?,?,?,?,?,?,?,?)`, account, method, address, subtotal, fee, subtotal+fee, kg, now, now+900, key, contact)
	if err != nil {
		return 0, err
	}
	order, err = result.LastInsertId()
	if err != nil {
		return 0, err
	}
	for _, line := range c.Lines {
		if line.Kg > 0 {
			if _, err = tx.ExecContext(ctx, "INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(?,?,?,?)", order, line.Key, line.Kg, pricePerKg); err != nil {
				return 0, err
			}
		}
	}
	return order, tx.Commit()
}

type orderSummary struct {
	ID, Total               int64
	Status, Method, Address string
	Deadline, Fulfillment   string
}

func registerReservations(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	mux.HandleFunc("POST /checkout/quotes/{key}/reserve", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		account, _, ok := currentAccount(store, r)
		if !ok {
			http.Error(w, "Masuk sebelum memesan.", 401)
			return
		}
		id, err := reserveQuote(r.Context(), store, account, r.PathValue("key"), time.Now().Unix())
		var shortage *shortStock
		switch {
		case errors.As(err, &shortage):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusConflict)
			views.ExecuteTemplate(w, "stock-shortage", shortage)
		case errors.Is(err, sql.ErrNoRows):
			http.NotFound(w, r)
		case err != nil:
			http.Error(w, "Stok belum dapat disisihkan.", 500)
		default:
			http.Redirect(w, r, fmt.Sprintf("/orders/%d", id), http.StatusSeeOther)
		}
	})
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		account, _, ok := currentAccount(store, r)
		if !ok {
			http.Error(w, "Masuk untuk melihat pesanan.", 401)
			return
		}
		if err := store.ExpireOrders(r.Context(), time.Now().Unix()); err != nil {
			http.Error(w, "Status belum tersedia.", 500)
			return
		}
		var o orderSummary
		var deadline int64
		err := store.QueryRowContext(r.Context(), `SELECT o.id,o.total,o.status,o.method,o.address,o.expires_at,COALESCE(f.kind,'')
			FROM orders o LEFT JOIN order_alerts f ON f.order_id=o.id AND f.kind IN ('pickup_ready','dispatched')
			WHERE o.id=? AND o.account_id=?`, r.PathValue("id"), account).Scan(&o.ID, &o.Total, &o.Status, &o.Method, &o.Address, &deadline, &o.Fulfillment)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Status belum tersedia.", 500)
			return
		}
		o.Deadline = time.Unix(deadline, 0).In(time.FixedZone("WIB", 7*60*60)).Format("02 Jan 2006 15:04:05 WIB")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "order-status", o)
	})
	mux.HandleFunc("GET /orders", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		account, _, ok := currentAccount(store, r)
		if !ok {
			http.Redirect(w, r, "/masuk?next=%2Forders", http.StatusSeeOther)
			return
		}
		if err := store.ExpireOrders(r.Context(), time.Now().Unix()); err != nil {
			http.Error(w, "Status belum tersedia.", 500)
			return
		}
		rows, err := store.QueryContext(r.Context(), "SELECT id,total,status FROM orders WHERE account_id=? ORDER BY id DESC", account)
		if err != nil {
			http.Error(w, "Pesanan belum tersedia.", 500)
			return
		}
		defer rows.Close()
		var orders []orderSummary
		for rows.Next() {
			var o orderSummary
			if err := rows.Scan(&o.ID, &o.Total, &o.Status); err != nil {
				http.Error(w, "Pesanan belum tersedia.", 500)
				return
			}
			orders = append(orders, o)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "Pesanan belum tersedia.", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "order-list", orders)
	})
}
