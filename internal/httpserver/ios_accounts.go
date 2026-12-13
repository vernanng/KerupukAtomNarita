package httpserver

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

type iosAccountsHTTP struct {
	*authHTTP
	apple *iosAppleProvider
}

type iosAccountView struct {
	ID        int64    `json:"id"`
	Role      string   `json:"role"`
	Name      string   `json:"customer_name"`
	WhatsApp  string   `json:"whatsapp"`
	OptedIn   bool     `json:"whatsapp_opt_in"`
	Providers []string `json:"providers"`
}

type iosSessionResponse struct {
	Token   string         `json:"session_token"`
	Account iosAccountView `json:"account"`
}

type iosRegistrationResponse struct {
	NeedsRegistration bool   `json:"needs_registration"`
	Ticket            string `json:"registration_ticket"`
	SuggestedName     string `json:"suggested_name"`
	Provider          string `json:"provider"`
}

func registerIOSAccounts(mux *http.ServeMux, auth *authHTTP) (*iosAccountsHTTP, error) {
	apple, err := configuredIOSApple()
	if err != nil {
		return nil, err
	}
	a := &iosAccountsHTTP{authHTTP: auth, apple: apple}
	mux.HandleFunc("POST /api/v1/auth/email/login", a.emailSession)
	mux.HandleFunc("POST /api/v1/auth/email/register", a.emailSession)
	mux.HandleFunc("POST /api/v1/auth/email/recover", a.emailSession)
	mux.HandleFunc("POST /api/v1/auth/logout", a.logout)
	mux.HandleFunc("GET /api/v1/account", a.account)
	mux.HandleFunc("PATCH /api/v1/account", a.account)
	mux.HandleFunc("PATCH /api/v1/account/whatsapp-consent", a.account)
	mux.HandleFunc("DELETE /api/v1/account", a.account)
	mux.HandleFunc("POST /api/v1/account/identities/apple", a.appleSession)
	mux.HandleFunc("POST /api/v1/auth/apple", a.appleSession)
	mux.HandleFunc("POST /api/v1/auth/apple/complete", a.completeRegistration)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/start", a.oauthStart)
	mux.HandleFunc("GET /api/v1/auth/oauth/{provider}/callback", a.oauthCallback)
	mux.HandleFunc("POST /api/v1/auth/oauth/exchange", a.oauthExchange)
	mux.HandleFunc("POST /api/v1/auth/oauth/complete", a.completeRegistration)
	return a, nil
}

func (a *iosAccountsHTTP) providers(r *http.Request) []string {
	providers := []string{"email"}
	if a.apple != nil && a.apple.signIn {
		providers = append(providers, "apple")
	}
	if !a.iosOAuthEnabled() && r.URL.Query().Get("platform") != "android" {
		return providers
	}
	for _, name := range []string{"google", "facebook"} {
		if _, available := a.oauthConfig(r, name); available {
			providers = append(providers, name)
		}
	}
	return providers
}

func validIOSHex(raw string) bool {
	if len(raw) != 64 {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

func iosBearer(r *http.Request) string {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return ""
	}
	scheme, value, found := strings.Cut(values[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || !validIOSHex(value) {
		return ""
	}
	return value
}

func iosAccount(store *sqlite.Store, r *http.Request) (id int64, role string, ok bool) {
	return accountForSession(store, r, iosBearer(r))
}

func writeIOSAccountJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func iosAccountError(w http.ResponseWriter, status int, code, message string) {
	writeIOSAccountJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": message}})
}

func iosAuthUnavailable(w http.ResponseWriter) {
	iosAccountError(w, http.StatusServiceUnavailable, "unavailable", "Layanan akun sementara tidak tersedia. Silakan coba lagi.")
}

func iosAuthRequired(w http.ResponseWriter) {
	iosAccountError(w, http.StatusUnauthorized, "unauthorized", "Silakan masuk kembali.")
}

func decodeIOSAccount(w http.ResponseWriter, r *http.Request, value any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 20<<10))
	d.DisallowUnknownFields()
	if err := d.Decode(value); err != nil || d.Decode(new(any)) != io.EOF {
		iosAccountError(w, http.StatusBadRequest, "invalid_input", "Periksa data akun Anda.")
		return false
	}
	return true
}

func (a *iosAccountsHTTP) emailSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Name     string `json:"customer_name"`
		Phone    string `json:"whatsapp"`
	}
	if !decodeIOSAccount(w, r, &in) {
		return
	}
	email := normalizedEmail(in.Email)
	register := r.URL.Path == "/api/v1/auth/email/register"
	recoverPassword := r.URL.Path == "/api/v1/auth/email/recover"
	if recoverPassword && (email == "" || len(in.Password) > 1024 || !utf8.ValidString(in.Password) ||
		utf8.RuneCountInString(in.Password) < emailPasswordMinimum("recover")) {
		iosAccountError(w, 400, "invalid_credentials", "Periksa email dan gunakan kata sandi baru minimal 15 karakter.")
		return
	}
	if email == "" || len(in.Password) == 0 || len(in.Password) > 1024 ||
		!utf8.ValidString(in.Password) || register && utf8.RuneCountInString(in.Password) < emailPasswordMinimum("register") {
		iosAccountError(w, http.StatusBadRequest, "invalid_credentials", "Periksa email dan kata sandi Anda. Gunakan minimal 8 karakter untuk kata sandi baru.")
		return
	}
	name, phone := sqlite.CustomerName(in.Name), normalizedRegistrationPhone(in.Phone)
	if register && (name == "" || phone == "") {
		iosAccountError(w, http.StatusBadRequest, "invalid_profile", "Masukkan nama dan nomor WhatsApp Indonesia yang valid.")
		return
	}
	if register && email == a.ownerEmail {
		iosAccountError(w, http.StatusConflict, "email_linked", "Email ini tidak dapat digunakan untuk pendaftaran.")
		return
	}
	select {
	case a.passwordWork <- struct{}{}:
		defer func() { <-a.passwordWork }()
	default:
		w.Header().Set("Retry-After", "5")
		iosAccountError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan. Coba lagi nanti.")
		return
	}
	now := time.Now()
	ctx := r.Context()
	err := a.store.LimitEmailAttempt(ctx, hash(emailSource(r)), hash(email), now.Unix(), now.Add(-emailAttemptWindow).Unix())
	if errors.Is(err, sqlite.ErrEmailLimit) {
		w.Header().Set("Retry-After", "900")
		iosAccountError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak percobaan. Coba lagi nanti.")
		return
	}
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	session, err := token()
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	expires := now.Add(sessionLifetime).Unix()
	if register || recoverPassword {
		digest, hashErr := hashPassword(in.Password)
		if hashErr != nil {
			iosAuthUnavailable(w)
			return
		}
		if recoverPassword {
			reference := session[:24]
			if email == a.ownerEmail {
				email = ""
			}
			if err := a.store.RequestPasswordReset(ctx, email, digest, reference, now.Unix(), now.Add(recoveryLifetime).Unix()); err != nil {
				iosAuthUnavailable(w)
				return
			}
			writeIOSAccountJSON(w, http.StatusAccepted, map[string]string{"reference": reference})
			return
		}
		err = a.store.AddEmailCredential(ctx, email, digest, nil, hash(session), phone, name, now.Unix(), expires)
	} else {
		var digest []byte
		err = a.store.QueryRowContext(ctx, "SELECT password_hash FROM email_credentials WHERE email=?", email).Scan(&digest)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			iosAuthUnavailable(w)
			return
		}
		if !validPassword(in.Password, digest) {
			iosAccountError(w, http.StatusUnauthorized, "invalid_credentials", "Email atau kata sandi salah.")
			return
		}
		err = a.store.StartEmailSession(ctx, email, digest, hash(session), now.Unix(), expires)
	}
	if err != nil {
		iosAccountStoreError(w, err)
		return
	}
	a.sessionResponse(w, r, session)
}

func iosAccountStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sqlite.ErrEmailInUse):
		iosAccountError(w, http.StatusConflict, "email_linked", "Email ini sudah terhubung dengan akun lain.")
	case errors.Is(err, sqlite.ErrIOSIdentityConflict), errors.Is(err, sqlite.ErrAccountRecoveryDenied), errors.Is(err, sqlite.ErrAccessConflict):
		iosAccountError(w, http.StatusConflict, "identity_conflict", "Identitas ini tidak dapat ditautkan. Hubungi Narita jika perlu bantuan.")
	case errors.Is(err, sqlite.ErrIOSAccountProtected):
		iosAccountError(w, http.StatusForbidden, "account_protected", "Perubahan ini hanya tersedia untuk akun pelanggan.")
	case errors.Is(err, sqlite.ErrIOSAccountOpenOrders):
		iosAccountError(w, http.StatusConflict, "orders_open", "Selesaikan pesanan aktif sebelum menghapus akun.")
	case errors.Is(err, sqlite.ErrIOSConsentConflict):
		iosAccountError(w, http.StatusConflict, "whatsapp_conflict", "Nomor WhatsApp ini terkait dengan akun lain.")
	case errors.Is(err, sqlite.ErrLinkSession), errors.Is(err, sql.ErrNoRows):
		iosAuthRequired(w)
	default:
		iosAuthUnavailable(w)
	}
}

func (a *iosAccountsHTTP) sessionResponse(w http.ResponseWriter, r *http.Request, session string) {
	id, role, ok := accountForSession(a.store, r, session)
	if !ok {
		iosAuthUnavailable(w)
		return
	}
	view, err := a.profile(r, id, role)
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	writeIOSAccountJSON(w, http.StatusOK, iosSessionResponse{Token: session, Account: view})
}

func (a *iosAccountsHTTP) profile(r *http.Request, id int64, role string) (iosAccountView, error) {
	view := iosAccountView{ID: id, Role: role, Providers: []string{}}
	var linked [4]bool
	err := a.store.QueryRowContext(r.Context(), `SELECT a.customer_name,
		COALESCE(NULLIF(c.whatsapp,''),NULLIF(a.phone,''),''),
		EXISTS(SELECT 1 FROM whatsapp_marketing_consents m WHERE m.account_id=a.id
			AND m.phone=ltrim(COALESCE(NULLIF(c.whatsapp,''),NULLIF(a.phone,''),''),'+') AND m.opted_in),
		EXISTS(SELECT 1 FROM email_credentials WHERE account_id=a.id),
		EXISTS(SELECT 1 FROM apple_identities WHERE account_id=a.id),
		EXISTS(SELECT 1 FROM google_identities WHERE account_id=a.id),
		EXISTS(SELECT 1 FROM facebook_identities WHERE account_id=a.id)
		FROM accounts a LEFT JOIN registration_contacts c ON c.account_id=a.id WHERE a.id=?`, id).
		Scan(&view.Name, &view.WhatsApp, &view.OptedIn, &linked[0], &linked[1], &linked[2], &linked[3])
	for i, provider := range []string{"email", "apple", "google", "facebook"} {
		if linked[i] {
			view.Providers = append(view.Providers, provider)
		}
	}
	return view, err
}

func (a *iosAccountsHTTP) logout(w http.ResponseWriter, r *http.Request) {
	session := iosBearer(r)
	if session != "" {
		if _, err := a.store.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", hash(session)); err != nil {
			iosAuthUnavailable(w)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (a *iosAccountsHTTP) account(w http.ResponseWriter, r *http.Request) {
	id, role, ok := iosAccount(a.store, r)
	if !ok {
		iosAuthRequired(w)
		return
	}
	session := hash(iosBearer(r))
	now := time.Now().Unix()
	var err error
	switch {
	case r.Method == http.MethodDelete:
		a.deleteAccount(w, r, session, now)
		return
	case r.URL.Path == "/api/v1/account/whatsapp-consent":
		var in struct {
			OptedIn *bool `json:"whatsapp_opt_in"`
		}
		if !decodeIOSAccount(w, r, &in) {
			return
		}
		if in.OptedIn == nil {
			iosAccountError(w, http.StatusBadRequest, "invalid_consent", "Pilih apakah Anda ingin menerima promo WhatsApp.")
			return
		}
		err = a.store.UpdateIOSConsent(r.Context(), session, now, *in.OptedIn)
	case r.Method == http.MethodPatch:
		var in struct {
			Name  *string `json:"customer_name"`
			Phone *string `json:"whatsapp"`
		}
		if !decodeIOSAccount(w, r, &in) {
			return
		}
		if in.Name != nil {
			*in.Name = sqlite.CustomerName(*in.Name)
		}
		if in.Phone != nil {
			*in.Phone = normalizedRegistrationPhone(*in.Phone)
		}
		if in.Name == nil && in.Phone == nil || in.Name != nil && *in.Name == "" || in.Phone != nil && *in.Phone == "" {
			iosAccountError(w, http.StatusBadRequest, "invalid_profile", "Masukkan nama dan nomor WhatsApp Indonesia yang valid.")
			return
		}
		err = a.store.UpdateIOSProfile(r.Context(), session, now, in.Name, in.Phone)
	}
	if err != nil {
		if errors.Is(err, sqlite.ErrRegistrationPhoneRequired) {
			iosAccountError(w, http.StatusBadRequest, "invalid_profile", "Tambahkan nomor WhatsApp di profil Anda.")
			return
		}
		iosAccountStoreError(w, err)
		return
	}
	view, err := a.profile(r, id, role)
	if err != nil {
		iosAuthUnavailable(w)
		return
	}
	writeIOSAccountJSON(w, http.StatusOK, view)
}
