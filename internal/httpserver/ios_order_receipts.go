package httpserver

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type iosOrderItem struct {
	iosCartItem
	UnitPrice int64 `json:"unit_price"`
}

type iosOrder struct {
	FulfillmentStatus string         `json:"fulfillment_status"`
	ID                int64          `json:"id"`
	Status            string         `json:"status"`
	PaymentMethod     string         `json:"payment_method"`
	DeliveryMethod    string         `json:"delivery_method"`
	Subtotal          int64          `json:"subtotal"`
	ShippingFee       int64          `json:"shipping_fee"`
	Total             int64          `json:"total"`
	Items             []iosOrderItem `json:"items"`
	CreatedAt         time.Time      `json:"created_at"`
	ExpiresAt         *time.Time     `json:"expires_at"`
	Address           string         `json:"address"`
	RecipientName     string         `json:"recipient_name"`
	PaymentFollowUp   string         `json:"payment_follow_up,omitempty"`
	CanPay            bool           `json:"can_pay"`
	CanCheckPayment   bool           `json:"can_check_payment"`
	AccessToken       string         `json:"order_access_token,omitempty"`

	attemptRef, attemptState string
}

const iosOrderColumns = `o.id,o.status,o.method,o.payment_method,o.subtotal,o.shipping_fee,o.total,o.created_at,o.expires_at,
	o.address,COALESCE(o.guest_name,ac.customer_name,''),COALESCE(a.reference,''),COALESCE(a.state,''),
	EXISTS(SELECT 1 FROM order_payment_holds h WHERE h.order_id=o.id),
	COALESCE(res.choice,''),COALESCE(res.refund_state,''),
	CASE
		WHEN o.status='paid' AND o.method='pickup' AND (o.payment_method='at_pickup' OR
			EXISTS(SELECT 1 FROM order_pickup_collections pc WHERE pc.order_id=o.id)) THEN 'collected'
		WHEN o.status IN ('paid','pickup_unpaid') AND o.method='pickup' AND
			EXISTS(SELECT 1 FROM order_alerts f WHERE f.order_id=o.id AND f.kind='pickup_ready') THEN 'pickup_ready'
		WHEN o.status='paid' AND EXISTS(SELECT 1 FROM order_alerts f WHERE f.order_id=o.id AND f.kind='dispatched') THEN 'dispatched'
		ELSE ''
	END,l.variant,l.quantity,l.pack_grams,l.unit_price`

const iosOrderJoins = `
	LEFT JOIN payment_resolutions res ON res.order_id=o.id
	LEFT JOIN accounts ac ON ac.id=o.account_id
	LEFT JOIN doku_attempts a ON a.order_id=o.id
	LEFT JOIN order_lines l ON l.order_id=o.id`

func (a iosOrderAPI) readOrders(r *http.Request, query string, args ...any) ([]iosOrder, error) {
	rows, err := a.checkout.store.QueryContext(r.Context(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := time.Now().Unix()
	orders := make([]iosOrder, 0)
	for rows.Next() {
		var o iosOrder
		var variant sql.NullString
		var qty, packGrams, unitPrice sql.NullInt64
		var created, expires int64
		var held bool
		var choice, refundState string
		if err = rows.Scan(&o.ID, &o.Status, &o.DeliveryMethod, &o.PaymentMethod, &o.Subtotal, &o.ShippingFee, &o.Total,
			&created, &expires, &o.Address, &o.RecipientName, &o.attemptRef, &o.attemptState, &held, &choice, &refundState, &o.FulfillmentStatus, &variant, &qty, &packGrams, &unitPrice); err != nil {
			return nil, err
		}
		if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
			o.CreatedAt = time.Unix(created, 0).UTC()
			if expires > 0 {
				expiry := time.Unix(expires, 0).UTC()
				o.ExpiresAt = &expiry
			}
			if o.Status == "pending" && expires <= now {
				o.Status = "expired"
			}
			if o.DeliveryMethod == "pickup" {
				o.DeliveryMethod = "moro_pickup"
			}
			switch o.PaymentMethod {
			case payOnline:
				o.PaymentMethod = "doku"
			case payAtPickup:
				o.PaymentMethod = "pay_at_store"
			}
			payable := a.checkout.ready && o.Status == "pending"
			o.CanPay = payable && !held
			o.PaymentFollowUp = paymentFollowUp(o.Status, held, choice, refundState)
			o.CanCheckPayment = a.checkout.ready && !held && canCheckDokuOrder(o.Status, o.attemptRef, o.attemptState)
			o.Items = make([]iosOrderItem, 0)
			orders = append(orders, o)
		}
		if variant.Valid {
			order := &orders[len(orders)-1]
			order.Items = append(order.Items, iosOrderItem{iosCartItem{catalog.Slug(variant.String), qty.Int64, packGrams.Int64}, unitPrice.Int64})
		}
	}
	return orders, rows.Err()
}

func (a iosOrderAPI) findOrder(w http.ResponseWriter, r *http.Request, b checkoutBuyer, id int64) (iosOrder, bool) {
	orders, err := a.readOrders(r, "SELECT "+iosOrderColumns+" FROM orders o"+iosOrderJoins+
		" WHERE o.id=? AND (o.account_id=? OR o.guest_browser_hash=?) ORDER BY l.variant,l.pack_grams", id, b.accountValue(), b.guest)
	if err != nil {
		iosOrderFault(w, err)
	} else if len(orders) == 0 {
		iosOrderError(w, http.StatusNotFound, "order_not_found", "Pesanan tidak ditemukan.", nil)
	} else {
		return orders[0], true
	}
	return iosOrder{}, false
}

func (a iosOrderAPI) writeReceipt(w http.ResponseWriter, r *http.Request, b checkoutBuyer, id int64, issueToken bool) {
	o, ok := a.findOrder(w, r, b, id)
	if !ok {
		return
	}
	if issueToken {
		o.AccessToken = iosGuestOrderToken(id, b.guest)
	}
	iosOrderJSON(w, http.StatusOK, o)
}

func (a iosOrderAPI) receipt(w http.ResponseWriter, r *http.Request) {
	b, id, ok := a.orderBuyer(w, r)
	if ok {
		a.writeReceipt(w, r, b, id, false)
	}
}

func (a iosOrderAPI) list(w http.ResponseWriter, r *http.Request) {
	b, ok := a.buyer(w, r, true)
	if !ok {
		return
	}
	params := r.URL.Query()
	limit, offset, filter := 20, 0, params.Get("filter")
	var limitErr, offsetErr error
	if params.Has("limit") {
		limit, limitErr = strconv.Atoi(params.Get("limit"))
	}
	if params.Has("offset") {
		offset, offsetErr = strconv.Atoi(params.Get("offset"))
	}
	if limitErr != nil || offsetErr != nil || limit < 1 || limit > 50 || offset < 0 || offset > 1<<31-1 || (filter != "" && filter != "unpaid") {
		iosOrderError(w, http.StatusBadRequest, "invalid_order_filter", "Filter atau halaman pesanan tidak valid.", nil)
		return
	}
	orders, err := a.readOrders(r, `WITH page AS (
		SELECT * FROM orders WHERE account_id=?
		AND (NOT ? OR status='pickup_unpaid' OR (status='pending' AND expires_at>?))
		ORDER BY id DESC LIMIT ? OFFSET ?
	)
	SELECT `+iosOrderColumns+" FROM page o"+iosOrderJoins+" ORDER BY o.id DESC,l.variant,l.pack_grams",
		b.account, filter == "unpaid", time.Now().Unix(), limit+1, offset)
	if err != nil {
		iosOrderFault(w, err)
		return
	}
	var next *int
	if len(orders) > limit {
		nextOffset := offset + limit
		next = &nextOffset
		orders = orders[:limit]
	}
	iosOrderJSON(w, http.StatusOK, struct {
		Orders     []iosOrder `json:"orders"`
		NextOffset *int       `json:"next_offset"`
	}{orders, next})
}

func (a iosOrderAPI) pay(w http.ResponseWriter, r *http.Request) {
	b, id, ok := a.orderBuyer(w, r)
	if !ok {
		return
	}
	o, ok := a.findOrder(w, r, b, id)
	if !ok {
		return
	}
	if !a.checkout.ready {
		iosOrderError(w, http.StatusServiceUnavailable, "payment_unavailable", "Pembayaran DOKU belum tersedia.", nil)
		return
	}
	ctx := r.Context()
	attempt, err := a.checkout.store.ClaimDokuAttempt(ctx, b.accountValue(), b.guest, id, 0, false, time.Now().Unix())
	switch {
	case errors.Is(err, sql.ErrNoRows):
		iosOrderError(w, http.StatusNotFound, "order_not_found", "Pesanan tidak ditemukan.", nil)
		return
	case errors.Is(err, sqlite.ErrDokuOrderNotPayable):
		iosOrderError(w, http.StatusConflict, "order_not_payable", "Pesanan ini tidak dapat dibayar.", nil)
		return
	case errors.Is(err, sqlite.ErrDokuPending):
		iosOrderError(w, http.StatusConflict, "payment_pending", "Pembayaran sedang diproses. Tunggu sebentar lalu coba lagi.", nil)
		return
	case err != nil:
		iosOrderFault(w, err)
		return
	}
	paymentURL, returnURL, err := a.payments.openCheckout(ctx, id, attempt, false)
	if err != nil {
		iosOrderError(w, http.StatusBadGateway, "payment_link_unavailable", "Tautan pembayaran belum tersedia. Coba lagi sebentar.", nil)
		return
	}
	a.payments.analytics.sendAddPaymentInfo(ctx, r, id)
	iosOrderJSON(w, http.StatusOK, struct {
		PaymentURL string     `json:"payment_url"`
		ReturnURL  string     `json:"return_url"`
		ExpiresAt  *time.Time `json:"expires_at"`
	}{paymentURL, returnURL, o.ExpiresAt})
}

func (a iosOrderAPI) checkPayment(w http.ResponseWriter, r *http.Request) {
	b, id, ok := a.orderBuyer(w, r)
	if !ok {
		return
	}
	o, ok := a.findOrder(w, r, b, id)
	if !ok {
		return
	}
	if !a.checkout.ready {
		iosOrderError(w, http.StatusServiceUnavailable, "payment_unavailable", "Pembayaran DOKU belum tersedia.", nil)
		return
	}
	if !o.CanCheckPayment {
		iosOrderJSON(w, http.StatusOK, o)
		return
	}
	result, err := a.payments.performOrderStatusCheck(r.Context(), id, o.Status, o.attemptRef, o.attemptState)
	if err != nil {
		iosOrderFault(w, err)
		return
	}
	if result == "gagal" {
		iosOrderError(w, http.StatusBadGateway, "payment_check_unavailable", "Status pembayaran belum dapat diperiksa. Coba lagi sebentar.", nil)
		return
	}
	a.writeReceipt(w, r, b, id, false)
}
