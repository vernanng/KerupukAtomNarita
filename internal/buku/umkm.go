package buku

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"hash"
	"net/url"
	"strconv"
	"time"
)

const UMKMAction = "umkm"

type umkmReview struct {
	ID, Actor                    int64
	Recorded, EvidenceVersion    string
	Eligibility, EligibilityRef  string
	Complete                     bool
	TurnoverRef, SettlementRef   string
	PreviousYear, OutsideBefore  sql.NullInt64
	OutsideMonth, OtherAggregate sql.NullInt64
	Withheld, Paid               sql.NullInt64
}

func (r umkmReview) Values() url.Values {
	values := url.Values{
		"eligibility": {r.Eligibility}, "eligibility_ref": {r.EligibilityRef},
		"turnover_ref": {r.TurnoverRef}, "settlement_ref": {r.SettlementRef},
	}
	if r.Complete {
		values.Set("complete", "ya")
	}
	for _, input := range r.amounts() {
		if input.value.Valid {
			values.Set(input.name, strconv.FormatInt(input.value.Int64, 10))
		}
	}
	return values
}

func (r *umkmReview) amounts() []struct {
	name  string
	value *sql.NullInt64
} {
	return []struct {
		name  string
		value *sql.NullInt64
	}{
		{"previous_year", &r.PreviousYear}, {"outside_before", &r.OutsideBefore},
		{"outside_month", &r.OutsideMonth}, {"other_aggregate", &r.OtherAggregate},
		{"withheld", &r.Withheld}, {"paid", &r.Paid},
	}
}

type UMKMMonth struct {
	Month, LatestClosed, From, Through, EvidenceVersion string
	Closed, CrossedLimit, Modern                        bool
	Rule, EligibilityIssue, Settlement                  string
	Gross, TaxThousandths                               int64
	DueRupiah                                           sql.NullInt64
	PreviousBasis                                       string
	Profile                                             TaxProfile
	Reviews                                             []umkmReview
	ReviewedPrevious, ReviewedBefore, ReviewedMonth     int64
	ReviewedMonthRecords                                int
	Outstanding                                         []Row
	EarlierOutside                                      int64
	Pending, Result                                     []Fact
}

func (m UMKMMonth) Latest() umkmReview {
	if len(m.Reviews) == 0 {
		return umkmReview{}
	}
	return m.Reviews[0]
}

func (r umkmReview) Facts() []Fact {
	values := r.Values()
	label := map[string]string{"eligible": "Memenuhi syarat", "ineligible": "Tidak memenuhi syarat", "manual": "Kasus khusus"}[r.Eligibility]
	facts := []Fact{
		{"Hasil telaah kelayakan", valueOrMissing(label)},
		{"Rujukan kelayakan", valueOrMissing(r.EligibilityRef)},
		{"Rujukan rekonsiliasi omzet", valueOrMissing(r.TurnoverRef)},
		{"Rujukan potong dan setor", valueOrMissing(r.SettlementRef)},
	}
	if r.Complete {
		facts = append(facts, Fact{"Cakupan omzet", "Dikonfirmasi lengkap"})
	}
	for _, field := range UMKMAmounts {
		v := missing
		if n, ok := ledgerAmount(values.Get(field.Name), 0); ok {
			v = money(n)
		}
		facts = append(facts, Fact{field.Label, v})
	}
	return facts
}

func valueOrMissing(value string) string {
	if value == "" {
		return missing
	}
	return value
}

var UMKMAmounts = []struct{ Name, Label string }{
	{"previous_year", "Total omzet untuk uji batas tahun lalu"},
	{"outside_before", "Omzet usaha di luar Buku sejak Januari sampai sebelum bulan ini"},
	{"outside_month", "Omzet usaha di luar Buku pada bulan ini"},
	{"other_aggregate", "Tambahan omzet untuk uji agregat tahun berjalan hingga akhir bulan"},
	{"withheld", "PPh final dipotong atau dipungut pihak lain untuk masa ini"},
	{"paid", "PPh final disetor sendiri untuk masa ini"},
}

// UMKMPeriod selects the month whose evidence is being reconciled.
// A current-month read can show evidence, but only a closed month can be saved.
func UMKMPeriod(raw string, now time.Time) (Period, error) {
	month, err := time.ParseInLocation("2006-01", raw, WIB)
	if err != nil || raw < "2023-01" || raw > now.In(WIB).Format("2006-01") {
		return Period{}, ledgerInvalid("Pilih bulan WIB sejak Januari 2023 yang sudah dimulai.")
	}
	return Period{Start: month, End: month.AddDate(0, 1, 0)}, nil
}

func readUMKMMonth(ctx context.Context, tx *sql.Tx, month Period, now time.Time) (UMKMMonth, error) {
	m := UMKMMonth{Month: month.From()[:7], From: month.From(), Through: month.Through()}
	today := now.In(WIB)
	m.LatestClosed = today.AddDate(0, 0, 1-today.Day()).AddDate(0, -1, 0).Format("2006-01")
	m.Closed = m.Month <= m.LatestClosed
	m.Through = min(m.Through, today.Format(Date))
	year := Period{Start: time.Date(month.Start.Year(), time.January, 1, 0, 0, 0, 0, WIB), End: month.End}
	profiles, err := readTaxProfileReview(ctx, tx, year)
	if err != nil {
		return m, err
	}
	first := 0
	for profiles.Periods[first].Through < m.From {
		first++
	}
	m.Profile = profiles.Periods[first].Profile
	m.Rule, m.Modern, m.EligibilityIssue = umkmRule(month, profiles.Periods[first:])
	if m.EligibilityIssue == "" && umkmTaxpayerChanged(m.Profile, profiles.Periods[:first]) {
		m.EligibilityIssue = "Profil mencatat perubahan wajib pajak, tahun pajak, atau rezim sebelumnya pada tahun ini. Rekonsiliasi per bagian tahun secara manual."
	}
	m.PreviousBasis = "Jumlah omzet usaha semua cabang, termasuk penggabungan keluarga bila berlaku. Untuk Pasal II PP 20/2026, periksa juga setiap tahun yang disyaratkan dalam peralihan."
	if m.Modern {
		m.PreviousBasis = "Jumlah omzet usaha dan pekerjaan bebas, final dan nonfinal, dalam dan luar negeri. Gabungkan omzet keluarga dan perseroan perorangan terkait jika diwajibkan Pasal 57–58."
		if m.Month == "2026-04" {
			m.PreviousBasis += " Untuk April, total ini harus mencakup dasar kedua aturan dan rujukan harus mengonfirmasi kelayakan sebelum dan sejak 22 April."
		}
	}
	if err := m.readEvidence(ctx, tx, month, profiles.Periods); err != nil {
		return m, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,actor_id,strftime('%Y-%m-%d %H:%M',recorded_at,'unixepoch','+7 hours'),
		evidence_version,eligibility,eligibility_ref,turnover_complete,turnover_ref,
		previous_year,outside_before,outside_month,other_aggregate,withheld,paid,settlement_ref
		FROM buku_umkm_month_reviews WHERE month=? ORDER BY id DESC`, m.Month)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var r umkmReview
		if err := rows.Scan(&r.ID, &r.Actor, &r.Recorded, &r.EvidenceVersion, &r.Eligibility, &r.EligibilityRef,
			&r.Complete, &r.TurnoverRef, &r.PreviousYear, &r.OutsideBefore, &r.OutsideMonth, &r.OtherAggregate,
			&r.Withheld, &r.Paid, &r.SettlementRef); err != nil {
			return m, err
		}
		m.Reviews = append(m.Reviews, r)
	}
	if err := rows.Err(); err != nil {
		return m, err
	}
	m.calculate()
	return m, nil
}

func (m *UMKMMonth) readEvidence(ctx context.Context, tx *sql.Tx, month Period, profiles []TaxProfilePeriod) error {
	ytd := fmt.Sprintf("%04d-01-01", month.Start.Year())
	previous := fmt.Sprintf("%04d-01-01", month.Start.Year()-1)
	// Include the dates of earlier classifications too. Moving a row to another
	// month or reversing it must invalidate the review for its old month.
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE relevant(id) AS (
		SELECT id FROM buku_documents WHERE day BETWEEN ?1 AND ?2
		UNION SELECT document_id FROM buku_journals WHERE day BETWEEN ?1 AND ?2
		UNION SELECT j.document_id FROM buku_tax_annotations a JOIN buku_journals j ON j.id=a.journal_id
			WHERE a.fiscal_day BETWEEN ?1 AND ?2
		UNION SELECT child.id FROM relevant r JOIN buku_documents child ON child.replaces=r.id
		UNION SELECT d.replaces FROM relevant r JOIN buku_documents d ON d.id=r.id WHERE d.replaces IS NOT NULL
	)
	SELECT d.id,COALESCE(child.id,0),returned.document_id IS NOT NULL,
		COALESCE(j.id,0),COALESCE(a.id,0),COALESCE(a.category,''),COALESCE(a.fiscal_day,''),COALESCE(a.gross,0),
		d.day,d.reference,COALESCE(j.day,'')
	FROM relevant r JOIN buku_documents d ON d.id=r.id
	LEFT JOIN buku_documents child ON child.replaces=d.id
	LEFT JOIN buku_document_returns returned ON returned.document_id=d.id
	LEFT JOIN buku_journals j ON j.document_id=d.id AND j.reverses IS NULL
		AND NOT EXISTS(SELECT 1 FROM buku_journals reversal WHERE reversal.reverses=j.id)
	LEFT JOIN buku_tax_annotations a ON a.id=(SELECT MAX(id) FROM buku_tax_annotations WHERE journal_id=j.id)
	ORDER BY d.id`, previous, m.Through)
	if err != nil {
		return err
	}
	defer rows.Close()
	version := sha256.New()
	fmt.Fprintln(version, m.Month)
	for _, profile := range profiles {
		fmt.Fprintln(version, profile.Profile.ID)
	}
	for rows.Next() {
		var doc, child, journal, annotation, amount int64
		var returned bool
		var category, day, documentDay, reference, journalDay string
		if err := rows.Scan(&doc, &child, &returned, &journal, &annotation, &category, &day, &amount, &documentDay, &reference, &journalDay); err != nil {
			return err
		}
		fmt.Fprintln(version, doc, child, returned, journal, annotation)
		if returned && child != 0 {
			continue
		}
		switch {
		case returned || category == "" || category == "pending":
			gap := Row{
				Label: reference, Link: "Periksa bukti",
				URL: fmt.Sprintf("/admin/buku/bukti?dari=%s&sampai=%s#bukti-%d", documentDay, documentDay, doc),
			}
			if journal != 0 {
				gap.Link = "Telaah jurnal"
				gap.URL = fmt.Sprintf("/admin/buku/pajak?dari=%s&sampai=%s#telaah-%d", journalDay, journalDay, journal)
			}
			m.Outstanding = append(m.Outstanding, gap)
		case category == "gross" && day >= previous && day < ytd:
			m.ReviewedPrevious += amount
		case category == "gross" && day >= ytd && day < m.From:
			m.ReviewedBefore += amount
		case category == "gross" && day >= m.From && day <= m.Through:
			m.ReviewedMonth += amount
			m.ReviewedMonthRecords++
		}
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if err := m.readEarlierReviews(ctx, tx, ytd[:7], version); err != nil {
		return err
	}
	m.EvidenceVersion = fmt.Sprintf("%x", version.Sum(nil))
	return nil
}

// A correction to an earlier confirmed month can change the cumulative base.
func (m *UMKMMonth) readEarlierReviews(ctx context.Context, tx *sql.Tx, first string, version hash.Hash) error {
	rows, err := tx.QueryContext(ctx, `SELECT id, CASE WHEN turnover_complete THEN outside_before+outside_month END
		FROM buku_umkm_month_reviews WHERE month>=? AND month<? AND id IN (
			SELECT MAX(id) FROM buku_umkm_month_reviews WHERE month>=? AND month<? GROUP BY month
		) ORDER BY month`, first, m.Month, first, m.Month)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var amount sql.NullInt64
		if err := rows.Scan(&id, &amount); err != nil {
			return err
		}
		fmt.Fprintln(version, id)
		if amount.Valid {
			m.EarlierOutside = max(m.EarlierOutside, amount.Int64)
		}
	}
	return rows.Err()
}

func (m *UMKMMonth) calculate() {
	add := func(label, message string) { m.Pending = append(m.Pending, Fact{label, message}) }
	r := m.Latest()
	if !m.Closed {
		add("Masa WIB", "Menunggu akhir bulan.")
	}
	if m.EligibilityIssue != "" {
		add("Profil atau ketentuan", m.EligibilityIssue)
	}
	if r.Eligibility != "eligible" {
		message := "Pemilik perlu menelaah dan mencatat syarat wajib pajak beserta rujukannya."
		switch r.Eligibility {
		case "ineligible":
			message = "Pemilik mencatat bahwa masa ini tidak memenuhi syarat PPh Final UMKM."
		case "manual":
			message = "Pemilik menandai kasus khusus untuk telaah di luar penghitungan Buku."
		}
		add("Kelayakan", message)
	}
	if r.ID != 0 && r.EvidenceVersion != m.EvidenceVersion {
		add("Telaah sebelumnya", "Profil atau bukti berubah. Rekonsiliasi dan simpan ulang sebelum menggunakan hasil.")
	}
	if len(m.Outstanding) != 0 {
		add("Bukti Buku", fmt.Sprintf("%d bukti belum tuntas dari awal tahun lalu hingga akhir masa ini. Periksa pengajuan, pembalikan dan klasifikasi.", len(m.Outstanding)))
	}
	if !r.Complete || !r.PreviousYear.Valid || !r.OutsideBefore.Valid || !r.OutsideMonth.Valid || (m.Modern && !r.OtherAggregate.Valid) {
		add("Rekonsiliasi omzet", "Konfirmasi kelengkapan dan isi total tahun lalu serta omzet di luar Buku. Masukkan 0 jika dokumen mendukung nol.")
	} else if r.OutsideBefore.Int64 < m.EarlierOutside {
		add("Rekonsiliasi kumulatif", "Omzet di luar Buku lebih kecil dari telaah bulan sebelumnya. Periksa atau koreksi masa sebelumnya.")
	} else if r.PreviousYear.Int64 < m.ReviewedPrevious {
		add("Rekonsiliasi tahun lalu", "Total setahun lebih kecil dari omzet yang telah ditelaah di Buku.")
	} else if r.PreviousYear.Int64 > finalTaxLimit {
		add("Batas tahun lalu", "Omzet melebihi Rp 4,8 miliar. Penghitungan standar PPh Final tidak berlaku untuk masa ini.")
	}
	if len(m.Pending) != 0 {
		return
	}

	before := m.ReviewedBefore + r.OutsideBefore.Int64
	gross := m.ReviewedMonth + r.OutsideMonth.Int64
	yearToDate := before + gross
	basis := gross
	if m.Profile.LegalForm == "individual" {
		basis = finalTaxIndividualBasis(before, gross)
	}
	aggregate := yearToDate
	if m.Modern {
		aggregate += r.OtherAggregate.Int64
	}
	m.CrossedLimit = aggregate > finalTaxLimit
	tax := basis * 5 // Thousandths of an IDR at 0.5%.
	m.Gross, m.TaxThousandths = gross, tax
	m.Result = []Fact{
		{"Total uji batas tahun lalu", money(r.PreviousYear.Int64)},
		{"Omzet usaha kumulatif sebelum bulan ini", money(before)},
		{"Omzet usaha bulan ini sebelum potongan", money(gross)},
		{"Omzet usaha kumulatif termasuk bulan ini", money(yearToDate)},
		{"Total uji batas tahun berjalan", money(aggregate)},
		{"Dasar pengenaan bulan ini", money(basis)},
		{"PPh Final bruto bulan ini (0,5%)", taxMoney(tax)},
	}
	if !r.Paid.Valid || !r.Withheld.Valid || r.SettlementRef == "" {
		m.Settlement = "Belum diketahui. Lengkapi bukti potong atau pungut dan setor untuk masa ini, termasuk konfirmasi bila nihil."
		return
	}
	m.Result = append(m.Result, Fact{"PPh Final dipotong atau dipungut", money(r.Withheld.Int64)}, Fact{"PPh Final disetor sendiri", money(r.Paid.Int64)})
	settled := (r.Paid.Int64 + r.Withheld.Int64) * 1000
	if tax%1000 != 0 && settled <= tax {
		m.Settlement = "Perlu rekonsiliasi pembulatan atas bukti potong dan setor sebelum menetapkan sisa."
		return
	}
	if settled > tax {
		m.Settlement = "Perlu rekonsiliasi. Jumlah bukti potong dan setor melebihi hasil PPh Final bruto."
		return
	}
	m.DueRupiah = sql.NullInt64{Int64: (tax - settled) / 1000, Valid: true}
	m.Settlement = taxMoney(tax - settled)
}

func saveUMKMMonth(ctx context.Context, tx *sql.Tx, actor int64, fields url.Values, now time.Time) error {
	period, err := UMKMPeriod(fields.Get("masa"), now)
	if err != nil {
		return err
	}
	m, err := readUMKMMonth(ctx, tx, period, now)
	if err != nil {
		return err
	}
	if !m.Closed {
		return ledgerInvalid("Simpan telaah setelah bulan WIB selesai.")
	}
	if fields.Get("version") != strconv.FormatInt(m.Latest().ID, 10) || fields.Get("evidence_version") != m.EvidenceVersion {
		return ledgerConflict("Telaah, profil, atau bukti sudah berubah. Buka kembali masa ini dan periksa angka sebelum menyimpan.")
	}
	r := umkmReview{Eligibility: fields.Get("eligibility"), Complete: fields.Get("complete") == "ya"}
	switch r.Eligibility {
	case "", "eligible", "ineligible", "manual":
	default:
		return ledgerInvalid("Pilih hasil telaah kelayakan yang tersedia.")
	}
	for _, input := range r.amounts() {
		if raw := fields.Get(input.name); raw != "" {
			n, ok := ledgerAmount(raw, 0)
			if !ok {
				return ledgerInvalid("Isi nominal dalam rupiah bulat antara 0 dan 10 miliar.")
			}
			*input.value = sql.NullInt64{Int64: n, Valid: true}
		}
	}
	for _, ref := range []struct {
		name string
		dest *string
	}{{"eligibility_ref", &r.EligibilityRef}, {"turnover_ref", &r.TurnoverRef}, {"settlement_ref", &r.SettlementRef}} {
		if raw := fields.Get(ref.name); raw != "" {
			*ref.dest = ledgerText(raw, 240)
			if *ref.dest == "" {
				return ledgerInvalid("Gunakan rujukan arsip yang valid hingga 240 karakter.")
			}
		}
	}
	if (r.Eligibility != "" && r.EligibilityRef == "") || (r.Complete && r.TurnoverRef == "") ||
		((r.Withheld.Valid || r.Paid.Valid) && r.SettlementRef == "") {
		return ledgerInvalid("Isi rujukan arsip untuk setiap konfirmasi kelayakan, kelengkapan omzet dan bukti pelunasan.")
	}
	if period.Start.Month() == time.January && r.OutsideBefore.Int64 != 0 {
		return ledgerInvalid("Omzet kumulatif sebelum Januari harus 0 untuk tahun pajak kalender.")
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO buku_umkm_month_reviews
		(month,actor_id,evidence_version,eligibility,eligibility_ref,turnover_complete,turnover_ref,
		previous_year,outside_before,outside_month,other_aggregate,withheld,paid,settlement_ref)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, m.Month, actor, m.EvidenceVersion,
		r.Eligibility, r.EligibilityRef, r.Complete, r.TurnoverRef, r.PreviousYear, r.OutsideBefore,
		r.OutsideMonth, r.OtherAggregate, r.Withheld, r.Paid, r.SettlementRef)
	return err
}
