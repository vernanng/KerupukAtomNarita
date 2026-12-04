package httpserver

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"example.com/go-web-app/internal/sqlite"
	"example.com/go-web-app/internal/whatsapp"
)

const sessionCookie = "narita_session"
const challengeCookie = "narita_challenge"
const codeLifetime = 5 * time.Minute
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
	u, err := url.ParseRequestURI(value)
	if err != nil || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.Contains(u.Path, "\\") || u.IsAbs() || u.Host != "" {
		return "/"
	}
	return u.RequestURI()
}

func token() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return hex.EncodeToString(b[:]), err
}

func hash(s string) []byte { sum := sha256.Sum256([]byte(s)); return sum[:] }

func writeCookie(w http.ResponseWriter, r *http.Request, name, value string, seconds int) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: r.TLS != nil || !local, SameSite: http.SameSiteLaxMode})
}

func currentAccount(s *sqlite.Store, r *http.Request) (id int64, role string, ok bool) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || len(c.Value) != 64 {
		return
	}
	err = s.QueryRowContext(r.Context(), `SELECT a.id,a.role FROM sessions s JOIN accounts a ON a.id=s.account_id
		WHERE s.token_hash=? AND s.expires_at>?`, hash(c.Value), time.Now().Unix()).Scan(&id, &role)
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

type loginView struct {
	Verify, SignedIn, Staff, ManageDelivery bool
	Next, Error                             string
}

func sendLoginCode(ctx context.Context, phone, code string) error {
	templateName := os.Getenv("WHATSAPP_AUTH_TEMPLATE")
	language := os.Getenv("WHATSAPP_AUTH_LANGUAGE")
	if language == "" {
		language = "id"
	}
	parameters := []map[string]string{{"type": "text", "text": code}}
	return whatsapp.SendTemplate(ctx, phone, templateName, language, []map[string]any{
		{"type": "body", "parameters": parameters},
		{"type": "button", "sub_type": "url", "index": "0", "parameters": parameters},
	})
}

var errSendLimit = errors.New("send limit reached")

func issueChallenge(ctx context.Context, s *sqlite.Store, phone, source, challenge, code string) error {
	now := time.Now().Unix()
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM login_challenges WHERE created_at <= ?", now-3600); err != nil {
		return err
	}
	var recent, phoneHourly, sourceHourly int
	err = tx.QueryRowContext(ctx, `SELECT count(*) FILTER(WHERE phone=? AND created_at>?),
		count(*) FILTER(WHERE phone=?),count(*) FILTER(WHERE source=?) FROM login_challenges WHERE phone=? OR source=?`,
		phone, now-60, phone, source, phone, source).Scan(&recent, &phoneHourly, &sourceHourly)
	if err != nil {
		return err
	}
	if recent > 0 || phoneHourly >= 5 || sourceHourly >= 30 {
		return errSendLimit
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO login_challenges(token_hash,code_hash,phone,source,created_at) VALUES(?,?,?,?,?)", hash(challenge), hash(challenge+":"+code), phone, source, now)
	if err != nil {
		return err
	}
	return tx.Commit()
}

var errInvalidCode = errors.New("invalid or expired code")

func redeemChallenge(ctx context.Context, s *sqlite.Store, challenge, code string) (string, error) {
	if len(challenge) != 64 || len(code) != 6 {
		return "", errInvalidCode
	}
	now := time.Now().Unix()
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var expected []byte
	var phone string
	err = tx.QueryRowContext(ctx, `UPDATE login_challenges SET attempts=attempts-1
		WHERE token_hash=? AND attempts>0 AND created_at>? RETURNING phone,code_hash`,
		hash(challenge), now-int64(codeLifetime.Seconds())).Scan(&phone, &expected)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errInvalidCode
	}
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare(expected, hash(challenge+":"+code)) != 1 {
		if err = tx.Commit(); err != nil {
			return "", err
		}
		return "", errInvalidCode
	}
	if _, err = tx.ExecContext(ctx, "UPDATE login_challenges SET attempts=0 WHERE token_hash=?", hash(challenge)); err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO accounts(phone) VALUES(?) ON CONFLICT(phone) DO NOTHING", phone); err != nil {
		return "", err
	}
	session, err := token()
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,account_id,expires_at) SELECT ?,id,? FROM accounts WHERE phone=?", hash(session), now+int64(sessionLifetime.Seconds()), phone)
	if err != nil {
		return "", err
	}
	return session, tx.Commit()
}

func registerAuth(mux *http.ServeMux, s *sqlite.Store, views *template.Template, send func(context.Context, string, string) error) {
	render := func(w http.ResponseWriter, status int, data loginView) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(status)
		if err := views.ExecuteTemplate(w, "login", data); err != nil {
			log.Printf("login template: %v", err)
		}
	}
	mux.HandleFunc("GET /masuk", func(w http.ResponseWriter, r *http.Request) {
		actor, role, ok := currentAccount(s, r)
		manage, err := canManageDelivery(r.Context(), s, actor, role)
		if err != nil {
			http.Error(w, "Izin belum tersedia.", 500)
			return
		}
		render(w, 200, loginView{Next: localNext(r.URL.Query().Get("next")), SignedIn: ok, ManageDelivery: manage, Staff: role == "owner" || role == "staff"})
	})
	mux.HandleFunc("POST /masuk", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		w.Header().Set("Cache-Control", "no-store")
		data := loginView{Next: localNext(r.PostFormValue("next"))}
		phone := normalizedPhone(r.PostFormValue("phone"))
		if phone == "" {
			data.Error = "Masukkan nomor WhatsApp yang benar."
			render(w, 400, data)
			return
		}
		challenge, err := token()
		if err != nil {
			http.Error(w, "Gagal membuat kode.", 500)
			return
		}
		n, err := rand.Int(rand.Reader, big.NewInt(1000000))
		if err != nil {
			http.Error(w, "Gagal membuat kode.", 500)
			return
		}
		code := fmt.Sprintf("%06d", n.Int64())
		source, _, _ := net.SplitHostPort(r.RemoteAddr)
		err = issueChallenge(r.Context(), s, phone, source, challenge, code)
		if errors.Is(err, errSendLimit) {
			data.Error = "Permintaan kode terlalu sering. Coba lagi nanti."
			render(w, 429, data)
			return
		}
		if err != nil {
			http.Error(w, "Gagal menyimpan permintaan.", 500)
			return
		}
		if err = send(r.Context(), phone, code); err != nil {
			log.Printf("WhatsApp login delivery failed: %v", err)
			data.Error = "Kode belum bisa dikirim. Coba lagi nanti."
			render(w, 503, data)
			return
		}
		writeCookie(w, r, challengeCookie, challenge, int(codeLifetime.Seconds()))
		data.Verify = true
		render(w, 200, data)
	})
	mux.HandleFunc("POST /masuk/verifikasi", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		w.Header().Set("Cache-Control", "no-store")
		data := loginView{Verify: true, Next: localNext(r.PostFormValue("next"))}
		challenge := ""
		if c, err := r.Cookie(challengeCookie); err == nil {
			challenge = c.Value
		}
		session, err := redeemChallenge(r.Context(), s, challenge, r.PostFormValue("code"))
		if errors.Is(err, errInvalidCode) {
			data.Error = "Kode salah atau sudah kedaluwarsa."
			render(w, 400, data)
			return
		}
		if err != nil {
			http.Error(w, "Gagal memulai sesi.", 500)
			return
		}
		writeCookie(w, r, challengeCookie, "", -1)
		writeCookie(w, r, sessionCookie, session, int(sessionLifetime.Seconds()))
		http.Redirect(w, r, data.Next, http.StatusSeeOther)
	})
	mux.HandleFunc("POST /keluar", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		navigation := pageNavigation(false, localNext(r.PostFormValue("next")))
		if c, err := r.Cookie(sessionCookie); err == nil {
			if _, err = s.ExecContext(r.Context(), "DELETE FROM sessions WHERE token_hash=?", hash(c.Value)); err != nil {
				http.Error(w, "Gagal keluar.", 500)
				return
			}
		}
		writeCookie(w, r, sessionCookie, "", -1)
		http.Redirect(w, r, navigation.HomeURL, http.StatusSeeOther)
	})
}
