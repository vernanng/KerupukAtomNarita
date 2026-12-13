package httpserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
)

const sessionCookie = "narita_session"
const sessionLifetime = 30 * 24 * time.Hour

var validPhone = regexp.MustCompile(`^[1-9][0-9]{7,14}$`)
var phoneFormatting = strings.NewReplacer(" ", "", "-", "", "(", "", ")", "")

func normalizedPhone(value string) string {
	s := phoneFormatting.Replace(strings.TrimSpace(value))
	if strings.HasPrefix(s, "+") {
		s = s[1:]
	} else if strings.HasPrefix(s, "0") {
		s = "62" + s[1:]
	}
	if !validPhone.MatchString(s) {
		return ""
	}
	return s
}

func localNext(value string) string {
	u, err := url.Parse(value)
	if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n\t") || u.IsAbs() || u.Host != "" {
		return "/"
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return "/"
		}
	}
	if query, err := url.ParseQuery(u.RawQuery); err == nil && query.Has("lang") {
		query.Del("lang")
		u.RawQuery = query.Encode()
	}
	return u.String()
}

func token() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func hash(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }

func writeCookie(w http.ResponseWriter, r *http.Request, name, value string, seconds int) {
	writeCookieAt(w, r, name, value, "/", seconds)
}

// Cookies are shared across ports. Keep each secondary preview signed in independently.
func cookieName(r *http.Request, name string) string {
	host, port, err := net.SplitHostPort(r.Host)
	if err == nil && r.TLS != nil && host == "127.0.0.1" && port != "3000" {
		return name + "_" + port
	}
	return name
}

func writeCookieAt(w http.ResponseWriter, r *http.Request, name, value, path string, seconds int) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	http.SetCookie(w, &http.Cookie{Name: cookieName(r, name), Value: value, Path: path, MaxAge: seconds, HttpOnly: true, Secure: r.TLS != nil || !local, SameSite: http.SameSiteLaxMode})
}

func writeAuthCookie(w http.ResponseWriter, r *http.Request, name, value string, seconds int) {
	writeCookieAt(w, r, name, value, "/masuk", seconds)
}

func readCookieToken(r *http.Request, name string) string {
	c, err := r.Cookie(cookieName(r, name))
	if err != nil || len(c.Value) != 64 {
		return ""
	}
	return c.Value
}

func currentAccount(s *sqlite.Store, r *http.Request) (id int64, role string, ok bool) {
	return accountForSession(s, r, readCookieToken(r, sessionCookie))
}

func accountForSession(s *sqlite.Store, r *http.Request, session string) (id int64, role string, ok bool) {
	if session == "" {
		return
	}
	err := s.QueryRowContext(r.Context(), `SELECT a.id,
		CASE WHEN a.managed AND m.token_hash IS NULL THEN 'customer' ELSE a.role END
		FROM sessions s JOIN account_access_roles a ON a.id=s.account_id
		LEFT JOIN managed_access_sessions m ON m.token_hash=s.token_hash
		WHERE s.token_hash=? AND s.expires_at>?`, hash(session), time.Now().Unix()).Scan(&id, &role)
	return id, role, err == nil
}

// Browsers identify the initiator of cross-origin writes. Provider webhooks
// authenticate independently and generally omit both headers.
func protectBrowserWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			origin := r.Header.Get("Origin")
			if origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) || (u.Scheme != "https" && u.Scheme != "http") {
					http.Error(w, "Permintaan lintas situs ditolak.", http.StatusForbidden)
					return
				}
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Permintaan lintas situs ditolak.", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func registerLogout(mux *http.ServeMux, s *sqlite.Store) {
	mux.HandleFunc("POST /keluar", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName(r, sessionCookie)); err == nil {
			if _, err = s.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", hash(c.Value)); err != nil {
				http.Error(w, "Gagal keluar.", 500)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		writeCookie(w, r, sessionCookie, "", -1)
		writeAuthCookie(w, r, googleFlowCookie, "", -1)
		writeAuthCookie(w, r, googleCartCookie, "", -1)
		writeAuthCookie(w, r, googleRegistrationCookie, "", -1)
		writeCookie(w, r, checkoutGoogleCookie, "", -1)
		writeAuthCookie(w, r, facebookFlowCookie, "", -1)
		writeAuthCookie(w, r, facebookCartCookie, "", -1)
		writeAuthCookie(w, r, facebookRegistrationCookie, "", -1)
		writeAuthCookie(w, r, recoveryCookie, "", -1)
		writeAuthCookie(w, r, formCookie, "", -1)
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}
