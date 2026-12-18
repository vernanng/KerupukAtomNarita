package httpserver

import (
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type googleAdsPurchaseView struct {
	TransactionID string
	Value         int64
}

type orderSummary struct {
	ID, Total                        int64
	Status, Method, ShippingProvince string
	Address, RecipientName           string
	Items                            string
	Deadline, Fulfillment            string
	Subtotal, ShippingFee            int64
	Lines                            []orderItem
	Notice, StatusNotice             string
	PaymentFollowUp                  string
	PaymentReady, PaymentHeld        bool
	SignedIn, Guest, PickupCollected bool
	ThankYou, ReturnView             bool
	CanCheckPayment                  bool
	CheckAction                      string
	Payment                          paymentDetails
	PaymentMethod                    string
	MetaPurchase                     int64
	GoogleAdsPurchase                *googleAdsPurchaseView
}

type orderItem struct {
	Name          string
	PackGrams     int64
	Qty           int64
	Kg, Amount    int64
	QuantityLabel string
}

var indonesianMonths = [...]string{
	"Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

func registerOrderHistory(mux *http.ServeMux, store *sqlite.Store, views *template.Template, paymentReady bool, analytics *storeAnalytics, meta *metaEvents) {
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		b, _ := requestBuyer(store, r)
		if !b.valid() {
			loginRedirect(w, r, r.URL.RequestURI(), "")
			return
		}
		id, err := bonID(r)
		if err != nil {
			pageNotFound(w)
			return
		}
		o, err := loadOrderSummary(r, store, id, paymentReady, b.account > 0, &b)
		if errors.Is(err, sql.ErrNoRows) {
			pageNotFound(w)
			return
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		o.ThankYou = r.URL.Query().Get("terima_kasih") == "1"
		o.CheckAction = fmt.Sprintf("/orders/%d/periksa", o.ID)
		applyOrderNotices(&o, r.URL.Query())
		if o.Status == "paid" && meta != nil && metaConsent(r) {
			if attributed, attrErr := store.HasMetaOrderAttribution(r.Context(), o.ID); attrErr == nil && attributed {
				o.MetaPurchase = o.ID
				meta.recordPaidOrder(r.Context(), o.ID)
			}
		}
		if o.Status == "paid" && analytics != nil && analytics.config.AdsPurchaseTarget() != "" && analyticsConsent(r) {
			if claimed, err := store.ClaimOrderGoogleAdsPurchase(r.Context(), o.ID); err == nil && claimed {
				o.GoogleAdsPurchase = &googleAdsPurchaseView{
					TransactionID: fmt.Sprintf("NARITA-%d", o.ID),
					Value:         o.Subtotal,
				}
			}
		}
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
		orders, err := customerOrders(r, store, account, -1)
		if err != nil {
			http.Error(w, "Pesanan belum tersedia.", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "order-list", orders)
	})
}

// SQLite accepts -1 for the full history. Project expired payments on the
// account page without running the store-wide stock release on sign-in.
func customerOrders(r *http.Request, store *sqlite.Store, account int64, limit int) ([]orderSummary, error) {
	rows, err := store.QueryContext(r.Context(), `SELECT id,total,method,
		CASE WHEN status='pending' AND expires_at<=? THEN 'expired' ELSE status END
		FROM orders WHERE account_id=? ORDER BY id DESC LIMIT ?`, time.Now().Unix(), account, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var orders []orderSummary
	for rows.Next() {
		var o orderSummary
		if err := rows.Scan(&o.ID, &o.Total, &o.Method, &o.Status); err != nil {
			return nil, err
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

func customerDashboardOrders(r *http.Request, store *sqlite.Store, account int64, filter string) ([]orderSummary, error) {
	now := time.Now().Unix()
	// Limit the account's orders before joining their lines so multi-item
	// orders never displace other orders from the dashboard.
	rows, err := store.QueryContext(r.Context(), `WITH recent AS (
		SELECT id,total,method,
			CASE WHEN status='pending' AND expires_at<=? THEN 'expired' ELSE status END AS display_status
		FROM orders
		WHERE account_id=? AND (NOT ? OR status='pickup_unpaid' OR (status='pending' AND expires_at>?))
		ORDER BY id DESC LIMIT 3
	)
	SELECT r.id,r.total,r.method,r.display_status,l.variant,COALESCE(l.pack_grams,1000),COALESCE(l.quantity,0)
	FROM recent r LEFT JOIN order_lines l ON l.order_id=r.id
	ORDER BY r.id DESC,l.variant,l.pack_grams`, now, account, filter == "unpaid", now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []orderSummary
	for rows.Next() {
		var o orderSummary
		var variant sql.NullString
		var packGrams, qty int64
		if err := rows.Scan(&o.ID, &o.Total, &o.Method, &o.Status, &variant, &packGrams, &qty); err != nil {
			return nil, err
		}
		if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
			orders = append(orders, o)
		}
		if variant.Valid {
			order := &orders[len(orders)-1]
			if order.Items != "" {
				order.Items += " · "
			}
			order.Items += fmt.Sprintf("%s %s", productName(variant.String), catalog.FormatLineQty(packGrams, qty))
		}
	}
	return orders, rows.Err()
}

func loadOrderSummary(r *http.Request, store *sqlite.Store, id int64, paymentReady, signedIn bool, ownerFilter *checkoutBuyer) (orderSummary, error) {
	o := orderSummary{PaymentReady: paymentReady, SignedIn: signedIn}
	var deadline int64
	var choice, refundState string
	query := `SELECT o.id,o.total,o.status,o.method,o.shipping_province,o.address,COALESCE(o.guest_name,''),o.expires_at,COALESCE(f.kind,''),o.subtotal,o.shipping_fee,o.account_id IS NULL,o.payment_method,
		EXISTS(SELECT 1 FROM order_payment_holds a WHERE a.order_id=o.id), p.order_id IS NOT NULL,
		COALESCE(res.choice,''), COALESCE(res.refund_state,'')
		FROM orders o LEFT JOIN payment_resolutions res ON res.order_id=o.id
		LEFT JOIN order_alerts f ON f.order_id=o.id AND f.kind IN ('pickup_ready','dispatched')
		LEFT JOIN order_pickup_collections p ON p.order_id=o.id
		WHERE o.id=?`
	args := []any{id}
	if ownerFilter != nil {
		query += ` AND (o.account_id=? OR o.guest_browser_hash=?)`
		args = append(args, ownerFilter.accountValue(), ownerFilter.guest)
	}
	err := store.QueryRowContext(r.Context(), query, args...).
		Scan(&o.ID, &o.Total, &o.Status, &o.Method, &o.ShippingProvince, &o.Address, &o.RecipientName, &deadline, &o.Fulfillment, &o.Subtotal, &o.ShippingFee, &o.Guest, &o.PaymentMethod, &o.PaymentHeld, &o.PickupCollected, &choice, &refundState)
	if errors.Is(err, sql.ErrNoRows) {
		return o, err
	}
	if err != nil {
		return o, errors.New("Status belum tersedia.")
	}
	if now := time.Now().Unix(); o.Status == "pending" && deadline <= now {
		err = store.ExpireOrders(r.Context(), now)
		if err == nil {
			err = store.QueryRowContext(r.Context(), "SELECT status FROM orders WHERE id=?", o.ID).Scan(&o.Status)
		}
		if err != nil {
			return o, errors.New("Status belum tersedia.")
		}
	}
	localDeadline := time.Unix(deadline, 0).In(time.FixedZone("WIB", 7*60*60))
	o.Deadline = localDeadline.Format("02 ") + indonesianMonths[localDeadline.Month()-1] + localDeadline.Format(" 2006 15:04:05 MST")
	o.Lines, err = orderItems(r, store, o.ID)
	if err != nil {
		return o, errors.New("Rincian pesanan belum tersedia.")
	}
	o.Payment, err = orderPaymentDetails(r.Context(), store, o.ID)
	if err != nil {
		return o, errors.New("Rincian pembayaran belum tersedia.")
	}
	if ownerFilter != nil {
		o.PaymentFollowUp = paymentFollowUp(o.Status, o.PaymentHeld, choice, refundState)
	}
	o.CanCheckPayment = paymentReady && !o.PaymentHeld && canCheckDokuOrder(o.Status, o.Payment.Reference, o.Payment.Status)
	return o, nil
}

func applyOrderNotices(o *orderSummary, query url.Values) {
	if o.PaymentHeld {
		return
	}
	if o.Status == "pending" {
		switch query.Get("pembayaran") {
		case "gagal":
			o.Notice = dokuLinkFailure
		case "menunggu":
			o.Notice = dokuPaymentPending
		}
	} else if !o.CanCheckPayment {
		return
	}
	switch query.Get("periksa") {
	case "gagal":
		o.Notice = "Status pembayaran belum dapat diperiksa dari DOKU. Coba lagi sebentar lagi."
	case "tunggu":
		o.StatusNotice = "Tunggu sebentar sebelum memeriksa status pembayaran lagi."
	case "menunggu":
		o.StatusNotice = "Pembayaran masih menunggu konfirmasi dari DOKU. Jika baru saja membayar, tunggu sebentar lalu periksa lagi."
	}
}

func orderItems(r *http.Request, store *sqlite.Store, id int64) ([]orderItem, error) {
	rows, err := store.QueryContext(r.Context(), "SELECT variant,pack_grams,quantity,quantity*unit_price FROM order_lines WHERE order_id=? ORDER BY variant,pack_grams", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []orderItem
	for rows.Next() {
		var item orderItem
		if err := rows.Scan(&item.Name, &item.PackGrams, &item.Qty, &item.Amount); err != nil {
			return nil, err
		}
		item.Name = productName(item.Name)
		item.QuantityLabel = catalog.FormatLineQty(item.PackGrams, item.Qty)
		if item.PackGrams == catalog.Pack1Kg {
			item.Kg = item.Qty
		}
		items = append(items, item)
	}
	return items, rows.Err()
}
