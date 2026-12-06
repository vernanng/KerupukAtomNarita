package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrGoogleAccountLinked = errors.New("Google account is already linked")
	ErrLinkSession         = errors.New("linking session is no longer active")
)

// FinishGoogleLogin finds or creates an account by subject. Ordinary sign-in
// uses verified email only to detect a local credential that needs explicit
// linking. The separately selected managed sign-in also checks access grants.
func (s *Store) FinishGoogleLogin(ctx context.Context, subject, verifiedEmail, authoritativeEmail, ownerEmail string, managedSignIn bool, sessionHash []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return err
	}
	var account int64
	err = tx.QueryRowContext(ctx, "SELECT account_id FROM google_identities WHERE subject=?", subject).Scan(&account)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var managed bool
	if managedSignIn {
		account, managed, err = finishAccessGoogle(ctx, tx, account, subject, authoritativeEmail, ownerEmail, now)
		if err != nil {
			return err
		}
	} else if account == 0 && verifiedEmail != "" {
		var exists bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM email_credentials WHERE email=?)", verifiedEmail).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrEmailInUse
		}
	}
	if account == 0 {
		var pending bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_recovery_requests WHERE method='google' AND identifier=? AND expires_at>?)", subject, now).Scan(&pending); err != nil {
			return err
		}
		if pending {
			return ErrAccountRecoveryDenied
		}
		newAccount, err := tx.ExecContext(ctx, "INSERT INTO accounts DEFAULT VALUES")
		if err != nil {
			return err
		}
		account, err = newAccount.LastInsertId()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO google_identities(subject,account_id,linked_at) VALUES(?,?,?)", subject, account, now); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,?)", sessionHash, account, expires); err != nil {
		return err
	}
	if managed {
		if _, err = tx.ExecContext(ctx, "INSERT INTO managed_access_sessions VALUES(?,?)", sessionHash, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) LinkGoogleAccount(ctx context.Context, subject string, sessionHash []byte, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	err = tx.QueryRowContext(ctx, `UPDATE sessions SET expires_at=expires_at WHERE token_hash=? AND expires_at>?
		AND NOT EXISTS(SELECT 1 FROM account_access_roles WHERE id=sessions.account_id AND managed) RETURNING account_id`,
		sessionHash, now).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkSession
	}
	if err != nil {
		return err
	}
	var linkedAccount int64
	err = tx.QueryRowContext(ctx, "SELECT account_id FROM google_identities WHERE subject=?", subject).Scan(&linkedAccount)
	if err == nil && linkedAccount == account {
		return nil
	}
	if err == nil {
		return ErrGoogleAccountLinked
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err = insertGoogleLink(ctx, tx, subject, account, now, nil); err != nil {
		return err
	}
	return tx.Commit()
}

func insertGoogleLink(ctx context.Context, tx *sql.Tx, subject string, account, now int64, request any) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO google_identities(subject,account_id,linked_at,recovery_request_id)
		VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, subject, account, now, request)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrGoogleAccountLinked
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM account_recovery_requests WHERE method='google' AND identifier=?", subject)
	return err
}
