package httpserver

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

type deliveryOptions struct {
	Moro, Batam, NeedsContact bool
	AccountPhone              string
}

func optionsFor(ctx context.Context, store *sqlite.Store, account int64, kg int64) (deliveryOptions, error) {
	o := deliveryOptions{Batam: kg > 20}
	if account > 0 {
		err := store.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM moro_delivery_eligibility WHERE account_id=accounts.id), COALESCE(phone,'') FROM accounts WHERE id=?", account).Scan(&o.Moro, &o.AccountPhone)
		o.NeedsContact = o.AccountPhone == ""
		return o, err
	}
	return o, nil
}

type deliveryQuote struct {
	ID, Method, Address, ContactPhone string
	ShippingFee, Total                int64
}

func (q deliveryQuote) MethodLabel() string {
	switch q.Method {
	case "pickup":
		return "Ambil di toko Narita, Moro"
	case "moro":
		return "Antar di Kecamatan Moro"
	case "batam":
		return "Kirim ke Batam"
	}
	return ""
}

func newQuote(b cart, o deliveryOptions, method, address string) (deliveryQuote, error) {
	q := deliveryQuote{Method: method, Total: b.Total}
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
