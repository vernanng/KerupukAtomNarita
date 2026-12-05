package buku

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestFinalTaxIllustration(t *testing.T) {
	now := time.Date(2026, time.December, 5, 9, 0, 0, 0, WIB)
	for _, test := range []struct {
		name, month, previous, before, current, basis, tax, rule string
		crossed, ineligible, invalid                             bool
	}{
		{name: "exemption exact", month: "2025-03", previous: "400000000", before: "490000000", current: "10000000", basis: "Rp 0", tax: "Rp 0,000", rule: "PP 55/2022 (Pasal"},
		{name: "crosses exemption", month: "2026-04", previous: "700000000", before: "490000000", current: "30000000", basis: "Rp 20.000.000", tax: "Rp 100.000,000", rule: "22 April 2026"},
		{name: "exact fractional rupiah", month: "2026-05", previous: "700000000", before: "500000000", current: "1", basis: "Rp 1", tax: "Rp 0,005", rule: "sebagaimana diubah PP 20/2026"},
		{name: "equal previous limit", month: "2026-06", previous: "4800000000", before: "4790000000", current: "10000000", basis: "Rp 10.000.000", tax: "Rp 50.000,000"},
		{name: "exceeds current limit", month: "2026-06", previous: "4800000000", before: "4790000000", current: "20000000", basis: "Rp 20.000.000", tax: "Rp 100.000,000", crossed: true},
		{name: "exceeds previous limit", month: "2026-06", previous: "4800000001", before: "0", current: "510000000", ineligible: true},
		{name: "no extra exemption", month: "2026-07", previous: "900000000", before: "510000000", current: "1000000", basis: "Rp 1.000.000", tax: "Rp 5.000,000"},
		{name: "missing is unknown", month: "2026-05", previous: "", before: "0", current: "0", invalid: true},
		{name: "January brought forward", month: "2026-01", previous: "0", before: "1", current: "0", invalid: true},
		{name: "negative gross", month: "2026-05", previous: "0", before: "0", current: "-1", invalid: true},
		{name: "outside verified period", month: "2027-01", previous: "0", before: "0", current: "0", invalid: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			fields := url.Values{
				"bulan": {test.month}, "tahun_lalu": {test.previous}, "sebelum": {test.before},
				"bulan_ini": {test.current}, "asumsi": {"ya"},
			}
			got, err := SimulateFinalTax(fields, now)
			if (err != nil) != test.invalid || got.Basis != test.basis || got.Amount != test.tax ||
				got.CrossedLimit != test.crossed || got.Ineligible != test.ineligible || !strings.Contains(got.Rule, test.rule) {
				t.Fatalf("got %#v, %v", got, err)
			}
		})
	}
}
