package checkout

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

type checkout struct {
	Config
	db    *sql.DB
	views *template.Template
}
type page struct {
	Product, Token, Status, PaymentURL string
	Price                              int64
	Enabled, Refresh                   bool
}

func Register(mux *http.ServeMux, db *sql.DB, views *template.Template, c Config) {
	h := checkout{c, db, views}
	mux.HandleFunc("GET /checkout", h.form)
	mux.HandleFunc("POST /checkout", h.start)
	mux.HandleFunc("GET /checkout/{ref}", h.receipt)
}
func (h checkout) render(w http.ResponseWriter, p page) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.views.ExecuteTemplate(w, "checkout", p); err != nil {
		log.Print("checkout template: ", err)
	}
}

func (h checkout) form(w http.ResponseWriter, r *http.Request) {
	p := page{Product: h.product, Price: h.price, Enabled: h.enabled()}
	if p.Enabled {
		var b [20]byte
		if _, err := rand.Read(b[:]); err != nil {
			http.Error(w, "Gagal memuat pembayaran.", 500)
			return
		}
		p.Token = hex.EncodeToString(b[:])
		http.SetCookie(w, &http.Cookie{Name: "narita_checkout", Value: p.Token, Path: "/checkout", MaxAge: 3600, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	h.render(w, p)
}

var referencePattern = regexp.MustCompile("^[a-f0-9]{40}$")

func (h checkout) start(w http.ResponseWriter, r *http.Request) {
	if !h.enabled() {
		http.Error(w, "Pembayaran uji belum tersedia.", 503)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	cookie, err := r.Cookie("narita_checkout")
	if err != nil || r.ParseForm() != nil {
		http.Error(w, "Muat ulang halaman pembayaran.", 403)
		return
	}
	ref := r.PostForm.Get("token")
	if !referencePattern.MatchString(ref) || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(ref)) != 1 {
		http.Error(w, "Muat ulang halaman pembayaran.", 403)
		return
	}
	// Claim the form once, before contacting Xendit. A lost response must not
	// turn a repeated browser submission into a second payment request.
	res, err := h.db.ExecContext(r.Context(), "INSERT INTO checkout_orders(reference, product, amount) VALUES(?,?,?) ON CONFLICT(reference) DO NOTHING", ref, h.product, h.price)
	if err != nil {
		http.Error(w, "Gagal menyimpan pesanan.", 500)
		return
	}
	n, err := res.RowsAffected()
	if err != nil {
		http.Error(w, "Gagal memeriksa pesanan.", 500)
		return
	}
	if n == 0 {
		http.Redirect(w, r, "/checkout/"+ref, 303)
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Second)
	defer cancel()
	s, err := h.create(ctx, ref)
	if err != nil || !s.matches(ref, h.price) || s.Status != "ACTIVE" || !validTestLink(s.Link) {
		log.Printf("checkout %s: gagal membuat sesi Xendit: %v", ref, err)
		_, _ = h.db.Exec("UPDATE checkout_orders SET status='UNCONFIRMED' WHERE reference=?", ref)
		http.Redirect(w, r, "/checkout/"+ref, 303)
		return
	}
	if _, err = h.db.Exec("UPDATE checkout_orders SET session_id=?,status='ACTIVE' WHERE reference=?", s.ID, ref); err != nil {
		http.Error(w, "Gagal menyimpan sesi pembayaran.", 500)
		return
	}
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, s.Link, 303)
}

var messages = map[string]string{
	"CREATING":    "Sesi pembayaran sedang disiapkan.",
	"UNCONFIRMED": "Sesi uji belum terkonfirmasi. Periksa transaksi di dasbor Xendit sebelum mencoba lagi.",
	"ACTIVE":      "Menunggu pembayaran.",
	"COMPLETED":   "Pembayaran uji berhasil.",
	"EXPIRED":     "Waktu pembayaran telah habis.",
	"CANCELED":    "Pembayaran dibatalkan.",
}

func (h checkout) receipt(w http.ResponseWriter, r *http.Request) {
	ref := r.PathValue("ref")
	if !referencePattern.MatchString(ref) {
		http.NotFound(w, r)
		return
	}
	var p page
	var id, state string
	err := h.db.QueryRowContext(r.Context(), "SELECT product,amount,session_id,status FROM checkout_orders WHERE reference=?", ref).Scan(&p.Product, &p.Price, &id, &state)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "Gagal membaca status.", 500)
		return
	}
	p.Token = ref
	p.Status = messages[state]
	p.Refresh = state == "ACTIVE" || state == "CREATING"
	if state != "ACTIVE" {
		h.render(w, p)
		return
	}
	p.Status = "Status pembayaran belum dapat diperiksa. Coba lagi."
	if h.key == "" {
		h.render(w, p)
		return
	}
	s, err := h.call(r.Context(), http.MethodGet, "/"+url.PathEscape(id), nil)
	if err != nil || s.ID != id || !s.matches(ref, p.Price) {
		h.render(w, p)
		return
	}
	switch s.Status {
	case "ACTIVE":
		p.Status = messages["ACTIVE"]
		if validTestLink(s.Link) {
			p.PaymentURL = s.Link
		}
	case "COMPLETED", "CANCELED", "EXPIRED":
		if _, err := h.db.ExecContext(r.Context(), "UPDATE checkout_orders SET status=? WHERE reference=? AND status='ACTIVE'", s.Status, ref); err != nil {
			http.Error(w, "Gagal menyimpan status.", 500)
			return
		}
		p.Status = messages[s.Status]
		p.Refresh = false
	}
	h.render(w, p)
}
