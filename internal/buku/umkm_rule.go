package buku

import "time"

func umkmRule(month Period, periods []TaxProfilePeriod) (label string, modern bool, issue string) {
	p := periods[0].Profile
	const old = "PP 55/2022 Pasal 56–61 dan 69"
	const amended = "PP 55/2022 sebagaimana diubah PP 20/2026, Pasal 56–58 dan 60–61"
	const transition = "PP 20/2026 Pasal II angka 1"
	const change = "2026-04-22"
	from, year := month.From(), month.Start.Year()
	label, modern = old, false
	if from >= change {
		label, modern = amended, true
	}
	if from == "2026-04-01" {
		label, modern = old+" · "+amended, true
	}
	for _, span := range periods[1:] {
		q := span.Profile
		if p.LegalForm != q.LegalForm || p.TaxYearStart != q.TaxYearStart || p.RegisteredOn != q.RegisteredOn ||
			p.PPhRegime != q.PPhRegime || p.PPhOn != q.PPhOn {
			return label, modern, "Fakta PPh berubah dalam masa ini. Perlu telaah per bagian masa."
		}
	}
	if p.ID == 0 || p.LegalForm == "" || p.TaxYearStart == "" || p.RegisteredOn == "" || p.PPhRegime == "" {
		return label, modern, "Lengkapi bentuk hukum, tanggal terdaftar, tahun pajak dan rezim PPh untuk seluruh masa."
	}
	if p.TaxYearStart != "01" {
		return label, modern, "Buku mendukung tahun pajak kalender. Tahun buku lain perlu telaah manual."
	}
	if p.PPhRegime != "final_turnover" {
		return label, modern, "Profil masa ini memakai rezim di luar PPh Final UMKM."
	}
	if p.PPhOn == "" || p.PPhOn > from || p.RegisteredOn > from {
		return label, modern, "Konfirmasi tanggal efektif PPh dan registrasi sejak awal masa. Masa dengan awal rezim atau registrasi di tengah bulan perlu telaah manual."
	}

	start, parseErr := time.ParseInLocation(Date, p.RegisteredOn, WIB)
	if parseErr != nil {
		return label, modern, "Tanggal registrasi belum valid."
	}
	// PP 55 Articles 59 and 69 carry over the PP 23 term for existing taxpayers.
	termStart, duration := max(start.Year(), 2018), 4
	switch p.LegalForm {
	case "individual":
		duration = 7
	case "individual_company":
		termStart = max(start.Year(), 2022)
	case "limited_company":
		duration = 3
	case "cv", "partnership", "cooperative":
	default:
		return label, modern, "Bentuk wajib pajak ini perlu telaah manual."
	}
	end := termStart + duration - 1
	switch {
	case p.LegalForm == "cooperative" && p.RegisteredOn < change && end >= 2024 && end <= 2029 && year >= 2025 && year <= 2029:
		return old + " · " + transition + " huruf b", false, ""
	case p.LegalForm == "individual" && end == 2024 && (year == 2025 || year == 2026),
		(p.LegalForm == "individual" || p.LegalForm == "individual_company") && end == 2025 && year == 2026:
		return old + " · " + transition + " huruf a", false, ""
	case modern && (p.LegalForm == "cv" || p.LegalForm == "partnership" || p.LegalForm == "limited_company"):
		if p.RegisteredOn < change && year <= end {
			return old + " · " + transition + " huruf e", false, ""
		}
		return amended, true, "Bentuk ini di luar rezim reguler PP 20/2026 dan masa peralihannya tidak tersedia."
	case modern && p.LegalForm == "cooperative" && year > start.Year()+3:
		return amended, true, "Jangka waktu final koperasi atau masa peralihannya telah berakhir."
	case from == "2026-04-01" && year > end:
		return label, modern, "Masa April 2026 memerlukan syarat kedua aturan, termasuk masa fasilitas PP 55/2022. Perlu telaah per bagian masa."
	case modern:
		return label, true, ""
	case year > end:
		return label, false, "Jangka waktu PPh final untuk bentuk dan tahun pajak ini telah berakhir."
	default:
		return label, false, ""
	}
}

// Prior-period gross must belong to the same taxpayer and tax year.
func umkmTaxpayerChanged(current TaxProfile, earlier []TaxProfilePeriod) bool {
	for _, span := range earlier {
		p := span.Profile
		if (p.LegalForm != "" && p.LegalForm != current.LegalForm) ||
			(p.RegisteredOn != "" && p.RegisteredOn != current.RegisteredOn) ||
			(p.TaxYearStart != "" && p.TaxYearStart != current.TaxYearStart) ||
			(p.PPhRegime != "" && p.PPhRegime != current.PPhRegime) {
			return true
		}
	}
	return false
}
