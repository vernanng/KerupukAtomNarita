package httpserver

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

type deliveryOptions struct {
	SignedIn, Moro, Batam, NeedsContact bool
}

func optionsFor(ctx context.Context, store *sqlite.Store, account int64, kg int64) (deliveryOptions, error) {
	o := deliveryOptions{SignedIn: account > 0, Batam: kg > 20}
	if account > 0 {
		err := store.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM moro_delivery_eligibility WHERE account_id=accounts.id), phone IS NULL FROM accounts WHERE id=?", account).Scan(&o.Moro, &o.NeedsContact)
		return o, err
	}
	return o, nil
}

func (c cart) kilograms() int64 {
	var kg int64
	for _, l := range c.Lines {
		kg += l.Kg
	}
	return kg
}

type deliveryQuote struct {
	ID, Method, Address, ContactPhone string
	BonAllowed                        bool
	Cart                              cart
	ShippingFee, Total                int64
}

func newQuote(b cart, o deliveryOptions, method, address string) (deliveryQuote, error) {
	q := deliveryQuote{Cart: b, Method: method, Total: b.Total}
	if b.Error != "" || b.Total <= 0 {
		return q, errors.New("Periksa kembali jumlah pesanan.")
	}
	switch method {
	case "pickup":
		return q, nil
	case "moro":
		if !o.Moro {
			return q, errors.New("Akun belum memenuhi syarat antar gratis di Moro.")
		}
	case "batam":
		if !o.Batam {
			return q, errors.New("Pengiriman Batam tersedia untuk pesanan di atas 20 kg.")
		}
		q.ShippingFee = 50000
	default:
		return q, errors.New("Pilih cara menerima pesanan yang tersedia.")
	}
	q.Address = strings.TrimSpace(address)
	if !utf8.ValidString(q.Address) || len([]rune(q.Address)) > 500 || q.Address == "" {
		return q, errors.New("Isi alamat pengiriman, maksimal 500 karakter.")
	}
	q.Total += q.ShippingFee
	return q, nil
}

func registerDelivery(mux *http.ServeMux, store *sqlite.Store, views *template.Template) {
	mux.HandleFunc("POST /checkout/quotes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		account, _, ok := currentAccount(store, r)
		if !ok {
			http.Error(w, "Masuk sebelum memesan.", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulir tidak valid.", 400)
			return
		}
		b := readCart(r.PostForm)
		options, err := optionsFor(r.Context(), store, account, b.kilograms())
		if err != nil {
			http.Error(w, "Pilihan pengiriman belum tersedia.", 500)
			return
		}
		q, err := newQuote(b, options, r.PostForm.Get("method"), r.PostForm.Get("address"))
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if raw := strings.TrimSpace(r.PostForm.Get("contact_phone")); options.NeedsContact && raw != "" {
			q.ContactPhone = normalizedPhone(raw)
			if q.ContactPhone == "" {
				http.Error(w, "Masukkan nomor WhatsApp yang benar untuk pemberitahuan pesanan.", http.StatusBadRequest)
				return
			}
		}
		var id [16]byte
		if _, err = rand.Read(id[:]); err != nil {
			http.Error(w, "Pesanan belum dapat ditinjau.", 500)
			return
		}
		q.ID = hex.EncodeToString(id[:])
		now := time.Now().Unix()
		// Confirmed orders keep their own snapshot. Old unconfirmed addresses need not be retained.
		_, err = store.ExecContext(r.Context(), "DELETE FROM delivery_quotes WHERE created_at < ?", now-86400)
		if err == nil {
			_, err = store.ExecContext(r.Context(), `INSERT INTO delivery_quotes
                (id,account_id,cart,method,address,subtotal,shipping_fee,total_kg,created_at,contact_phone)
                VALUES(?,?,?,?,?,?,?,?,?,NULLIF(?,''))`, q.ID, account, b.Query, q.Method, q.Address, b.Total, q.ShippingFee, b.kilograms(), now, q.ContactPhone)
		}
		if err != nil {
			http.Error(w, "Pesanan belum dapat ditinjau.", 500)
			return
		}
		http.Redirect(w, r, "/checkout/quotes/"+q.ID, http.StatusSeeOther)
	})
	mux.HandleFunc("GET /checkout/quotes/{key}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		account, _, ok := currentAccount(store, r)
		if !ok {
			http.Error(w, "Masuk sebelum memesan.", http.StatusUnauthorized)
			return
		}
		var q deliveryQuote
		var query string
		var subtotal int64
		err := store.QueryRowContext(r.Context(), `SELECT id,cart,method,address,subtotal,shipping_fee,COALESCE(contact_phone,''),
                EXISTS(SELECT 1 FROM bon_limits b WHERE b.account_id=delivery_quotes.account_id AND (b.limit_kg>0 OR b.once_kg>0))
            FROM delivery_quotes WHERE id=? AND account_id=? AND created_at>=?`, r.PathValue("key"), account, time.Now().Unix()-86400).Scan(&q.ID, &query, &q.Method, &q.Address, &subtotal, &q.ShippingFee, &q.ContactPhone, &q.BonAllowed)
		if errors.Is(err, sql.ErrNoRows) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			http.Error(w, "Rincian belum tersedia.", 500)
			return
		}
		values, err := url.ParseQuery(query)
		if err != nil {
			http.Error(w, "Rincian tidak valid.", 500)
			return
		}
		q.Cart = readCart(values)
		q.Total = subtotal + q.ShippingFee
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "quoted-page", q)
	})
}
