package httpserver

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/xendit"
)

type resolution struct {
	ID, AccountID, Total                                                  int64
	Status, OfferedDate, Choice, RefundState, PaymentID, Reference, Today string
	Staff, SignedIn                                                       bool
	Provider                                                              string
	Sandbox                                                               bool
}

func (p *payments) resolutionRoutes(mux *http.ServeMux, views *template.Template) {
	page := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		b, role := requestBuyer(p.store, r)
		if !b.valid() {
			http.Error(w, "Masuk untuk melihat pesanan.", 401)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pageNotFound(w)
			return
		}
		v := resolution{Sandbox: p.sandbox != nil, Staff: role == "staff" || role == "owner", SignedIn: b.account > 0}
		err = p.store.QueryRowContext(r.Context(), `SELECT o.id,COALESCE(o.account_id,0),o.status,o.total,COALESCE(d.provider_reference,x.payment_id),COALESCE(d.reference,'refund-'||x.reference),
 COALESCE(s.offered_date,''),COALESCE(s.choice,''),COALESCE(s.refund_state,''),CASE WHEN d.id IS NOT NULL THEN 'DOKU' ELSE 'Xendit' END FROM orders o
 LEFT JOIN xendit_attempts x ON x.order_id=o.id
 LEFT JOIN doku_attempts a ON a.order_id=o.id LEFT JOIN doku_activity d ON d.reference=a.reference AND d.kind='payment'
 LEFT JOIN payment_resolutions s ON s.order_id=o.id WHERE o.id=? AND (o.status='late_paid' OR s.order_id IS NOT NULL)
 AND (d.id IS NOT NULL OR x.payment_id IS NOT NULL) AND (? OR o.account_id=? OR o.guest_browser_hash=?)`, id, v.Staff, b.accountValue(), b.guest).
			Scan(&v.ID, &v.AccountID, &v.Status, &v.Total, &v.PaymentID, &v.Reference, &v.OfferedDate, &v.Choice, &v.RefundState, &v.Provider)
		if errors.Is(err, sql.ErrNoRows) {
			pageNotFound(w)
			return
		}
		if err != nil {
			http.Error(w, "Pesanan belum dapat dimuat.", 500)
			return
		}
		v.Today = time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
		if r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if err := views.ExecuteTemplate(w, "resolution", v); err != nil {
				return
			}
			return
		}
		if v.Status != "late_paid" {
			http.Redirect(w, r, r.URL.Path, 303)
			return
		}
		if err = p.applyResolution(r, v); err != nil {
			if errors.Is(err, errResolutionConflict) {
				http.Error(w, "Periksa kembali pilihan, tanggal, dan ketersediaan stok.", 409)
				return
			}
			http.Error(w, "Penyelesaian belum selesai. Buka kembali pesanan untuk memeriksa status.", 503)
			return
		}
		http.Redirect(w, r, r.URL.Path, 303)
	}
	mux.HandleFunc("GET /orders/{id}/resolution", page)
	mux.HandleFunc("POST /orders/{id}/resolution", page)
	if p.sandbox == nil {
		mux.HandleFunc("POST /webhooks/xendit/refund", p.refundWebhook)
	}
}

var errResolutionConflict = errors.New("unavailable resolution")

func (p *payments) applyResolution(r *http.Request, v resolution) error {
	ctx := r.Context()
	switch action := r.PostFormValue("action"); action {
	case "offer", "wait":
		day := r.PostFormValue("date")
		if _, err := time.Parse(time.DateOnly, day); err != nil || day < v.Today {
			return errResolutionConflict
		}
		var res sql.Result
		var err error
		if action == "offer" && v.Staff {
			res, err = p.store.ExecContext(ctx, `INSERT INTO payment_resolutions(order_id,offered_date) VALUES(?,?) ON CONFLICT(order_id) DO UPDATE SET offered_date=excluded.offered_date WHERE choice=''`, v.ID, day)
		} else if action == "wait" && !v.Staff {
			res, err = p.store.ExecContext(ctx, "UPDATE payment_resolutions SET choice='wait' WHERE order_id=? AND offered_date=? AND choice=''", v.ID, day)
		} else {
			return errResolutionConflict
		}
		return resolutionChanged(res, err)
	case "allocate":
		if !v.Staff || v.Choice != "wait" {
			return errResolutionConflict
		}
		tx, err := p.store.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err = sqlite.ReleaseExpiredOrders(ctx, tx, time.Now().Unix()); err != nil {
			return err
		}
		if err = resolutionChanged(tx.ExecContext(ctx, `UPDATE orders SET status='paid' WHERE id=? AND status='late_paid' AND EXISTS(SELECT 1 FROM payment_resolutions WHERE order_id=orders.id AND choice='wait')`, v.ID)); err != nil {
			return err
		}
		ok, err := reservePaidLines(ctx, tx, v.ID)
		if err != nil {
			return err
		}
		if !ok {
			return errResolutionConflict
		}
		return tx.Commit()
	case "refund":
		if v.Staff || (v.Sandbox && v.Provider == "Xendit") {
			return errResolutionConflict
		}
		// Record the choice before network I/O. Only the winner initiates the full refund.
		res, err := p.store.ExecContext(ctx, `INSERT INTO payment_resolutions(order_id,choice,refund_state) VALUES(?,'refund','REQUESTED') ON CONFLICT(order_id) DO UPDATE SET choice='refund',refund_state='REQUESTED' WHERE choice=''`, v.ID)
		if err = resolutionChanged(res, err); err != nil {
			if v.Choice == "refund" && errors.Is(err, errResolutionConflict) {
				return nil
			}
			return err
		}
		if v.Provider == "DOKU" {
			return nil
		}
		return p.submitRefund(ctx, v)
	case "reconcile":
		if !v.Staff || v.Choice != "refund" {
			return errResolutionConflict
		}
		if v.Provider == "DOKU" {
			if p.sandbox == nil {
				return errResolutionConflict
			}
			return p.sandbox.recheck(ctx, v.Reference)
		}
		if v.Sandbox {
			return errResolutionConflict
		}
		refunds, err := p.client.RefundsForPayment(ctx, v.PaymentID)
		if err != nil {
			return err
		}
		// An operator can complete a failed refund in Xendit. Accept that receipt
		// only after pulling it for this payment and verifying the full amount.
		for _, refund := range refunds {
			if refund.Status == "SUCCEEDED" && refund.PaymentID == v.PaymentID && refund.Amount == v.Total && refund.BusinessID == p.business && refund.Currency == "IDR" {
				return p.recordRefundReference(ctx, refund, v.Reference)
			}
		}
		for _, refund := range refunds {
			if refund.Reference == v.Reference {
				return p.recordRefund(ctx, refund)
			}
		}
		// Same original payment, full amount and stable provider reference across retries.
		if len(refunds) > 0 {
			return errResolutionConflict
		}
		return p.submitRefund(ctx, v)
	default:
		return errResolutionConflict
	}
}
func resolutionChanged(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errResolutionConflict
	}
	return nil
}

func (p *payments) submitRefund(ctx context.Context, v resolution) error {
	now := time.Now().Unix()
	res, err := p.store.ExecContext(ctx, "UPDATE payment_resolutions SET submitted_at=? WHERE order_id=? AND choice='refund' AND refund_id IS NULL AND (submitted_at IS NULL OR submitted_at < ?)", now, v.ID, now-60)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	refund, err := p.client.FullRefund(ctx, v.Reference, v.PaymentID, v.Total)
	if err != nil {
		return err
	}
	if refund.Reference != v.Reference || refund.PaymentID != v.PaymentID {
		return errPaymentMismatch
	}
	return p.recordRefund(ctx, refund)
}

func (p *payments) recordRefund(ctx context.Context, refund xendit.Refund) error {
	return p.recordRefundReference(ctx, refund, refund.Reference)
}
func (p *payments) recordRefundReference(ctx context.Context, refund xendit.Refund, expectedReference string) error {
	if refund.Reference == "" || refund.ID == "" || p.business == "" || refund.BusinessID != p.business || refund.Currency != "IDR" || refund.Amount <= 0 {
		return errPaymentMismatch
	}
	switch refund.Status {
	case "PENDING", "SUCCEEDED", "FAILED":
	default:
		return errPaymentMismatch
	}
	tx, err := p.store.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `UPDATE payment_resolutions SET refund_id=?,provider_reference=?,refund_state=CASE WHEN refund_state='SUCCEEDED' THEN refund_state WHEN refund_state='FAILED' AND ?='PENDING' THEN refund_state ELSE ? END
 WHERE choice='refund' AND (refund_id IS NULL OR refund_id=? OR (refund_state='FAILED' AND ?='SUCCEEDED')) AND order_id=(SELECT o.id FROM orders o JOIN xendit_attempts a ON a.order_id=o.id WHERE o.total=? AND a.payment_id=? AND 'refund-'||a.reference=? AND o.status IN ('late_paid','refunded')) RETURNING order_id`,
		refund.ID, refund.Reference, refund.Status, refund.Status, refund.ID, refund.Status, refund.Amount, refund.PaymentID, expectedReference).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return errPaymentMismatch
	}
	if err != nil {
		return err
	}
	if refund.Status == "SUCCEEDED" {
		if _, err = tx.ExecContext(ctx, "UPDATE orders SET status='refunded' WHERE id=? AND status='late_paid'", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
func (p *payments) refundWebhook(w http.ResponseWriter, r *http.Request) {
	if p.token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("x-callback-token")), []byte(p.token)) != 1 {
		http.Error(w, "Unauthorized", 401)
		return
	}
	var ev struct {
		Event    string        `json:"event"`
		Business string        `json:"business_id"`
		Data     xendit.Refund `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ev); err != nil {
		http.Error(w, "Invalid payload", 400)
		return
	}
	if ev.Business != p.business || ev.Data.BusinessID != p.business {
		http.Error(w, "Unauthorized", 401)
		return
	}
	if ev.Event != "refund.succeeded" && ev.Event != "refund.failed" {
		w.WriteHeader(200)
		return
	}
	if ev.Event == "refund.succeeded" && ev.Data.Status != "SUCCEEDED" || ev.Event == "refund.failed" && ev.Data.Status != "FAILED" {
		http.Error(w, "Invalid refund", 422)
		return
	}
	if err := p.recordRefund(r.Context(), ev.Data); err != nil {
		if errors.Is(err, errPaymentMismatch) {
			http.Error(w, "Refund mismatch", 422)
		} else {
			http.Error(w, "Retry later", 503)
		}
		return
	}
	fmt.Fprintln(w, "OK")
}
