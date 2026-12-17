package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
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
	"strings"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/doku"
	"example.com/go-web-app/internal/sqlite"
)

type dokuPayments struct {
	store          *sqlite.Store
	meta           *metaEvents
	client         doku.Client
	origin         string
	ready          bool
	privateInquiry bool
	analytics      *storeAnalytics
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
	mux.HandleFunc("POST /orders/{id}/periksa", p.checkOrder)
	mux.HandleFunc("GET /orders/{id}/terima-kasih/{token}", func(w http.ResponseWriter, r *http.Request) { p.orderReturn(w, r, views) })
	mux.HandleFunc("POST /orders/{id}/terima-kasih/{token}/periksa", p.checkOrderReturn)
	mux.HandleFunc("POST /bon/{id}/bayar", func(w http.ResponseWriter, r *http.Request) { p.start(w, r, true) })
	mux.HandleFunc("POST /bon/{id}/periksa", p.checkBon)
	if !p.privateInquiry {
		mux.HandleFunc("POST /webhooks/doku", p.webhook)
	}
}

func dokuReturnToken(secret string, orderID int64, reference, requestID string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "narita-doku-return:%d:%s:%s", orderID, reference, requestID)
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

func (p *dokuPayments) validReturnAttempt(ctx context.Context, orderID int64, rawToken string) (string, bool, error) {
	if !p.client.Configured() || len(rawToken) != 32 {
		return "", false, nil
	}
	var ref, reqID string
	err := p.store.QueryRowContext(ctx, `SELECT reference, request_id FROM doku_attempts WHERE order_id=?`, orderID).Scan(&ref, &reqID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	expected := dokuReturnToken(p.client.Secret, orderID, ref, reqID)
	return ref, subtle.ConstantTimeCompare([]byte(rawToken), []byte(expected)) == 1, nil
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
	paymentURL, _, err := p.openCheckout(r.Context(), id, a, installment)
	if errors.Is(err, errDokuInvalidCheckoutURL) {
		http.Error(w, "Tautan DOKU tidak valid.", 502)
		return
	}
	if err != nil {
		if !installment {
			dokuLinkUnavailable(w, r, id)
		} else {
			dokuBonLinkUnavailable(w, r, id)
		}
		return
	}
	if !installment {
		p.meta.addPaymentInfo(w, r, id)
		p.analytics.sendAddPaymentInfo(r.Context(), r, id)
	}
	http.Redirect(w, r, paymentURL, 303)
}

var errDokuInvalidCheckoutURL = errors.New("invalid DOKU checkout URL")

func (p *dokuPayments) openCheckout(ctx context.Context, id int64, a sqlite.DokuAttempt, installment bool) (paymentURL, returnURL string, err error) {
	path := fmt.Sprintf("/orders/%d/terima-kasih/%s", id, dokuReturnToken(p.client.Secret, id, a.Ref, a.RequestID))
	if installment {
		path = fmt.Sprintf("/bon/%d", id)
	}
	returnURL = p.origin + path
	if a.URL == "" {
		details := p.checkoutDetails(ctx, id, a.Amount, installment)
		a.URL, err = p.client.Checkout(ctx, doku.Order{Reference: a.Ref, Amount: doku.Amount(a.Amount), Currency: a.Currency}, a.RequestID, returnURL, a.Minutes, details)
		if err != nil {
			return "", "", err
		}
		if err = resolutionChanged(p.store.ExecContext(ctx, `UPDATE doku_attempts SET checkout_url=?
			WHERE reference=? AND state='pending' AND checkout_url=''`, a.URL, a.Ref)); err != nil {
			return "", "", err
		}
	}
	if !p.client.CheckoutURL(a.URL) {
		return "", "", errDokuInvalidCheckoutURL
	}
	return a.URL, returnURL, nil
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
	p.meta.recordPaidDokuReference(r.Context(), event.Order.Reference)
	if orderID, err := p.store.OrderIDForDokuReference(r.Context(), event.Order.Reference); err == nil && orderID > 0 {
		p.analytics.sendPurchaseForOrder(r.Context(), orderID)
	}
	w.WriteHeader(http.StatusOK)
}

func (p *dokuPayments) recheck(ctx context.Context, ref string) error {
	return p.recheckWithCooldown(ctx, ref, 60, 60)
}

func (p *dokuPayments) recheckWithCooldown(ctx context.Context, ref string, minAge, cooldown int64) error {
	if !p.client.Configured() || !doku.ValidReference(ref) {
		return bon.ErrInvalid
	}
	now := time.Now().Unix()
	res, err := p.store.ExecContext(ctx, `UPDATE doku_attempts SET checked_at=? WHERE reference=? AND created_at<=?
		AND COALESCE(checked_at,0)<=?`, now, ref, now-minAge, now-cooldown)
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
	if err := p.store.RecordDokuEvent(ctx, event, "status", request, "status"); err != nil {
		return err
	}
	p.meta.recordPaidDokuReference(ctx, event.Order.Reference)
	if orderID, lookupErr := p.store.OrderIDForDokuReference(ctx, event.Order.Reference); lookupErr == nil && orderID > 0 {
		p.analytics.sendPurchaseForOrder(ctx, orderID)
	}
	return nil
}

func (p *dokuPayments) orderReturn(w http.ResponseWriter, r *http.Request, views *template.Template) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	id, err := bonID(r)
	if err != nil {
		pageNotFound(w)
		return
	}
	rawToken := r.PathValue("token")
	_, ok, err := p.validReturnAttempt(r.Context(), id, rawToken)
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	if !ok {
		pageNotFound(w)
		return
	}
	b, _ := requestBuyer(p.store, r)
	if b.valid() {
		var owns bool
		err = p.store.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM orders WHERE id=? AND (account_id=? OR guest_browser_hash=?))`,
			id, b.accountValue(), b.guest).Scan(&owns)
		if err != nil {
			http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
			return
		}
		if owns {
			target := fmt.Sprintf("/orders/%d?terima_kasih=1", id)
			switch periksa := r.URL.Query().Get("periksa"); periksa {
			case "tunggu", "gagal", "menunggu":
				target += "&periksa=" + periksa
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		}
	}
	o, err := loadOrderSummary(r, p.store, id, p.ready, b.account > 0, nil)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	o.Address = ""
	o.ShippingProvince = ""
	o.RecipientName = ""
	o.ThankYou = true
	o.ReturnView = true
	o.CheckAction = fmt.Sprintf("/orders/%d/terima-kasih/%s/periksa", o.ID, rawToken)
	applyOrderNotices(&o, r.URL.Query())
	// Allow browsers to send the real Origin header on same-origin status-check POSTs while stripping referrers cross-origin.
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = views.ExecuteTemplate(w, "order-status", o)
}

func canCheckDokuOrder(status, ref, attemptState string) bool {
	// Inventory expiry can precede the provider's final payment result.
	return (status == "pending" || status == "expired") && ref != "" && attemptState == "pending"
}

func (p *dokuPayments) performOrderStatusCheck(ctx context.Context, orderID int64, status, ref, attemptState string) (string, error) {
	if !canCheckDokuOrder(status, ref, attemptState) {
		return "", nil
	}
	err := p.recheckWithCooldown(ctx, ref, 0, 15)
	if errors.Is(err, bon.ErrPending) {
		return "tunggu", nil
	}
	if err != nil {
		return "gagal", nil
	}
	if err := p.store.QueryRowContext(ctx, `SELECT o.status,a.state FROM orders o JOIN doku_attempts a ON a.order_id=o.id WHERE o.id=? AND a.reference=?`, orderID, ref).Scan(&status, &attemptState); err != nil {
		return "", err
	}
	if canCheckDokuOrder(status, ref, attemptState) {
		return "menunggu", nil
	}
	return "", nil
}

func (p *dokuPayments) checkOrder(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	b, _ := requestBuyer(p.store, r)
	if !b.valid() {
		http.Error(w, "Masuk untuk memeriksa pembayaran.", http.StatusUnauthorized)
		return
	}
	id, err := bonID(r)
	if err != nil {
		pageNotFound(w)
		return
	}
	if !p.ready {
		http.Error(w, "Pembayaran DOKU belum tersedia.", http.StatusServiceUnavailable)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	_ = r.ParseForm()
	thankYou := r.PostForm.Get("terima_kasih") == "1"
	var status, ref, attemptState string
	err = p.store.QueryRowContext(r.Context(), `SELECT o.status, COALESCE(a.reference,''), COALESCE(a.state,'')
		FROM orders o LEFT JOIN doku_attempts a ON a.order_id=o.id
		WHERE o.id=? AND (o.account_id=? OR o.guest_browser_hash=?)`,
		id, b.accountValue(), b.guest).Scan(&status, &ref, &attemptState)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	periksa, err := p.performOrderStatusCheck(r.Context(), id, status, ref, attemptState)
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	q := url.Values{}
	if thankYou {
		q.Set("terima_kasih", "1")
	}
	if periksa != "" {
		q.Set("periksa", periksa)
	}
	target := fmt.Sprintf("/orders/%d", id)
	if encoded := q.Encode(); encoded != "" {
		target += "?" + encoded
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (p *dokuPayments) checkOrderReturn(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	id, err := bonID(r)
	if err != nil {
		pageNotFound(w)
		return
	}
	rawToken := r.PathValue("token")
	ref, ok, err := p.validReturnAttempt(r.Context(), id, rawToken)
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	if !ok {
		pageNotFound(w)
		return
	}
	if !p.ready {
		http.Error(w, "Pembayaran DOKU belum tersedia.", http.StatusServiceUnavailable)
		return
	}
	var status, attemptState string
	err = p.store.QueryRowContext(r.Context(), `SELECT o.status, COALESCE(a.state,'')
		FROM orders o LEFT JOIN doku_attempts a ON a.order_id=o.id AND a.reference=?
		WHERE o.id=?`, ref, id).Scan(&status, &attemptState)
	if errors.Is(err, sql.ErrNoRows) {
		pageNotFound(w)
		return
	}
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	periksa, err := p.performOrderStatusCheck(r.Context(), id, status, ref, attemptState)
	if err != nil {
		http.Error(w, "Status belum tersedia.", http.StatusInternalServerError)
		return
	}
	target := fmt.Sprintf("/orders/%d/terima-kasih/%s", id, rawToken)
	if periksa != "" {
		target += "?periksa=" + periksa
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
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

func adminPaymentTime(seconds int64) string {
	if seconds == 0 {
		return "Unknown"
	}
	return wibPaymentTime(seconds)
}

func dokuProvinceName(province string) string {
	if name := kantorPosProvinceName(province); name != "" {
		return name
	}
	return strings.TrimSpace(province)
}

func dokuShippingLineName(method, province string) string {
	switch method {
	case "kantor_pos":
		if prov := dokuProvinceName(province); prov != "" {
			return "Ongkos Kirim Kantor Pos " + prov
		}
		return "Ongkos Kirim Kantor Pos"
	case "moro":
		return "Ongkos Kirim Moro"
	case "batam":
		return "Ongkos Kirim Batam"
	case "karimun":
		return "Ongkos Kirim Karimun"
	case "tanjung_batu":
		return "Ongkos Kirim Tanjung Batu"
	default:
		return "Ongkos Kirim"
	}
}

func formatDokuAddress(address, province string) string {
	normalized := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(address)
	parts := strings.Split(normalized, "\n")
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			lines = append(lines, trimmed)
		}
	}
	joined := strings.Join(lines, ", ")
	if joined == "" {
		return ""
	}
	if prov := dokuProvinceName(province); prov != "" && !strings.Contains(strings.ToLower(joined), strings.ToLower(prov)) {
		joined += ", " + prov
	}
	return joined
}

func (p *dokuPayments) checkoutDetails(ctx context.Context, id, amount int64, installment bool) doku.CheckoutDetails {
	if installment {
		items := []doku.LineItem{{
			ID:       fmt.Sprintf("bon-%d", id),
			Name:     fmt.Sprintf("Cicilan Bon Narita %d", id),
			Price:    doku.Amount(amount),
			Quantity: 1,
			SKU:      fmt.Sprintf("BON-%d", id),
			Category: "installment",
		}}
		info, err := p.store.DokuBonDetails(ctx, id)
		if err != nil {
			log.Printf("doku bon %d checkout details: %v", id, err)
			return doku.CheckoutDetails{LineItems: items}
		}
		return doku.CheckoutDetails{
			LineItems: items,
			Customer: &doku.Customer{
				ID:      fmt.Sprintf("acct-%d", info.AccountID),
				Name:    info.CustomerName,
				Email:   info.Email,
				Phone:   normalizedPhone(info.ContactPhone),
				Country: "ID",
			},
		}
	}
	info, err := p.store.DokuOrderDetails(ctx, id)
	if err != nil {
		log.Printf("doku order %d checkout details: %v", id, err)
		return doku.CheckoutDetails{}
	}
	items := make([]doku.LineItem, 0, len(info.Lines)+1)
	for _, line := range info.Lines {
		slug := catalog.Slug(line.Variant)
		packGrams := line.PackGrams
		if packGrams <= 0 {
			packGrams = catalog.Pack1Kg
		}
		qty := line.Quantity
		if qty <= 0 {
			qty = line.Kg
		}
		packKey := catalog.PackKey(slug, packGrams)
		sku := packKey
		name := productName(line.Variant)
		title := "Kerupuk Atom Narita " + name + " " + catalog.FormatGramsID(packGrams)
		if prod, ok := productByStorageKey(line.Variant); ok {
			sku = prod.PackID(packGrams)
			title = prod.PackTitle(packGrams)
		}
		items = append(items, doku.LineItem{
			ID:       packKey,
			Name:     title,
			Price:    doku.Amount(line.UnitPrice),
			Quantity: qty,
			SKU:      sku,
			Category: "food-and-beverage",
		})
	}
	if info.ShippingFee > 0 {
		items = append(items, doku.LineItem{
			ID:       "shipping-" + info.Method,
			Name:     dokuShippingLineName(info.Method, info.ShippingProvince),
			Price:    doku.Amount(info.ShippingFee),
			Quantity: 1,
			SKU:      "SHIPPING-" + strings.ToUpper(strings.ReplaceAll(info.Method, "_", "-")),
			Category: "shipping",
		})
	}
	customerID := fmt.Sprintf("guest-order-%d", info.OrderID)
	if info.AccountID > 0 {
		customerID = fmt.Sprintf("acct-%d", info.AccountID)
	}
	return doku.CheckoutDetails{
		LineItems: items,
		Customer: &doku.Customer{
			ID:      customerID,
			Name:    info.CustomerName,
			Email:   info.Email,
			Phone:   normalizedPhone(info.ContactPhone),
			Address: formatDokuAddress(info.Address, info.ShippingProvince),
			Country: "ID",
		},
	}
}
