package httpserver

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

type deliveryOptions struct {
	Moro, NeedsContact bool
	BatamFee           int64
	AccountPhone       string
}

const moroDeliveryMinimum = 5
const moroDeliveryError = "Antar gratis di Moro tersedia untuk pesanan di atas 5 kg. Pilih ambil di toko."
const batamDeliveryBlockKg = 20
const batamDeliveryBlockFee = 40_000
const batamDeliveryError = "Pengiriman ke Batam hanya tersedia jika total berat keranjang tepat 20 kg, 40 kg, 60 kg, dan seterusnya."

func batamShippingFee(kg int64) int64 {
	if kg <= 0 || kg%batamDeliveryBlockKg != 0 {
		return 0
	}
	return kg / batamDeliveryBlockKg * batamDeliveryBlockFee
}

func optionsFor(ctx context.Context, store *sqlite.Store, account int64, kg int64) (deliveryOptions, error) {
	o := deliveryOptions{Moro: kg > moroDeliveryMinimum, BatamFee: batamShippingFee(kg), NeedsContact: true}
	if account > 0 {
		err := store.QueryRowContext(ctx, "SELECT COALESCE(phone,'') FROM accounts WHERE id=?", account).Scan(&o.AccountPhone)
		o.NeedsContact = o.AccountPhone == ""
		return o, err
	}
	return o, nil
}

type deliveryQuote struct {
	ID, Method, Address, ContactPhone string
	GuestName                         string
	ShippingFee, Total                int64
}

type deliveryError struct{ field, message string }

func (e *deliveryError) Error() string { return e.message }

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
			return q, &deliveryError{"delivery-method", moroDeliveryError}
		}
	case "batam":
		if o.BatamFee == 0 {
			return q, &deliveryError{"delivery-method", batamDeliveryError}
		}
		q.ShippingFee = o.BatamFee
	default:
		return q, &deliveryError{"delivery-method", "Pilih cara menerima pesanan yang tersedia."}
	}
	q.Address = strings.TrimSpace(address)
	if !utf8.ValidString(q.Address) || len([]rune(q.Address)) > 500 || q.Address == "" {
		return q, &deliveryError{"delivery-address", "Isi alamat pengiriman, maksimal 500 karakter."}
	}
	q.Total += q.ShippingFee
	return q, nil
}

func savedDeliveryIssue(method string, kg, fee int64) string {
	switch method {
	case "moro":
		if kg <= moroDeliveryMinimum {
			return moroDeliveryError
		}
	case "batam":
		currentFee := batamShippingFee(kg)
		if currentFee == 0 {
			return batamDeliveryError
		}
		if fee != currentFee {
			return "Ongkir Batam pada tinjauan ini sudah tidak berlaku. Tinjau ulang untuk melihat ongkir terbaru."
		}
	}
	return ""
}
