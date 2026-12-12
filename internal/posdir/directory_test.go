package posdir

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestDirectoryCoverage(t *testing.T) {
	rows := directory()
	if len(rows) != 83_712 {
		t.Fatalf("directory has %d rows, want 83,712", len(rows))
	}
	provinces := make(map[string]bool)
	cities := make(map[string]bool)
	codes := make(map[string]bool)
	codePattern := regexp.MustCompile("^[1-9][0-9]{4}$")
	for _, row := range rows {
		d := row.destination
		if !codePattern.MatchString(d.PostalCode) || d.Province == "" || d.City == "" || d.District == "" || d.Village == "" {
			t.Fatalf("incomplete destination: %+v", d)
		}
		provinces[d.Province] = true
		cities[d.Province+"/"+d.City] = true
		codes[d.PostalCode] = true
	}
	if len(provinces) != 38 || len(cities) != 514 || len(codes) != 10_668 {
		t.Fatalf("coverage = %d provinces, %d cities, %d postcodes", len(provinces), len(cities), len(codes))
	}
}

func TestSearch(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  Destination
	}{
		{"10110", Destination{"DKI Jakarta", "Kota Jakarta Pusat", "Gambir", "Gambir", "10110"}},
		{"29663 KARIMUN moro timur", Destination{"Kepulauan Riau", "Kabupaten Karimun", "Moro", "Moro Timur", "29663"}},
		{"papua barat daya, kasi baru 98383", Destination{"Papua Barat Daya", "Kabupaten Tambrauw", "Kasi", "Kasi Baru", "98383"}},
		{"kasi baru", Destination{"Papua Barat Daya", "Kabupaten Tambrauw", "Kasi", "Kasi Baru", "98383"}},
	} {
		if !slices.Contains(Search(tc.query), tc.want) {
			t.Errorf("Search(%q) did not find %+v", tc.query, tc.want)
		}
	}
	if n := len(Search("kabupaten")); n != 20 {
		t.Errorf("broad query returned %d entries, want limit of 20", n)
	}
	for _, query := range []string{"", "mo", "   ", "$@#", "00000", strings.Repeat("a", 201)} {
		if got := Search(query); len(got) != 0 {
			t.Errorf("Search(%q) = %v, want no results", query, got)
		}
	}
}

func TestSearchRepresentsExactCityAndRegency(t *testing.T) {
	for _, tc := range []struct{ query, city string }{
		{"bandung", "Kabupaten Bandung"},
		{"bandung", "Kota Bandung"},
		{"surabaya", "Kota Surabaya"},
	} {
		if !slices.ContainsFunc(Search(tc.query), func(d Destination) bool { return d.City == tc.city }) {
			t.Errorf("Search(%q) did not represent %s", tc.query, tc.city)
		}
	}
}

func TestSearchRanksQualifiedExactNames(t *testing.T) {
	for _, query := range []string{"Kintamani 80652", "80652 Bali Kintamani"} {
		want := Destination{"Bali", "Kabupaten Bangli", "Kintamani", "Kintamani", "80652"}
		if !slices.Contains(Search(query), want) {
			t.Errorf("Search(%q) did not find %+v", query, want)
		}
	}
	for _, city := range []string{"Kabupaten Bandung", "Kota Bandung"} {
		if !slices.ContainsFunc(Search("Bandung Jawa Barat"), func(d Destination) bool { return d.City == city }) {
			t.Errorf("Search(Bandung Jawa Barat) did not represent %s", city)
		}
	}
	if got := Search("Karanganyar"); len(got) == 0 || got[0].City != "Kabupaten Karanganyar" {
		t.Errorf("Search(Karanganyar) must prioritize Kabupaten Karanganyar, got %v", got)
	}
	if got := Search("Moro 29663 10110"); len(got) != 0 {
		t.Errorf("Search using two different postcodes = %v, want no results", got)
	}
}
