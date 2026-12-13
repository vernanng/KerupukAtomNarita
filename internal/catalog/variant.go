package catalog

import (
	"fmt"
	"strings"
)

const (
	Bulat             = "bulat"
	Panjang           = "panjang"
	WarnaWarniPanjang = "warna-warni-panjang"
	WarnaWarniBulat   = "warna-warni-bulat"
	warnaWarniBulatDB = "warna-warna-bulat"

	Pack500g       int64 = 500
	Pack1Kg        int64 = 1000
	Pack500gSuffix       = "-500g"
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

// PackKey returns the cart/route key for a variety and pack weight (500 g or 1 kg).
func PackKey(slug string, packGrams int64) string {
	if packGrams == Pack500g {
		return slug + Pack500gSuffix
	}
	return slug
}

// SplitCartKey parses a canonical or legacy cart key into its base SQLite storage key and pack weight in grams.
func SplitCartKey(raw string) (storageKey string, packGrams int64, ok bool) {
	packGrams = Pack1Kg
	base := raw
	if trimmed, has500g := strings.CutSuffix(raw, Pack500gSuffix); has500g {
		packGrams = Pack500g
		base = trimmed
	}
	key := StorageKey(base)
	if !ValidStorageKey(key) {
		return "", 0, false
	}
	return key, packGrams, true
}

func ValidCartKey(raw string) bool {
	_, _, ok := SplitCartKey(raw)
	return ok
}

// BillableKg returns the whole-kilogram ceiling used for Pos Reguler freight.
func BillableKg(grams int64) int64 {
	if grams <= 0 {
		return 0
	}
	return (grams + 999) / 1000
}

// FormatGramsID formats a weight in Indonesian storefront copy (e.g., "500 g", "1 kg", "1,5 kg").
func FormatGramsID(grams int64) string {
	if grams <= 0 {
		return "0 kg"
	}
	if grams < 1000 {
		return fmt.Sprintf("%d g", grams)
	}
	whole := grams / 1000
	rem := grams % 1000
	if rem == 0 {
		return fmt.Sprintf("%d kg", whole)
	}
	if rem == 500 {
		return fmt.Sprintf("%d,5 kg", whole)
	}
	return fmt.Sprintf("%d,%03d kg", whole, rem)
}

// FormatGramsEN formats a weight in English Admin Console copy (e.g., "500 g", "1 kg", "1.5 kg").
func FormatGramsEN(grams int64) string {
	if grams <= 0 {
		return "0 kg"
	}
	if grams < 1000 {
		return fmt.Sprintf("%d g", grams)
	}
	whole := grams / 1000
	rem := grams % 1000
	if rem == 0 {
		return fmt.Sprintf("%d kg", whole)
	}
	if rem == 500 {
		return fmt.Sprintf("%d.5 kg", whole)
	}
	return fmt.Sprintf("%d.%03d kg", whole, rem)
}

// FormatKgDecimalEN formats grams as a decimal kilogram string for <input type="number" step="0.5">.
func FormatKgDecimalEN(grams int64) string {
	if grams <= 0 {
		return "0"
	}
	whole := grams / 1000
	rem := grams % 1000
	if rem == 0 {
		return fmt.Sprintf("%d", whole)
	}
	if rem == 500 {
		return fmt.Sprintf("%d.5", whole)
	}
	return fmt.Sprintf("%d.%03d", whole, rem)
}

// FormatLineQty formats a single order line's quantity by pack weight.
func FormatLineQty(packGrams, qty int64) string {
	if packGrams == Pack500g {
		return fmt.Sprintf("%d × 500 g", qty)
	}
	return fmt.Sprintf("%d kg", qty)
}
