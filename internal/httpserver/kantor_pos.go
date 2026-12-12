package httpserver

import (
	"regexp"
	"strings"
)

const (
	kantorPosOriginPostalCode       = "29663"
	kantorPosMinKg            int64 = 1
	kantorPosMaxKg            int64 = 50
	kantorPosWeightError            = "Pengiriman Kantor Pos (Pos Reguler) tersedia untuk berat 1–50 kg. Kurangi berat atau bagi menjadi beberapa pesanan."
	kantorPosProvinceError          = "Pilih provinsi tujuan untuk pengiriman Kantor Pos."
	kantorPosAddressError           = "Isi alamat lengkap tujuan pengiriman termasuk kode pos 5 digit (contoh: 10110), maksimal 500 karakter."
)

var kantorPosPostalCodePattern = regexp.MustCompile(`\b[1-9][0-9]{4}\b`)

type kantorPosProvince struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	Region     string `json:"region"`
	Reference  string `json:"referenceCity"`
	PostalCode string `json:"postalCode"`
	RatePerKg  int64  `json:"ratePerKg"`
	ETADays    int    `json:"etaDays"`
}

type kantorPosRegionGroup struct {
	Region    string
	Provinces []kantorPosProvince
}

// Verified Pos Indonesia Pos Reguler rates from Moro (29663) across all 38 Indonesian provinces.
var kantorPosProvinces = []kantorPosProvince{
	// Sumatera (10)
	{Code: "aceh", Name: "Aceh", Region: "Sumatera", Reference: "Banda Aceh", PostalCode: "23111", RatePerKg: 52_200, ETADays: 6},
	{Code: "sumatera_utara", Name: "Sumatera Utara", Region: "Sumatera", Reference: "Medan", PostalCode: "20111", RatePerKg: 30_600, ETADays: 6},
	{Code: "sumatera_barat", Name: "Sumatera Barat", Region: "Sumatera", Reference: "Padang", PostalCode: "25111", RatePerKg: 29_700, ETADays: 4},
	{Code: "riau", Name: "Riau", Region: "Sumatera", Reference: "Pekanbaru", PostalCode: "28111", RatePerKg: 27_000, ETADays: 5},
	{Code: "kepulauan_riau", Name: "Kepulauan Riau", Region: "Sumatera", Reference: "Tanjungpinang", PostalCode: "29111", RatePerKg: 19_800, ETADays: 4},
	{Code: "jambi", Name: "Jambi", Region: "Sumatera", Reference: "Jambi", PostalCode: "36111", RatePerKg: 40_500, ETADays: 6},
	{Code: "sumatera_selatan", Name: "Sumatera Selatan", Region: "Sumatera", Reference: "Palembang", PostalCode: "30111", RatePerKg: 34_200, ETADays: 6},
	{Code: "bangka_belitung", Name: "Kepulauan Bangka Belitung", Region: "Sumatera", Reference: "Pangkalpinang", PostalCode: "33111", RatePerKg: 42_300, ETADays: 7},
	{Code: "bengkulu", Name: "Bengkulu", Region: "Sumatera", Reference: "Bengkulu", PostalCode: "38114", RatePerKg: 43_200, ETADays: 9},
	{Code: "lampung", Name: "Lampung", Region: "Sumatera", Reference: "Bandar Lampung", PostalCode: "35111", RatePerKg: 39_600, ETADays: 6},

	// Jawa (6)
	{Code: "dki_jakarta", Name: "DKI Jakarta", Region: "Jawa", Reference: "Jakarta Pusat", PostalCode: "10110", RatePerKg: 43_650, ETADays: 5},
	{Code: "banten", Name: "Banten", Region: "Jawa", Reference: "Serang", PostalCode: "42111", RatePerKg: 45_900, ETADays: 5},
	{Code: "jawa_barat", Name: "Jawa Barat", Region: "Jawa", Reference: "Bandung", PostalCode: "40111", RatePerKg: 45_450, ETADays: 6},
	{Code: "jawa_tengah", Name: "Jawa Tengah", Region: "Jawa", Reference: "Semarang", PostalCode: "50111", RatePerKg: 35_100, ETADays: 6},
	{Code: "di_yogyakarta", Name: "DI Yogyakarta", Region: "Jawa", Reference: "Yogyakarta", PostalCode: "55111", RatePerKg: 40_500, ETADays: 6},
	{Code: "jawa_timur", Name: "Jawa Timur", Region: "Jawa", Reference: "Surabaya", PostalCode: "60111", RatePerKg: 42_300, ETADays: 6},

	// Bali & Nusa Tenggara (3)
	{Code: "bali", Name: "Bali", Region: "Bali & Nusa Tenggara", Reference: "Denpasar", PostalCode: "80111", RatePerKg: 42_300, ETADays: 7},
	{Code: "nusa_tenggara_barat", Name: "Nusa Tenggara Barat", Region: "Bali & Nusa Tenggara", Reference: "Mataram", PostalCode: "83111", RatePerKg: 44_100, ETADays: 8},
	{Code: "nusa_tenggara_timur", Name: "Nusa Tenggara Timur", Region: "Bali & Nusa Tenggara", Reference: "Kupang", PostalCode: "85111", RatePerKg: 83_250, ETADays: 8},

	// Kalimantan (5)
	{Code: "kalimantan_barat", Name: "Kalimantan Barat", Region: "Kalimantan", Reference: "Pontianak", PostalCode: "78111", RatePerKg: 53_100, ETADays: 8},
	{Code: "kalimantan_tengah", Name: "Kalimantan Tengah", Region: "Kalimantan", Reference: "Palangka Raya", PostalCode: "73111", RatePerKg: 75_600, ETADays: 9},
	{Code: "kalimantan_selatan", Name: "Kalimantan Selatan", Region: "Kalimantan", Reference: "Banjarbaru", PostalCode: "70712", RatePerKg: 67_500, ETADays: 8},
	{Code: "kalimantan_timur", Name: "Kalimantan Timur", Region: "Kalimantan", Reference: "Samarinda", PostalCode: "75111", RatePerKg: 72_900, ETADays: 9},
	{Code: "kalimantan_utara", Name: "Kalimantan Utara", Region: "Kalimantan", Reference: "Tanjung Selor", PostalCode: "77211", RatePerKg: 103_950, ETADays: 10},

	// Sulawesi (6)
	{Code: "sulawesi_utara", Name: "Sulawesi Utara", Region: "Sulawesi", Reference: "Manado", PostalCode: "95111", RatePerKg: 90_900, ETADays: 9},
	{Code: "gorontalo", Name: "Gorontalo", Region: "Sulawesi", Reference: "Gorontalo", PostalCode: "96111", RatePerKg: 109_350, ETADays: 9},
	{Code: "sulawesi_tengah", Name: "Sulawesi Tengah", Region: "Sulawesi", Reference: "Palu", PostalCode: "94111", RatePerKg: 78_300, ETADays: 9},
	{Code: "sulawesi_barat", Name: "Sulawesi Barat", Region: "Sulawesi", Reference: "Mamuju", PostalCode: "91511", RatePerKg: 88_200, ETADays: 9},
	{Code: "sulawesi_selatan", Name: "Sulawesi Selatan", Region: "Sulawesi", Reference: "Makassar", PostalCode: "90111", RatePerKg: 72_900, ETADays: 8},
	{Code: "sulawesi_tenggara", Name: "Sulawesi Tenggara", Region: "Sulawesi", Reference: "Kendari", PostalCode: "93111", RatePerKg: 92_250, ETADays: 8},

	// Maluku & Papua (8)
	{Code: "maluku", Name: "Maluku", Region: "Maluku & Papua", Reference: "Ambon", PostalCode: "97111", RatePerKg: 94_950, ETADays: 9},
	{Code: "maluku_utara", Name: "Maluku Utara", Region: "Maluku & Papua", Reference: "Sofifi", PostalCode: "97827", RatePerKg: 105_750, ETADays: 14},
	{Code: "papua", Name: "Papua", Region: "Maluku & Papua", Reference: "Jayapura", PostalCode: "99111", RatePerKg: 131_850, ETADays: 9},
	{Code: "papua_barat", Name: "Papua Barat", Region: "Maluku & Papua", Reference: "Manokwari", PostalCode: "98311", RatePerKg: 177_300, ETADays: 9},
	{Code: "papua_barat_daya", Name: "Papua Barat Daya", Region: "Maluku & Papua", Reference: "Sorong", PostalCode: "98411", RatePerKg: 192_600, ETADays: 9},
	{Code: "papua_tengah", Name: "Papua Tengah", Region: "Maluku & Papua", Reference: "Nabire", PostalCode: "98811", RatePerKg: 189_900, ETADays: 12},
	{Code: "papua_pegunungan", Name: "Papua Pegunungan", Region: "Maluku & Papua", Reference: "Wamena", PostalCode: "99511", RatePerKg: 188_550, ETADays: 13},
	{Code: "papua_selatan", Name: "Papua Selatan", Region: "Maluku & Papua", Reference: "Merauke", PostalCode: "99611", RatePerKg: 133_200, ETADays: 9},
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
