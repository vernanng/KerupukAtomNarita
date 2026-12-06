package catalog

const (
	Bulat             = "bulat"
	Panjang           = "panjang"
	WarnaWarniPanjang = "warna-warni-panjang"
	WarnaWarniBulat   = "warna-warni-bulat"
	warnaWarniBulatDB = "warna-warna-bulat"
)

// StorageKey preserves the variant's identity in SQLite, including saved carts.
func StorageKey(slug string) string {
	if slug == WarnaWarniBulat {
		return warnaWarniBulatDB
	}
	return slug
}

// Slug also accepts the old spelling from saved records and shared URLs.
func Slug(key string) string {
	if key == warnaWarniBulatDB {
		return WarnaWarniBulat
	}
	return key
}

func ValidStorageKey(key string) bool {
	switch key {
	case Bulat, Panjang, WarnaWarniPanjang, warnaWarniBulatDB:
		return true
	default:
		return false
	}
}
