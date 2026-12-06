package catalog

const (
	Bulat             = "bulat"
	Panjang           = "panjang"
	WarnaWarniPanjang = "warna-warni-panjang"
	WarnaWarnaBulat   = "warna-warna-bulat"
)

func ValidVariant(key string) bool {
	switch key {
	case Bulat, Panjang, WarnaWarniPanjang, WarnaWarnaBulat:
		return true
	default:
		return false
	}
}
