package httpserver

import (
	"database/sql"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

func validateRegistrationProfile(view *loginView, submittedName, submittedPhone string, requirePhone bool) string {
	if utf8.ValidString(submittedName) {
		view.CustomerName = submittedName
	} else {
		view.CustomerName = ""
	}
	if sqlite.CustomerName(submittedName) == "" {
		view.CustomerNameInvalid = true
	}
	if !requirePhone {
		return ""
	}
	if utf8.ValidString(submittedPhone) {
		view.RegistrationPhone = submittedPhone
	} else {
		view.RegistrationPhone = ""
	}
	contact := normalizedRegistrationPhone(submittedPhone)
	if contact == "" {
		view.RegistrationPhoneError = registrationPhoneError
	}
	return contact
}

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
	submittedName := r.PostForm.Get("customer_name")
	contact := validateRegistrationProfile(&view, submittedName, r.PostForm.Get("registration_phone"), true)
	if view.CustomerNameInvalid || view.RegistrationPhoneError != "" {
		a.render(w, r, http.StatusBadRequest, view)
		return
	}
	session, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	next, err = a.store.CompleteGoogleRegistration(ctx, hash(ticket), hash(session), submittedName, contact,
		now.Unix(), now.Add(sessionLifetime).Unix())
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		view.CustomerNameInvalid = true
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sqlite.ErrRegistrationPhoneRequired):
		view.RegistrationPhoneError = registrationPhoneError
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
		a.meta.completeRegistration(w, r)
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
	submittedName := r.PostForm.Get("customer_name")
	contact := validateRegistrationProfile(&view, submittedName, r.PostForm.Get("registration_phone"), true)
	if view.CustomerNameInvalid || view.RegistrationPhoneError != "" {
		a.render(w, r, http.StatusBadRequest, view)
		return
	}
	session, err := token()
	if err != nil {
		authUnavailable(w)
		return
	}
	next, err = a.store.CompleteFacebookRegistration(ctx, hash(ticket), hash(session), submittedName, contact,
		now.Unix(), now.Add(sessionLifetime).Unix())
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		view.CustomerNameInvalid = true
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sqlite.ErrRegistrationPhoneRequired):
		view.RegistrationPhoneError = registrationPhoneError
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
		a.meta.completeRegistration(w, r)
		redirectPage(w, r, localNext(next))
	}
}

func (a *authHTTP) customerProfile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if r.Method == http.MethodGet {
		next := localNext(r.URL.Query().Get("next"))
		_, role, signedIn := currentAccount(a.store, r)
		if !signedIn {
			loginRedirect(w, r, next, "session")
			return
		}
		if role != "customer" {
			redirectPage(w, r, next)
			return
		}
		needsName, needsPhone, err := a.store.SessionCustomerProfileStatus(ctx, hash(readCookieToken(r, sessionCookie)), time.Now().Unix())
		if err != nil {
			authUnavailable(w)
			return
		}
		if !needsName && !needsPhone {
			redirectPage(w, r, next)
			return
		}
		a.render(w, r, http.StatusOK, loginView{Next: next, Mode: "complete-profile"})
		return
	}
	if !a.readForm(w, r) {
		return
	}
	next := localNext(r.PostForm.Get("next"))
	_, role, signedIn := currentAccount(a.store, r)
	if !signedIn || role != "customer" {
		http.Error(w, "Masuk dengan akun pelanggan untuk melengkapi profil.", http.StatusForbidden)
		return
	}
	sessionHash := hash(readCookieToken(r, sessionCookie))
	now := time.Now().Unix()
	needsName, needsPhone, err := a.store.SessionCustomerProfileStatus(ctx, sessionHash, now)
	if err != nil {
		authUnavailable(w)
		return
	}
	if !needsName && !needsPhone {
		loginRedirect(w, r, next, "session")
		return
	}
	view := loginView{Next: next, Mode: "complete-profile"}
	submittedName := r.PostForm.Get("customer_name")
	contact := validateRegistrationProfile(&view, submittedName, r.PostForm.Get("registration_phone"), needsPhone)
	if view.CustomerNameInvalid || view.RegistrationPhoneError != "" {
		a.render(w, r, http.StatusBadRequest, view)
		return
	}
	err = a.store.CompleteCustomerProfile(ctx, sessionHash, now, submittedName, contact)
	switch {
	case errors.Is(err, sqlite.ErrCustomerNameRequired):
		view.CustomerNameInvalid = true
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sqlite.ErrRegistrationPhoneRequired):
		view.RegistrationPhoneError = registrationPhoneError
		a.render(w, r, http.StatusBadRequest, view)
	case errors.Is(err, sqlite.ErrLinkSession):
		loginRedirect(w, r, next, "session")
	case err != nil:
		authUnavailable(w)
	default:
		redirectPage(w, r, next)
	}
}
