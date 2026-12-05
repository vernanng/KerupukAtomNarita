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
		return FinalTaxExample{}, ledgerInvalid("Pilih bulan sejak Januari 2023 hingga Desember 2026 yang sudah dimulai.")
	}
	previous, previousOK := ledgerAmount(fields.Get("tahun_lalu"), 0)
	before, beforeOK := ledgerAmount(fields.Get("sebelum"), 0)
	current, currentOK := ledgerAmount(fields.Get("bulan_ini"), 0)
	if !previousOK || !beforeOK || !currentOK || (date.Month() == time.January && before != 0) {
		return FinalTaxExample{}, ledgerInvalid("Isi ketiga omzet. Untuk Januari, omzet sebelum bulan ini harus 0.")
	}
	result := FinalTaxExample{Month: month, Rule: "PP 55/2022 (Pasal 56–61). Untuk 2025 atau 2026, telaah keberlakuan ketentuan peralihan PP 20/2026 Pasal II."}
	switch {
	case month == "2026-04":
		result.Rule = "PP 20/2026 berlaku mulai 22 April 2026. Untuk bulan peralihan ini, telaah PP 55/2022 dan PP 20/2026 Pasal I–II."
	case month > "2026-04":
		result.Rule = "PP 55/2022 Pasal 56–58 sebagaimana diubah PP 20/2026, dan Pasal 60–61 PP 55/2022. Ketentuan peralihan ada pada Pasal II PP 20/2026."
	}
	if previous > finalTaxLimit {
		result.Ineligible = true
		return result, nil
	}
	if fields.Get("asumsi") != "ya" {
		return FinalTaxExample{}, ledgerInvalid("Konfirmasikan asumsi wajib pajak orang pribadi pada contoh.")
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
