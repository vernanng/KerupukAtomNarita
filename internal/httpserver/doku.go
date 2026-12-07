package httpserver

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
)

type dokuPayments struct {
	store          *sqlite.Store
	client         doku.Client
	origin         string
	ready          bool
	privateInquiry bool
}

// ValidateDokuConfiguration lets server startup reject an invalid provider
// environment before opening its SQLite file.
func ValidateDokuConfiguration() error {
	_, err := configuredDoku(nil)
	return err
}

func configuredDoku(store *sqlite.Store) (*dokuPayments, error) {
	mode := os.Getenv("NARITA_DOKU_MODE")
	endpoint := os.Getenv("DOKU_API_BASE_URL")
	if endpoint != "" && endpoint != doku.APIOrigin {
		return nil, errors.New("DOKU_API_BASE_URL must be the official DOKU sandbox origin")
	}
	if mode == "" {
		return nil, nil
	}
	if mode != "sandbox" {
		return nil, errors.New("NARITA_DOKU_MODE only accepts sandbox")
	}
	origin := strings.TrimRight(os.Getenv("DOKU_SANDBOX_RETURN_ORIGIN"), "/")
	localReturn := false
	if origin != "" {
		u, err := url.Parse(origin)
		if err == nil {
			localReturn = u.Hostname() == "127.0.0.1" || u.Hostname() == "::1" || u.Hostname() == "localhost"
		}
		if err != nil || (u.Scheme != "https" && !(localReturn && u.Scheme == "http")) || u.Hostname() == "" || u.User != nil ||
			u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return nil, errors.New("DOKU_SANDBOX_RETURN_ORIGIN must be HTTPS or a loopback HTTP origin")
		}
	}
	c := doku.Client{Merchant: os.Getenv("DOKU_SANDBOX_CLIENT_ID"), Secret: os.Getenv("DOKU_SANDBOX_SECRET_KEY")}
	if (c.Merchant != "" || c.Secret != "") && !c.Configured() {
		return nil, errors.New("DOKU sandbox credential configuration is incomplete or invalid")
	}
	privateInquiry := os.Getenv("DOKU_SANDBOX_PRIVATE_INQUIRY") == "true"
	callbackReady := os.Getenv("DOKU_SANDBOX_CALLBACK_READY") == "true"
	if privateInquiry && callbackReady {
		return nil, errors.New("DOKU sandbox private inquiry and callback readiness cannot both be enabled")
	}
	return &dokuPayments{
		store: store, client: c, origin: origin, privateInquiry: privateInquiry,
		ready: c.Configured() && origin != "" && (localReturn || privateInquiry || callbackReady),
	}, nil
}

func (p *dokuPayments) register(mux *http.ServeMux, views *template.Template) {
	mux.HandleFunc("POST /orders/{id}/pay", func(w http.ResponseWriter, r *http.Request) { p.start(w, r, false) })
	mux.HandleFunc("POST /bon/{id}/bayar", func(w http.ResponseWriter, r *http.Request) { p.start(w, r, true) })
	mux.HandleFunc("POST /bon/{id}/periksa", p.checkBon)
	if !p.privateInquiry {
		mux.HandleFunc("POST /webhooks/doku", p.webhook)
	}
	p.registerReview(mux, views)
}

type dokuAttempt struct {
	Ref, RequestID, Currency, State, URL string
	Order, Pickup, Amount                int64
	Minutes                              int
}

const dokuAttemptFields = `reference,request_id,currency,state,checkout_url,COALESCE(order_id,0),COALESCE(pickup_id,0),amount,checkout_minutes`

func scanDokuAttempt(row *sql.Row) (a dokuAttempt, err error) {
	err = row.Scan(&a.Ref, &a.RequestID, &a.Currency, &a.State, &a.URL, &a.Order, &a.Pickup, &a.Amount, &a.Minutes)
	return
}

func (p *dokuPayments) start(w http.ResponseWriter, r *http.Request, installment bool) {
	w.Header().Set("Cache-Control", "no-store")
	b, _ := requestBuyer(p.store, r)
	if !b.valid() || installment && b.account <= 0 {
		http.Error(w, "Masuk untuk membayar.", 401)
		return
	}
	id, err := bonID(r)
	if err != nil {
		pageNotFound(w)
		return
	}
	if !p.ready {
		http.Error(w, "Pembayaran DOKU Sandbox belum tersedia.", 503)
		return
	}
	var amount int64
	if installment {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err = r.ParseForm(); err != nil {
			bonError(w, bon.ErrInvalid)
			return
		}
		amount, err = bonNumber(r.PostForm.Get("amount"))
		if err != nil {
			bonError(w, err)
			return
		}
	}
	a, err := p.claim(r.Context(), b, id, amount, installment)
	if err != nil {
		if !installment && errors.Is(err, bon.ErrState) {
			http.Redirect(w, r, fmt.Sprintf("/orders/%d", id), 303)
			return
		}
		bonError(w, err)
		return
	}
	if a.URL == "" {
		path := fmt.Sprintf("/orders/%d", id)
		if installment {
			path = fmt.Sprintf("/bon/%d", id)
		}
		a.URL, err = p.client.Checkout(r.Context(), doku.Order{Reference: a.Ref, Amount: doku.Amount(a.Amount), Currency: a.Currency}, a.RequestID, p.origin+path, a.Minutes)
		if err == nil {
			err = resolutionChanged(p.store.ExecContext(r.Context(), `UPDATE doku_attempts SET checkout_url=?
				WHERE reference=? AND state='pending' AND checkout_url=''`, a.URL, a.Ref))
		}
		if err != nil {
			if !installment {
				dokuLinkUnavailable(w, r, id)
			} else {
				http.Error(w, "Tautan belum tersedia. Periksa status sebelum mencoba lagi.", 502)
			}
			return
		}
	}
	if !doku.CheckoutURL(a.URL) {
		http.Error(w, "Tautan DOKU Sandbox tidak valid.", 502)
		return
	}
	http.Redirect(w, r, a.URL, 303)
}

func (p *dokuPayments) claim(ctx context.Context, b checkoutBuyer, id, amount int64, installment bool) (dokuAttempt, error) {
	var a dokuAttempt
	tx, err := p.store.BeginTx(ctx, nil)
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	minutes := 60
	// An unresolved historical claim could still have collected funds.
	var priorPayment bool
	var orderID, pickupID any
	if installment {
		pickupID = id
		var due int64
		err = tx.QueryRowContext(ctx, `SELECT b.due, EXISTS(SELECT 1 FROM bon_payment_attempts x
			WHERE x.pickup_id=b.id AND x.state IN ('creating','open'))
			FROM bon_balances b WHERE b.id=? AND b.account_id=?`, id, b.accountValue()).Scan(&due, &priorPayment)
		if err != nil {
			return a, err
		}
		if amount <= 0 || amount > due {
			return a, bon.ErrAmount
		}
		a, err = scanDokuAttempt(tx.QueryRowContext(ctx, `SELECT `+dokuAttemptFields+` FROM doku_attempts WHERE pickup_id=? AND state='pending'`, id))
	} else {
		orderID = id
		var status string
		var expires int64
		err = tx.QueryRowContext(ctx, `SELECT total,status,expires_at,EXISTS(SELECT 1 FROM xendit_attempts x WHERE x.order_id=o.id AND x.payment_id IS NULL)
			FROM orders o WHERE id=? AND (account_id=? OR guest_browser_hash=?)`, id, b.accountValue(), b.guest).Scan(&amount, &status, &expires, &priorPayment)
		if err != nil {
			return a, err
		}
		if status != "pending" || expires <= now {
			return a, bon.ErrState
		}
		minutes = int((expires - now + 59) / 60)
		a, err = scanDokuAttempt(tx.QueryRowContext(ctx, `SELECT `+dokuAttemptFields+` FROM doku_attempts WHERE order_id=?`, id))
	}
	if priorPayment {
		return a, bon.ErrPending
	}
	if errors.Is(err, sql.ErrNoRows) {
		ref, err := doku.NewReference()
		if err != nil {
			return a, err
		}
		request, err := doku.NewReference()
		if err != nil {
			return a, err
		}
		a = dokuAttempt{Ref: "N" + ref, RequestID: request, Amount: amount, Currency: "IDR", State: "pending", Minutes: minutes}
		if _, err = tx.ExecContext(ctx, `INSERT INTO doku_attempts(reference,request_id,order_id,pickup_id,amount,currency,checkout_minutes)
			VALUES(?,?,?,?,?,?,?)`, a.Ref, a.RequestID, orderID, pickupID, a.Amount, a.Currency, a.Minutes); err != nil {
			return a, err
		}
	} else if err != nil {
		return a, err
	}
	if a.Amount != amount || a.State != "pending" {
		return a, bon.ErrPending
	}
	if a.URL == "" {
		// Keep the invoice and request ID stable after uncertain network outcomes.
		res, err := tx.ExecContext(ctx, `UPDATE doku_attempts SET creating_at=? WHERE reference=?
			AND (creating_at IS NULL OR creating_at<=?)`, now, a.Ref, now-60)
		if err != nil {
			return a, err
		}
		count, err := res.RowsAffected()
		if err != nil {
			return a, err
		}
		if count != 1 {
			return a, bon.ErrPending
		}
	}
	return a, tx.Commit()
}

func (p *dokuPayments) webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		http.Error(w, "Invalid notification", 400)
		return
	}
	if !p.client.VerifyNotification(r.Header, body) {
		http.Error(w, "Unauthorized", 401)
		return
	}
	var event doku.Event
	if json.Unmarshal(body, &event) != nil || !doku.ValidReference(event.Order.Reference) {
		http.Error(w, "Invalid notification", 400)
		return
	}
	sum := sha256.Sum256(body)
	if err := p.recordEvent(r.Context(), event, "notification", r.Header.Get("Request-Id"), hex.EncodeToString(sum[:])); err != nil {
		http.Error(w, "Confirmation unavailable", 503)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (p *dokuPayments) recordEvent(ctx context.Context, event doku.Event, source, requestID, digest string) error {
	tx, err := p.store.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var priorDigest, priorRef, priorOutcome string
	err = tx.QueryRowContext(ctx, `SELECT digest,reference,outcome FROM doku_events WHERE source=? AND request_id=? ORDER BY id LIMIT 1`, source, requestID).Scan(&priorDigest, &priorRef, &priorOutcome)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	outcome := "request_conflict"
	retry := err == nil && priorDigest == digest && priorOutcome == "refund_unconfirmed"
	if err == nil && priorDigest == digest && !retry {
		return nil
	}
	if priorDigest == "" || retry {
		outcome, err = p.applyEvent(ctx, tx, event, source)
		if err != nil {
			return err
		}
	}
	ref := event.Order.Reference
	if outcome == "request_conflict" {
		ref = priorRef
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO doku_events(source,request_id,digest,reference,provider_reference,status,currency,amount,outcome)
		VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(source,request_id,digest) DO UPDATE SET outcome=excluded.outcome`, source, requestID, digest, ref, event.Transaction.OriginalRequest, event.Transaction.Status, event.Order.Currency, int64(event.Order.Amount), outcome); err != nil {
		return err
	}
	return tx.Commit()
}

func (p *dokuPayments) applyEvent(ctx context.Context, tx *sql.Tx, event doku.Event, source string) (string, error) {
	a, err := scanDokuAttempt(tx.QueryRowContext(ctx, `SELECT `+dokuAttemptFields+` FROM doku_attempts WHERE reference=?`, event.Order.Reference))
	if errors.Is(err, sql.ErrNoRows) {
		return "unmatched", nil
	}
	if err != nil {
		return "", err
	}
	currency := event.Order.Currency
	// The Indonesian DOKU VA status omits currency. Its signed invoice status
	// identifies the original Checkout whose signed response confirmed IDR.
	if currency == "" && source == "status" && event.Transaction.Status == "SUCCESS" &&
		event.Service.ID == "VIRTUAL_ACCOUNT" && event.Channel.ID == "VIRTUAL_ACCOUNT_DOKU" &&
		a.Currency == "IDR" && doku.CheckoutURL(a.URL) {
		currency = a.Currency
	}
	if currency == "" {
		return "currency_unconfirmed", nil
	}
	if currency != a.Currency {
		return "currency_mismatch", nil
	}
	if int64(event.Order.Amount) != a.Amount {
		return "amount_mismatch", nil
	}
	t := event.Transaction
	isRefund := t.Status == "REFUNDED"
	if isRefund && t.Type != "FULL_REFUND" {
		return "refund_unconfirmed", nil
	}
	if !doku.ValidReference(t.OriginalRequest) || (!isRefund && t.OriginalRequest != a.RequestID) {
		return "reference_mismatch", nil
	}
	switch t.Status {
	case "EXPIRED":
		if source == "status" {
			_, err = tx.ExecContext(ctx, `UPDATE doku_attempts SET state='expired' WHERE reference=? AND state='pending'`, a.Ref)
		}
		return "observed", err
	case "PENDING", "FAILED", "REDIRECT", "TIMEOUT":
		return "observed", nil
	case "SUCCESS":
		// Checkout receives a variety of channel payloads. An explicit non-
		// capture transaction type (such as authorization) is not a receipt.
		switch t.Type {
		case "", "PAYMENT", "SALE", "CAPTURE", "PAY":
		default:
			return "unsupported_activity", nil
		}
	case "REFUNDED":
	default:
		return "unsupported_activity", nil
	}
	if !doku.ValidReference(event.Channel.ID) {
		return "channel_missing", nil
	}
	happened, err := time.Parse(time.RFC3339Nano, t.Date)
	if err != nil {
		return "time_missing", nil
	}
	kind := "payment"
	if isRefund {
		kind = "refund"
	}
	var receiptRef, receiptChannel string
	err = tx.QueryRowContext(ctx, `SELECT provider_reference,channel FROM doku_activity WHERE reference=? AND kind=?`, a.Ref, kind).Scan(&receiptRef, &receiptChannel)
	if err == nil {
		if receiptRef != t.OriginalRequest || receiptChannel != event.Channel.ID {
			return "reference_mismatch", nil
		}
		return "duplicate", nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if isRefund {
		var eligible bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM payment_resolutions r JOIN orders o ON o.id=r.order_id
			JOIN doku_activity a ON a.reference=? AND a.kind='payment'
			WHERE r.order_id=? AND r.choice='refund' AND o.status='late_paid' AND a.channel=? AND a.happened_at<=?)`, a.Ref, a.Order, event.Channel.ID, happened.Unix()).Scan(&eligible)
		if err != nil {
			return "", err
		}
		if !eligible || a.State != "paid" || t.OriginalRequest == a.RequestID {
			return "refund_unconfirmed", nil
		}
	} else if a.Pickup != 0 {
		var due, reserved int64
		err = tx.QueryRowContext(ctx, `SELECT due,COALESCE((SELECT SUM(amount) FROM doku_attempts
			WHERE pickup_id=b.id AND reference<>? AND state='pending'),0) FROM bon_balances b WHERE b.id=?`, a.Ref, a.Pickup).Scan(&due, &reserved)
		if err != nil {
			return "", err
		}
		if a.Amount > due-reserved {
			return "balance_mismatch", nil
		}
	} else {
		if err = sqlite.ReleaseExpiredOrders(ctx, tx, time.Now().Unix()); err != nil {
			return "", err
		}
		var status string
		if err = tx.QueryRowContext(ctx, `SELECT status FROM orders WHERE id=? AND total=?`, a.Order, a.Amount).Scan(&status); err != nil {
			return "", err
		}
		if status != "expired" && status != "pending" {
			return "state_mismatch", nil
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO doku_activity(reference,kind,provider_reference,amount,channel,happened_at,source)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(provider_reference) DO NOTHING`, a.Ref, kind, t.OriginalRequest, a.Amount, event.Channel.ID, happened.Unix(), source)
	if err != nil {
		return "", err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "reference_mismatch", nil
	}
	next := "paid"
	switch {
	case isRefund:
		next = "refunded"
		if _, err = tx.ExecContext(ctx, `UPDATE payment_resolutions SET refund_state='SUCCEEDED',provider_reference=? WHERE order_id=?`, t.OriginalRequest, a.Order); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `UPDATE orders SET status='refunded' WHERE id=?`, a.Order)
	case a.Pickup != 0:
		_, err = tx.ExecContext(ctx, `INSERT INTO bon_receipts(pickup_id,amount,channel,reference,created_at) VALUES(?,?,'doku',?,?)`, a.Pickup, a.Amount, a.Ref, happened.Unix())
	default:
		orderStatus := "paid"
		var expired bool
		if err = tx.QueryRowContext(ctx, `SELECT status='expired' FROM orders WHERE id=?`, a.Order).Scan(&expired); err != nil {
			return "", err
		}
		if expired {
			secured, err := sqlite.ReservePaidLines(ctx, tx, a.Order)
			if err != nil {
				return "", err
			}
			if !secured {
				orderStatus = "late_paid"
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE orders SET status=? WHERE id=?`, orderStatus, a.Order)
	}
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `UPDATE doku_attempts SET state=? WHERE reference=?`, next, a.Ref)
	return "verified", err
}

func (p *dokuPayments) recheck(ctx context.Context, ref string) error {
	if !p.client.Configured() || !doku.ValidReference(ref) {
		return bon.ErrInvalid
	}
	now := time.Now().Unix()
	res, err := p.store.ExecContext(ctx, `UPDATE doku_attempts SET checked_at=? WHERE reference=? AND created_at<=?
		AND COALESCE(checked_at,0)<=?`, now, ref, now-60, now-60)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return bon.ErrPending
	}
	request, err := doku.NewReference()
	if err != nil {
		return err
	}
	event, err := p.client.Status(ctx, ref, request)
	if err != nil {
		return err
	}
	return p.recordEvent(ctx, event, "status", request, "status")
}

func (p *dokuPayments) checkBon(w http.ResponseWriter, r *http.Request) {
	account, role, ok := currentAccount(p.store, r)
	if !ok {
		http.Error(w, "Masuk untuk memeriksa cicilan.", 401)
		return
	}
	id, err := bonID(r)
	if err != nil {
		bonError(w, err)
		return
	}
	var ref string
	err = p.store.QueryRowContext(r.Context(), `SELECT a.reference FROM doku_attempts a JOIN bon_pickups b ON b.id=a.pickup_id
		WHERE b.id=? AND (b.account_id=? OR ? IN ('staff','owner')) AND a.state='pending'`, id, account, role).Scan(&ref)
	if err == nil {
		err = p.recheck(r.Context(), ref)
	}
	if err != nil {
		bonError(w, err)
		return
	}
	bonRedirect(w, r, id)
}

func wibPaymentTime(seconds int64) string {
	if seconds == 0 {
		return "Belum diketahui"
	}
	return time.Unix(seconds, 0).In(time.FixedZone("WIB", 7*3600)).Format("02-01-2006 15:04 WIB")
}

func dokuEntity(order, pickup int64) string {
	if order != 0 {
		return "Pesanan #" + strconv.FormatInt(order, 10)
	}
	if pickup != 0 {
		return "Pengambilan Bon #" + strconv.FormatInt(pickup, 10)
	}
	return "Belum cocok"
}
