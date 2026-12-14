package sqlite

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
)

var ErrAccountRecoveryDenied = errors.New("request or unlinked legacy account unavailable")

func (s *Store) RequestAccountRecovery(ctx context.Context, method, identifier string, digest, receipt []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM account_recovery_requests WHERE expires_at<=?", now); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO account_recovery_requests(method,identifier,password_hash,receipt_hash,expires_at)
		SELECT ?,?,?,?,? WHERE
		(?='google' AND NOT EXISTS(SELECT 1 FROM google_identities WHERE subject=?)) OR
		(?='facebook' AND NOT EXISTS(SELECT 1 FROM facebook_identities WHERE subject=?)) OR
		(?='email' AND NOT EXISTS(SELECT 1 FROM email_credentials WHERE email=?)
			AND NOT EXISTS(SELECT 1 FROM owner_access WHERE email=?))`,
		method, identifier, digest, receipt, expires, method, identifier, method, identifier, method, identifier, identifier)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrAccountRecoveryDenied
	}
	return tx.Commit()
}

// ApproveAccountRecovery runs after the operator confirms ownership out of
// band, including the reference generated in the claimant's own browser.
func (s *Store) ApproveAccountRecovery(ctx context.Context, request, account, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var method, identifier string
	var digest []byte
	err = tx.QueryRowContext(ctx, `DELETE FROM account_recovery_requests WHERE id=? AND expires_at>?
		AND EXISTS(SELECT 1 FROM accounts WHERE id=? AND phone IS NOT NULL)
		RETURNING method,identifier,password_hash`, request, now, account).Scan(&method, &identifier, &digest)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccountRecoveryDenied
	}
	if err != nil {
		return err
	}
	switch method {
	case "email":
		err = insertEmailCredential(ctx, tx, identifier, digest, account, request, false)
	case "google":
		err = insertGoogleLink(ctx, tx, identifier, account, now, request)
	case "facebook":
		var role string
		if err = tx.QueryRowContext(ctx, "SELECT role FROM account_access_roles WHERE id=? AND NOT managed", account).Scan(&role); err != nil || role != "customer" {
			return ErrAccountRecoveryDenied
		}
		err = insertFacebookLink(ctx, tx, identifier, account, now, request)
	default:
		return ErrAccountRecoveryDenied
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}

// Check persistent roles even when exclusive-admin mode masks a staff role.
const resetCustomer = `SELECT e.account_id FROM email_credentials e
JOIN main.account_access_roles a ON a.id=e.account_id
WHERE a.role='customer' AND NOT a.managed
AND NOT EXISTS (SELECT 1 FROM owner_access WHERE email=e.email)
AND NOT EXISTS (SELECT 1 FROM exclusive_admin_access WHERE account_id=e.account_id OR email=e.email)`

func (s *Store) RequestPasswordReset(ctx context.Context, email string, digest []byte, reference string, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM password_resets WHERE expires_at<=?", now); err != nil {
		return err
	}
	key := sha256.Sum256([]byte(reference))
	// An unknown or privileged address gets the same receipt without a usable request.
	_, err = tx.ExecContext(ctx, `INSERT INTO password_resets(reference_hash,account_id,password_hash,expires_at)
		SELECT ?,account_id,?,? FROM (`+resetCustomer+` AND e.email=?)`, key[:], digest, expires, email)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) ApprovePasswordReset(ctx context.Context, reference string, account, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	key := sha256.Sum256([]byte(reference))
	var digest []byte
	err = tx.QueryRowContext(ctx, `DELETE FROM password_resets WHERE reference_hash=? AND account_id=?
		AND expires_at>? AND account_id IN (`+resetCustomer+`) RETURNING password_hash`, key[:], account, now).Scan(&digest)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccountRecoveryDenied
	}
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE email_credentials SET password_hash=? WHERE account_id=?", digest, account); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=?", account); err != nil {
		return err
	}
	return tx.Commit()
}
