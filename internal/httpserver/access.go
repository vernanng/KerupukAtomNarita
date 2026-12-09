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
	"ditambahkan": "Email staf ditambahkan. Akses menunggu verifikasi Google.",
	"dicabut":     "Akses staf dicabut.",
	"disimpan":    "Kata sandi pemilik disimpan. Sesi pemilik lainnya telah diakhiri.",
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
		http.Error(w, "Halaman ini hanya untuk pemilik.", http.StatusForbidden)
		return "", false, false
	}
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
			return "", false, false
		}
		if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
			subtle.ConstantTimeCompare([]byte(accessFormToken(session)), []byte(r.PostForm.Get("form_token"))) != 1 {
			http.Error(w, "Buka kembali halaman Kelola akses staf dan coba lagi.", http.StatusForbidden)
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
		http.Error(w, "Akses staf tidak tersedia.", http.StatusForbidden)
		return
	}
	session, recent, ok := a.requireOwnerAccess(w, r)
	if !ok {
		return
	}
	email := normalizedEmail(r.PostForm.Get("email"))
	if email == "" {
		a.renderAccess(w, r, session, recent, http.StatusBadRequest, "Masukkan alamat email staf yang valid.", "")
		return
	}
	err := a.store.InviteStaff(r.Context(), hash(session), email, a.ownerEmail, time.Now().Unix())
	switch {
	case errors.Is(err, sqlite.ErrAccessDenied):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "Email ini sudah terdaftar atau tidak bisa ditambahkan sebagai staf.", email)
	case err != nil:
		authUnavailable(w)
	default:
		accessRedirect(w, r, "ditambahkan")
	}
}

func (a *authHTTP) revokeStaff(w http.ResponseWriter, r *http.Request) {
	if a.store.AdminEmail() != "" {
		http.Error(w, "Akses staf tidak tersedia.", http.StatusForbidden)
		return
	}
	session, recent, ok := a.requireOwnerAccess(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PostForm.Get("id"), 10, 64)
	kind := r.PostForm.Get("kind")
	if err != nil || id <= 0 || (kind != "email" && kind != "legacy") {
		http.Error(w, "Pilihan staf tidak valid.", http.StatusBadRequest)
		return
	}
	err = a.store.RevokeStaff(r.Context(), hash(session), id, kind == "legacy", time.Now().Unix())
	switch {
	case errors.Is(err, sqlite.ErrAccessDenied):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "Akses staf ini sudah berubah. Periksa daftar terbaru.", "")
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
		a.renderAccess(w, r, session, false, http.StatusForbidden, "Masuk kembali dengan Google untuk mengatur kata sandi pemilik.", "")
		return
	}
	password := r.PostForm.Get("password")
	if !utf8.ValidString(password) || len(password) > 1024 || utf8.RuneCountInString(password) < 15 || password != r.PostForm.Get("confirm_password") {
		a.renderAccess(w, r, session, recent, http.StatusBadRequest, "Gunakan minimal 15 karakter dan pastikan kedua kata sandi sama.", "")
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
		a.renderAccess(w, r, session, false, http.StatusForbidden, "Masuk kembali dengan Google untuk mengatur kata sandi pemilik.", "")
	case errors.Is(err, sqlite.ErrEmailInUse):
		a.renderAccess(w, r, session, recent, http.StatusConflict, "Email pemilik sudah digunakan oleh akun lain. Hubungi pengelola Narita untuk pemulihan akses.", "")
	case err != nil:
		authUnavailable(w)
	default:
		accessRedirect(w, r, "disimpan")
	}
}
