package buku

import (
	"fmt"
	"net/url"
	"time"
)

const finalTaxLimit = 4_800_000_000
const personExemption = 500_000_000

type FinalTaxExample struct {
	Month, Rule, Basis, Amount string
	CrossedLimit, Ineligible   bool
}

// SimulateFinalTax is a standalone illustration for an assumed eligible resident
// individual with eligible business income. It never reads or writes Narita data.
func SimulateFinalTax(fields url.Values, now time.Time) (FinalTaxExample, error) {
	month := fields.Get("bulan")
	date, err := time.ParseInLocation("2006-01", month, WIB)
	if err != nil || month < "2023-01" || month > "2026-12" || month > now.In(WIB).Format("2006-01") {
		return FinalTaxExample{}, ledgerInvalid("Select a month that has started, from January 2023 through December 2026.")
	}
	previous, previousOK := ledgerAmount(fields.Get("tahun_lalu"), 0)
	before, beforeOK := ledgerAmount(fields.Get("sebelum"), 0)
	current, currentOK := ledgerAmount(fields.Get("bulan_ini"), 0)
	if !previousOK || !beforeOK || !currentOK || (date.Month() == time.January && before != 0) {
		return FinalTaxExample{}, ledgerInvalid("Enter all three turnover amounts. For January, turnover before this month must be 0.")
	}
	result := FinalTaxExample{Month: month, Rule: "PP 55/2022 (Articles 56–61). For 2025 or 2026, check whether the transition rules in PP 20/2026 Article II apply."}
	switch {
	case month == "2026-04":
		result.Rule = "PP 20/2026 took effect on 22 April 2026. For this transition month, review PP 55/2022 and PP 20/2026 Articles I–II."
	case month > "2026-04":
		result.Rule = "PP 55/2022 Articles 56–58, as amended by PP 20/2026, and PP 55/2022 Articles 60–61. See PP 20/2026 Article II for transition rules."
	}
	if previous > finalTaxLimit {
		result.Ineligible = true
		return result, nil
	}
	if fields.Get("asumsi") != "ya" {
		return FinalTaxExample{}, ledgerInvalid("Confirm the individual taxpayer assumptions in the example.")
	}
	basis := finalTaxIndividualBasis(before, current)
	result.Basis = money(basis)
	result.Amount = taxMoney(basis * 5)
	result.CrossedLimit = before+current > finalTaxLimit
	return result, nil
}

func finalTaxIndividualBasis(before, current int64) int64 {
	return max(0, before+current-personExemption) - max(0, before-personExemption)
}

func taxMoney(thousandths int64) string {
	return money(thousandths/1000) + fmt.Sprintf(",%03d", thousandths%1000)
}
