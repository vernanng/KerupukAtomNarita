package httpserver

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const adminPath = "/admin"
const formCookie = "narita_login_form"
const recoveryCookie = "narita_account_recovery"
const recoveryLifetime = 24 * time.Hour

type authHTTP struct {
	store          *sqlite.Store
	views          *template.Template
	google         *googleProvider
	facebook       *facebookProvider
	meta           *metaEvents
	ownerEmail     string
	includePending bool
	passwordWork   chan struct{}
}

type loginView struct {
	OrderFilter                             string
	RecentOrders                            []orderSummary
	OrdersUnavailable                       bool
	Console                                 consoleView
	Next, Mode, Message, FormToken          string
	GoogleAction, GoogleIntent              string
	FacebookAction, FacebookIntent          string
	Email, GoogleLoginURL, FacebookLoginURL string
	RegistrationPhone                       string
	RegistrationPhoneError                  string
	RegistrationContact                     string
	CustomerName                            string
	CustomerNameInvalid, NeedsName          bool
	NeedsPhone                              bool
	EmailInvalid, PasswordInvalid           bool
	SignedIn, Staff                         bool
	OrderSignInNote                         bool
	GoogleReady, GoogleLinked, EmailLinked  bool
	FacebookReady, FacebookLinked           bool
	AccessAdmin, Managed, Exclusive         bool
	Invalid                                 bool
	PasswordMinimum                         int
	Recovery, AccountID                     int64
	ResetReference                          string
	WhatsAppPhone                           string
	WhatsAppOptIn                           bool
}

var loginMessages = map[string]string{
	"google-unavailable":    "Google belum tersedia. Anda tetap bisa menggunakan email.",
	"facebook-unavailable":  "Facebook belum tersedia. Anda tetap bisa menggunakan email.",
	"expired":               "Permintaan masuk kedaluwarsa. Silakan mulai lagi.",
	"canceled":              "Masuk dengan Google dibatalkan. Anda dapat mencoba lagi.",
	"facebook-canceled":     "Masuk dengan Facebook dibatalkan. Anda dapat mencoba lagi.",
	"unavailable":           "Proses masuk belum berhasil. Silakan coba lagi.",
	"session":               "Sesi Anda berubah. Buka kembali halaman akun untuk melanjutkan.",
	"conflict":              "Metode masuk ini sudah digunakan atau akun ini sudah memiliki metode tersebut.",
	"access-conflict":       "Akses ini sudah terhubung ke akun Google lain. Hubungi Narita untuk peninjauan.",
	"email-linked":          "Masuk dengan email dan kata sandi, lalu hubungkan Google dari Akun Narita.",
	"facebook-email-linked": "Masuk dengan email dan kata sandi, lalu hubungkan Facebook dari Akun Narita.",
	"linked":                "Metode masuk berhasil ditambahkan.",
	"recovery-conflict":     "Permintaan pemulihan belum dapat diproses. Hubungi Narita atau masuk jika akun Anda sudah terhubung.",
	"wa-opt-in":             "Info promo WhatsApp diaktifkan.",
	"wa-opt-out":            "Anda berhenti menerima info promo WhatsApp.",
	"wa-phone-invalid":      "Masukkan nomor WhatsApp yang valid, misalnya 081234567890.",
}

var ownerLoginMessages = map[string]string{
	"google-unavailable":    "Google sign-in is unavailable. You can still use email.",
	"facebook-unavailable":  "Facebook sign-in is unavailable. You can still use email.",
	"expired":               "This sign-in request expired. Please start again.",
	"canceled":              "Google sign-in was canceled. You can try again.",
	"facebook-canceled":     "Facebook sign-in was canceled. You can try again.",
	"unavailable":           "Sign-in could not be completed. Please try again.",
	"session":               "Your session changed. Reopen your account to continue.",
	"conflict":              "This sign-in method is already in use.",
	"access-conflict":       "This access is linked to another Google account. Contact Narita for review.",
	"email-linked":          "Sign in with your email and password, then link Google from your Narita account.",
	"facebook-email-linked": "Sign in with your email and password, then link Facebook from your Narita account.",
	"linked":                "Sign-in method added.",
	"recovery-conflict":     "Account recovery is unavailable. Contact Narita or sign in if your account is already linked.",
}

func registerAuth(mux *http.ServeMux, store *sqlite.Store, views *template.Template, google *googleProvider, facebook *facebookProvider, ownerEmail string, includePending bool, meta *metaEvents) *authHTTP {
	a := &authHTTP{includePending: includePending, store: store, views: views, google: google, facebook: facebook, meta: meta, ownerEmail: ownerEmail, passwordWork: make(chan struct{}, 4)}
	mux.HandleFunc("GET "+adminPath, authHeaders(a.loginPage))
	mux.HandleFunc("GET /masuk", authHeaders(a.loginPage))
	mux.HandleFunc("POST /masuk/email", authHeaders(a.email))
	mux.HandleFunc("POST /masuk/google", authHeaders(a.startGoogle))
	mux.HandleFunc("POST "+checkoutGooglePath, authHeaders(a.startGoogle))
	mux.HandleFunc("GET "+googleCallback, authHeaders(a.callbackGoogle))
	mux.HandleFunc("GET /masuk/google/nama", authHeaders(a.googleRegistration))
	mux.HandleFunc("POST /masuk/google/nama", authHeaders(a.googleRegistration))
	mux.HandleFunc("POST /masuk/facebook", authHeaders(a.startFacebook))
	mux.HandleFunc("GET "+facebookCallback, authHeaders(a.callbackFacebook))
	mux.HandleFunc("GET /masuk/facebook/nama", authHeaders(a.facebookRegistration))
	mux.HandleFunc("POST /masuk/facebook/nama", authHeaders(a.facebookRegistration))
	mux.HandleFunc("GET /masuk/profil", authHeaders(a.customerProfile))
	mux.HandleFunc("POST /masuk/profil", authHeaders(a.customerProfile))
	mux.HandleFunc("POST /masuk/nama", authHeaders(a.completeCustomerName))
	mux.HandleFunc("POST /masuk/whatsapp", authHeaders(a.updateWhatsAppConsent))
	a.registerAccess(mux)
	registerLogout(mux, store)
	return a
}

func authHeaders(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next(w, r)
	}
}

func authUnavailable(w http.ResponseWriter) {
	http.Error(w, adminWording(w, "Masuk sementara tidak tersedia. Silakan coba lagi.", "Sign-in is temporarily unavailable. Try again."), http.StatusServiceUnavailable)
}

func loginRedirect(w http.ResponseWriter, r *http.Request, next, notice string) {
	query := url.Values{"next": {localNext(next)}}
	if notice != "" {
		query.Set("notice", notice)
	}
	http.Redirect(w, r, "/masuk?"+query.Encode(), http.StatusSeeOther)
}

func (a *authHTTP) finishSignIn(w http.ResponseWriter, r *http.Request, session, next string) {
	if next == "/" || next == "/masuk" {
		now := time.Now().Unix()
		owner, _, err := a.store.OwnerAccess(r.Context(), hash(session), now, now)
		if err != nil {
			authUnavailable(w)
			return
		}
		if owner {
			next = adminPath
		}
	}
	writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
	redirectPage(w, r, next)
}

func (a *authHTTP) finishSocialSignIn(w http.ResponseWriter, r *http.Request, session, next string) {
	_, needsPhone, err := a.store.SessionCustomerProfileStatus(r.Context(), hash(session), time.Now().Unix())
	if err != nil {
		authUnavailable(w)
		return
	}
	if needsPhone {
		writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
		target := "/masuk/profil"
		if next = localNext(next); next != "/" {
			target += "?next=" + url.QueryEscape(next)
		}
		redirectPage(w, r, target)
		return
	}
	a.finishSignIn(w, r, session, next)
}

func (a *authHTTP) loginPage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	data := loginView{Next: localNext(query.Get("next")), Mode: query.Get("mode"), Message: loginMessages[query.Get("notice")]}
	if data.Mode != "register" && data.Mode != "recover" && data.Mode != "reset" && data.Mode != "link" {
		data.Mode = ""
	}
	if receipt := readCookieToken(r, recoveryCookie); receipt != "" {
		err := a.store.QueryRowContext(r.Context(), `SELECT id FROM account_recovery_requests
			WHERE receipt_hash=? AND expires_at>?`, hash(receipt), time.Now().Unix()).Scan(&data.Recovery)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			authUnavailable(w)
			return
		}
	}
	a.render(w, r, http.StatusOK, data)
}

func (a *authHTTP) render(w http.ResponseWriter, r *http.Request, status int, data loginView) {
	account, role, ok := currentAccount(a.store, r)
	if ok && data.Mode != "link" && data.Mode != "complete-profile" || !ok && (data.Mode == "link" || data.Mode == "complete-profile") {
		data.Mode = ""
	}
	if r.URL.Path == adminPath && !ok {
		loginRedirect(w, r, adminPath, "")
		return
	}
	data.SignedIn = ok
	data.OrderSignInNote = !ok && data.Mode == "" && data.Message == "" && strings.HasPrefix(data.Next, "/orders/")
	data.Exclusive = a.store.AdminEmail() != ""
	data.PasswordMinimum = emailPasswordMinimum(data.Mode)
	data.AccountID = account
	data.GoogleReady = a.googleAvailable(r)
	data.GoogleAction = "/masuk/google"
	data.GoogleIntent = "signin"
	data.FacebookReady = a.facebookAvailable(r)
	data.FacebookAction = "/masuk/facebook"
	data.FacebookIntent = "signin"
	if data.Mode == "register" {
		data.GoogleIntent = "register"
		data.FacebookIntent = "register"
	}
	if !ok && !data.GoogleReady {
		data.GoogleLoginURL = a.alternateGoogleLogin(data.Next, data.Mode)
	}
	if !ok && !data.FacebookReady {
		data.FacebookLoginURL = a.alternateFacebookLogin(data.Next, data.Mode)
	}
	data.Staff = role == "owner" || role == "staff"
	var err error
	if ok {
		var savedName, legacyPhone, regContact string
		err = a.store.QueryRowContext(r.Context(), `SELECT
				EXISTS(SELECT 1 FROM google_identities WHERE account_id=?),
				EXISTS(SELECT 1 FROM facebook_identities WHERE account_id=?),
				EXISTS(SELECT 1 FROM email_credentials WHERE account_id=?),
				r.managed,a.customer_name,COALESCE(a.phone,''),
				COALESCE((SELECT whatsapp FROM registration_contacts WHERE account_id=?),'')
				FROM account_access_roles r JOIN accounts a ON a.id=r.id WHERE r.id=?`, account, account, account, account, account).
			Scan(&data.GoogleLinked, &data.FacebookLinked, &data.EmailLinked, &data.Managed, &savedName, &legacyPhone, &regContact)
		if err == nil && role == "owner" {
			data.AccessAdmin, err = verifiedOwner(a.store, r)
		}
		if err != nil {
			authUnavailable(w)
			return
		}
		if data.CustomerName == "" && !data.CustomerNameInvalid {
			data.CustomerName = savedName
		}
		data.RegistrationContact = regContact
		if data.AccessAdmin {
			if r.URL.Path == "/masuk" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
				target := adminPath
				if notice := r.URL.Query().Get("notice"); loginMessages[notice] != "" {
					target += "?notice=" + url.QueryEscape(notice)
				}
				http.Redirect(w, r, target, http.StatusSeeOther)
				return
			}
			w.Header().Set("Content-Language", "en")
			if data.Message != "" {
				if notice := ownerLoginMessages[r.URL.Query().Get("notice")]; r.Method == http.MethodGet && notice != "" {
					data.Message = notice
				} else {
					data.Message = "The account request could not be completed. Please try again."
				}
			}
			if f := r.URL.Query().Get("view"); f == "pickup" || f == "shipping" {
				data.OrderFilter = f
			}
			data.Console = readConsoleFor(r.Context(), a.store, a.includePending, data.OrderFilter)
		} else {
			if r.URL.Query().Get("view") == "unpaid" {
				data.OrderFilter = "unpaid"
			}
			data.RecentOrders, err = customerDashboardOrders(r, a.store, account, data.OrderFilter)
			data.OrdersUnavailable = err != nil
			data.WhatsAppPhone, data.WhatsAppOptIn, _ = a.store.AccountWhatsAppConsent(r.Context(), account)
		}
		data.NeedsName = !data.Staff && !data.Managed && savedName == ""
		data.NeedsPhone = !data.Staff && !data.Managed && legacyPhone == "" && regContact == ""
	}
	if r.URL.Path == adminPath && !data.AccessAdmin {
		http.Error(w, "Halaman ini hanya untuk pemilik.", http.StatusForbidden)
		return
	}
	data.FormToken, err = authFormToken(w, r, formCookie, "/masuk")
	if err != nil {
		authUnavailable(w)
		return
	}
	// A no-referrer document policy can make browsers send a null Origin on
	// native form submissions. Keep that policy on provider redirects only.
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data.Invalid = status >= 400
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	view := "login"
	if r.Method == http.MethodGet && status == http.StatusOK && data.SignedIn && data.Mode != "complete-profile" && data.Message == "" {
		switch {
		case data.AccessAdmin && r.URL.Path == adminPath && wantsFragment(r, "owner-orders", account):
			view = "owner-orders"
		case !data.AccessAdmin && r.URL.Path == "/masuk" && wantsFragment(r, "customer-orders", account):
			view = "customer-orders"
		}
		if view != "login" {
			fragmentTarget(w, view)
		}
	}
	w.WriteHeader(status)
	_ = a.views.ExecuteTemplate(w, view, data)
}

func authFormToken(w http.ResponseWriter, r *http.Request, name, path string) (string, error) {
	if current := readCookieToken(r, name); current != "" {
		return current, nil
	}
	value, err := token()
	if err != nil {
		return "", err
	}
	writeCookieAt(w, r, name, value, path, int(recoveryLifetime.Seconds()))
	return value, nil
}

func (a *authHTTP) readForm(w http.ResponseWriter, r *http.Request) bool {
	return readBoundAuthForm(w, r, formCookie)
}

func readBoundAuthForm(w http.ResponseWriter, r *http.Request, cookie string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return false
	}
	binding := readCookieToken(r, cookie)
	if binding == "" || r.Header.Get("Sec-Fetch-Site") == "same-site" ||
		subtle.ConstantTimeCompare([]byte(binding), []byte(r.PostForm.Get("form_token"))) != 1 {
		http.Error(w, "Buka kembali halaman masuk dan coba lagi.", http.StatusForbidden)
		return false
	}
	return true
}

func (a *authHTTP) requestRecovery(w http.ResponseWriter, r *http.Request, method, identifier string, digest []byte, now time.Time) error {
	receipt, err := token()
	if err != nil {
		return err
	}
	err = a.store.RequestAccountRecovery(r.Context(), method, identifier, digest, hash(receipt), now.Unix(), now.Add(recoveryLifetime).Unix())
	if err == nil {
		writeAuthCookie(w, r, recoveryCookie, receipt, int(recoveryLifetime.Seconds()))
	}
	return err
}

type accountLookup interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Resolve staff lookups using an account ID or the old verified phone, never
// an order-specific contact or a password sign-in identifier.
func findAccount(ctx context.Context, q accountLookup, rawID, rawPhone, role string) (int64, error) {
	var account, id int64
	phone := normalizedPhone(rawPhone)
	if rawID != "" && rawPhone == "" {
		id, _ = strconv.ParseInt(rawID, 10, 64)
	}
	if id <= 0 && (rawID != "" || phone == "") {
		return 0, sql.ErrNoRows
	}
	err := q.QueryRowContext(ctx, "SELECT id FROM account_access_roles WHERE (id=? OR phone=NULLIF(?,'')) AND (?='' OR role=?)",
		id, phone, role, role).Scan(&account)
	return account, err
}

func (a *authHTTP) alternateGoogleLogin(next, mode string) string {
	if a.google == nil {
		return ""
	}
	query := url.Values{"next": {next}}
	if mode == "register" || mode == "recover" {
		query.Set("mode", mode)
	}
	loginURL := *a.google.origin
	loginURL.Path = "/masuk"
	loginURL.RawQuery = query.Encode()
	return loginURL.String()
}

func (a *authHTTP) updateWhatsAppConsent(w http.ResponseWriter, r *http.Request) {
	if !a.readForm(w, r) {
		return
	}
	next := localNext(r.PostForm.Get("next"))
	account, role, signedIn := currentAccount(a.store, r)
	if !signedIn || role != "customer" {
		http.Error(w, "Masuk dengan akun pelanggan untuk mengubah preferensi WhatsApp.", http.StatusForbidden)
		return
	}
	phone := normalizedPhone(r.PostForm.Get("contact_phone"))
	if phone == "" {
		loginRedirect(w, r, next, "wa-phone-invalid")
		return
	}
	action := r.PostForm.Get("action")
	if action != "opt_in" && action != "opt_out" {
		http.Error(w, "Tindakan tidak valid.", http.StatusBadRequest)
		return
	}
	var customerName string
	_ = a.store.QueryRowContext(r.Context(), "SELECT COALESCE(customer_name,'') FROM accounts WHERE id=?", account).Scan(&customerName)
	if err := a.store.UpsertWhatsAppConsent(r.Context(), phone, account, customerName, action == "opt_in", "account"); err != nil {
		authUnavailable(w)
		return
	}
	notice := "wa-opt-out"
	if action == "opt_in" {
		notice = "wa-opt-in"
	}
	loginRedirect(w, r, next, notice)
}
