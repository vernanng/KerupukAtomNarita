package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type prepLine struct {
	Variant             string
	Kg                  int64
	Grams               int64
	PackGrams, Quantity int64
}

func (l prepLine) QuantityLabel() string {
	return catalog.FormatLineQty(l.PackGrams, l.Quantity)
}

func (l prepLine) StockLabel() string {
	return catalog.FormatGramsEN(l.Grams)
}

type prepOrder struct {
	ID, Total, AccountID                                    int64
	GuestName, CustomerName                                 string
	Method, ShippingProvince, Address, Phone, Alert, Status string
	Fulfillment, CustomerAlert                              string
	PaymentMethod                                           string
	Lines                                                   []prepLine
	Payment                                                 paymentDetails
	Sandbox, PickupCollected                                bool
}

const staffOrderPageSize = 25

const actionableOrder = `o.status IN ('late_paid','pickup_unpaid') OR (? AND o.status='pending')
          OR (o.status='paid' AND o.payment_method='online'
              AND NOT EXISTS(SELECT 1 FROM order_pickup_collections p WHERE p.order_id=o.id)
              AND NOT EXISTS(SELECT 1 FROM order_alerts f WHERE f.order_id=o.id AND f.kind='dispatched'))`

type staffOrdersPage struct {
	Orders       []prepOrder
	History      bool
	IsOwner      bool
	Selected     int64
	Newer, Older string
}

func staffOrderURL(id int64) string {
	return fmt.Sprintf("/admin/orders?pesanan=%d#pesanan-%d", id, id)
}

func staffOrderAccess(w http.ResponseWriter, r *http.Request, store *sqlite.Store) (int64, string) {
	actor, role, ok := currentAccount(store, r)
	if !ok || (role != "owner" && role != "staff") {
		http.Error(w, "Verified owner access is required.", http.StatusForbidden)
		return 0, ""
	}
	w.Header().Set("Cache-Control", "no-store")
	return actor, role
}

func registerStaffOrders(mux *http.ServeMux, store *sqlite.Store, views *template.Template, sandbox bool, analytics *storeAnalytics, meta *metaEvents) {
	mux.HandleFunc("POST /admin/orders/{id}/fulfill", func(w http.ResponseWriter, r *http.Request) {
		actor, role := staffOrderAccess(w, r, store)
		if role == "" {
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pageNotFound(w)
			return
		}
		var method, status, payment string
		err = store.QueryRowContext(r.Context(), "SELECT method,status,payment_method FROM orders WHERE id=?", id).Scan(&method, &status, &payment)
		if errors.Is(err, sql.ErrNoRows) {
			pageNotFound(w)
			return
		}
		if err != nil {
			http.Error(w, "Could not read orders.", 500)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		action := r.PostFormValue("action")
		switch {
		case action == "pickup_paid" || action == "pickup_cancel":
			if payment != payAtPickup {
				http.Error(w, "This action is unavailable for the order.", http.StatusConflict)
				return
			}
			err = finishPickup(r.Context(), store, id, actor, action)
		case action == "pickup_collected":
			err = collectPrepaidPickup(r.Context(), store, id, actor)
		case action == "pickup_ready" && method == "pickup" &&
			(status == "pickup_unpaid" || (status == "paid" && payment == payOnline)):
			_, err = store.ExecContext(r.Context(), `INSERT INTO order_alerts(order_id,kind)
 SELECT id,'pickup_ready' FROM orders WHERE id=? AND method='pickup'
 AND (status='pickup_unpaid' OR (status='paid' AND payment_method='online'))
 ON CONFLICT(order_id,kind) DO NOTHING`, id)
		case action == "dispatched" && method != "pickup" && status == "paid":
			_, err = store.ExecContext(r.Context(), `INSERT INTO order_alerts(order_id,kind)
 SELECT id,'dispatched' FROM orders WHERE id=? AND status='paid' AND method=?
 ON CONFLICT(order_id,kind) DO NOTHING`, id, method)
		default:
			err = errPickupState
		}
		if errors.Is(err, errPickupState) {
			http.Error(w, "This action is unavailable for the order.", http.StatusConflict)
			return
		}
		if err != nil {
			http.Error(w, "Could not save the status.", 500)
			return
		}
		if action == "pickup_paid" {
			meta.recordPaidOrder(r.Context(), id)
			analytics.sendPurchaseForOrder(r.Context(), id)
		}
		if r.Header.Get("Narita-Fragment") == "order-ticket" {
			// The popup follows the redirect without changing the dashboard URL.
			http.Redirect(w, r, staffOrderURL(id), http.StatusSeeOther)
			return
		}
		redirectPage(w, r, staffOrderURL(id))
	})
	mux.HandleFunc("GET /admin/orders", func(w http.ResponseWriter, r *http.Request) {
		_, role := staffOrderAccess(w, r, store)
		if role == "" {
			return
		}
		q, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			http.Error(w, "The order link is invalid.", http.StatusBadRequest)
			return
		}
		before, after, selected := staffOrderParam(q, "sebelum"), staffOrderParam(q, "sesudah"), staffOrderParam(q, "pesanan")
		if before < 0 || after < 0 || selected < 0 || (before > 0 && after > 0) || (selected > 0 && (before > 0 || after > 0)) {
			http.Error(w, "The order link is invalid.", http.StatusBadRequest)
			return
		}
		page := staffOrdersPage{History: q.Get("riwayat") == "1", IsOwner: role == "owner", Selected: selected}
		minID, maxID := int64(1), int64(math.MaxInt64)
		if before > 0 {
			maxID = before - 1
		}
		if selected > 0 {
			minID, maxID = selected, selected
		}
		direction := " DESC"
		if after > 0 {
			direction = " ASC"
			if after == math.MaxInt64 {
				maxID = 0
			} else {
				minID = after + 1
			}
		}
		// Page by order ID before loading lines so a card never spans two pages.
		rows, err := store.QueryContext(r.Context(), `WITH page_ids AS (
   SELECT o.id FROM orders o
   WHERE o.id BETWEEN ? AND ?
     AND EXISTS(SELECT 1 FROM order_lines l WHERE l.order_id=o.id)
     AND (`+actionableOrder+`
          OR (? AND (o.status='paid' OR (o.status='cancelled' AND o.payment_method='at_pickup')
              OR (? AND EXISTS(SELECT 1 FROM doku_attempts d WHERE d.order_id=o.id)))))
   ORDER BY o.id`+direction+` LIMIT ?
   ) SELECT o.id,o.total,COALESCE(o.account_id,0),COALESCE(o.guest_name,''),CASE WHEN ? THEN COALESCE(a.customer_name,'') ELSE '' END,o.method,o.shipping_province,o.address,COALESCE(o.contact_phone,a.phone,''),COALESCE(q.state,''),o.status,o.payment_method,COALESCE(f.kind,''),COALESCE(f.state,''),p.order_id IS NOT NULL,l.variant,l.pack_grams,l.quantity
   FROM page_ids JOIN orders o ON o.id=page_ids.id
   LEFT JOIN accounts a ON a.id=o.account_id JOIN order_lines l ON l.order_id=o.id
   LEFT JOIN order_alerts q ON q.order_id=o.id AND q.kind='paid'
   LEFT JOIN order_alerts f ON f.order_id=o.id AND f.kind IN ('pickup_ready','dispatched')
   LEFT JOIN order_pickup_collections p ON p.order_id=o.id
   ORDER BY o.id`+direction+`,l.variant,l.pack_grams`, minID, maxID, sandbox, page.History || selected > 0, sandbox, staffOrderPageSize+1, role == "owner")
		if err != nil {
			http.Error(w, "The order list is unavailable.", 500)
			return
		}
		defer rows.Close()
		orders := []prepOrder{}
		for rows.Next() {
			o := prepOrder{Sandbox: sandbox}
			var l prepLine
			if err := rows.Scan(&o.ID, &o.Total, &o.AccountID, &o.GuestName, &o.CustomerName, &o.Method, &o.ShippingProvince, &o.Address, &o.Phone, &o.Alert, &o.Status, &o.PaymentMethod, &o.Fulfillment, &o.CustomerAlert, &o.PickupCollected, &l.Variant, &l.PackGrams, &l.Quantity); err != nil {
				http.Error(w, "Could not read orders.", 500)
				return
			}
			if l.PackGrams == catalog.Pack1Kg {
				l.Kg = l.Quantity
			}
			if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
				orders = append(orders, o)
			}
			latest := &orders[len(orders)-1]
			latest.Lines = append(latest.Lines, l)
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "Could not read orders.", 500)
			return
		}
		rows.Close()
		page.setLinks(orders, before, after)
		orders = orders[:min(len(orders), staffOrderPageSize)]
		if after > 0 {
			slices.Reverse(orders)
		}
		if selected > 0 && len(orders) == 0 {
			pageNotFound(w)
			return
		}
		for i := range orders {
			orders[i].Payment, err = orderPaymentDetails(r.Context(), store, orders[i].ID)
			if err != nil {
				http.Error(w, "Payment details are unavailable.", 500)
				return
			}
		}
		page.Orders = orders
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "staff-orders", page)
	})
}

func staffOrderParam(q url.Values, name string) int64 {
	values := q[name]
	if len(values) == 0 {
		return 0
	}
	n, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || n <= 0 || len(values) != 1 {
		return -1
	}
	return n
}

func (p *staffOrdersPage) setLinks(orders []prepOrder, before, after int64) {
	link := func(key string, id int64) string {
		q := url.Values{}
		if p.History {
			q.Set("riwayat", "1")
		}
		if id > 0 {
			q.Set(key, strconv.FormatInt(id, 10))
		}
		return (&url.URL{Path: "/admin/orders", RawQuery: q.Encode()}).String()
	}
	more := len(orders) > staffOrderPageSize
	if len(orders) == 0 {
		if before > 0 || after > 0 {
			p.Newer = link("", 0)
		}
		return
	}
	first, last := orders[0].ID, orders[min(len(orders), staffOrderPageSize)-1].ID
	if after > 0 {
		p.Older = link("sebelum", first)
		if more {
			p.Newer = link("sesudah", last)
		}
		return
	}
	if before > 0 {
		p.Newer = link("sesudah", first)
	}
	if more {
		p.Older = link("sebelum", last)
	}
}

var errPickupState = errors.New("pickup is not awaiting payment")

func collectPrepaidPickup(ctx context.Context, store *sqlite.Store, id, actor int64) error {
	result, err := store.ExecContext(ctx, `INSERT INTO order_pickup_collections(order_id,staff_id)
		SELECT o.id,? FROM orders o JOIN order_alerts a ON a.order_id=o.id AND a.kind='pickup_ready'
		WHERE o.id=? AND o.method='pickup' AND o.status='paid' AND o.payment_method='online'
		ON CONFLICT(order_id) DO NOTHING`, actor, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 1 {
		return err
	}
	var recorded bool
	if err := store.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM order_pickup_collections WHERE order_id=?)", id).Scan(&recorded); err != nil {
		return err
	}
	if !recorded {
		return errPickupState
	}
	return nil
}

func finishPickup(ctx context.Context, store *sqlite.Store, id, actor int64, action string) error {
	tx, err := store.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	next := "cancelled"
	var paidBy any
	if action == "pickup_paid" {
		next, paidBy = "paid", actor
	}
	result, err := tx.ExecContext(ctx, `UPDATE orders SET status=?, pickup_paid_by=?
		WHERE id=? AND payment_method='at_pickup' AND status='pickup_unpaid'`, next, paidBy, id)
	if err != nil {
		return err
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if changed == 0 {
		var status string
		if err := tx.QueryRowContext(ctx, "SELECT status FROM orders WHERE id=?", id).Scan(&status); err != nil {
			return err
		}
		if status == next {
			return nil
		}
		return errPickupState
	}
	if next == "paid" {
		_, err = tx.ExecContext(ctx, "INSERT INTO buku_order_events VALUES(?,'payment',unixepoch())", id)
	} else {
		_, err = tx.ExecContext(ctx, `WITH returned AS (
			SELECT variant, SUM(quantity * pack_grams) AS grams FROM order_lines WHERE order_id=? GROUP BY variant
		) UPDATE online_stock AS s SET grams=s.grams+r.grams, kg=(s.grams+r.grams)/1000
			FROM returned r WHERE r.variant=s.variant`, id)
	}
	if err != nil {
		return err
	}
	// A finished pickup no longer needs an unsent ready message.
	if _, err := tx.ExecContext(ctx, "DELETE FROM order_alerts WHERE order_id=? AND kind='pickup_ready' AND state='pending'", id); err != nil {
		return err
	}
	return tx.Commit()
}
