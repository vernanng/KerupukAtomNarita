package buku

import (
	"context"
	"database/sql"
	"errors"
)

func checkDokuBank(ctx context.Context, tx *sql.Tx, b DokuBank) error {
	var payoutDay, kind string
	var sameSource, referenceUsed bool
	err := tx.QueryRowContext(ctx, `SELECT p.day,p.evidence_kind,
		(p.source=? COLLATE NOCASE OR EXISTS(SELECT 1 FROM doku_payout_imports WHERE payout=p.reference AND source=? COLLATE NOCASE)),
		(EXISTS(SELECT 1 FROM doku_bank_credit_history WHERE payout<>p.reference AND reference=? COLLATE NOCASE)
		 OR EXISTS(SELECT 1 FROM doku_bank_credits WHERE payout<>p.reference AND reference=? COLLATE NOCASE)
		 OR EXISTS(SELECT 1 FROM buku_bank_entries WHERE reference=? COLLATE NOCASE))
		FROM doku_payouts p WHERE p.reference=?`, b.Source, b.Source, b.Reference, b.Reference, b.Reference, b.Payout).
		Scan(&payoutDay, &kind, &sameSource, &referenceUsed)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (b.Day < payoutDay || b.EvidenceKind != kind)) {
		return ErrInvalid
	}
	if err != nil {
		return err
	}
	if sameSource {
		return ledgerConflict("Gunakan sumber mutasi bank yang terpisah dari ekspor DOKU.")
	}
	if referenceUsed {
		return ledgerConflict("Referensi kredit bank sudah digunakan. Periksa bukti sebelum mengoreksi.")
	}
	return nil
}

func readDokuBankHistory(ctx context.Context, tx *sql.Tx, ref string) ([]DokuBankRevision, error) {
	rows, err := tx.QueryContext(ctx, `SELECT reference,day,amount,source,evidence_kind,correction,corrected_by,corrected_at
		FROM doku_bank_credit_history WHERE payout=? ORDER BY version`, ref)
	if err != nil {
		return nil, err
	}
	var history []DokuBankRevision
	err = collectDokuRows(rows, func() error {
		var revision DokuBankRevision
		if err := rows.Scan(&revision.Reference, &revision.Day, &revision.Amount, &revision.Source, &revision.EvidenceKind,
			&revision.Reason, &revision.Actor, &revision.At); err != nil {
			return err
		}
		history = append(history, revision)
		return nil
	})
	return history, err
}

func correctDokuBank(ctx context.Context, tx *sql.Tx, actor int64, b DokuBank, version int, reason string) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO doku_bank_credit_history(payout,version,reference,day,amount,source,evidence_kind,actor_id,corrected_by,correction)
		SELECT payout,?,reference,day,amount,source,evidence_kind,actor_id,?,? FROM doku_bank_credits c
		WHERE payout=? AND (SELECT count(*) FROM doku_bank_credit_history WHERE payout=c.payout)=?
		AND NOT EXISTS(SELECT 1 FROM doku_journal_documents WHERE kind IN ('fee','payout') AND reference=c.payout)`,
		version, actor, reason, b.Payout, version)
	if err := ledgerChanged(result, err, "Bukti sudah berubah atau pencairan sudah memiliki jurnal. Buka ulang Buku dan periksa riwayat."); err != nil {
		return err
	}
	if err := checkDokuBank(ctx, tx, b); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE doku_bank_credits SET reference=?,day=?,amount=?,source=?,evidence_kind=?,actor_id=? WHERE payout=?`,
		b.Reference, b.Day, b.Amount, b.Source, b.EvidenceKind, actor, b.Payout)
	return err
}
