package httpserver

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

const accessPath = "/admin/akses"
const ownerVerificationLifetime = 10 * time.Minute

type accessPage struct {
	Entries                   []sqlite.StaffAccess
	FormToken, Message, Email string
	RecentGoogle, Invalid     bool
	Exclusive                 bool
}

var accessNotices = map[string]string{
	"ditambahkan": "Staff email added. Awaiting Google verification.",
	"dicabut":     "Staff access revoked.",
	"disimpan":    "Owner password saved. Other owner sessions have ended.",
}

func (a *authHTTP) registerAccess(mux *http.ServeMux) {
	mux.HandleFunc("GET "+accessPath, authHeaders(a.accessPage))
	mux.HandleFunc("POST "+accessPath+"/tambah", authHeaders(a.inviteStaff))
	mux.HandleFunc("POST "+accessPath+"/cabut", authHeaders(a.revokeStaff))
	mux.HandleFunc("POST "+accessPath+"/kata-sandi", authHeaders(a.ownerPassword))
}

func verifiedOwner(store *sqlite.Store, r *http.Request) (bool, error) {
	now := time.Now().Unix()
	owner, _, err := store.OwnerAccess(r.Context(), hash(readCookieToken(r, sessionCookie)), now, now)
	return owner, err
}

func accessFormToken(session string) string {
	return hex.EncodeToString(hash("narita:staff-access:" + session))
}

func (a *authHTTP) requireOwnerAccess(w http.ResponseWriter, r *http.Request) (session string, recent, ok bool) {
	if _, _, signedIn := currentAccount(a.store, r); !signedIn {
		loginRedirect(w, r, accessPath, "")
		return "", false, false
	}
	session = readCookieToken(r, sessionCookie)
	now := time.Now()
	admin, recent, err := a.store.OwnerAccess(r.Context(), hash(session), now.Unix(), now.Add(-ownerVerificationLifetime).Unix())
	if err != nil {
		authUnavailable(w)
		return "", false, false
	}
	if !admin {
		http.Error(w, "Only the verified owner can open this page.", http.StatusForbidden)
		return "", false, false
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "The form is invalid.", http.StatusBadRequest)
			return "", false, false
		}
		if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
			subtle.ConstantTimeCompare([]byte(accessFormToken(session)), []byte(r.PostForm.Get("form_token"))) != 1 {
			http.Error(w, "Reopen Owner access and try again.", http.StatusForbidden)
			return "", false, false
		}
	}
	return session, recent, true
}

func (a *authHTTP) accessPage(w http.ResponseWriter, r *http.Request) {
	session, recent, ok := a.requireOwnerAccess(w, r)
	if ok {
		a.renderAccess(w, r, session, recent, http.StatusOK, accessNotices[r.URL.Query().Get("status")], "")
	}
}

func (a *authHTTP) renderAccess(w http.ResponseWriter, r *http.Request, session string, recent bool, status int, message, email string) {
	exclusive := a.store.AdminEmail() != ""
	var entries []sqlite.StaffAccess
	if !exclusive {
		var err error
		entries, err = a.store.ListStaffAccess(r.Context(), hash(session), time.Now().Unix())
		if err != nil {
			authUnavailable(w)
			return
		}
	}
	w.Header().Set("Referrer-Policy", "strict-origin")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = a.views.ExecuteTemplate(w, "staff-access", accessPage{
		Entries: entries, FormToken: accessFormToken(session), RecentGoogle: recent,
		Invalid: status >= 400, Message: message, Email: email, Exclusive: exclusive,
	})
}

func accessRedirect(w http.ResponseWriter, r *http.Request, status string) {
	http.Redirect(w, r, accessPath+"?status="+status+"#hasil-akses", http.StatusSeeOther)
}

func (a *authHTTP) inviteStaff(w http.ResponseWriter, r *http.Request) {
	if a.store.AdminEmail() != "" {
		http.Error(w, "Staff access is unavailable.", http.StatusForbidden)
		return
	}
	session, recent, ok := a.requireOwnerAccess(w, r)
	if !ok {
		return
	}
	email := normalizedEmail(r.PostForm.Get("email"))
	if email == "" {
		a.renderAccess(w, r, session, recent, http.StatusBadRequest, "Enter a valid staff email address.", "")
		return
	}
	err := a.store.InviteStaff(r.Context(), hash(session), email, a.ownerEmail, time.Now().Unix())
	switch {
	case errors.Is(err, sqlite.ErrAccessDenied):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "This email is already registered or cannot be added.", email)
	case err != nil:
		authUnavailable(w)
	default:
		accessRedirect(w, r, "ditambahkan")
	}
}

func (a *authHTTP) revokeStaff(w http.ResponseWriter, r *http.Request) {
	if a.store.AdminEmail() != "" {
		http.Error(w, "Staff access is unavailable.", http.StatusForbidden)
		return
	}
	session, recent, ok := a.requireOwnerAccess(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PostForm.Get("id"), 10, 64)
	kind := r.PostForm.Get("kind")
	if err != nil || id <= 0 || (kind != "email" && kind != "legacy") {
		http.Error(w, "The staff selection is invalid.", http.StatusBadRequest)
		return
	}
	err = a.store.RevokeStaff(r.Context(), hash(session), id, kind == "legacy", time.Now().Unix())
	switch {
	case errors.Is(err, sqlite.ErrAccessDenied):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "This grant has changed. Check the current staff list.", "")
	case err != nil:
		authUnavailable(w)
	default:
		accessRedirect(w, r, "dicabut")
	}
}

func (a *authHTTP) ownerPassword(w http.ResponseWriter, r *http.Request) {
	session, recent, ok := a.requireOwnerAccess(w, r)
	if !ok {
		return
	}
	if !recent {
		a.renderAccess(w, r, session, false, http.StatusForbidden, "Sign in again with Google to set the owner password.", "")
		return
	}
	password := r.PostForm.Get("password")
	if !utf8.ValidString(password) || len(password) > 1024 || utf8.RuneCountInString(password) < 15 || password != r.PostForm.Get("confirm_password") {
		a.renderAccess(w, r, session, recent, http.StatusBadRequest, "Use at least 15 characters and make sure both passwords match.", "")
		return
	}
	select {
	case a.passwordWork <- struct{}{}:
		defer func() { <-a.passwordWork }()
	default:
		w.Header().Set("Retry-After", "5")
		a.renderAccess(w, r, session, recent, http.StatusTooManyRequests, "Terlalu banyak percobaan. Coba lagi nanti.", "")
		return
	}
	digest, err := hashPassword(password)
	if err != nil {
		authUnavailable(w)
		return
	}
	now := time.Now()
	err = a.store.SetOwnerPassword(r.Context(), hash(session), digest, now.Unix(), now.Add(-ownerVerificationLifetime).Unix())
	switch {
	case errors.Is(err, sqlite.ErrAccessDenied):
		a.renderAccess(w, r, session, false, http.StatusForbidden, "Sign in again with Google to set the owner password.", "")
	case errors.Is(err, sqlite.ErrEmailInUse):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "Another account is using the owner email. Contact the Narita operator to recover access.", "")
	case err != nil:
		authUnavailable(w)
	default:
		accessRedirect(w, r, "disimpan")
	}
}
