package httpserver

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
	"golang.org/x/crypto/argon2"
)

const passwordSaltBytes = 16
const passwordDigestBytes = 32
const emailAttemptWindow = 15 * time.Minute
const registrationPhoneError = "Masukkan nomor HP Indonesia dengan 11–15 digit termasuk kode negara 62."

var registrationMobile = regexp.MustCompile(`^8[0-9]{8,12}$`)

func normalizedRegistrationPhone(value string) string {
	national := phoneFormatting.Replace(strings.TrimSpace(value))
	switch {
	case strings.HasPrefix(national, "+62"):
		national = national[3:]
	case strings.HasPrefix(national, "628"):
		national = national[2:]
	default:
		national = strings.TrimPrefix(national, "0")
	}
	if !registrationMobile.MatchString(national) {
		return ""
	}
	return "+62" + national
}

func emailPasswordMinimum(mode string) int {
	switch mode {
	case "register":
		return 8
	case "recover", "link", "reset":
		return 15
	default:
		return 0
	}
}

// Count Unicode code points for new passwords, but bound the encoded input
// for every operation. Existing passwords are never trimmed or normalized.
func emailPasswordIssue(mode, password string) string {
	switch {
	case password == "" || !utf8.ValidString(password):
		return "Periksa email dan kata sandi Anda."
	case len(password) > 1024:
		return "Kata sandi terlalu panjang. Gunakan maksimal 1024 byte."
	}
	if minimum := emailPasswordMinimum(mode); minimum > 0 && utf8.RuneCountInString(password) < minimum {
		return fmt.Sprintf("Gunakan kata sandi minimal %d karakter.", minimum)
	}
	return ""
}

func normalizedEmail(raw string) string {
	email := strings.ToLower(strings.TrimSpace(raw))
	if len(email) > 254 {
		return ""
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return ""
	}
	return email
}

func passwordKey(password string, salt []byte) []byte {
	// Version 1 uses Argon2id with 19 MiB, two iterations, and one lane.
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, passwordDigestBytes)
}

func hashPassword(password string) ([]byte, error) {
	header := make([]byte, 1+passwordSaltBytes)
	header[0] = 1
	if _, err := rand.Read(header[1:]); err != nil {
		return nil, err
	}
	return append(header, passwordKey(password, header[1:])...), nil
}

func validPassword(password string, digest []byte) bool {
	valid := len(digest) == 1+passwordSaltBytes+passwordDigestBytes && digest[0] == 1
	if !valid {
		// Give nonexistent accounts the same verification cost.
		digest = make([]byte, 1+passwordSaltBytes+passwordDigestBytes)
	}
	key := passwordKey(password, digest[1:1+passwordSaltBytes])
	return subtle.ConstantTimeCompare(key, digest[1+passwordSaltBytes:]) == 1 && valid
}

func emailSource(r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	addr := peer.Addr().Unmap()
	if addr.Is6() {
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}

func (a *authHTTP) email(w http.ResponseWriter, r *http.Request) {
	if !a.readForm(w, r) {
		return
	}
	mode := r.PostForm.Get("mode")
	switch mode {
	case "signin", "register", "recover", "link", "reset":
	default:
		http.Error(w, "Pilihan masuk tidak tersedia.", http.StatusBadRequest)
		return
	}
	next := localNext(r.PostForm.Get("next"))
	_, _, signedIn := currentAccount(a.store, r)
	if (mode == "link") != signedIn {
		loginRedirect(w, r, next, "session")
		return
	}

	rawEmail := strings.TrimSpace(r.PostForm.Get("email"))
	email, password := normalizedEmail(rawEmail), r.PostForm.Get("password")
	view := loginView{Next: next, Mode: mode, Email: email}
	if view.Email == "" && utf8.ValidString(rawEmail) {
		view.Email = rawEmail
	}
	if mode == "register" {
		view.RegistrationPhone = r.PostForm.Get("registration_phone")
		view.CustomerName = r.PostForm.Get("customer_name")
	}
	fail := func(status int, message string) {
		view.Message = message
		a.render(w, r, status, view)
	}
	issue := emailPasswordIssue(mode, password)
	if email == "" || issue != "" {
		view.EmailInvalid = email == ""
		view.PasswordInvalid = issue != ""
		if email == "" {
			issue = "Periksa email dan kata sandi Anda."
		}
		fail(http.StatusBadRequest, issue)
		return
	}
	var contact string
	if mode == "register" {
		if sqlite.CustomerName(view.CustomerName) == "" {
			view.CustomerNameInvalid = true
			fail(http.StatusBadRequest, "")
			return
		}
		contact = normalizedRegistrationPhone(view.RegistrationPhone)
		if contact == "" {
			view.RegistrationPhoneError = registrationPhoneError
			fail(http.StatusBadRequest, "")
			return
		}
	}
	if mode != "signin" && mode != "reset" && email == a.ownerEmail {
		view.EmailInvalid = true
		fail(http.StatusConflict, "Permintaan belum dapat diselesaikan dengan email ini.")
		return
	}

	select {
	case a.passwordWork <- struct{}{}:
		defer func() { <-a.passwordWork }()
	default:
		w.Header().Set("Retry-After", "5")
		fail(http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi nanti.")
		return
	}
	ctx := r.Context()
	now := time.Now()
	err := a.store.LimitEmailAttempt(ctx, hash(emailSource(r)), hash(email), now.Unix(), now.Add(-emailAttemptWindow).Unix())
	if errors.Is(err, sqlite.ErrEmailLimit) {
		w.Header().Set("Retry-After", "900")
		fail(http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi nanti.")
		return
	}
	if err != nil {
		a.passwordUnavailable(w, r, view)
		return
	}

	if mode == "signin" {
		var digest []byte
		err = a.store.QueryRowContext(ctx, "SELECT password_hash FROM email_credentials WHERE email=?", email).Scan(&digest)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			authUnavailable(w)
			return
		}
		if !validPassword(password, digest) {
			view.EmailInvalid = true
			view.PasswordInvalid = true
			fail(http.StatusUnauthorized, "Email atau kata sandi salah.")
			return
		}
		a.passwordSession(w, r, view, digest, "", now)
		return
	}
	digest, err := hashPassword(password)
	if err != nil {
		a.passwordUnavailable(w, r, view)
		return
	}
	switch mode {
	case "register":
		a.passwordSession(w, r, view, digest, contact, now)
		return
	case "link":
		err = a.store.AddEmailCredential(ctx, email, digest, hash(readCookieToken(r, sessionCookie)), nil, "", "", now.Unix(), 0)
	case "reset":
		reference, err := a.requestPasswordReset(r, email, digest, now)
		if err != nil {
			a.passwordUnavailable(w, r, view)
			return
		}
		view.ResetReference = reference
		a.render(w, r, http.StatusAccepted, view)
		return
	case "recover":
		err = a.requestRecovery(w, r, "email", email, digest, now)
	}
	switch {
	case errors.Is(err, sqlite.ErrEmailInUse), errors.Is(err, sqlite.ErrAccountRecoveryDenied):
		view.EmailInvalid = true
		fail(http.StatusConflict, "Permintaan belum dapat diselesaikan dengan email ini.")
	case errors.Is(err, sqlite.ErrLinkSession):
		loginRedirect(w, r, next, "session")
	case err != nil:
		authUnavailable(w)
	case mode == "link":
		loginRedirect(w, r, next, "linked")
	default:
		loginRedirect(w, r, next, "")
	}
}

// A receipt acknowledges the request only. Eligibility and verification
// stay server-side, separate from linking a method to a legacy account.
func (a *authHTTP) requestPasswordReset(r *http.Request, email string, digest []byte, now time.Time) (string, error) {
	raw, err := token()
	if err != nil {
		return "", err
	}
	reference := raw[:24]
	if email == a.ownerEmail {
		email = ""
	}
	err = a.store.RequestPasswordReset(r.Context(), email, digest, reference, now.Unix(), now.Add(recoveryLifetime).Unix())
	return reference, err
}

func (a *authHTTP) passwordUnavailable(w http.ResponseWriter, r *http.Request, view loginView) {
	if view.Mode == "register" {
		view.Message = "Pendaftaran sementara tidak tersedia. Silakan coba lagi."
		a.render(w, r, http.StatusServiceUnavailable, view)
		return
	}
	authUnavailable(w)
}

func (a *authHTTP) passwordSession(w http.ResponseWriter, r *http.Request, view loginView, digest []byte, contact string, now time.Time) {
	session, err := token()
	if err != nil {
		a.passwordUnavailable(w, r, view)
		return
	}
	expires := now.Add(sessionLifetime).Unix()
	if view.Mode == "register" {
		err = a.store.AddEmailCredential(r.Context(), view.Email, digest, nil, hash(session), contact, view.CustomerName, now.Unix(), expires)
	} else {
		err = a.store.StartEmailSession(r.Context(), view.Email, digest, hash(session), now.Unix(), expires)
	}
	if errors.Is(err, sqlite.ErrEmailInUse) {
		view.EmailInvalid = true
		view.Message = "Permintaan belum dapat diselesaikan dengan email ini."
		a.render(w, r, http.StatusConflict, view)
		return
	}
	if err != nil {
		a.passwordUnavailable(w, r, view)
		return
	}
	if view.Mode == "register" {
		a.meta.completeRegistration(w, r)
	}
	a.finishSignIn(w, r, session, view.Next)
}
