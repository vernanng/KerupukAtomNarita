package buku

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"time"
)

type LedgerDocument struct {
	ID, Actor, Amount, Replaces                                     int64
	Day, Reference, Source, Origin, OriginRef, OriginDoc, OriginDay string
	Status, ReturnReason, DokuURL                                   string
}

func (d LedgerDocument) CanPost() bool {
	return d.DokuURL == "" && (d.Status == "Awaiting review" || d.Status == "Reversed · review again")
}

func (d LedgerDocument) OriginURL() string {
	report := d.Origin
	switch report {
	case "bon":
	case "cash":
		report = "kas"
	case "batch":
		report = "hpp"
	default:
		return ""
	}
	return fmt.Sprintf("/admin/buku/%s?dari=%s&sampai=%s", report, d.OriginDay, d.OriginDay)
}

type Journal struct {
	ID, DocumentID, Actor, Reverses, ReversedBy                    int64
	Day, Note, Reference, Source, ReversedOn, DocumentDay, DokuURL string
	Lines                                                          []Fact
	Tax                                                            []TaxAnnotation
}

func (j Journal) TaxVersion() int64 {
	if len(j.Tax) == 0 {
		return 0
	}
	return j.Tax[0].ID
}

type TaxAnnotation struct {
	Category, Day, Note string
	Actor, ID           int64
	Gross               sql.NullInt64
	Recorded            string
}

func (a TaxAnnotation) Label() string {
	switch a.Category {
	case "gross":
		return "Gross turnover from evidence"
	case "outside":
		return "Outside the final PPh base for UMKM"
	default:
		return "Requires review"
	}
}

type LedgerPage struct {
	Documents                     []LedgerDocument
	Journals                      []Journal
	Balances                      []AccountBalance
	Totals                        []Fact
	TaxExample                    *FinalTaxExample
	TaxProfile                    TaxProfileReview
	UMKM                          *UMKMMonth
	Annual                        *UMKMYear
	WaitingEvidence, Returned     int64
	Unclassified, Reversals       int64
	GrossRecords, DocumentedGross int64
}

type AccountBalance struct {
	Account                       string
	Opening, Debit, Credit, Close int64 // Opening and Close are debit less credit.
}

func (a AccountBalance) OpeningLabel() string { return balanceLabel(a.Opening) }
func (a AccountBalance) CloseLabel() string   { return balanceLabel(a.Close) }

func balanceLabel(net int64) string {
	switch {
	case net > 0:
		return money(net) + " D"
	case net < 0:
		return money(-net) + " K"
	default:
		return money(0)
	}
}

func ReadLedger(ctx context.Context, db *sql.DB, page string, actor int64, admin bool, p Period, month Period, now time.Time) (LedgerPage, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return LedgerPage{}, err
	}
	defer tx.Rollback()
	var result LedgerPage
	switch page {
	case "bukti":
		result.Documents, err = ledgerDocuments(ctx, tx, actor, admin, p)
	case "jurnal":
		result.Balances, result.Totals, err = ledgerBalances(ctx, tx, p)
		if err == nil {
			result.Journals, err = ledgerJournals(ctx, tx, p, false)
		}
	case "pajak":
		if !admin {
			return result, ErrLedgerAccess
		}
		result.Journals, err = ledgerJournals(ctx, tx, p, true)
		if err == nil {
			err = result.taxSummary(ctx, tx, p)
		}
		if err == nil {
			result.TaxProfile, err = readTaxProfileReview(ctx, tx, p)
		}
		if err == nil && !month.Start.IsZero() {
			var review UMKMMonth
			review, err = readUMKMMonth(ctx, tx, month, now)
			result.UMKM = &review
			if err == nil {
				result.Annual, err = readUMKMYear(ctx, tx, month, review, now)
			}
		}
	default:
		return result, fmt.Errorf("unknown ledger page: %q", page)
	}
	return result, err
}

func ledgerDocuments(ctx context.Context, tx *sql.Tx, actor int64, admin bool, p Period) ([]LedgerDocument, error) {
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.day,d.reference,d.source,d.amount,d.origin,d.origin_reference,d.origin_source,d.submitted_by,
		CASE WHEN t.document_id IS NOT NULL THEN 'Returned'
		WHEN `+ledgerActive+` THEN 'Posted'
		WHEN EXISTS(SELECT 1 FROM buku_journals j WHERE j.document_id=d.id) THEN 'Reversed · review again'
		ELSE 'Awaiting review' END,COALESCE(t.reason,''),COALESCE(d.replaces,0),COALESCE(b.day,d.day), COALESCE(dl.kind,''), COALESCE(dl.reference,'')
		FROM buku_documents d LEFT JOIN buku_document_returns t ON t.document_id=d.id
		LEFT JOIN buku_batch_sales s ON d.origin='batch' AND s.reference=d.origin_reference
		LEFT JOIN buku_batches b ON b.reference=s.batch_reference
		LEFT JOIN doku_journal_documents dl ON dl.document_id=d.id
		WHERE d.day BETWEEN ? AND ? AND (? OR d.submitted_by=?) ORDER BY d.day DESC,d.id DESC`, p.From(), p.Through(), admin, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var docs []LedgerDocument
	for rows.Next() {
		var d LedgerDocument
		var kind, ref string
		if err := rows.Scan(&d.ID, &d.Day, &d.Reference, &d.Source, &d.Amount, &d.Origin, &d.OriginRef,
			&d.OriginDoc, &d.Actor, &d.Status, &d.ReturnReason, &d.Replaces, &d.OriginDay, &kind, &ref); err != nil {
			return nil, err
		}
		d.DokuURL = dokuJournalSource(kind, ref)
		docs = append(docs, d)
	}
	return docs, rows.Err()
}

func ledgerBalances(ctx context.Context, tx *sql.Tx, p Period) ([]AccountBalance, []Fact, error) {
	rows, err := tx.QueryContext(ctx, `SELECT l.account,
		SUM(CASE WHEN j.day<? THEN CASE l.side WHEN 'D' THEN l.amount ELSE -l.amount END ELSE 0 END),
		SUM(CASE WHEN j.day>=? AND l.side='D' THEN l.amount ELSE 0 END),
		SUM(CASE WHEN j.day>=? AND l.side='K' THEN l.amount ELSE 0 END)
		FROM buku_journal_lines l JOIN buku_journals j ON j.id=l.journal_id WHERE j.day<=? GROUP BY l.account`,
		p.From(), p.From(), p.From(), p.Through())
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	byAccount := map[string]AccountBalance{}
	for rows.Next() {
		var account string
		var balance AccountBalance
		if err := rows.Scan(&account, &balance.Opening, &balance.Debit, &balance.Credit); err != nil {
			return nil, nil, err
		}
		balance.Close = balance.Opening + balance.Debit - balance.Credit
		byAccount[account] = balance
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var totals [6]int64
	var balances []AccountBalance
	for _, option := range LedgerAccounts {
		balance, ok := byAccount[option.Value]
		if !ok {
			continue
		}
		balance.Account = option.Label
		balances = append(balances, balance)
		totals[0] += max(balance.Opening, 0)
		totals[1] += max(-balance.Opening, 0)
		totals[2] += balance.Debit
		totals[3] += balance.Credit
		totals[4] += max(balance.Close, 0)
		totals[5] += max(-balance.Close, 0)
	}
	return balances, []Fact{
		{"Total opening debit balance", money(totals[0])}, {"Total opening credit balance", money(totals[1])},
		{"Mutasi debit periode", money(totals[2])}, {"Mutasi kredit periode", money(totals[3])},
		{"Total closing debit balance", money(totals[4])}, {"Total closing credit balance", money(totals[5])},
	}, nil
}

func ledgerJournals(ctx context.Context, tx *sql.Tx, p Period, tax bool) ([]Journal, error) {
	// Tax review includes fiscal evidence whose reviewed date differs from posting.
	// Both views include all lines for each matching journal in one query.
	rows, err := tx.QueryContext(ctx, `SELECT j.id,j.document_id,j.day,j.note,j.actor_id,COALESCE(j.reverses,0),
		d.reference,d.source,d.day,COALESCE(r.id,0),COALESCE(r.day,''),l.account,l.side,l.amount,COALESCE(dl.kind,''),COALESCE(dl.reference,'')
		FROM buku_journals j JOIN buku_documents d ON d.id=j.document_id
		JOIN buku_journal_lines l ON l.journal_id=j.id LEFT JOIN buku_journals r ON r.reverses=j.id
		LEFT JOIN doku_journal_documents dl ON dl.document_id=d.id
		WHERE j.day BETWEEN ? AND ? OR (? AND EXISTS (
			SELECT 1 FROM buku_tax_annotations a WHERE a.id=(
			    SELECT latest.id FROM buku_tax_annotations latest WHERE latest.journal_id=j.id ORDER BY latest.id DESC LIMIT 1
			) AND a.fiscal_day BETWEEN ? AND ?))
		ORDER BY j.day DESC,j.id DESC,l.line`, p.From(), p.Through(), tax, p.From(), p.Through())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var journals []Journal
	for rows.Next() {
		var j Journal
		var account, side, kind, ref string
		var amount int64
		if err := rows.Scan(&j.ID, &j.DocumentID, &j.Day, &j.Note, &j.Actor, &j.Reverses,
			&j.Reference, &j.Source, &j.DocumentDay, &j.ReversedBy, &j.ReversedOn, &account, &side, &amount, &kind, &ref); err != nil {
			return nil, err
		}
		if len(journals) == 0 || journals[len(journals)-1].ID != j.ID {
			j.DokuURL = dokuJournalSource(kind, ref)
			journals = append(journals, j)
		}
		current := &journals[len(journals)-1]
		current.Lines = append(current.Lines, Fact{ledgerAccountLabel(account) + " · " + side, money(amount)})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if tax {
		err = readTaxAnnotations(ctx, tx, journals, p)
	}
	return journals, err
}

func readTaxAnnotations(ctx context.Context, tx *sql.Tx, journals []Journal, p Period) error {
	if len(journals) == 0 {
		return nil
	}
	byID := make(map[int64]*Journal, len(journals))
	for i := range journals {
		byID[journals[i].ID] = &journals[i]
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.journal_id,a.id,a.category,COALESCE(a.fiscal_day,''),a.gross,a.note,a.actor_id,
		strftime('%Y-%m-%d %H:%M',a.recorded_at,'unixepoch','+7 hours')
		FROM buku_tax_annotations a JOIN buku_journals j ON j.id=a.journal_id
		WHERE j.day BETWEEN ? AND ? OR EXISTS (
			SELECT 1 FROM buku_tax_annotations latest WHERE latest.journal_id=j.id
			AND latest.id=(SELECT MAX(id) FROM buku_tax_annotations WHERE journal_id=j.id)
			AND latest.fiscal_day BETWEEN ? AND ?)
		ORDER BY a.journal_id,a.id DESC`, p.From(), p.Through(), p.From(), p.Through())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var a TaxAnnotation
		if err := rows.Scan(&id, &a.ID, &a.Category, &a.Day, &a.Gross, &a.Note, &a.Actor, &a.Recorded); err != nil {
			return err
		}
		if j := byID[id]; j != nil {
			j.Tax = append(j.Tax, a)
		}
	}
	return rows.Err()
}

func (result *LedgerPage) taxSummary(ctx context.Context, tx *sql.Tx, p Period) error {
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FILTER (WHERE t.document_id IS NULL),
		COUNT(*) FILTER (WHERE t.document_id IS NOT NULL) FROM buku_documents d
		LEFT JOIN buku_document_returns t ON t.document_id=d.id
		WHERE d.day BETWEEN ? AND ? AND NOT `+ledgerActive, p.From(), p.Through()).
		Scan(&result.WaitingEvidence, &result.Returned); err != nil {
		return err
	}
	for _, j := range result.Journals {
		switch {
		case j.Reverses != 0 || j.ReversedBy != 0:
			result.Reversals++
		case len(j.Tax) == 0 || j.Tax[0].Category == "pending":
			result.Unclassified++
		case j.Tax[0].Category == "gross" && p.includes(j.Tax[0].Day):
			result.GrossRecords++
			result.DocumentedGross += j.Tax[0].Gross.Int64
		}
	}
	gross := "No reviewed gross turnover"
	if result.GrossRecords > 0 {
		gross = money(result.DocumentedGross)
	}
	result.Totals = []Fact{
		{"Gross turnover from reviewed evidence", gross},
		{"Evidence awaiting journal entry", strconv.FormatInt(result.WaitingEvidence, 10)},
		{"Returned evidence", strconv.FormatInt(result.Returned, 10)},
		{"Journal entries awaiting classification", strconv.FormatInt(result.Unclassified, 10)},
		{"Journal lines associated with reversals", strconv.FormatInt(result.Reversals, 10)},
	}
	return nil
}

func dokuJournalSource(kind, reference string) string {
	switch kind {
	case "payment", "refund":
		return "/admin/buku/doku?ref=" + url.QueryEscape(reference)
	case "fee", "payout":
		return "/admin/buku/doku?batch=" + url.QueryEscape(reference) + "#pencairan"
	default:
		return ""
	}
}
