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
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
	"golang.org/x/crypto/argon2"
)

const passwordSaltBytes = 16
const passwordDigestBytes = 32
const emailAttemptWindow = 15 * time.Minute

func emailPasswordMinimum(mode string) int {
	switch mode {
	case "register":
		return 8
	case "recover", "link":
		return 15
	default:
		return 0
	}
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
	case "signin", "register", "recover", "link":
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

	email, password := normalizedEmail(r.PostForm.Get("email")), r.PostForm.Get("password")
	fail := func(status int, message string) {
		a.render(w, r, status, loginView{Next: next, Mode: mode, Message: message, Email: email})
	}
	if email == "" || !utf8.ValidString(password) || len(password) == 0 || len(password) > 1024 {
		fail(http.StatusBadRequest, "Periksa email dan kata sandi Anda.")
		return
	}
	if minimum := emailPasswordMinimum(mode); minimum > 0 && utf8.RuneCountInString(password) < minimum {
		fail(http.StatusBadRequest, fmt.Sprintf("Gunakan kata sandi minimal %d karakter.", minimum))
		return
	}
	if mode != "signin" && email == a.ownerEmail {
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
		authUnavailable(w)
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
			fail(http.StatusUnauthorized, "Email atau kata sandi salah.")
			return
		}
		a.passwordSession(w, r, email, next, digest, false, now)
		return
	}
	digest, err := hashPassword(password)
	if err != nil {
		authUnavailable(w)
		return
	}
	switch mode {
	case "register":
		a.passwordSession(w, r, email, next, digest, true, now)
		return
	case "link":
		err = a.store.AddEmailCredential(ctx, email, digest, hash(readCookieToken(r, sessionCookie)), nil, now.Unix(), 0)
	case "recover":
		err = a.requestRecovery(w, r, "email", email, digest, now)
	}
	switch {
	case errors.Is(err, sqlite.ErrEmailInUse), errors.Is(err, sqlite.ErrAccountRecoveryDenied):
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

func (a *authHTTP) passwordSession(w http.ResponseWriter, r *http.Request, email, next string, digest []byte, register bool, now time.Time) {
	session, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	expires := now.Add(sessionLifetime).Unix()
	if register {
		err = a.store.AddEmailCredential(r.Context(), email, digest, nil, hash(session), now.Unix(), expires)
	} else {
		err = a.store.StartEmailSession(r.Context(), email, digest, hash(session), now.Unix(), expires)
	}
	if errors.Is(err, sqlite.ErrEmailInUse) {
		a.render(w, r, http.StatusConflict, loginView{Next: next, Mode: "register", Email: email, Message: "Permintaan belum dapat diselesaikan dengan email ini."})
		return
	}
	if err != nil {
		authUnavailable(w)
		return
	}
	writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
	redirectPage(w, r, next)
}
