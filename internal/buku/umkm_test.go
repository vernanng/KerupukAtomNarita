package buku

import (
	"database/sql"
	"strings"
	"testing"
	"time"
)

func TestUMKMPeriodEligibility(t *testing.T) {
	now := time.Date(2031, 1, 1, 0, 0, 0, 0, WIB)
	tests := []struct {
		name, month, form, registered, rule, issue string
		modern                                     bool
	}{
		{"old OP", "2024-04", "individual", "2017-06-01", "dan 69", "", false},
		{"OP extension first year", "2025-02", "individual", "2018-06-01", "huruf a", "", false},
		{"OP extension second year", "2026-02", "individual", "2018-06-01", "huruf a", "", false},
		{"OP uses current law", "2026-06", "individual", "2022-12-27", "sebagaimana diubah", "", true},
		{"OP uses both in April", "2026-04", "individual", "2022-12-27", "dan 69 · PP 55", "", true},
		{"individual company extension", "2026-02", "individual_company", "2022-06-01", "huruf a", "", false},
		{"individual company after change", "2026-06", "individual_company", "2026-04-22", "sebagaimana diubah", "", true},
		{"older ordinary PT expired", "2026-02", "limited_company", "2023-05-01", "dan 69", "telah berakhir", false},
		{"CV at transition", "2026-04", "cv", "2023-01-01", "huruf e", "", false},
		{"CV in transition", "2026-10", "cv", "2023-01-01", "huruf e", "", false},
		{"CV after transition", "2027-01", "cv", "2023-01-01", "sebagaimana diubah", "masa peralihannya tidak tersedia", true},
		{"new CV", "2026-09", "cv", "2026-04-22", "sebagaimana diubah", "masa peralihannya tidak tersedia", true},
		{"old coop restored", "2025-06", "cooperative", "2021-01-01", "huruf b", "", false},
		{"old coop through 2029", "2029-12", "cooperative", "2023-06-01", "huruf b", "", false},
		{"old coop after 2029", "2030-01", "cooperative", "2023-06-01", "sebagaimana diubah", "telah berakhir", true},
		{"new coop fourth year", "2029-06", "cooperative", "2026-08-01", "sebagaimana diubah", "", true},
		{"new coop expired", "2030-01", "cooperative", "2026-08-01", "sebagaimana diubah", "telah berakhir", true},
		{"unknown form", "2026-06", "", "2023-01-01", "sebagaimana diubah", "Lengkapi bentuk hukum", true},
		{"partial month", "2026-06", "individual", "2026-06-13", "sebagaimana diubah", "di tengah bulan", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			month, err := UMKMPeriod(tc.month, now)
			if err != nil {
				t.Fatal(err)
			}
			p := TaxProfile{ID: 1, LegalForm: tc.form, RegisteredOn: tc.registered, TaxYearStart: "01",
				PPhRegime: "final_turnover", PPhOn: tc.registered}
			rule, modern, issue := umkmRule(month, []TaxProfilePeriod{{Profile: p}})
			if !strings.Contains(rule, tc.rule) || modern != tc.modern || (tc.issue == "" && issue != "") ||
				!strings.Contains(issue, tc.issue) {
				t.Fatalf("rule=%q modern=%v issue=%q", rule, modern, issue)
			}
		})
	}
}

func TestUMKMBoundariesAndSettlement(t *testing.T) {
	valid := func(n int64) sql.NullInt64 { return sql.NullInt64{Int64: n, Valid: true} }
	tests := []struct {
		name, form, basis, tax, settlement string
		before, gross, previous, other     int64
		block, crossed                     bool
	}{
		{"OP below band", "individual", "Rp 0", "Rp 0,000", "Rp 0,000", 0, 499_999_999, 0, 0, false, false},
		{"OP exactly 500m", "individual", "Rp 0", "Rp 0,000", "Rp 0,000", 490_000_000, 10_000_000, 0, 0, false, false},
		{"OP one IDR above band", "individual", "Rp 1", "Rp 0,005", "Perlu rekonsiliasi pembulatan", 490_000_000, 10_000_001, 0, 0, false, false},
		{"company no OP band", "individual_company", "Rp 500.000.000", "Rp 2.500.000,000", "Rp 2.500.000,000", 0, 500_000_000, 0, 0, false, false},
		{"prior year exact limit", "individual", "Rp 100.000", "Rp 500,000", "Rp 500,000", 510_000_000, 100_000, 4_800_000_000, 0, false, false},
		{"prior year over limit", "individual", "", "", "", 510_000_000, 100_000, 4_800_000_001, 0, true, false},
		{"aggregate exactly limit", "cooperative", "Rp 100.000", "Rp 500,000", "Rp 500,000", 0, 100_000, 100_000, 4_799_900_000, false, false},
		{"aggregate over limit", "cooperative", "Rp 100.000", "Rp 500,000", "Rp 500,000", 0, 100_000, 100_000, 4_799_900_001, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := umkmReview{Complete: true, PreviousYear: valid(tc.previous), Eligibility: "eligible",
				OutsideBefore: valid(0), OutsideMonth: valid(0), OtherAggregate: valid(tc.other),
				Paid: valid(0), Withheld: valid(0), SettlementRef: "arsip"}
			m := UMKMMonth{Profile: TaxProfile{LegalForm: tc.form}, Closed: true, Modern: true,
				ReviewedBefore: tc.before, ReviewedMonth: tc.gross, Reviews: []umkmReview{r}}
			m.calculate()
			if tc.block {
				if len(m.Result) != 0 || len(m.Pending) != 1 || m.Pending[0].Label != "Batas tahun lalu" {
					t.Fatalf("unexpected result for over-limit eligibility: %+v", m)
				}
				return
			}
			if len(m.Pending) != 0 || len(m.Result) < 7 || m.Result[5].Value != tc.basis ||
				m.Result[6].Value != tc.tax || !strings.HasPrefix(m.Settlement, tc.settlement) || m.CrossedLimit != tc.crossed {
				t.Fatalf("unexpected calculation: basis/tax=%+v, settlement=%s, pending=%v, crossed=%v", m.Result, m.Settlement, m.Pending, m.CrossedLimit)
			}
		})
	}
}

func TestUMKMChangeInTaxpayerDuringYear(t *testing.T) {
	current := TaxProfile{LegalForm: "individual", RegisteredOn: "2023-01-01", TaxYearStart: "01", PPhRegime: "final_turnover"}
	for _, tc := range []struct {
		prior   TaxProfile
		changed bool
	}{
		{TaxProfile{}, false},
		{TaxProfile{PKPStatus: "pkp"}, false},
		{TaxProfile{LegalForm: "individual_company"}, true},
		{TaxProfile{RegisteredOn: "2024-01-01"}, true},
		{TaxProfile{TaxYearStart: "07"}, true},
		{TaxProfile{PPhRegime: "general"}, true},
	} {
		if got := umkmTaxpayerChanged(current, []TaxProfilePeriod{{Profile: tc.prior}}); got != tc.changed {
			t.Errorf("profile %+v gave change %v", tc.prior, got)
		}
	}
}
