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
	"log"
	"net"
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
	c := doku.Client{Production: mode == "production"}
	if endpoint := os.Getenv("DOKU_API_BASE_URL"); endpoint != "" && endpoint != c.APIOrigin() {
		return nil, errors.New("DOKU_API_BASE_URL does not match the selected environment")
	}
	if mode == "" {
		return nil, nil
	}
	if mode != "sandbox" && !c.Production {
		return nil, errors.New("unknown NARITA_DOKU_MODE")
	}
	if c.Production {
		c.Merchant, c.Secret = os.Getenv("DOKU_PRODUCTION_CLIENT_ID"), os.Getenv("DOKU_PRODUCTION_SECRET_KEY")
		if !c.Configured() || os.Getenv("DOKU_SANDBOX_CLIENT_ID") != "" || os.Getenv("DOKU_SANDBOX_SECRET_KEY") != "" || os.Getenv("DOKU_SANDBOX_RETURN_ORIGIN") != "" || os.Getenv("DOKU_SANDBOX_PRIVATE_INQUIRY") == "true" || os.Getenv("DOKU_SANDBOX_CALLBACK_READY") == "true" {
			return nil, errors.New("production requires dedicated DOKU credentials and no sandbox configuration")
		}
		origin, err := canonicalGoogleOrigin(os.Getenv("NARITA_PUBLIC_URL"))
		if err != nil || origin.Scheme != "https" || net.ParseIP(origin.Hostname()) != nil || !strings.Contains(origin.Hostname(), ".") || strings.HasSuffix(strings.ToLower(origin.Hostname()), ".localhost") || origin.Port() != "" || os.Getenv("DOKU_PRODUCTION_CALLBACK_READY") != "true" {
			return nil, errors.New("production requires a canonical public HTTPS origin and configured DOKU notifications")
		}
		return &dokuPayments{store: store, client: c, origin: origin.String(), ready: true}, nil
	}
	if os.Getenv("DOKU_PRODUCTION_CLIENT_ID") != "" || os.Getenv("DOKU_PRODUCTION_SECRET_KEY") != "" || os.Getenv("DOKU_PRODUCTION_CALLBACK_READY") == "true" {
		return nil, errors.New("sandbox cannot use production settings")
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
	c.Merchant, c.Secret = os.Getenv("DOKU_SANDBOX_CLIENT_ID"), os.Getenv("DOKU_SANDBOX_SECRET_KEY")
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
		http.Error(w, "Pembayaran DOKU belum tersedia.", 503)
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
	a, err := p.store.ClaimDokuAttempt(r.Context(), b.accountValue(), b.guest, id, amount, installment, time.Now().Unix())
	if err != nil {
		if !installment {
			switch {
			case errors.Is(err, sql.ErrNoRows):
				pageNotFound(w)
				return
			case errors.Is(err, sqlite.ErrDokuOrderNotPayable):
				http.Redirect(w, r, fmt.Sprintf("/orders/%d", id), http.StatusSeeOther)
				return
			case errors.Is(err, sqlite.ErrDokuPending):
				if acceptsHTML(r) {
					http.Redirect(w, r, fmt.Sprintf("/orders/%d?pembayaran=menunggu", id), http.StatusSeeOther)
					return
				}
				http.Error(w, bon.ErrPending.Error(), http.StatusConflict)
				return
			default:
				log.Printf("doku order %d: %v", id, err)
				http.Error(w, "Pembayaran belum bisa diproses.", http.StatusInternalServerError)
				return
			}
		}
		switch {
		case errors.Is(err, sqlite.ErrDokuAmount):
			err = bon.ErrAmount
		case errors.Is(err, sqlite.ErrDokuPending):
			if acceptsHTML(r) {
				http.Redirect(w, r, fmt.Sprintf("/bon/%d?pembayaran=menunggu", id), http.StatusSeeOther)
				return
			}
			err = bon.ErrPending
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
				dokuBonLinkUnavailable(w, r, id)
			}
			return
		}
	}
	if !p.client.CheckoutURL(a.URL) {
		http.Error(w, "Tautan DOKU tidak valid.", 502)
		return
	}
	http.Redirect(w, r, a.URL, 303)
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
	if err := p.store.RecordDokuEvent(r.Context(), event, "notification", r.Header.Get("Request-Id"), hex.EncodeToString(sum[:])); err != nil {
		http.Error(w, "Confirmation unavailable", 503)
		return
	}
	w.WriteHeader(http.StatusOK)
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
	return p.store.RecordDokuEvent(ctx, event, "status", request, "status")
}

func (p *dokuPayments) checkBon(w http.ResponseWriter, r *http.Request) {
	account, _, ok := currentAccount(p.store, r)
	if !ok {
		http.Error(w, "Masuk untuk memeriksa cicilan.", 401)
		return
	}
	id, err := bonID(r)
	if err != nil {
		bonError(w, err)
		return
	}
	owner, err := verifiedOwner(p.store, r)
	if err != nil {
		bonError(w, err)
		return
	}
	if owner {
		w.Header().Set("Content-Language", "en")
	}
	var ref string
	err = p.store.QueryRowContext(r.Context(), `SELECT a.reference FROM doku_attempts a JOIN bon_pickups b ON b.id=a.pickup_id
		WHERE b.id=? AND (b.account_id=? OR ?) AND a.state='pending'`, id, account, owner).Scan(&ref)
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

func adminPaymentTime(seconds int64) string {
	if seconds == 0 {
		return "Unknown"
	}
	return wibPaymentTime(seconds)
}
