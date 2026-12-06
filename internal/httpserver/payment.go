package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/xendit"
)

type payments struct {
	store                   *sqlite.Store
	sandbox                 *dokuPayments
	client                  xendit.Client
	token, business, origin string
}

func paymentRoutes(mux *http.ServeMux, store *sqlite.Store, views *template.Template, sandbox *dokuPayments) *payments {
	p := payments{store: store, sandbox: sandbox, client: xendit.Client{Key: os.Getenv("XENDIT_SECRET_KEY")}, token: os.Getenv("XENDIT_WEBHOOK_TOKEN"), business: os.Getenv("XENDIT_BUSINESS_ID"), origin: strings.TrimRight(os.Getenv("NARITA_PUBLIC_URL"), "/")}
	p.resolutionRoutes(mux, views)
	if sandbox != nil {
		sandbox.register(mux, views)
		return &p
	}
	mux.HandleFunc("POST /orders/{id}/pay", p.pay)
	mux.HandleFunc("POST /webhooks/xendit", p.webhook)
	mux.HandleFunc("POST /bon/{id}/bayar", p.payBon)
	mux.HandleFunc("POST /bon/{id}/periksa", p.checkBon)
	return &p
}

func (p *payments) configured() bool {
	origin, err := url.Parse(p.origin)
	return err == nil && origin.Scheme == "https" && origin.Host != "" && origin.User == nil && origin.Path == "" && origin.RawQuery == "" && origin.Fragment == "" && p.client.Key != "" && p.token != "" && p.business != ""
}

func (p *payments) pay(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	b, _ := requestBuyer(p.store, r)
	if !b.valid() {
		http.Error(w, "Masuk untuk membayar.", http.StatusUnauthorized)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		pageNotFound(w)
		return
	}
	var total, expires int64
	var status string
	err = p.store.QueryRowContext(r.Context(), "SELECT total,expires_at,status FROM orders WHERE id=? AND (account_id=? OR guest_browser_hash=?)", id, b.accountValue(), b.guest).Scan(&total, &expires, &status)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Pesanan belum dapat dimuat.", 500)
		return
	}
	now := time.Now().Unix()
	if status != "pending" || expires <= now {
		http.Redirect(w, r, fmt.Sprintf("/orders/%d", id), 303)
		return
	}
	if !p.configured() {
		paymentProblem(w, r, id, "tidak-tersedia", http.StatusServiceUnavailable)
		return
	}
	// Claim before calling Xendit: two tabs must never return different payable links.
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		http.Error(w, "Pembayaran belum tersedia.", 500)
		return
	}
	ref := "order-" + hex.EncodeToString(nonce[:])
	result, err := p.store.ExecContext(r.Context(), `INSERT INTO xendit_attempts(order_id,reference,created_at)
 VALUES(?,?,?) ON CONFLICT(order_id) DO UPDATE SET reference=excluded.reference,created_at=excluded.created_at
 WHERE session_id IS NULL AND created_at < ?`, id, ref, now, now-60)
	if err != nil {
		http.Error(w, "Pembayaran belum tersedia.", 500)
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		http.Error(w, "Pembayaran belum tersedia.", 500)
		return
	}
	if n == 0 {
		var existing sql.NullString
		if err = p.store.QueryRowContext(r.Context(), "SELECT checkout_url FROM xendit_attempts WHERE order_id=?", id).Scan(&existing); err != nil {
			http.Error(w, "Pembayaran belum tersedia.", 500)
			return
		}
		if !existing.Valid {
			w.Header().Set("Retry-After", "5")
			paymentProblem(w, r, id, "sedang-disiapkan", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, existing.String, 303)
		return
	}
	// Xendit requires at least ten minutes at creation. A late-opening shopper
	// still gets a checkout, while inventory always uses the original deadline.
	sessionExpiry := time.Unix(expires, 0)
	if minimum := time.Now().Add(11 * time.Minute); sessionExpiry.Before(minimum) {
		sessionExpiry = minimum
	}
	session, err := p.client.CreateSession(r.Context(), ref, total, sessionExpiry, fmt.Sprintf("%s/orders/%d", p.origin, id))
	if err != nil || session.BusinessID != p.business {
		paymentProblem(w, r, id, "gagal", http.StatusBadGateway)
		return
	}
	// A superseded request cannot publish its checkout URL.
	result, err = p.store.ExecContext(r.Context(), "UPDATE xendit_attempts SET session_id=?, checkout_url=? WHERE reference=? AND session_id IS NULL", session.ID, session.URL, ref)
	if err != nil {
		http.Error(w, "Pembayaran belum tersedia.", 500)
		return
	}
	if n, err = result.RowsAffected(); err != nil || n != 1 {
		http.Error(w, "Coba buka kembali pesanan.", 409)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, session.URL, 303)
}

var orderPaymentNotices = map[string]string{
	"tidak-tersedia":   "Pembayaran belum tersedia.",
	"sedang-disiapkan": "Tautan pembayaran sedang disiapkan. Tunggu sebentar, lalu coba lagi.",
	"gagal":            "Tautan pembayaran belum tersedia. Coba lagi dari pesanan ini.",
}

func paymentProblem(w http.ResponseWriter, r *http.Request, id int64, code string, status int) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, fmt.Sprintf("/orders/%d?pembayaran=%s", id, code), http.StatusSeeOther)
		return
	}
	http.Error(w, orderPaymentNotices[code], status)
}

var errPaymentMismatch = errors.New("payment does not match the order")

func (p *payments) webhook(w http.ResponseWriter, r *http.Request) {
	if p.token == "" || p.business == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("x-callback-token")), []byte(p.token)) != 1 {
		http.Error(w, "Unauthorized", 401)
		return
	}
	var event struct {
		Event    string          `json:"event"`
		Business string          `json:"business_id"`
		Data     json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&event); err != nil {
		http.Error(w, "Invalid payload", 400)
		return
	}
	if event.Business != p.business {
		http.Error(w, "Unauthorized", 401)
		return
	}
	if event.Event != "payment_session.completed" {
		w.WriteHeader(200)
		return
	}
	var data xendit.Session
	if err := json.Unmarshal(event.Data, &data); err != nil || data.BusinessID != p.business || data.ID == "" || data.PaymentID == "" || data.Reference == "" || data.Currency != "IDR" || data.Amount <= 0 || data.Status != "COMPLETED" || data.Type != "PAY" {
		http.Error(w, "Invalid payment", 422)
		return
	}
	err := p.confirm(r.Context(), data)
	if errors.Is(err, errPaymentMismatch) {
		http.Error(w, "Payment mismatch", 422)
		return
	}
	if err != nil {
		http.Error(w, "Confirmation unavailable", 503)
		return
	}
	w.WriteHeader(200)
}

func (p *payments) confirm(ctx context.Context, data xendit.Session) error {
	if strings.HasPrefix(data.Reference, "bon-") {
		return p.confirmBon(ctx, data)
	}
	tx, err := p.store.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = sqlite.ReleaseExpiredOrders(ctx, tx, time.Now().Unix()); err != nil {
		return err
	}
	var id, amount int64
	var status, sessionID string
	var paidID sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT o.id,o.total,o.status,COALESCE(a.session_id,''),a.payment_id FROM xendit_attempts a JOIN orders o ON o.id=a.order_id WHERE a.reference=?`, data.Reference).Scan(&id, &amount, &status, &sessionID, &paidID)
	if errors.Is(err, sql.ErrNoRows) {
		return errPaymentMismatch
	}
	if err != nil {
		return err
	}
	if sessionID != data.ID || amount != data.Amount {
		return errPaymentMismatch
	}
	if paidID.Valid {
		if paidID.String == data.PaymentID {
			return nil
		}
		return errPaymentMismatch
	}
	if status != "pending" && status != "expired" {
		return errPaymentMismatch
	}
	next := "paid"
	if status == "expired" {
		secured, err := reservePaidLines(ctx, tx, id)
		if err != nil {
			return err
		}
		if !secured {
			next = "late_paid"
		}
	}
	if _, err = tx.ExecContext(ctx, "UPDATE xendit_attempts SET payment_id=? WHERE order_id=?", data.PaymentID, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE orders SET status=? WHERE id=?", next, id); err != nil {
		return err
	}
	return tx.Commit()
}

// The caller holds the SQLite write transaction throughout the availability check.
func reservePaidLines(ctx context.Context, tx *sql.Tx, id int64) (bool, error) {
	var count, available int
	err := tx.QueryRowContext(ctx, `SELECT COUNT(*),COUNT(CASE WHEN s.kg>=l.kg THEN 1 END) FROM order_lines l LEFT JOIN online_stock s ON s.variant=l.variant WHERE l.order_id=?`, id).Scan(&count, &available)
	if err != nil {
		return false, err
	}
	if count == 0 {
		return false, errors.New("order has no items")
	}
	if available != count {
		return false, nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE online_stock SET kg=online_stock.kg-l.kg FROM order_lines l WHERE l.order_id=? AND online_stock.variant=l.variant`, id)
	return err == nil, err
}
