package buku

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"example.com/go-web-app/internal/doku"
)

type DokuBatch struct {
	Reference    string     `json:"reference"`
	Day          string     `json:"day"`
	Source       string     `json:"source"`
	EvidenceKind string     `json:"evidence_kind"`
	Items        []DokuItem `json:"items"`
}

type DokuItem struct {
	ProviderReference string `json:"provider_reference"`
	Reference         string `json:"invoice"`
	Kind              string `json:"kind"`
	Amount            int64  `json:"amount"`
	Fee               *int64 `json:"fee"`
	FeeSource, Match  string `json:"-"`
}

type DokuBank struct {
	Reference, Payout, Day, Source, EvidenceKind string
	Amount                                       int64
}

type DokuConflict struct {
	Payout, RelatedPayout, Reference, Reason, Review string
}

type DokuJournal struct {
	ID  int64
	Day string
}

func (j DokuJournal) URL() string {
	return fmt.Sprintf("/staf/buku/jurnal?dari=%s&sampai=%s#jurnal-%d", j.Day, j.Day, j.ID)
}

type DokuPayout struct {
	DokuBatch
	Bank                             []DokuBank
	Conflicts                        []DokuConflict
	Gross, Refunds                   int64
	Fees, Expected, Actual, Variance sql.NullInt64
	Ready                            bool
	FeeJournal, PayoutJournal        DokuJournal
}

func dokuDay(day string, now time.Time) bool {
	_, err := ParsePeriod(day, day, now)
	return day != "" && err == nil
}

func dokuEvidence(kind, source string) bool {
	return (kind == "sandbox_export" || kind == "fixture") && ledgerText(source, 240) == source && source != ""
}

// SaveDoku authenticates with the same managed session as Buku's other journal writes.
func SaveDoku(ctx context.Context, db *sql.DB, session []byte, action string, fields url.Values, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var actor int64
	if action == "evidence" {
		err = tx.QueryRowContext(ctx, `SELECT a.id FROM sessions s JOIN account_access_roles a ON a.id=s.account_id
			LEFT JOIN managed_access_sessions m ON m.token_hash=s.token_hash
			WHERE s.token_hash=? AND s.expires_at>? AND a.role IN ('owner','staff')
			AND (NOT a.managed OR m.token_hash IS NOT NULL)`, session, now.Unix()).Scan(&actor)
	} else {
		err = tx.QueryRowContext(ctx, `SELECT account_id FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?`,
			session, now.Unix()).Scan(&actor)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLedgerAccess
	}
	if err != nil {
		return err
	}
	switch action {
	case "evidence", "review":
		err = saveDokuReview(ctx, tx, actor, action, fields)
	case "import":
		err = importDokuBatch(ctx, tx, actor, fields.Get("evidence"), now)
	case "bank":
		err = saveDokuBank(ctx, tx, actor, fields, now)
	case "conflict":
		note := ledgerText(fields.Get("note"), 240)
		if note == "" {
			return ErrInvalid
		}
		res, saveErr := tx.ExecContext(ctx, `UPDATE doku_reconciliation_conflicts SET review=?,reviewed_by=?,reviewed_at=unixepoch()
			WHERE payout=? AND related_payout=? AND reference=? AND reason=? AND reviewed_by IS NULL`,
			note, actor, fields.Get("payout"), fields.Get("related"), fields.Get("reference"), fields.Get("reason"))
		err = ledgerChanged(res, saveErr, "Konflik sudah ditinjau atau tidak tersedia.")
	case "post":
		err = postDoku(ctx, tx, actor, fields, now)
	default:
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

func saveDokuReview(ctx context.Context, tx *sql.Tx, actor int64, action string, fields url.Values) error {
	note := ledgerText(fields.Get("note"), 240)
	if note == "" {
		return ErrInvalid
	}
	if action == "review" {
		id, err := strconv.ParseInt(fields.Get("id"), 10, 64)
		if err != nil || id < 1 {
			return ErrInvalid
		}
		res, err := tx.ExecContext(ctx, `UPDATE doku_review_evidence SET review=?,reviewed_by=?,reviewed_at=unixepoch()
			WHERE id=? AND reviewed_by IS NULL`, note, actor, id)
		return ledgerChanged(res, err, "Bukti sudah ditinjau atau tidak tersedia.")
	}
	ref := fields.Get("reference")
	if !doku.ValidReference(ref) {
		return ErrInvalid
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO doku_review_evidence(reference,evidence,actor_id)
		SELECT ?,?,? WHERE EXISTS(SELECT 1 FROM doku_attempts WHERE reference=?) OR EXISTS(SELECT 1 FROM doku_events WHERE reference=?)
		ON CONFLICT DO NOTHING`, ref, note, actor, ref, ref)
	return ledgerChanged(res, err, "Bukti sudah diajukan atau referensi tidak tersedia.")
}

func importDokuBatch(ctx context.Context, tx *sql.Tx, actor int64, raw string, now time.Time) error {
	var b DokuBatch
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&b) != nil || !json.Valid([]byte(raw)) ||
		!doku.ValidReference(b.Reference) || !dokuEvidence(b.EvidenceKind, b.Source) ||
		!dokuDay(b.Day, now) || len(b.Items) == 0 || len(b.Items) > 200 {
		return ErrInvalid
	}
	seen := make(map[string]bool)
	for _, i := range b.Items {
		if !doku.ValidReference(i.Reference) || !doku.ValidReference(i.ProviderReference) || seen[i.ProviderReference] ||
			(i.Kind != "payment" && i.Kind != "refund") || i.Amount < 1 || i.Amount > maxRupiah ||
			(i.Fee != nil && (*i.Fee < 0 || *i.Fee > maxRupiah)) {
			return ErrInvalid
		}
		seen[i.ProviderReference] = true
	}
	slices.SortFunc(b.Items, func(x, y DokuItem) int { return strings.Compare(x.ProviderReference, y.ProviderReference) })
	canonical, err := json.Marshal(b)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(canonical)
	digest := hex.EncodeToString(sum[:])
	var day, kind string
	err = tx.QueryRowContext(ctx, `SELECT day,evidence_kind FROM doku_payouts WHERE reference=?`, b.Reference).Scan(&day, &kind)
	if err == nil {
		if day != b.Day || kind != b.EvidenceKind {
			return dokuConflict(ctx, tx, actor, b.Reference, "", b.Reference, "Tanggal atau jenis bukti pencairan berbeda")
		}
		return supplementDokuFees(ctx, tx, actor, b, digest)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	conflict := false
	for _, i := range b.Items {
		var existing string
		err = tx.QueryRowContext(ctx, `SELECT payout FROM doku_payout_items WHERE provider_reference=?`, i.ProviderReference).Scan(&existing)
		if err == nil {
			conflict = true
			if err = dokuConflict(ctx, tx, actor, b.Reference, existing, i.ProviderReference, "Aktivitas sudah ditautkan ke pencairan lain"); err != nil {
				return err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	if conflict {
		return nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO doku_payouts(reference,day,source,evidence_kind,actor_id)
		VALUES(?,?,?,?,?)`, b.Reference, b.Day, b.Source, b.EvidenceKind, actor); err != nil {
		return err
	}
	for _, i := range b.Items {
		var source any
		if i.Fee != nil {
			source = b.Source
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO doku_payout_items(provider_reference,payout,reference,kind,amount,fee,fee_source)
			VALUES(?,?,?,?,?,?,?)`, i.ProviderReference, b.Reference, i.Reference, i.Kind, i.Amount, i.Fee, source); err != nil {
			return err
		}
	}
	return rememberDokuImport(ctx, tx, actor, b, digest)
}

func rememberDokuImport(ctx context.Context, tx *sql.Tx, actor int64, b DokuBatch, digest string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO doku_payout_imports(payout,document_hash,source,actor_id)
		VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, b.Reference, digest, b.Source, actor)
	return err
}

func supplementDokuFees(ctx context.Context, tx *sql.Tx, actor int64, b DokuBatch, digest string) error {
	var count int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM doku_payout_items WHERE payout=?`, b.Reference).Scan(&count); err != nil {
		return err
	}
	if count != len(b.Items) {
		return dokuConflict(ctx, tx, actor, b.Reference, "", b.Reference, "Daftar aktivitas berbeda")
	}
	for _, i := range b.Items {
		var invoice, kind string
		var amount int64
		var fee sql.NullInt64
		err := tx.QueryRowContext(ctx, `SELECT reference,kind,amount,fee FROM doku_payout_items WHERE payout=? AND provider_reference=?`,
			b.Reference, i.ProviderReference).Scan(&invoice, &kind, &amount, &fee)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && (invoice != i.Reference || kind != i.Kind || amount != i.Amount)) {
			return dokuConflict(ctx, tx, actor, b.Reference, "", i.ProviderReference, "Rincian aktivitas berbeda")
		}
		if err != nil {
			return err
		}
		if i.Fee != nil && fee.Valid && *i.Fee != fee.Int64 {
			return dokuConflict(ctx, tx, actor, b.Reference, "", i.ProviderReference, "Biaya terdokumentasi berbeda")
		}
	}
	for _, i := range b.Items {
		if i.Fee != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE doku_payout_items SET fee=?,fee_source=? WHERE payout=? AND provider_reference=? AND fee IS NULL`,
				*i.Fee, b.Source, b.Reference, i.ProviderReference); err != nil {
				return err
			}
		}
	}
	return rememberDokuImport(ctx, tx, actor, b, digest)
}

func saveDokuBank(ctx context.Context, tx *sql.Tx, actor int64, f url.Values, now time.Time) error {
	b := DokuBank{Reference: f.Get("reference"), Payout: f.Get("payout"), Day: f.Get("day"), Source: f.Get("source"), EvidenceKind: f.Get("evidence_kind")}
	var valid bool
	b.Amount, valid = ledgerAmount(f.Get("amount"), 1)
	if !valid || !dokuDay(b.Day, now) || !doku.ValidReference(b.Reference) || !doku.ValidReference(b.Payout) || !dokuEvidence(b.EvidenceKind, b.Source) {
		return ErrInvalid
	}
	var prior DokuBank
	err := tx.QueryRowContext(ctx, `SELECT reference,payout,day,source,evidence_kind,amount FROM doku_bank_credits WHERE reference=? OR payout=? ORDER BY (reference=?) DESC LIMIT 1`, b.Reference, b.Payout, b.Reference).
		Scan(&prior.Reference, &prior.Payout, &prior.Day, &prior.Source, &prior.EvidenceKind, &prior.Amount)
	if err == nil {
		if prior == b {
			return nil
		}
		return dokuConflict(ctx, tx, actor, b.Payout, prior.Payout, b.Reference, "Referensi kredit bank memiliki bukti berbeda")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var payoutDay, kind string
	err = tx.QueryRowContext(ctx, `SELECT day,evidence_kind FROM doku_payouts WHERE reference=?`, b.Payout).Scan(&payoutDay, &kind)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (b.Day < payoutDay || b.EvidenceKind != kind)) {
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO doku_bank_credits(reference,payout,day,amount,source,evidence_kind,actor_id)
		VALUES(?,?,?,?,?,?,?)`, b.Reference, b.Payout, b.Day, b.Amount, b.Source, b.EvidenceKind, actor); err != nil {
		return err
	}
	return nil
}

func dokuConflict(ctx context.Context, tx *sql.Tx, actor int64, payout, related, ref, reason string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO doku_reconciliation_conflicts(payout,related_payout,reference,reason,actor_id)
		VALUES(?,?,?,?,?) ON CONFLICT DO NOTHING`, payout, related, ref, reason, actor)
	return err
}

// ReadDokuPayouts reads settlements and related evidence in one snapshot.
// An absent fee or bank credit remains unknown, including for zero-fee batches.
func ReadDokuPayouts(ctx context.Context, db *sql.DB, ref string) ([]DokuPayout, []DokuConflict, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT reference FROM doku_payouts WHERE ?='' OR reference=? ORDER BY day DESC,reference LIMIT 100`, ref, ref)
	if err != nil {
		return nil, nil, err
	}
	var refs []string
	if err = collectDokuRows(rows, func() error {
		var ref string
		err := rows.Scan(&ref)
		refs = append(refs, ref)
		return err
	}); err != nil {
		return nil, nil, err
	}
	var payouts []DokuPayout
	for _, ref := range refs {
		b, err := readDokuPayout(ctx, tx, ref)
		if err != nil {
			return nil, nil, err
		}
		payouts = append(payouts, b)
	}
	conflicts, err := readDokuConflicts(ctx, tx, ref)
	return payouts, conflicts, err
}

func collectDokuRows(rows *sql.Rows, scan func() error) error {
	defer rows.Close()
	for rows.Next() {
		if err := scan(); err != nil {
			return err
		}
	}
	return rows.Err()
}

func readDokuConflicts(ctx context.Context, tx *sql.Tx, ref string) ([]DokuConflict, error) {
	rows, err := tx.QueryContext(ctx, `SELECT payout,related_payout,reference,reason,COALESCE(review,'')
		FROM doku_reconciliation_conflicts WHERE ?='' OR payout=? OR related_payout=? ORDER BY created_at DESC LIMIT 200`, ref, ref, ref)
	if err != nil {
		return nil, err
	}
	var conflicts []DokuConflict
	err = collectDokuRows(rows, func() error {
		var c DokuConflict
		if err := rows.Scan(&c.Payout, &c.RelatedPayout, &c.Reference, &c.Reason, &c.Review); err != nil {
			return err
		}
		conflicts = append(conflicts, c)
		return nil
	})
	return conflicts, err
}

func readDokuPayout(ctx context.Context, tx *sql.Tx, ref string) (DokuPayout, error) {
	var b DokuPayout
	err := tx.QueryRowContext(ctx, `SELECT reference,day,source,evidence_kind FROM doku_payouts WHERE reference=?`, ref).
		Scan(&b.Reference, &b.Day, &b.Source, &b.EvidenceKind)
	if err != nil {
		return b, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT i.provider_reference,i.reference,i.kind,i.amount,i.fee,COALESCE(i.fee_source,''),
		CASE WHEN a.id IS NULL THEN 'Bukti transaksi belum ada'
		     WHEN a.reference<>i.reference OR a.amount<>i.amount OR a.kind<>i.kind OR
		          date(a.happened_at,'unixepoch','+7 hours')>p.day THEN 'Bukti transaksi berbeda'
		     ELSE 'Cocok' END
		FROM doku_payout_items i JOIN doku_payouts p ON p.reference=i.payout
		LEFT JOIN doku_activity a ON a.provider_reference=i.provider_reference WHERE i.payout=? ORDER BY i.provider_reference`, ref)
	if err != nil {
		return b, err
	}
	matched := true
	b.Fees.Valid = true
	err = collectDokuRows(rows, func() error {
		var i DokuItem
		if err := rows.Scan(&i.ProviderReference, &i.Reference, &i.Kind, &i.Amount, &i.Fee, &i.FeeSource, &i.Match); err != nil {
			return err
		}
		b.Items = append(b.Items, i)
		if i.Kind == "payment" {
			b.Gross += i.Amount
		} else {
			b.Refunds += i.Amount
		}
		if i.Fee == nil {
			b.Fees.Valid = false
		} else {
			b.Fees.Int64 += *i.Fee
		}
		matched = matched && i.Match == "Cocok"
		return nil
	})
	if err != nil {
		return b, err
	}
	if b.Fees.Valid {
		b.Expected = sql.NullInt64{Int64: b.Gross - b.Refunds - b.Fees.Int64, Valid: true}
	}
	rows, err = tx.QueryContext(ctx, `SELECT reference,payout,day,source,evidence_kind,amount
		FROM doku_bank_credits WHERE payout=? ORDER BY day,reference`, ref)
	if err != nil {
		return b, err
	}
	err = collectDokuRows(rows, func() error {
		var c DokuBank
		if err := rows.Scan(&c.Reference, &c.Payout, &c.Day, &c.Source, &c.EvidenceKind, &c.Amount); err != nil {
			return err
		}
		b.Bank = append(b.Bank, c)
		b.Actual.Int64 += c.Amount
		b.Actual.Valid = true
		return nil
	})
	if err != nil {
		return b, err
	}
	if b.Expected.Valid && b.Actual.Valid {
		b.Variance = sql.NullInt64{Int64: b.Actual.Int64 - b.Expected.Int64, Valid: true}
	}
	b.Conflicts, err = readDokuConflicts(ctx, tx, ref)
	if err != nil {
		return b, err
	}
	b.Ready = matched && b.Variance.Valid && b.Variance.Int64 == 0 && b.Actual.Int64 > 0
	for _, c := range b.Conflicts {
		b.Ready = b.Ready && c.Review != ""
	}
	b.FeeJournal, err = dokuActiveJournal(ctx, tx, "fee", ref)
	if err != nil {
		return b, err
	}
	b.PayoutJournal, err = dokuActiveJournal(ctx, tx, "payout", ref)
	return b, err
}

func dokuActiveJournal(ctx context.Context, tx *sql.Tx, kind, ref string) (j DokuJournal, err error) {
	err = tx.QueryRowContext(ctx, `SELECT j.id,j.day FROM doku_journal_documents l JOIN buku_journals j ON j.document_id=l.document_id
		WHERE l.kind=? AND l.reference=? AND j.reverses IS NULL AND NOT EXISTS(SELECT 1 FROM buku_journals r WHERE r.reverses=j.id)`, kind, ref).Scan(&j.ID, &j.Day)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return
}

func postDoku(ctx context.Context, tx *sql.Tx, actor int64, f url.Values, now time.Time) error {
	kind, ref := f.Get("kind"), f.Get("reference")
	note := ledgerText(f.Get("note"), 240)
	if note == "" || !doku.ValidReference(ref) {
		return ErrInvalid
	}
	var day, source, debit, credit string
	var amount int64
	switch kind {
	case "payment", "refund":
		var pickup, seconds int64
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(t.pickup_id,0),a.happened_at,a.amount,a.source FROM doku_activity a
			JOIN doku_attempts t ON t.reference=a.reference WHERE a.kind=? AND a.provider_reference=?`, kind, ref).Scan(&pickup, &seconds, &amount, &source)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		day = dayAt(seconds)
		debit, credit = "clearing", "sales"
		if pickup != 0 {
			credit = "receivables"
		}
		if kind == "refund" {
			debit, credit = "sales", "clearing"
		}
	case "fee", "payout":
		b, err := readDokuPayout(ctx, tx, ref)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		if !b.Ready {
			return ledgerConflict("Bukti pencairan belum cocok atau belum lengkap.")
		}
		day, source = b.Day, b.Source
		if kind == "fee" {
			amount, debit, credit = b.Fees.Int64, "expense", "clearing"
		} else {
			day = b.Bank[len(b.Bank)-1].Day
			amount, debit, credit = b.Actual.Int64, "bank", "clearing"
		}
	default:
		return ErrInvalid
	}
	if amount <= 0 || amount > maxRupiah {
		return ErrInvalid
	}
	journal, err := dokuActiveJournal(ctx, tx, kind, ref)
	if err != nil || journal.ID != 0 {
		return err
	}
	var doc int64
	err = tx.QueryRowContext(ctx, `SELECT document_id FROM doku_journal_documents WHERE kind=? AND reference=?`, kind, ref).Scan(&doc)
	if errors.Is(err, sql.ErrNoRows) {
		docRef := fmt.Sprintf("DOKU/%s/%s", kind, ref)
		err = tx.QueryRowContext(ctx, `INSERT INTO buku_documents(day,reference,source,amount,origin,origin_reference,origin_source,submitted_by)
			VALUES(?,?,?,?,'document','','',?) ON CONFLICT DO NOTHING RETURNING id`, day, docRef, source, amount, actor).Scan(&doc)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO doku_journal_documents VALUES(?,?,?)`, kind, ref, doc)
	}
	if err != nil {
		return err
	}
	amountText := strconv.FormatInt(amount, 10)
	fields := url.Values{"day": {f.Get("day")}, "account1": {debit}, "side1": {"D"}, "amount1": {amountText},
		"account2": {credit}, "side2": {"K"}, "amount2": {amountText}}
	if fields.Get("day") == "" {
		fields.Set("day", day)
	}
	if fields.Get("day") < day {
		return ErrInvalid
	}
	return postLedgerJournal(ctx, tx, actor, doc, note, fields, now)
}
