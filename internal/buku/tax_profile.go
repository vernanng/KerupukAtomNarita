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
	{"legal_form", "Bentuk hukum", []Option{
		{"individual", "Orang pribadi"}, {"individual_company", "Perseroan perorangan"},
		{"limited_company", "Perseroan terbatas (PT)"}, {"cv", "Persekutuan komanditer (CV)"},
		{"partnership", "Firma"}, {"cooperative", "Koperasi"}, {"other", "Bentuk lain"},
	}},
	{"framework", "Standar pelaporan (SAK)", []Option{
		{"emkm", "SAK EMKM"}, {"ep", "SAK Entitas Privat"}, {"etap", "SAK ETAP"},
		{"international", "SAK Internasional"}, {"indonesia", "SAK Indonesia"}, {"other", "Standar lain"},
	}},
	{"tax_year_start", "Tahun pajak", []Option{
		{"01", "Kalender (Januari–Desember)"}, {"02", "Mulai 1 Februari"}, {"03", "Mulai 1 Maret"},
		{"04", "Mulai 1 April"}, {"05", "Mulai 1 Mei"}, {"06", "Mulai 1 Juni"}, {"07", "Mulai 1 Juli"},
		{"08", "Mulai 1 Agustus"}, {"09", "Mulai 1 September"}, {"10", "Mulai 1 Oktober"},
		{"11", "Mulai 1 November"}, {"12", "Mulai 1 Desember"}, {"other", "Tahun pajak lain"},
	}},
	{"pph_regime", "Rezim PPh", []Option{
		{"final_turnover", "PPh final atas omzet tertentu"}, {"general", "Ketentuan umum PPh"}, {"other", "Rezim lain"},
	}},
	{"pkp_status", "Status PKP", []Option{{"pkp", "PKP"}, {"non_pkp", "Non-PKP"}}},
}

type TaxProfileDateField struct{ Name, Label, Requires string }

var TaxProfileDates = []TaxProfileDateField{
	{"registered_on", "Tanggal terdaftar wajib pajak", ""},
	{"framework_on", "Tanggal penerapan standar", "framework"},
	{"pph_on", "Tanggal efektif rezim PPh", "pph_regime"},
	{"pkp_on", "Tanggal efektif status PKP", "pkp_status"},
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
		return ledgerInvalid("Buka kembali profil pajak sebelum menyimpan.")
	}
	effective := fields.Get("effective_on")
	if effective == "" || !validProfileDay(effective, now.In(WIB).Format(Date)) {
		return ledgerInvalid("Isi tanggal mulai berlaku yang valid hingga hari ini (WIB).")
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
			return ledgerInvalid("Pilih nilai yang tersedia untuk " + choice.Label + ".")
		}
	}
	for _, date := range TaxProfileDates {
		value := fields.Get(date.Name)
		if value == "" {
			continue
		}
		if !validProfileDay(value, effective) {
			return ledgerInvalid(date.Label + " harus valid dan paling lambat pada tanggal mulai berlaku profil.")
		}
		if date.Requires != "" && fields.Get(date.Requires) == "" {
			return ledgerInvalid(date.Label + " memerlukan pilihan yang diketahui.")
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buku_tax_profiles(effective_on,legal_form,registered_on,framework,framework_on,
		tax_year_start,pph_regime,pph_on,pkp_status,pkp_on,actor_id)
		SELECT ?,?,?,?,?,?,?,?,?,?,? WHERE COALESCE((SELECT MAX(id) FROM buku_tax_profiles),0)=?
		AND ?>=COALESCE((SELECT MAX(effective_on) FROM buku_tax_profiles),'')`,
		effective, fields.Get("legal_form"), fields.Get("registered_on"), fields.Get("framework"), fields.Get("framework_on"),
		fields.Get("tax_year_start"), fields.Get("pph_regime"), fields.Get("pph_on"), fields.Get("pkp_status"), fields.Get("pkp_on"), actor,
		version, effective)
	return ledgerChanged(res, err, "Profil sudah berubah atau tanggal mulai berlaku mendahului profil terakhir. Muat ulang profil dan periksa tanggalnya.")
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
