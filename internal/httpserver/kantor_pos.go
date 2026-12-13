package httpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/posdir"
)

func searchPostalDestinations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if !utf8.ValidString(q) || utf8.RuneCountInString(q) > 80 {
		http.Error(w, "Pencarian tidak valid.", http.StatusBadRequest)
		return
	}
	type result struct {
		posdir.Destination
		ProvinceCode string
	}
	results := []result{}
	for _, d := range posdir.Search(q) {
		item := result{Destination: d}
		// Directory entries cannot override the province used to charge freight.
		for _, p := range kantorPosProvinces {
			if p.Name == d.Province && p.matchesPostalCode(d.PostalCode) {
				item.ProvinceCode = p.Code
				break
			}
		}
		results = append(results, item)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(results); err != nil {
		return
	}
}

const (
	kantorPosOriginPostalCode       = "29663"
	kantorPosMinKg            int64 = 1
	kantorPosMaxKg            int64 = 50
	kantorPosMinGrams         int64 = 500
	kantorPosMaxGrams         int64 = 50_000
	kantorPosWeightError            = "Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 500 g–50 kg. Kurangi berat atau bagi menjadi beberapa pesanan."
	kantorPosProvinceError          = "Pilih provinsi tujuan untuk pengiriman Kantor Pos."
	kantorPosCityError              = "Isi kota atau kabupaten tujuan untuk pengiriman Kantor Pos (maksimal 100 karakter, tanpa koma)."
	kantorPosPostalCodeError        = "Isi kode pos 5 digit tujuan untuk pengiriman Kantor Pos (contoh: 10110)."
	kantorPosAddressError           = "Isi alamat jalan, nomor rumah, atau kelurahan/kecamatan tujuan pengiriman (minimal 5 karakter, maksimal 350 karakter)."
)

var kantorPosPostalCodePattern = regexp.MustCompile(`^[1-9][0-9]{4}$`)

type kantorPosProvince struct {
	Code           string   `json:"code"`
	Name           string   `json:"name"`
	Region         string   `json:"region"`
	Reference      string   `json:"referenceCity"`
	PostalCode     string   `json:"postalCode"`
	PostalPrefixes []string `json:"-"`
	RatePerKg      int64    `json:"ratePerKg"`
	ETADays        int      `json:"etaDays"`
}

func (p kantorPosProvince) matchesPostalCode(code string) bool {
	// Check district exceptions before the broader province prefixes.
	switch code {
	case "98051", "98052", "98053", "98054", "98055", "98056", "98057", "98058", "98059",
		"98371", "98372", "98373", "98374", "98375":
		return p.Code == "papua_barat_daya"
	case "96353":
		return p.Code == "sulawesi_tenggara"
	case "99766":
		return p.Code == "papua_selatan"
	case "99000":
		return p.Code == "papua_tengah"
	}
	for _, prefix := range p.PostalPrefixes {
		if strings.HasPrefix(code, prefix) {
			return true
		}
	}
	return false
}

func addressCharCounts(s string) (letters, digits int) {
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
		} else if unicode.IsDigit(r) {
			digits++
		}
	}
	return letters, digits
}

func validateKantorPosDestination(prov kantorPosProvince, city, postalCode, street string) (formatted, field, errMsg string) {
	city = strings.TrimSpace(city)
	cityLetters, _ := addressCharCounts(city)
	if !utf8.ValidString(city) || len([]rune(city)) < 3 || len([]rune(city)) > 100 || strings.Contains(city, ",") || cityLetters < 3 {
		return "", "shipping-city", kantorPosCityError
	}
	postalCode = strings.TrimSpace(postalCode)
	if !kantorPosPostalCodePattern.MatchString(postalCode) {
		return "", "shipping-postal-code", kantorPosPostalCodeError
	}
	if !prov.matchesPostalCode(postalCode) {
		return "", "shipping-postal-code", fmt.Sprintf("Kode pos %s tidak sesuai dengan provinsi %s. Periksa kembali provinsi atau kode pos tujuan.", postalCode, prov.Name)
	}
	street = strings.TrimSpace(street)
	streetLetters, streetDigits := addressCharCounts(street)
	if !utf8.ValidString(street) || len([]rune(street)) < 5 || len([]rune(street)) > 350 || streetLetters < 2 || streetLetters+streetDigits < 5 || strings.EqualFold(street, city) {
		return "", "delivery-address", kantorPosAddressError
	}
	return fmt.Sprintf("%s, %s %s", street, city, postalCode), "", ""
}

func splitKantorPosAddress(formatted string) (street, city, postalCode string) {
	idx := strings.LastIndex(formatted, ", ")
	if idx < 0 {
		return formatted, "", ""
	}
	left, right := formatted[:idx], strings.TrimSpace(formatted[idx+2:])
	sp := strings.LastIndex(right, " ")
	if sp < 0 {
		return formatted, "", ""
	}
	c, pc := strings.TrimSpace(right[:sp]), strings.TrimSpace(right[sp+1:])
	if !kantorPosPostalCodePattern.MatchString(pc) || c == "" {
		return formatted, "", ""
	}
	return left, c, pc
}

type kantorPosRegionGroup struct {
	Region    string
	Provinces []kantorPosProvince
}

// Verified Pos Indonesia Pos Reguler rates from Moro (29663) across all 38 Indonesian provinces.
var kantorPosProvinces = []kantorPosProvince{
	// Sumatera (10)
	{Code: "aceh", Name: "Aceh", Region: "Sumatera", Reference: "Banda Aceh", PostalCode: "23111", PostalPrefixes: []string{"23", "24"}, RatePerKg: 52_200, ETADays: 6},
	{Code: "sumatera_utara", Name: "Sumatera Utara", Region: "Sumatera", Reference: "Medan", PostalCode: "20111", PostalPrefixes: []string{"20", "21", "22"}, RatePerKg: 30_600, ETADays: 6},
	{Code: "sumatera_barat", Name: "Sumatera Barat", Region: "Sumatera", Reference: "Padang", PostalCode: "25111", PostalPrefixes: []string{"25", "26", "27"}, RatePerKg: 29_700, ETADays: 4},
	{Code: "riau", Name: "Riau", Region: "Sumatera", Reference: "Pekanbaru", PostalCode: "28111", PostalPrefixes: []string{"28", "292", "293", "295"}, RatePerKg: 27_000, ETADays: 5},
	{Code: "kepulauan_riau", Name: "Kepulauan Riau", Region: "Sumatera", Reference: "Tanjungpinang", PostalCode: "29111", PostalPrefixes: []string{"291", "294", "296", "297", "298", "299"}, RatePerKg: 19_800, ETADays: 4},
	{Code: "jambi", Name: "Jambi", Region: "Sumatera", Reference: "Jambi", PostalCode: "36111", PostalPrefixes: []string{"36", "37"}, RatePerKg: 40_500, ETADays: 6},
	{Code: "sumatera_selatan", Name: "Sumatera Selatan", Region: "Sumatera", Reference: "Palembang", PostalCode: "30111", PostalPrefixes: []string{"30", "31", "32"}, RatePerKg: 34_200, ETADays: 6},
	{Code: "bangka_belitung", Name: "Kepulauan Bangka Belitung", Region: "Sumatera", Reference: "Pangkalpinang", PostalCode: "33111", PostalPrefixes: []string{"33"}, RatePerKg: 42_300, ETADays: 7},
	{Code: "bengkulu", Name: "Bengkulu", Region: "Sumatera", Reference: "Bengkulu", PostalCode: "38114", PostalPrefixes: []string{"38", "39"}, RatePerKg: 43_200, ETADays: 9},
	{Code: "lampung", Name: "Lampung", Region: "Sumatera", Reference: "Bandar Lampung", PostalCode: "35111", PostalPrefixes: []string{"34", "35"}, RatePerKg: 39_600, ETADays: 6},

	// Jawa (6)
	{Code: "dki_jakarta", Name: "DKI Jakarta", Region: "Jawa", Reference: "Jakarta Pusat", PostalCode: "10110", PostalPrefixes: []string{"10", "11", "12", "13", "14"}, RatePerKg: 43_650, ETADays: 5},
	{Code: "banten", Name: "Banten", Region: "Jawa", Reference: "Serang", PostalCode: "42111", PostalPrefixes: []string{"15", "42"}, RatePerKg: 45_900, ETADays: 5},
	{Code: "jawa_barat", Name: "Jawa Barat", Region: "Jawa", Reference: "Bandung", PostalCode: "40111", PostalPrefixes: []string{"16", "17", "40", "41", "43", "44", "45", "46"}, RatePerKg: 45_450, ETADays: 6},
	{Code: "jawa_tengah", Name: "Jawa Tengah", Region: "Jawa", Reference: "Semarang", PostalCode: "50111", PostalPrefixes: []string{"50", "51", "52", "53", "54", "56", "57", "58", "59"}, RatePerKg: 35_100, ETADays: 6},
	{Code: "di_yogyakarta", Name: "DI Yogyakarta", Region: "Jawa", Reference: "Yogyakarta", PostalCode: "55111", PostalPrefixes: []string{"55"}, RatePerKg: 40_500, ETADays: 6},
	{Code: "jawa_timur", Name: "Jawa Timur", Region: "Jawa", Reference: "Surabaya", PostalCode: "60111", PostalPrefixes: []string{"60", "61", "62", "63", "64", "65", "66", "67", "68", "69"}, RatePerKg: 42_300, ETADays: 6},

	// Bali & Nusa Tenggara (3)
	{Code: "bali", Name: "Bali", Region: "Bali & Nusa Tenggara", Reference: "Denpasar", PostalCode: "80111", PostalPrefixes: []string{"80", "81", "82"}, RatePerKg: 42_300, ETADays: 7},
	{Code: "nusa_tenggara_barat", Name: "Nusa Tenggara Barat", Region: "Bali & Nusa Tenggara", Reference: "Mataram", PostalCode: "83111", PostalPrefixes: []string{"83", "84"}, RatePerKg: 44_100, ETADays: 8},
	{Code: "nusa_tenggara_timur", Name: "Nusa Tenggara Timur", Region: "Bali & Nusa Tenggara", Reference: "Kupang", PostalCode: "85111", PostalPrefixes: []string{"85", "86", "87"}, RatePerKg: 83_250, ETADays: 8},

	// Kalimantan (5)
	{Code: "kalimantan_barat", Name: "Kalimantan Barat", Region: "Kalimantan", Reference: "Pontianak", PostalCode: "78111", PostalPrefixes: []string{"78", "79"}, RatePerKg: 53_100, ETADays: 8},
	{Code: "kalimantan_tengah", Name: "Kalimantan Tengah", Region: "Kalimantan", Reference: "Palangka Raya", PostalCode: "73111", PostalPrefixes: []string{"73", "74"}, RatePerKg: 75_600, ETADays: 9},
	{Code: "kalimantan_selatan", Name: "Kalimantan Selatan", Region: "Kalimantan", Reference: "Banjarbaru", PostalCode: "70712", PostalPrefixes: []string{"70", "71", "72"}, RatePerKg: 67_500, ETADays: 8},
	{Code: "kalimantan_timur", Name: "Kalimantan Timur", Region: "Kalimantan", Reference: "Samarinda", PostalCode: "75111", PostalPrefixes: []string{"75", "76", "773"}, RatePerKg: 72_900, ETADays: 9},
	{Code: "kalimantan_utara", Name: "Kalimantan Utara", Region: "Kalimantan", Reference: "Tanjung Selor", PostalCode: "77211", PostalPrefixes: []string{"771", "772", "774", "775", "776", "777"}, RatePerKg: 103_950, ETADays: 10},

	// Sulawesi (6)
	{Code: "sulawesi_utara", Name: "Sulawesi Utara", Region: "Sulawesi", Reference: "Manado", PostalCode: "95111", PostalPrefixes: []string{"95"}, RatePerKg: 90_900, ETADays: 9},
	{Code: "gorontalo", Name: "Gorontalo", Region: "Sulawesi", Reference: "Gorontalo", PostalCode: "96111", PostalPrefixes: []string{"96"}, RatePerKg: 109_350, ETADays: 9},
	{Code: "sulawesi_tengah", Name: "Sulawesi Tengah", Region: "Sulawesi", Reference: "Palu", PostalCode: "94111", PostalPrefixes: []string{"94"}, RatePerKg: 78_300, ETADays: 9},
	{Code: "sulawesi_barat", Name: "Sulawesi Barat", Region: "Sulawesi", Reference: "Mamuju", PostalCode: "91511", PostalPrefixes: []string{"913", "914", "915"}, RatePerKg: 88_200, ETADays: 9},
	{Code: "sulawesi_selatan", Name: "Sulawesi Selatan", Region: "Sulawesi", Reference: "Makassar", PostalCode: "90111", PostalPrefixes: []string{"90", "910", "911", "912", "916", "917", "918", "919", "92"}, RatePerKg: 72_900, ETADays: 8},
	{Code: "sulawesi_tenggara", Name: "Sulawesi Tenggara", Region: "Sulawesi", Reference: "Kendari", PostalCode: "93111", PostalPrefixes: []string{"93"}, RatePerKg: 92_250, ETADays: 8},

	// Maluku & Papua (8)
	{Code: "maluku", Name: "Maluku", Region: "Maluku & Papua", Reference: "Ambon", PostalCode: "97111", PostalPrefixes: []string{"970", "971", "972", "973", "974", "975", "976"}, RatePerKg: 94_950, ETADays: 9},
	{Code: "maluku_utara", Name: "Maluku Utara", Region: "Maluku & Papua", Reference: "Sofifi", PostalCode: "97827", PostalPrefixes: []string{"977", "978", "979"}, RatePerKg: 105_750, ETADays: 14},
	{Code: "papua", Name: "Papua", Region: "Maluku & Papua", Reference: "Jayapura", PostalCode: "99111", PostalPrefixes: []string{"981", "982", "985", "991", "992", "993", "9946", "9947", "9948", "9949"}, RatePerKg: 131_850, ETADays: 9},
	{Code: "papua_barat", Name: "Papua Barat", Region: "Maluku & Papua", Reference: "Manokwari", PostalCode: "98311", PostalPrefixes: []string{"980", "983", "986"}, RatePerKg: 177_300, ETADays: 9},
	{Code: "papua_barat_daya", Name: "Papua Barat Daya", Region: "Maluku & Papua", Reference: "Sorong", PostalCode: "98411", PostalPrefixes: []string{"984"}, RatePerKg: 192_600, ETADays: 9},
	{Code: "papua_tengah", Name: "Papua Tengah", Region: "Maluku & Papua", Reference: "Nabire", PostalCode: "98811", PostalPrefixes: []string{"987", "988", "989", "9990", "9991", "9995", "9996", "9997", "9998", "9999"}, RatePerKg: 189_900, ETADays: 12},
	{Code: "papua_pegunungan", Name: "Papua Pegunungan", Region: "Maluku & Papua", Reference: "Wamena", PostalCode: "99511", PostalPrefixes: []string{"990", "9940", "9941", "9942", "9943", "9944", "9945", "995", "9970", "9971", "9972", "9973", "9974", "9975", "9976", "9992", "9993", "9994"}, RatePerKg: 188_550, ETADays: 13},
	{Code: "papua_selatan", Name: "Papua Selatan", Region: "Maluku & Papua", Reference: "Merauke", PostalCode: "99611", PostalPrefixes: []string{"996", "9977", "9978", "9979", "998"}, RatePerKg: 133_200, ETADays: 9},
}

var kantorPosProvinceByCode = func() map[string]kantorPosProvince {
	m := make(map[string]kantorPosProvince, len(kantorPosProvinces))
	for _, p := range kantorPosProvinces {
		m[p.Code] = p
	}
	return m
}()

var kantorPosRegions = func() []kantorPosRegionGroup {
	var groups []kantorPosRegionGroup
	index := make(map[string]int)
	for _, p := range kantorPosProvinces {
		i, ok := index[p.Region]
		if !ok {
			i = len(groups)
			index[p.Region] = i
			groups = append(groups, kantorPosRegionGroup{Region: p.Region})
		}
		groups[i].Provinces = append(groups[i].Provinces, p)
	}
	return groups
}()

func kantorPosRegionGroups() []kantorPosRegionGroup {
	return kantorPosRegions
}

func lookupKantorPosProvince(code string) (kantorPosProvince, bool) {
	p, ok := kantorPosProvinceByCode[strings.TrimSpace(code)]
	return p, ok
}

func kantorPosProvinceName(code string) string {
	if p, ok := lookupKantorPosProvince(code); ok {
		return p.Name
	}
	return ""
}

func kantorPosShippingFee(provinceCode string, kg int64) (int64, bool) {
	if kg < kantorPosMinKg || kg > kantorPosMaxKg {
		return 0, false
	}
	p, ok := lookupKantorPosProvince(provinceCode)
	if !ok {
		return 0, false
	}
	return kg * p.RatePerKg, true
}

func kantorPosShippingFeeGrams(provinceCode string, grams int64) (int64, bool) {
	if grams < kantorPosMinGrams || grams > kantorPosMaxGrams {
		return 0, false
	}
	return kantorPosShippingFee(provinceCode, catalog.BillableKg(grams))
}

func kantorPosMinRatePerKg() int64 {
	minRate := kantorPosProvinces[0].RatePerKg
	for _, p := range kantorPosProvinces[1:] {
		if p.RatePerKg < minRate {
			minRate = p.RatePerKg
		}
	}
	return minRate
}

func kantorPosMaxRatePerKg() int64 {
	maxRate := kantorPosProvinces[0].RatePerKg
	for _, p := range kantorPosProvinces[1:] {
		if p.RatePerKg > maxRate {
			maxRate = p.RatePerKg
		}
	}
	return maxRate
}
