package buku

import "time"

func umkmRule(month Period, periods []TaxProfilePeriod) (label string, modern bool, issue string) {
	p := periods[0].Profile
	const old = "PP 55/2022 Articles 56–61 and 69"
	const amended = "PP 55/2022 as amended by PP 20/2026, Articles 56–58 and 60–61"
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
			return label, modern, "PPh facts changed this period. Review each part separately."
		}
	}
	if p.ID == 0 || p.LegalForm == "" || p.TaxYearStart == "" || p.RegisteredOn == "" || p.PPhRegime == "" {
		return label, modern, "Complete the legal form, registration date, tax year and PPh regime for the full period."
	}
	if p.TaxYearStart != "01" {
		return label, modern, "The ledger supports calendar tax years. Other fiscal years need manual review."
	}
	if p.PPhRegime != "final_turnover" {
		return label, modern, "The profile uses a regime outside final PPh for UMKM this period."
	}
	if p.PPhOn == "" || p.PPhOn > from || p.RegisteredOn > from {
		return label, modern, "Confirm that PPh and registration were effective at the start of the period. A regime or registration that started mid-month needs manual review."
	}

	start, parseErr := time.ParseInLocation(Date, p.RegisteredOn, WIB)
	if parseErr != nil {
		return label, modern, "The registration date is invalid."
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
		return label, modern, "This legal form needs manual review."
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
		return amended, true, "This legal form falls outside the regular PP 20/2026 regime and has no supported transition period."
	case modern && p.LegalForm == "cooperative" && year > start.Year()+3:
		return amended, true, "The cooperative final-tax or transition period has ended."
	case from == "2026-04-01" && year > end:
		return label, modern, "April 2026 requires both sets of eligibility rules, including the PP 55/2022 relief period. Review each part separately."
	case modern:
		return label, true, ""
	case year > end:
		return label, false, "The final PPh period for this legal form and tax year has ended."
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
