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
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const formCookie = "narita_login_form"
const recoveryCookie = "narita_account_recovery"
const recoveryLifetime = 24 * time.Hour

type authHTTP struct {
	store        *sqlite.Store
	views        *template.Template
	google       *googleProvider
	ownerEmail   string
	passwordWork chan struct{}
}

type loginView struct {
	Next, Mode, Message, FormToken         string
	Email, GoogleLoginURL                  string
	SignedIn, Staff, ManageDelivery        bool
	GoogleReady, GoogleLinked, EmailLinked bool
	AccessAdmin, Managed                   bool
	Invalid                                bool
	Recovery, AccountID                    int64
}

var loginMessages = map[string]string{
	"expired":           "Permintaan masuk kedaluwarsa. Silakan mulai lagi.",
	"canceled":          "Masuk dengan Google dibatalkan. Anda dapat mencoba lagi.",
	"unavailable":       "Proses masuk belum berhasil. Silakan coba lagi.",
	"session":           "Sesi Anda berubah. Buka kembali halaman akun untuk melanjutkan.",
	"no-google":         "Akun Google ini belum terhubung. Jika Anda punya akun lama, pilih Pulihkan akun lama.",
	"conflict":          "Metode masuk ini sudah digunakan atau akun ini sudah memiliki metode tersebut.",
	"access-conflict":   "Akses ini sudah terhubung ke akun Google lain. Hubungi Narita untuk peninjauan.",
	"linked":            "Metode masuk berhasil ditambahkan.",
	"recovery-conflict": "Permintaan pemulihan belum dapat diproses. Hubungi Narita atau masuk jika akun Anda sudah terhubung.",
}

func registerAuth(mux *http.ServeMux, store *sqlite.Store, views *template.Template, google *googleProvider, ownerEmail string) {
	a := &authHTTP{store: store, views: views, google: google, ownerEmail: ownerEmail, passwordWork: make(chan struct{}, 4)}
	mux.HandleFunc("GET /masuk", authHeaders(a.loginPage))
	mux.HandleFunc("POST /masuk/email", authHeaders(a.email))
	mux.HandleFunc("POST /masuk/google", authHeaders(a.startGoogle))
	mux.HandleFunc("GET "+googleCallback, authHeaders(a.callbackGoogle))
	a.registerAccess(mux)
	registerLogout(mux, store)
}

func authHeaders(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next(w, r)
	}
}

func authUnavailable(w http.ResponseWriter) {
	http.Error(w, "Masuk sementara tidak tersedia. Silakan coba lagi.", http.StatusServiceUnavailable)
}

func loginRedirect(w http.ResponseWriter, r *http.Request, next, notice string) {
	query := url.Values{"next": {localNext(next)}}
	if notice != "" {
		query.Set("notice", notice)
	}
	http.Redirect(w, r, "/masuk?"+query.Encode(), http.StatusSeeOther)
}

func (a *authHTTP) loginPage(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	data := loginView{Next: localNext(query.Get("next")), Mode: query.Get("mode"), Message: loginMessages[query.Get("notice")]}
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
	if ok && data.Mode != "link" || !ok && data.Mode == "link" {
		data.Mode = ""
	}
	data.SignedIn = ok
	data.AccountID = account
	data.GoogleReady = a.googleAvailable(r)
	if !ok && !data.GoogleReady && a.google != nil {
		query := url.Values{"next": {data.Next}}
		if data.Mode == "register" || data.Mode == "recover" {
			query.Set("mode", data.Mode)
		}
		loginURL := *a.google.origin
		loginURL.Path = "/masuk"
		loginURL.RawQuery = query.Encode()
		data.GoogleLoginURL = loginURL.String()
	}
	data.Staff = role == "owner" || role == "staff"
	var err error
	if ok {
		data.ManageDelivery, err = canManageDelivery(r.Context(), a.store, account, role)
		if err == nil {
			err = a.store.QueryRowContext(r.Context(), `SELECT
				EXISTS(SELECT 1 FROM google_identities WHERE account_id=?),
				EXISTS(SELECT 1 FROM email_credentials WHERE account_id=?),
				managed FROM account_access_roles WHERE id=?`, account, account, account).
				Scan(&data.GoogleLinked, &data.EmailLinked, &data.Managed)
		}
		if err == nil && data.Managed && role == "owner" {
			now := time.Now()
			data.AccessAdmin, _, err = a.store.OwnerAccess(r.Context(), hash(readCookieToken(r, sessionCookie)), now.Unix(), now.Unix())
		}
		if err != nil {
			authUnavailable(w)
			return
		}
	}
	data.FormToken = readCookieToken(r, formCookie)
	if data.FormToken == "" {
		data.FormToken, err = token()
		if err != nil {
			authUnavailable(w)
			return
		}
		writeAuthCookie(w, r, formCookie, data.FormToken, int(recoveryLifetime.Seconds()))
	}
	// A no-referrer document policy can make browsers send a null Origin on
	// native form submissions. Keep that policy on provider redirects only.
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	data.Invalid = status >= 400
	if data.Invalid {
		w.Header().Set("HX-Push-Url", "false")
	}
	w.WriteHeader(status)
	_ = a.views.ExecuteTemplate(w, "login", data)
}

func (a *authHTTP) readForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
		return false
	}
	binding := readCookieToken(r, formCookie)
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
