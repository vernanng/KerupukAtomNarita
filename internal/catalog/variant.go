package catalog

const (
	Panjang           = "panjang"
	LegacyPanjang     = "lonjong"
	MisspelledPanjang = "longjong"
)

// Slug resolves old names to the public catalog slug.
func Slug(key string) string {
	switch key {
	case LegacyPanjang, MisspelledPanjang:
		return Panjang
	default:
		return key
	}
}

// StorageKey preserves the identity shared by stock, order lines, Bon and
// saved quotes, including when the previous binary uses the same database.
func StorageKey(slug string) string {
	if Slug(slug) == Panjang {
		return LegacyPanjang
	}
	return slug
}
