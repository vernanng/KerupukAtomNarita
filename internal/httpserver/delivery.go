package httpserver

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"example.com/go-web-app/internal/sqlite"
)

const (
	payOnline   = "online"
	payAtPickup = "at_pickup"
)

type deliveryOptions struct {
	BatamFee       int64
	KantorPosReady bool
	AccountPhone   string
	AccountName    string
}

const checkoutPhoneError = "Masukkan nomor WhatsApp yang valid, misalnya 081234567890."
const moroDeliveryError = "Pengantaran di Kecamatan Moro sudah dihentikan. Pilih ambil di toko atau pengiriman ke Batam jika tersedia."
const shippingBlockKg = 20
const batamDeliveryBlockFee = 40_000
const batamDeliveryError = "Pengiriman ke Batam hanya tersedia jika total berat keranjang tepat 20 kg, 40 kg, 60 kg, dan seterusnya."

func batamShippingFee(kg int64) int64 {
	if kg <= 0 || kg%shippingBlockKg != 0 {
		return 0
	}
	return kg / shippingBlockKg * batamDeliveryBlockFee
}

func optionsFor(ctx context.Context, store *sqlite.Store, account int64, kg int64) (deliveryOptions, error) {
	o := deliveryOptions{
		BatamFee:       batamShippingFee(kg),
		KantorPosReady: kg >= kantorPosMinKg && kg <= kantorPosMaxKg,
	}
	if account > 0 {
		var name string
		err := store.QueryRowContext(ctx, "SELECT COALESCE(phone,''), COALESCE(customer_name,'') FROM accounts WHERE id=?", account).Scan(&o.AccountPhone, &name)
		o.AccountPhone = normalizedPhone(o.AccountPhone)
		o.AccountName = strings.TrimSpace(name)
		return o, err
	}
	return o, nil
}

type deliveryQuote struct {
	ID, Method, ShippingProvince, Address, ContactPhone string
	ShippingCity, ShippingPostalCode, ShippingStreet    string
	GuestName, PaymentMethod                            string
	ShippingFee, Total                                  int64
	MarketingOptIn                                      bool
}

func (q deliveryQuote) FormAddress() string {
	if q.Method == "kantor_pos" && q.ShippingStreet != "" {
		return q.ShippingStreet
	}
	return q.Address
}

func parseMarketingOptIn(values url.Values) (bool, error) {
	entries := values["whatsapp_marketing_opt_in"]
	if len(entries) == 0 {
		return false, nil
	}
	if len(entries) == 1 && entries[0] == "1" {
		return true, nil
	}
	if len(entries) == 1 && entries[0] == "" {
		return false, nil
	}
	return false, &deliveryError{"whatsapp-opt-in", "Pilihan promo WhatsApp tidak valid."}
}

type deliveryError struct{ field, message string }

func (e *deliveryError) Error() string { return e.message }

func deliveryLabel(method string) string {
	switch method {
	case "pickup":
		return "Ambil di toko Narita, Moro"
	case "moro":
		return "Antar di Kecamatan Moro"
	case "karimun":
		return "Ambil di pelabuhan tujuan, Kabupaten Karimun"
	case "tanjung_batu":
		return "Ambil di pelabuhan Tanjung Batu"
	case "batam":
		return "Antar ke alamat di Batam"
	case "kantor_pos":
		return "Kirim via Kantor Pos (Pos Reguler)"
	}
	return ""
}

func (q deliveryQuote) MethodLabel() string  { return deliveryLabel(q.Method) }
func (q deliveryQuote) ProvinceName() string { return kantorPosProvinceName(q.ShippingProvince) }

func portShippingRate(method string) int64 {
	switch method {
	case "karimun":
		return 30_000
	case "tanjung_batu":
		return 20_000
	}
	return 0
}

func newQuote(b cart, method, province, city, postalCode, address, payment string, onlineReady bool) (deliveryQuote, error) {
	q := deliveryQuote{Method: method, PaymentMethod: payment, Total: b.Total}
	if b.Error != "" || b.Total <= 0 {
		return q, errors.New("Periksa kembali jumlah pesanan.")
	}
	switch payment {
	case payAtPickup:
		if method != "pickup" {
			return q, &deliveryError{"payment-method", "Bayar saat ambil hanya tersedia di toko Narita, Moro."}
		}
	case payOnline:
		if !onlineReady {
			return q, &deliveryError{"payment-method", "Pembayaran online sementara tidak tersedia."}
		}
	default:
		return q, &deliveryError{"payment-method", "Pilih cara pembayaran yang tersedia."}
	}
	switch method {
	case "pickup":
		return q, nil
	case "moro":
		return q, &deliveryError{"delivery-method", moroDeliveryError}
	case "batam":
		q.ShippingFee = batamShippingFee(b.Weight)
		if q.ShippingFee == 0 {
			return q, &deliveryError{"delivery-method", batamDeliveryError}
		}
	case "karimun", "tanjung_batu":
		// Partial-block port pricing is pending confirmation.
		if b.Weight%shippingBlockKg != 0 {
			return q, &deliveryError{"delivery-method", "Ongkir untuk berat ini belum tersedia. Hubungi toko Narita."}
		}
		q.ShippingFee = b.Weight / shippingBlockKg * portShippingRate(method)
	case "kantor_pos":
		if b.Weight < kantorPosMinKg || b.Weight > kantorPosMaxKg {
			return q, &deliveryError{"delivery-method", kantorPosWeightError}
		}
		prov, ok := lookupKantorPosProvince(province)
		if !ok {
			return q, &deliveryError{"shipping-province", kantorPosProvinceError}
		}
		q.ShippingProvince = prov.Code
		q.ShippingFee = b.Weight * prov.RatePerKg
		q.Total += q.ShippingFee
		formatted, field, errMsg := validateKantorPosDestination(prov, city, postalCode, address)
		if errMsg != "" {
			return q, &deliveryError{field, errMsg}
		}
		q.ShippingCity = strings.TrimSpace(city)
		q.ShippingPostalCode = strings.TrimSpace(postalCode)
		q.ShippingStreet = strings.TrimSpace(address)
		q.Address = formatted
		return q, nil
	default:
		return q, &deliveryError{"delivery-method", "Pilih cara menerima pesanan yang tersedia."}
	}
	q.Total += q.ShippingFee
	if method != "tanjung_batu" {
		q.Address = strings.TrimSpace(address)
		if !utf8.ValidString(q.Address) || len([]rune(q.Address)) > 500 || q.Address == "" {
			if method == "karimun" {
				return q, &deliveryError{"delivery-address", "Isi nama pelabuhan tujuan, maksimal 500 karakter."}
			}
			return q, &deliveryError{"delivery-address", "Isi alamat pengiriman, maksimal 500 karakter."}
		}
	}
	return q, nil
}

func savedDeliveryIssue(method, province string, kg, fee int64) string {
	switch method {
	case "karimun", "tanjung_batu":
		if kg <= 0 || kg%shippingBlockKg != 0 || fee != kg/shippingBlockKg*portShippingRate(method) {
			return "Ongkir pelabuhan tidak sesuai. Tinjau ulang pilihan pengiriman."
		}
	case "moro":
		return moroDeliveryError
	case "batam":
		currentFee := batamShippingFee(kg)
		if currentFee == 0 {
			return batamDeliveryError
		}
		if fee != currentFee {
			return "Ongkir Batam pada tinjauan ini sudah tidak berlaku. Tinjau ulang untuk melihat ongkir terbaru."
		}
	case "kantor_pos":
		if kg < kantorPosMinKg || kg > kantorPosMaxKg {
			return kantorPosWeightError
		}
		currentFee, ok := kantorPosShippingFee(province, kg)
		if !ok {
			return kantorPosProvinceError
		}
		if fee != currentFee {
			return "Ongkir Kantor Pos pada tinjauan ini sudah tidak berlaku. Tinjau ulang untuk melihat ongkir terbaru."
		}
	}
	return ""
}

func adminDeliveryLabel(method string) string {
	switch method {
	case "pickup":
		return "Pickup at the Narita store in Moro"
	case "moro":
		return "Delivery in Moro"
	case "karimun":
		return "Pickup at the destination port in Karimun"
	case "tanjung_batu":
		return "Pickup at Tanjung Batu port"
	case "batam":
		return "Delivery to a Batam address"
	case "kantor_pos":
		return "Kantor Pos (Pos Reguler)"
	}
	return ""
}

func (p checkoutPage) PreviewFee(method string) int64 {
	if method == "batam" {
		return batamShippingFee(p.Cart.Weight)
	}
	if method == "kantor_pos" {
		fee, _ := kantorPosShippingFee(p.Quote.ShippingProvince, p.Cart.Weight)
		return fee
	}
	if p.Cart.Weight%shippingBlockKg == 0 {
		return p.Cart.Weight / shippingBlockKg * portShippingRate(method)
	}
	return 0
}
func (p checkoutPage) PreviewTotal() int64 { return p.Cart.Total + p.PreviewFee(p.Quote.Method) }
