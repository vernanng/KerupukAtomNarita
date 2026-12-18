package httpserver

import (
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

type resolution struct {
	buyer                                                      checkoutBuyer
	ID, Total                                                  int64
	Status, OfferedDate, Choice, RefundState, Reference, Today string
	Staff, SignedIn                                            bool
	Sandbox                                                    bool
}

type orderResolution struct {
	store     *sqlite.Store
	sandbox   *dokuPayments
	analytics *storeAnalytics
}

func registerResolution(mux *http.ServeMux, store *sqlite.Store, views *template.Template, sandbox *dokuPayments, analytics *storeAnalytics) {
	p := orderResolution{store: store, sandbox: sandbox, analytics: analytics}
	page := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		b, _ := requestBuyer(p.store, r)
		if !b.valid() {
			http.Error(w, "Masuk untuk melihat pesanan.", 401)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pageNotFound(w)
			return
		}
		owner, err := verifiedOwner(p.store, r)
		if err != nil {
			authUnavailable(w)
			return
		}
		if owner {
			w.Header().Set("Content-Language", "en")
		}
		v := resolution{ID: id, buyer: b, Sandbox: p.sandbox != nil, Staff: owner, SignedIn: b.account > 0}
		err = p.loadResolution(r, &v)
		if errors.Is(err, sql.ErrNoRows) {
			pageNotFound(w)
			return
		}
		if err != nil {
			http.Error(w, adminWording(w, "Pesanan belum dapat dimuat.", "Could not load the order."), 500)
			return
		}
		if r.Method == "GET" {
			// Preserve agreed dates, but never offer an expired choice.
			if v.Choice == "" && !v.canWait() {
				v.OfferedDate = ""
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			if err := views.ExecuteTemplate(w, "resolution", v); err != nil {
				return
			}
			return
		}
		if v.Reference == "" {
			http.Error(w, adminWording(w, "Hubungi toko untuk menindaklanjuti pesanan ini.", "Review the order before taking further action."), http.StatusConflict)
			return
		}
		if v.Status != "late_paid" {
			http.Redirect(w, r, r.URL.Path, 303)
			return
		}
		if err = p.applyResolution(r, v); err != nil {
			if errors.Is(err, errResolutionConflict) {
				http.Error(w, adminWording(w, "Periksa kembali pilihan, tanggal, dan ketersediaan stok.", "Check the selected action, date and stock availability."), 409)
				return
			}
			http.Error(w, adminWording(w, "Penyelesaian belum selesai. Buka kembali pesanan untuk memeriksa status.", "The resolution is incomplete. Reopen the order to check its status."), 503)
			return
		}
		http.Redirect(w, r, r.URL.Path, 303)
	}
	mux.HandleFunc("GET /orders/{id}/resolution", page)
	mux.HandleFunc("POST /orders/{id}/resolution", page)
}

func (p orderResolution) loadResolution(r *http.Request, v *resolution) error {
	v.Today = time.Now().In(time.FixedZone("WIB", 7*3600)).Format(time.DateOnly)
	return p.store.QueryRowContext(r.Context(), `SELECT o.id,o.status,o.total,COALESCE(d.reference,''),
 COALESCE(s.offered_date,''),COALESCE(s.choice,''),COALESCE(s.refund_state,'') FROM orders o
 LEFT JOIN doku_attempts a ON a.order_id=o.id LEFT JOIN doku_activity d ON d.reference=a.reference AND d.kind='payment'
 LEFT JOIN payment_resolutions s ON s.order_id=o.id WHERE o.id=? AND (o.status='late_paid' OR s.order_id IS NOT NULL)
 AND (? OR o.account_id=? OR o.guest_browser_hash=?)`, v.ID, v.Staff, v.buyer.accountValue(), v.buyer.guest).
		Scan(&v.ID, &v.Status, &v.Total, &v.Reference, &v.OfferedDate, &v.Choice, &v.RefundState)
}

var errResolutionConflict = errors.New("unavailable resolution")

func (p orderResolution) applyResolution(r *http.Request, v resolution) error {
	ctx := r.Context()
	switch action := r.PostFormValue("action"); action {
	case "wait", "refund":
		return p.recordChoice(r, v, action, r.PostFormValue("date"))
	case "offer":
		day := r.PostFormValue("date")
		if _, err := time.Parse(time.DateOnly, day); !v.Staff || err != nil || day < v.Today {
			return errResolutionConflict
		}
		res, err := p.store.ExecContext(ctx, `INSERT INTO payment_resolutions(order_id,offered_date)
 SELECT ?1,?2 WHERE ?2>=date('now','+7 hours')
 ON CONFLICT(order_id) DO UPDATE SET offered_date=excluded.offered_date WHERE choice=''`, v.ID, day)
		return resolutionChanged(res, err)
	case "allocate":
		if !v.Staff || v.Choice != "wait" {
			return errResolutionConflict
		}
		ok, err := p.store.AllocateLatePaidStock(ctx, v.ID, time.Now().Unix())
		if err != nil {
			return err
		}
		if !ok {
			return errResolutionConflict
		}
		if p.sandbox != nil {
			p.sandbox.meta.recordPaidOrder(ctx, v.ID)
		}
		p.analytics.sendPurchaseForOrder(ctx, v.ID)
		return nil
	case "reconcile":
		if !v.Staff || v.Choice != "refund" || p.sandbox == nil {
			return errResolutionConflict
		}
		return p.sandbox.recheck(ctx, v.Reference)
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

func (v resolution) canWait() bool {
	_, err := time.Parse(time.DateOnly, v.OfferedDate)
	return err == nil && v.OfferedDate >= v.Today
}

// Only record a buyer preference. Staff allocate stock or reconcile the refund.
// Recheck ownership, payment and the offer at the write, including racing clients.
func (p orderResolution) recordChoice(r *http.Request, v resolution, choice, day string) error {
	if v.Staff || v.Status != "late_paid" || v.Reference == "" {
		return errResolutionConflict
	}
	if choice == "wait" {
		if day != v.OfferedDate || !v.canWait() {
			return errResolutionConflict
		}
	} else if choice != "refund" || day != "" {
		return errResolutionConflict
	}
	if v.Choice == choice {
		return nil
	}
	const eligible = `SELECT o.id FROM orders o JOIN doku_attempts a ON a.order_id=o.id
 JOIN doku_activity d ON d.reference=a.reference AND d.kind='payment'
 WHERE o.id=? AND o.status='late_paid' AND (o.account_id=? OR o.guest_browser_hash=?)`
	args := []any{v.ID, v.buyer.accountValue(), v.buyer.guest}
	if choice == "wait" {
		return resolutionChanged(p.store.ExecContext(r.Context(), `UPDATE payment_resolutions SET choice='wait'
 WHERE order_id IN (`+eligible+`) AND offered_date=? AND offered_date>=date('now','+7 hours') AND choice=''`, append(args, day)...))
	}
	return resolutionChanged(p.store.ExecContext(r.Context(), `INSERT INTO payment_resolutions(order_id,choice,refund_state)
 SELECT id,'refund','REQUESTED' FROM (`+eligible+`) WHERE true
 ON CONFLICT(order_id) DO UPDATE SET choice='refund',refund_state='REQUESTED' WHERE choice=''`, args...))
}
