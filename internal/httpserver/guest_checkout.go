package httpserver

import (
	"database/sql"
	"net/http"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const guestCheckoutCookie = "narita_guest_checkout"
const guestCheckoutLifetime = 30 * 24 * time.Hour

// The browser secret stays out of order URLs and payment-provider redirects.
// Each guest quote and order is bound to its hash, never to a phone number.
type checkoutBuyer struct {
	account int64
	guest   []byte
}

func requestBuyer(store *sqlite.Store, r *http.Request) (checkoutBuyer, string) {
	account, role, _ := currentAccount(store, r)
	b := checkoutBuyer{account: account}
	if secret := readCookieToken(r, guestCheckoutCookie); secret != "" {
		b.guest = hash(secret)
	}
	return b, role
}

func (b checkoutBuyer) valid() bool { return b.account > 0 || b.guest != nil }

func (b checkoutBuyer) accountValue() sql.NullInt64 {
	return sql.NullInt64{Int64: b.account, Valid: b.account > 0}
}

func guestCheckoutSession(w http.ResponseWriter, r *http.Request) error {
	_, err := ensureGuestCheckoutSession(w, r)
	return err
}

func ensureGuestCheckoutSession(w http.ResponseWriter, r *http.Request) (string, error) {
	secret := readCookieToken(r, guestCheckoutCookie)
	if secret == "" {
		var err error
		secret, err = token()
		if err != nil {
			return "", err
		}
	}
	writeCookie(w, r, guestCheckoutCookie, secret, int(guestCheckoutLifetime.Seconds()))
	return secret, nil
}
