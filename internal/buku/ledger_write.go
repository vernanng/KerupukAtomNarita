package buku

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const JournalLineCount = 4

var LedgerAccounts = []Option{
	{"cash", "Kas"}, {"bank", "Bank"}, {"clearing", "Dana dalam penyelesaian"},
	{"receivables", "Piutang"}, {"inventory", "Persediaan"}, {"other_assets", "Aset lain"},
	{"payables", "Utang usaha"}, {"other_liabilities", "Liabilitas lain"}, {"equity", "Ekuitas"},
	{"sales", "Penjualan"}, {"other_income", "Penghasilan lain"}, {"cogs", "Harga pokok penjualan"},
	{"expense", "Beban"},
}

var ErrLedgerAccess = errors.New("Akses Buku keuangan sudah berubah.")

type ledgerLine struct {
	Account, Side string
	Amount        int64
}

func ledgerText(value string, max int) string {
	value = strings.TrimSpace(value)
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > max ||
		strings.ContainsFunc(value, unicode.IsControl) {
		return ""
	}
	return value
}

func ledgerInvalid(message string) error  { return fmt.Errorf("%w %s", ErrInvalid, message) }
func ledgerConflict(message string) error { return fmt.Errorf("%w %s", ErrConflict, message) }

func ledgerAmount(value string, min int64) (int64, bool) {
	n, err := strconv.ParseInt(value, 10, 64)
	return n, err == nil && n >= min && n <= maxRupiah
}

// SaveLedger authenticates again inside the same transaction as each write.
// Revoking a managed session and saving cannot interleave on the store.
func SaveLedger(ctx context.Context, db *sql.DB, session []byte, action string, fields url.Values, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var actor int64
	if action == "bukti" {
		err = tx.QueryRowContext(ctx, `SELECT a.id FROM sessions s JOIN account_access_roles a ON a.id=s.account_id
			LEFT JOIN managed_access_sessions m ON m.token_hash=s.token_hash
			WHERE s.token_hash=? AND s.expires_at>? AND a.role IN ('owner','staff')
			AND (NOT a.managed OR m.token_hash IS NOT NULL)`, session, now.Unix()).Scan(&actor)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT account_id FROM managed_owner_sessions
			WHERE token_hash=? AND expires_at>?`, session, now.Unix()).Scan(&actor)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLedgerAccess
	}
	if err != nil {
		return err
	}
	switch action {
	case "bukti":
		err = submitLedgerDocument(ctx, tx, actor, fields, now)
	case UMKMAction:
		err = saveUMKMMonth(ctx, tx, actor, fields, now)
	case TaxProfileAction:
		err = saveTaxProfile(ctx, tx, actor, fields, now)
	case "jurnal", "kembalikan", "balik", "tinjau":
		id, parseErr := strconv.ParseInt(fields.Get("id"), 10, 64)
		note := ledgerText(fields.Get("note"), 240)
		if parseErr != nil || id <= 0 || note == "" {
			return ledgerInvalid("Isi referensi dan alasan atau catatan pemeriksaan.")
		}
		switch action {
		case "jurnal":
			var dokuDocument bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM doku_journal_documents WHERE document_id=?)`, id).Scan(&dokuDocument); err != nil {
				return err
			}
			if dokuDocument {
				return ledgerInvalid("Poskan jurnal DOKU dari halaman rekonsiliasi DOKU.")
			}
			err = postLedgerJournal(ctx, tx, actor, id, note, fields, now)
		case "kembalikan":
			err = returnLedgerDocument(ctx, tx, actor, id, note)
		case "balik":
			err = reverseLedgerJournal(ctx, tx, actor, id, note, fields.Get("day"), now)
		case "tinjau":
			err = annotateLedgerTax(ctx, tx, actor, id, note, fields, now)
		}
	default:
		return ledgerInvalid("Tindakan tidak dikenal.")
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func submitLedgerDocument(ctx context.Context, tx *sql.Tx, actor int64, fields url.Values, now time.Time) error {
	ref := ledgerText(fields.Get("reference"), 128)
	source := ledgerText(fields.Get("source"), 240)
	day := fields.Get("day")
	amount, amountOK := ledgerAmount(fields.Get("amount"), 0)
	if ref == "" || source == "" || !amountOK {
		return ledgerInvalid("Isi referensi unik, lokasi dokumen dan nominal rupiah yang tertera.")
	}
	if _, err := ParsePeriod(day, day, now); day == "" || err != nil {
		return ledgerInvalid("Isi tanggal bukti yang valid.")
	}
	origin := fields.Get("origin")
	originRef := ledgerText(fields.Get("origin_reference"), 128)
	originSource := ""
	switch origin {
	case "document":
		if fields.Get("origin_reference") != "" {
			return ledgerInvalid("Pilih jenis sumber Buku untuk menautkan referensinya.")
		}
	case "cash", "batch", "bon", "xendit":
		if originRef == "" {
			return ledgerInvalid("Isi referensi sumber dari laporan Buku.")
		}
		actualDay, actualAmount, actualSource, err := findLedgerOrigin(ctx, tx, origin, originRef)
		if errors.Is(err, sql.ErrNoRows) {
			return ledgerInvalid("Sumber tidak ditemukan atau tanggal sumber belum terbukti.")
		}
		if err != nil {
			return err
		}
		if actualDay != day || actualAmount != amount {
			return ledgerInvalid("Tanggal dan nominal harus sama dengan sumber Buku yang dipilih.")
		}
		originSource = actualSource
	default:
		return ledgerInvalid("Pilih jenis sumber bukti.")
	}
	var replaces any
	if raw := fields.Get("replaces"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return ledgerInvalid("Isi nomor bukti yang dikembalikan.")
		}
		replaces = id
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buku_documents(day,reference,source,amount,origin,origin_reference,origin_source,submitted_by,replaces)
		SELECT ?,?,?,?,?,?,?,?,? WHERE (? IS NULL OR EXISTS(
			SELECT 1 FROM buku_documents d JOIN buku_document_returns r ON r.document_id=d.id
			WHERE d.id=? AND d.submitted_by=?))
		AND (?='document' OR NOT EXISTS (
			SELECT 1 FROM buku_documents d WHERE d.origin=? AND d.origin_reference=?
			AND NOT EXISTS(SELECT 1 FROM buku_document_returns r WHERE r.document_id=d.id)))
		ON CONFLICT DO NOTHING`, day, ref, source, amount, origin, originRef, originSource, actor, replaces,
		replaces, replaces, actor, origin, origin, originRef)
	return ledgerChanged(res, err, "Referensi atau sumber sudah diajukan, atau bukti yang dipilih belum dapat diganti.")
}

func findLedgerOrigin(ctx context.Context, tx *sql.Tx, origin, ref string) (day string, amount int64, source string, err error) {
	switch origin {
	case "cash":
		err = tx.QueryRowContext(ctx, `SELECT day,amount,source FROM buku_cash_movements WHERE reference=?`, ref).Scan(&day, &amount, &source)
	case "batch":
		err = tx.QueryRowContext(ctx, `SELECT day,revenue,source FROM buku_batch_sales WHERE reference=?`, ref).Scan(&day, &amount, &source)
	case "xendit":
		err = tx.QueryRowContext(ctx, `SELECT day,gross,source FROM buku_xendit_events WHERE reference=?`, ref).Scan(&day, &amount, &source)
	case "bon":
		id, parseErr := strconv.ParseInt(ref, 10, 64)
		if parseErr != nil || id <= 0 || strconv.FormatInt(id, 10) != ref {
			return "", 0, "", sql.ErrNoRows
		}
		var timestamp int64
		err = tx.QueryRowContext(ctx, `SELECT h.happened_at,p.total FROM buku_bon_handover h JOIN bon_pickups p ON p.id=h.pickup_id
			WHERE h.pickup_id=? AND h.happened_at IS NOT NULL`, id).Scan(&timestamp, &amount)
		if err == nil {
			day, source = dayAt(timestamp), "Serah terima bon #"+ref
		}
	}
	return
}

func ledgerChanged(res sql.Result, err error, message string) error {
	if err != nil {
		return err
	}
	count, err := res.RowsAffected()
	if err == nil && count == 0 {
		return ledgerConflict(message)
	}
	return err
}

const ledgerActive = `EXISTS(SELECT 1 FROM buku_journals j WHERE j.document_id=d.id AND j.reverses IS NULL
	AND NOT EXISTS(SELECT 1 FROM buku_journals r WHERE r.reverses=j.id))`

func returnLedgerDocument(ctx context.Context, tx *sql.Tx, actor, id int64, note string) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO buku_document_returns(document_id,reason,actor_id)
		SELECT d.id,?,? FROM buku_documents d WHERE d.id=? AND NOT `+ledgerActive+`
		AND NOT EXISTS(SELECT 1 FROM doku_journal_documents WHERE document_id=d.id) ON CONFLICT DO NOTHING`, note, actor, id)
	return ledgerChanged(res, err, "Bukti sudah dikembalikan, tidak tersedia, atau masih memiliki jurnal aktif.")
}

func parseLedgerLines(fields url.Values) ([]ledgerLine, error) {
	var lines []ledgerLine
	var debit, credit int64
	used := make(map[string]bool)
	for n := 1; n <= JournalLineCount; n++ {
		index := strconv.Itoa(n)
		account, side, raw := fields.Get("account"+index), fields.Get("side"+index), fields.Get("amount"+index)
		if account == "" && side == "" && raw == "" {
			continue
		}
		amount, valid := ledgerAmount(raw, 1)
		if !valid || ledgerAccountLabel(account) == "" || (side != "D" && side != "K") || used[account] {
			return nil, ledgerInvalid("Lengkapi akun, sisi dan nominal positif pada setiap baris. Gunakan setiap akun satu kali.")
		}
		used[account] = true
		lines = append(lines, ledgerLine{account, side, amount})
		if side == "D" {
			debit += amount
		} else {
			credit += amount
		}
	}
	if debit == 0 || debit != credit {
		return nil, ledgerInvalid("Jumlah debit dan kredit harus sama dan lebih dari nol.")
	}
	return lines, nil
}

func ledgerAccountLabel(account string) string {
	for _, choice := range LedgerAccounts {
		if choice.Value == account {
			return choice.Label
		}
	}
	return ""
}

func postLedgerJournal(ctx context.Context, tx *sql.Tx, actor, id int64, note string, fields url.Values, now time.Time) error {
	day := fields.Get("day")
	if _, err := ParsePeriod(day, day, now); day == "" || err != nil {
		return ledgerInvalid("Isi tanggal jurnal yang valid.")
	}
	lines, err := parseLedgerLines(fields)
	if err != nil {
		return err
	}
	var journal int64
	err = tx.QueryRowContext(ctx, `INSERT INTO buku_journals(document_id,day,note,actor_id)
		SELECT d.id,?,?,? FROM buku_documents d WHERE d.id=? AND d.day<=?
		AND NOT EXISTS(SELECT 1 FROM buku_document_returns WHERE document_id=d.id) AND NOT `+ledgerActive+`
		AND NOT EXISTS(SELECT 1 FROM buku_journals r WHERE r.document_id=d.id AND r.reverses IS NOT NULL AND r.day>?)
		RETURNING id`, day, note, actor, id, day, day).Scan(&journal)
	if errors.Is(err, sql.ErrNoRows) {
		return ledgerConflict("Bukti tidak tersedia atau sudah diproses, atau tanggal mendahului bukti atau jurnal pembalik.")
	}
	if err != nil {
		return err
	}
	for n, line := range lines {
		if _, err := tx.ExecContext(ctx, `INSERT INTO buku_journal_lines VALUES(?,?,?,?,?)`, journal, n+1, line.Account, line.Side, line.Amount); err != nil {
			return err
		}
	}
	return nil
}

func reverseLedgerJournal(ctx context.Context, tx *sql.Tx, actor, id int64, note, day string, now time.Time) error {
	if _, err := ParsePeriod(day, day, now); day == "" || err != nil {
		return ledgerInvalid("Isi tanggal jurnal pembalik yang valid.")
	}
	var journal int64
	err := tx.QueryRowContext(ctx, `INSERT INTO buku_journals(document_id,day,note,reverses,actor_id)
		SELECT document_id,?,?,id,? FROM buku_journals WHERE id=? AND reverses IS NULL AND day<=?
		ON CONFLICT(reverses) DO NOTHING RETURNING id`, day, note, actor, id, day).Scan(&journal)
	if errors.Is(err, sql.ErrNoRows) {
		return ledgerConflict("Jurnal tidak tersedia, sudah dibalik, atau tanggal pembalik mendahului jurnal asal.")
	}
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO buku_journal_lines
		SELECT ?,line,account,CASE side WHEN 'D' THEN 'K' ELSE 'D' END,amount FROM buku_journal_lines WHERE journal_id=?`, journal, id)
	return err
}

func annotateLedgerTax(ctx context.Context, tx *sql.Tx, actor, id int64, note string, fields url.Values, now time.Time) error {
	version, err := strconv.ParseInt(fields.Get("version"), 10, 64)
	if err != nil || version < 0 {
		return ledgerInvalid("Buka kembali halaman untuk memperoleh versi telaah.")
	}
	category := fields.Get("category")
	var gross, fiscalDay any
	day := fields.Get("fiscal_day")
	switch category {
	case "gross":
		amount, valid := ledgerAmount(fields.Get("gross"), 0)
		if !valid {
			return ledgerInvalid("Isi omzet bruto dari bukti sebelum potongan.")
		}
		if _, err := ParsePeriod(day, day, now); day == "" || err != nil {
			return ledgerInvalid("Isi tanggal omzet berdasarkan bukti pajak.")
		}
		gross, fiscalDay = amount, day
	case "outside", "pending":
		if fields.Get("gross") != "" || day != "" {
			return ledgerInvalid("Kosongkan tanggal omzet dan nominal jika bukti belum mendukung klasifikasi omzet.")
		}
	default:
		return ledgerInvalid("Pilih klasifikasi pemeriksaan pajak.")
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO buku_tax_annotations(journal_id,category,fiscal_day,gross,note,actor_id)
		SELECT j.id,?,?,?,?,? FROM buku_journals j WHERE j.id=? AND j.reverses IS NULL
		AND NOT EXISTS(SELECT 1 FROM buku_journals r WHERE r.reverses=j.id)
		AND COALESCE((SELECT MAX(a.id) FROM buku_tax_annotations a WHERE a.journal_id=j.id),0)=?`,
		category, fiscalDay, gross, note, actor, id, version)
	return ledgerChanged(res, err, "Jurnal sudah dibalik atau telaah sudah berubah. Buka kembali laporan.")
}
