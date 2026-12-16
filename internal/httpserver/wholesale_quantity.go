package httpserver

import (
	"maps"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"example.com/go-web-app/internal/catalog"
)

// Match the decimal and exponent spellings allowed by an HTML number input.
var wholesaleNumber = regexp.MustCompile(`^(-?)([0-9]*)(?:\.([0-9]+))?(?:[eE]([+-]?[0-9]+))?$`)

// Convert exact whole counts to digits for readCart's uint32 range check.
// Leave invalid text intact so readCart reports its usual validation error.
func wholesaleQuantity(raw string) string {
	m := wholesaleNumber.FindStringSubmatch(raw)
	if m == nil || (m[2] == "" && m[3] == "") {
		return raw
	}
	digits := strings.TrimLeft(m[2]+m[3], "0")
	if digits == "" {
		return "0"
	}
	if m[1] == "-" {
		return raw
	}
	var exponent int64
	if m[4] != "" {
		var err error
		exponent, err = strconv.ParseInt(m[4], 10, 32)
		if err != nil {
			return raw
		}
	}
	significant := strings.TrimRight(digits, "0")
	// Shift the decimal point without expanding an arbitrarily large exponent.
	zeros := exponent - int64(len(m[3])) + int64(len(digits)-len(significant))
	if zeros < 0 || int64(len(significant))+zeros > 10 {
		return raw
	}
	return significant + strings.Repeat("0", int(zeros))
}

func readWholesaleCart(values url.Values, controls ...string) cart {
	normalized := maps.Clone(values)
	for key, entries := range values {
		if catalog.ValidCartKey(key) && len(entries) == 1 {
			normalized[key] = []string{wholesaleQuantity(entries[0])}
		}
	}
	return readCart(normalized, controls...)
}
