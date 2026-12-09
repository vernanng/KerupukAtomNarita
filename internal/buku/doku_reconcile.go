package buku

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

func (b *DokuPayout) classify(ctx context.Context, tx *sql.Tx, missing, different bool) error {
	if different {
		b.Problems = append(b.Problems, "Compare the invoice, reference, type, amount and activity date with the verified DOKU transaction.")
	}
	for _, c := range b.Conflicts {
		if c.Review == "" {
			b.Problems = append(b.Problems, "Review the reference conflicts below and record which evidence is rejected.")
			break
		}
	}
	var owner bool
	if len(b.Bank) != 0 {
		bank := b.Bank[0]
		var sameSource, usedElsewhere bool
		err := tx.QueryRowContext(ctx, `SELECT (?=? COLLATE NOCASE OR EXISTS(SELECT 1 FROM doku_payout_imports WHERE payout=? AND source=? COLLATE NOCASE)),
			(EXISTS(SELECT 1 FROM buku_bank_entries WHERE reference=? COLLATE NOCASE)
			 OR EXISTS(SELECT 1 FROM doku_bank_credits WHERE payout<>? AND reference=? COLLATE NOCASE)
			 OR EXISTS(SELECT 1 FROM doku_bank_credit_history WHERE payout<>? AND reference=? COLLATE NOCASE)),
			EXISTS(SELECT 1 FROM account_access_roles WHERE id=? AND role='owner' AND managed)`,
			b.Source, bank.Source, b.Reference, bank.Source, bank.Reference, b.Reference, bank.Reference,
			b.Reference, bank.Reference, b.bankOwner).Scan(&sameSource, &usedElsewhere, &owner)
		if err != nil {
			return err
		}
		if sameSource || bank.EvidenceKind != b.EvidenceKind || bank.Day < b.Day {
			b.Problems = append(b.Problems, "Check the credit against a separate bank statement with the right date and evidence type.")
		}
		if usedElsewhere {
			b.Problems = append(b.Problems, "Another record uses this credit reference. Check for duplicate posting.")
		}
	}
	if b.Variance.Valid && b.Variance.Int64 != 0 {
		b.Problems = append(b.Problems, "Compare the bank credit with the gross amount less refunds and fees in the DOKU export.")
	}
	if len(b.Problems) != 0 {
		b.Status, b.StatusLabel = "exception", "Needs review"
		if b.Variance.Valid && b.Variance.Int64 != 0 {
			b.StatusLabel = "Payout discrepancy"
		}
	}
	if missing || len(b.Items) == 0 {
		b.Problems = append(b.Problems, "Wait for DOKU to confirm unverified payments or refunds.")
	}
	if !b.Fees.Valid {
		b.Problems = append(b.Problems, "Import the same activity list again with documented fees, including zero if documented.")
	}
	if !b.Actual.Valid {
		b.Problems = append(b.Problems, "Record the credit from the bank statement when available.")
	}
	if len(b.Problems) != 0 {
		if b.Status == "" {
			b.Status, b.StatusLabel = "pending", "Awaiting evidence"
		}
		return nil
	}
	b.Ready = true
	switch {
	case b.PayoutJournal.ID != 0 && (b.Fees.Int64 == 0 || b.FeeJournal.ID != 0):
		b.Status, b.StatusLabel = "history", "Reconciled"
	case b.PayoutJournal.ReversedID != 0 || b.FeeJournal.ReversedID != 0:
		b.Status, b.StatusLabel = "exception", "Journal entry reversed"
		b.Problems = append(b.Problems, "Review the reversal and evidence before deciding whether to repost the entry.")
	default:
		if !owner {
			b.Problems = append(b.Problems, "The verified owner must review this entry because the person who recorded the credit no longer has owner access.")
		}
		if b.Fees.Int64 > maxRupiah {
			b.Problems = append(b.Problems, "Fees exceed the limit for one journal entry. Review them before posting.")
		}
		var blocked bool
		err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM buku_documents d
			LEFT JOIN doku_journal_documents l ON l.document_id=d.id
			LEFT JOIN buku_document_returns r ON r.document_id=d.id
			WHERE (d.reference=? OR (? AND d.reference=?)) AND (l.document_id IS NULL OR r.document_id IS NOT NULL))`,
			dokuJournalReference("payout", b.Reference), b.Fees.Int64 > 0, dokuJournalReference("fee", b.Reference)).Scan(&blocked)
		if err != nil {
			return err
		}
		if blocked {
			b.Problems = append(b.Problems, "The journal document reference is in use or the evidence was returned. Review the ledger record.")
		}
		if len(b.Problems) != 0 {
			b.Status, b.StatusLabel = "exception", "Journal entry needs review"
		} else {
			b.Status, b.StatusLabel = "pending", "Matched · awaiting automatic posting"
		}
	}
	return nil
}

// ReconcileDokuPayouts runs independently of payment confirmation and HTTP reads.
// It can catch up after restart or after evidence arrives in separate requests.
func ReconcileDokuPayouts(ctx context.Context, db *sql.DB, now time.Time) error {
	rows, err := db.QueryContext(ctx, `SELECT b.payout FROM doku_bank_credits b
		WHERE NOT EXISTS(SELECT 1 FROM doku_journal_documents WHERE kind='payout' AND reference=b.payout)
		OR (EXISTS(SELECT 1 FROM doku_payout_items WHERE payout=b.payout AND fee>0)
		    AND NOT EXISTS(SELECT 1 FROM doku_journal_documents WHERE kind='fee' AND reference=b.payout))
		ORDER BY b.day,b.payout`)
	if err != nil {
		return err
	}
	var refs []string
	if err := collectDokuRows(rows, func() error {
		var ref string
		if err := rows.Scan(&ref); err != nil {
			return err
		}
		refs = append(refs, ref)
		return nil
	}); err != nil {
		return err
	}
	var failures []error
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := reconcileDokuPayout(ctx, db, ref, now); err != nil {
			failures = append(failures, fmt.Errorf("DOKU payout %s: %w", ref, err))
		}
	}
	return errors.Join(failures...)
}

func reconcileDokuPayout(ctx context.Context, db *sql.DB, ref string, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	b, err := readDokuPayout(ctx, tx, ref)
	if err != nil || !b.Ready || b.Status != "pending" {
		return err
	}
	bank := b.Bank[0]
	note := "Rekonsiliasi otomatis DOKU dengan mutasi bank " + bank.Reference + "."
	if b.Fees.Int64 > 0 && b.FeeJournal.ID == 0 {
		if err := postDokuJournal(ctx, tx, b.bankOwner, "fee", ref, b.Day, b.Source, "expense", "clearing", b.Fees.Int64, b.Day, note, now); err != nil {
			return err
		}
	}
	if b.PayoutJournal.ID == 0 {
		if err := postDokuJournal(ctx, tx, b.bankOwner, "payout", ref, bank.Day, bank.Source, "bank", "clearing", bank.Amount, bank.Day, note, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}
