package httpserver

import (
	"database/sql"
	"errors"
	"net/http"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

func (a *authHTTP) completeCustomerName(w http.ResponseWriter, r *http.Request) {
	if !a.readForm(w, r) {
		return
	}
	next := localNext(r.PostForm.Get("next"))
	_, role, signedIn := currentAccount(a.store, r)
	if !signedIn || role != "customer" {
		http.Error(w, "Masuk dengan akun pelanggan untuk menyimpan nama.", http.StatusForbidden)
		return
	}
	err := a.store.CompleteCustomerName(r.Context(), hash(readCookieToken(r, sessionCookie)), time.Now().Unix(), r.PostForm.Get("customer_name"))
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		a.render(w, r, http.StatusBadRequest, loginView{Next: next, CustomerNameInvalid: true})
	case errors.Is(err, sqlite.ErrLinkSession):
		loginRedirect(w, r, next, "session")
	case err != nil:
		authUnavailable(w)
	default:
		loginRedirect(w, r, next, "")
	}
}

func (a *authHTTP) googleRegistration(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now()
	ticket := readCookieToken(r, googleRegistrationCookie)
	_, _, signedIn := currentAccount(a.store, r)
	if signedIn {
		loginRedirect(w, r, "/", "session")
		return
	}
	var next string
	err := a.store.QueryRowContext(ctx, "SELECT next_url FROM google_customer_registrations WHERE token_hash=? AND expires_at>?",
		hash(ticket), now.Unix()).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		loginRedirect(w, r, a.googleResumeNext(r), "expired")
		return
	}
	if err != nil {
		authUnavailable(w)
		return
	}
	view := loginView{Next: localNext(next), Mode: "google-name"}
	if r.Method == http.MethodGet {
		a.render(w, r, http.StatusOK, view)
		return
	}
	if !a.readForm(w, r) {
		return
	}
	session, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	next, err = a.store.CompleteGoogleRegistration(ctx, hash(ticket), hash(session), r.PostForm.Get("customer_name"),
		now.Unix(), now.Add(sessionLifetime).Unix())
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		view.CustomerNameInvalid = true
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sql.ErrNoRows):
		loginRedirect(w, r, view.Next, "expired")
	case errors.Is(err, sqlite.ErrEmailInUse):
		loginRedirect(w, r, view.Next, "email-linked")
	case errors.Is(err, sqlite.ErrAccountRecoveryDenied):
		loginRedirect(w, r, view.Next, "recovery-conflict")
	case err != nil:
		authUnavailable(w)
	default:
		writeAuthCookie(w, r, googleRegistrationCookie, "", -1)
		writeAuthCookie(w, r, googleCartCookie, "", -1)
		writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
		a.meta.completeRegistration(r)
		redirectPage(w, r, localNext(next))
	}
}

func (a *authHTTP) facebookRegistration(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	now := time.Now()
	ticket := readCookieToken(r, facebookRegistrationCookie)
	_, _, signedIn := currentAccount(a.store, r)
	if signedIn {
		loginRedirect(w, r, "/", "session")
		return
	}
	var suggestedName, next string
	err := a.store.QueryRowContext(ctx, "SELECT suggested_name,next_url FROM facebook_customer_registrations WHERE token_hash=? AND expires_at>?",
		hash(ticket), now.Unix()).Scan(&suggestedName, &next)
	if errors.Is(err, sql.ErrNoRows) {
		loginRedirect(w, r, a.facebookResumeNext(r), "expired")
		return
	}
	if err != nil {
		authUnavailable(w)
		return
	}
	view := loginView{Next: localNext(next), Mode: "facebook-name", CustomerName: suggestedName}
	if r.Method == http.MethodGet {
		a.render(w, r, http.StatusOK, view)
		return
	}
	if !a.readForm(w, r) {
		return
	}
	session, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	submittedName := r.PostForm.Get("customer_name")
	view.CustomerName = submittedName
	next, err = a.store.CompleteFacebookRegistration(ctx, hash(ticket), hash(session), submittedName,
		now.Unix(), now.Add(sessionLifetime).Unix())
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		view.CustomerNameInvalid = true
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sql.ErrNoRows):
		loginRedirect(w, r, view.Next, "expired")
	case errors.Is(err, sqlite.ErrEmailInUse):
		loginRedirect(w, r, view.Next, "facebook-email-linked")
	case errors.Is(err, sqlite.ErrAccountRecoveryDenied):
		loginRedirect(w, r, view.Next, "recovery-conflict")
	case err != nil:
		authUnavailable(w)
	default:
		writeAuthCookie(w, r, facebookRegistrationCookie, "", -1)
		writeAuthCookie(w, r, facebookCartCookie, "", -1)
		writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
		a.meta.completeRegistration(r)
		redirectPage(w, r, localNext(next))
	}
}
