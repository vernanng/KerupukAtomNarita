package buku

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"
	"time"
)

const TaxProfileAction = "profil"

type TaxProfile struct {
	ID, Actor                                        int64
	EffectiveOn, Recorded                            string
	LegalForm, RegisteredOn, Framework, FrameworkOn  string
	TaxYearStart, PPhRegime, PPhOn, PKPStatus, PKPOn string
}

type TaxProfilePeriod struct {
	From, Through string
	Profile       TaxProfile
	Corrections   []TaxProfile // Superseded entries for the same effective date, latest first.
}

type TaxProfileReview struct {
	Latest  TaxProfile
	Periods []TaxProfilePeriod
}

type TaxProfileChoice struct {
	Name, Label string
	Options     []Option
}

var TaxProfileChoices = []TaxProfileChoice{
	{"legal_form", "Legal form", []Option{
		{"individual", "Individual"}, {"individual_company", "Single-member company"},
		{"limited_company", "Limited liability company (PT)"}, {"cv", "Limited partnership (CV)"},
		{"partnership", "General partnership"}, {"cooperative", "Cooperative"}, {"other", "Other form"},
	}},
	{"framework", "Reporting standard (SAK)", []Option{
		{"emkm", "SAK EMKM"}, {"ep", "SAK for Private Entities"}, {"etap", "SAK ETAP"},
		{"international", "International SAK"}, {"indonesia", "SAK Indonesia"}, {"other", "Other standard"},
	}},
	{"tax_year_start", "Tax year", []Option{
		{"01", "Calendar year (January–December)"}, {"02", "Starts 1 February"}, {"03", "Starts 1 March"},
		{"04", "Starts 1 April"}, {"05", "Starts 1 May"}, {"06", "Starts 1 June"}, {"07", "Starts 1 July"},
		{"08", "Starts 1 August"}, {"09", "Starts 1 September"}, {"10", "Starts 1 October"},
		{"11", "Starts 1 November"}, {"12", "Starts 1 December"}, {"other", "Other tax year"},
	}},
	{"pph_regime", "PPh regime", []Option{
		{"final_turnover", "Final PPh on qualifying turnover"}, {"general", "General PPh rules"}, {"other", "Other regime"},
	}},
	{"pkp_status", "PKP status", []Option{{"pkp", "PKP"}, {"non_pkp", "Non-PKP"}}},
}

type TaxProfileDateField struct{ Name, Label, Requires string }

var TaxProfileDates = []TaxProfileDateField{
	{"registered_on", "Taxpayer registration date", ""},
	{"framework_on", "Standard adoption date", "framework"},
	{"pph_on", "PPh regime effective date", "pph_regime"},
	{"pkp_on", "PKP effective date", "pkp_status"},
}

func (p TaxProfile) Values() url.Values {
	return url.Values{
		"legal_form": {p.LegalForm}, "registered_on": {p.RegisteredOn}, "framework": {p.Framework},
		"framework_on": {p.FrameworkOn}, "tax_year_start": {p.TaxYearStart}, "pph_regime": {p.PPhRegime},
		"pph_on": {p.PPhOn}, "pkp_status": {p.PKPStatus}, "pkp_on": {p.PKPOn},
	}
}

func (p TaxProfile) Facts() []Fact {
	values := p.Values()
	facts := make([]Fact, 0, len(TaxProfileChoices)+len(TaxProfileDates))
	for _, choice := range TaxProfileChoices {
		label := missing
		for _, option := range choice.Options {
			if option.Value == values.Get(choice.Name) {
				label = option.Label
				break
			}
		}
		facts = append(facts, Fact{choice.Label, label})
	}
	for _, date := range TaxProfileDates {
		value := values.Get(date.Name)
		if value == "" {
			value = missing
		}
		facts = append(facts, Fact{date.Label, value})
	}
	return facts
}

func saveTaxProfile(ctx context.Context, tx *sql.Tx, actor int64, fields url.Values, now time.Time) error {
	version, err := strconv.ParseInt(fields.Get("version"), 10, 64)
	if err != nil || version < 0 {
		return ledgerInvalid("Reopen the tax profile before saving.")
	}
	effective := fields.Get("effective_on")
	if effective == "" || !validProfileDay(effective, now.In(WIB).Format(Date)) {
		return ledgerInvalid("Enter a valid effective date through today (WIB).")
	}
	for _, choice := range TaxProfileChoices {
		value := fields.Get(choice.Name)
		if value == "" {
			continue
		}
		valid := false
		for _, option := range choice.Options {
			if option.Value == value {
				valid = true
				break
			}
		}
		if !valid {
			return ledgerInvalid("Select a supported value for " + choice.Label + ".")
		}
	}
	for _, date := range TaxProfileDates {
		value := fields.Get(date.Name)
		if value == "" {
			continue
		}
		if !validProfileDay(value, effective) {
			return ledgerInvalid(date.Label + " must be valid and on or before the profile effective date.")
		}
		if date.Requires != "" && fields.Get(date.Requires) == "" {
			return ledgerInvalid(date.Label + " requires a known value.")
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buku_tax_profiles(effective_on,legal_form,registered_on,framework,framework_on,
		tax_year_start,pph_regime,pph_on,pkp_status,pkp_on,actor_id)
		SELECT ?,?,?,?,?,?,?,?,?,?,? WHERE COALESCE((SELECT MAX(id) FROM buku_tax_profiles),0)=?
		AND ?>=COALESCE((SELECT MAX(effective_on) FROM buku_tax_profiles),'')`,
		effective, fields.Get("legal_form"), fields.Get("registered_on"), fields.Get("framework"), fields.Get("framework_on"),
		fields.Get("tax_year_start"), fields.Get("pph_regime"), fields.Get("pph_on"), fields.Get("pkp_status"), fields.Get("pkp_on"), actor,
		version, effective)
	return ledgerChanged(res, err, "The profile changed or the effective date precedes the latest profile. Reload the profile and check the date.")
}

func validProfileDay(value, through string) bool {
	day, err := time.ParseInLocation(Date, value, WIB)
	return err == nil && day.Year() >= 2000 && day.Format(Date) == value && value <= through
}

const taxProfileColumns = `id,effective_on,legal_form,registered_on,framework,framework_on,tax_year_start,pph_regime,pph_on,pkp_status,pkp_on,actor_id,recorded_at`

func scanTaxProfile(row interface{ Scan(...any) error }) (TaxProfile, error) {
	var p TaxProfile
	var recorded int64
	err := row.Scan(&p.ID, &p.EffectiveOn, &p.LegalForm, &p.RegisteredOn, &p.Framework, &p.FrameworkOn,
		&p.TaxYearStart, &p.PPhRegime, &p.PPhOn, &p.PKPStatus, &p.PKPOn, &p.Actor, &recorded)
	if err == nil {
		p.Recorded = time.Unix(recorded, 0).In(WIB).Format("2006-01-02 15:04:05")
	}
	return p, err
}

func readTaxProfileReview(ctx context.Context, tx *sql.Tx, p Period) (TaxProfileReview, error) {
	var result TaxProfileReview
	latest, err := scanTaxProfile(tx.QueryRowContext(ctx, `SELECT `+taxProfileColumns+` FROM buku_tax_profiles ORDER BY id DESC LIMIT 1`))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return result, err
	}
	result.Latest = latest
	rows, err := tx.QueryContext(ctx, `SELECT `+taxProfileColumns+` FROM buku_tax_profiles
		WHERE effective_on BETWEEN COALESCE((SELECT MAX(effective_on) FROM buku_tax_profiles WHERE effective_on<=?),?) AND ?
		ORDER BY effective_on,id DESC`, p.From(), p.From(), p.Through())
	if err != nil {
		return result, err
	}
	defer rows.Close()
	// Begin with an unknown profile. A record effective on or before the first
	// day takes its place, and later records split the inclusive WIB range.
	periods := []TaxProfilePeriod{{From: p.From()}}
	for rows.Next() {
		profile, err := scanTaxProfile(rows)
		if err != nil {
			return result, err
		}
		last := &periods[len(periods)-1]
		switch {
		case profile.EffectiveOn == last.Profile.EffectiveOn:
			last.Corrections = append(last.Corrections, profile)
		case profile.EffectiveOn <= p.From():
			last.Profile = profile
		default:
			day, err := time.ParseInLocation(Date, profile.EffectiveOn, WIB)
			if err != nil {
				return result, err
			}
			last.Through = day.AddDate(0, 0, -1).Format(Date)
			periods = append(periods, TaxProfilePeriod{From: profile.EffectiveOn, Profile: profile})
		}
	}
	periods[len(periods)-1].Through = p.Through()
	result.Periods = periods
	return result, rows.Err()
}
