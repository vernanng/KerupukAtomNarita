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

type GoogleLoginFlow struct {
	StateHash, BrowserHash, SessionHash []byte
	Verifier, Nonce, Intent, NextURL    string
	ExpiresAt                           int64
}

// ReplaceGoogleLoginFlow retains the previous flow if saving its replacement fails.
func (s *Store) ReplaceGoogleLoginFlow(ctx context.Context, previousBrowserHash []byte, now int64, flow GoogleLoginFlow) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM google_login_flows WHERE expires_at<=? OR browser_hash=?", now, previousBrowserHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO google_login_flows(state_hash,browser_hash,verifier,nonce,intent,next_url,session_hash,expires_at) VALUES(?,?,?,?,?,?,?,?)", flow.StateHash, flow.BrowserHash, flow.Verifier, flow.Nonce, flow.Intent, flow.NextURL, flow.SessionHash, flow.ExpiresAt); err != nil {
		return err
	}
	return tx.Commit()
}

// FinishGoogleLogin finds or creates an account by subject. The main sign-in
// also checks managed access grants against an authoritative Google mailbox.
func (s *Store) FinishGoogleLogin(ctx context.Context, subject, verifiedEmail, authoritativeEmail, ownerEmail string, managedSignIn bool, sessionHash []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.finishGoogleLogin(ctx, tx, subject, verifiedEmail, authoritativeEmail, ownerEmail, "", "", managedSignIn, sessionHash, now, expires); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) finishGoogleLogin(ctx context.Context, tx *sql.Tx, subject, verifiedEmail, authoritativeEmail, ownerEmail, name, registrationPhone string, managedSignIn bool, sessionHash []byte, now, expires int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return err
	}
	var account int64
	err := tx.QueryRowContext(ctx, "SELECT account_id FROM google_identities WHERE subject=?", subject).Scan(&account)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var managed bool
	if managedSignIn {
		account, managed, err = s.finishAccessGoogle(ctx, tx, account, subject, authoritativeEmail, ownerEmail, now)
		if err != nil {
			return err
		}
	}
	if account == 0 && verifiedEmail != "" {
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
		if name == "" {
			return ErrCustomerNameRequired
		}
		if registrationPhone == "" {
			return ErrRegistrationPhoneRequired
		}
		newAccount, err := tx.ExecContext(ctx, "INSERT INTO accounts(customer_name) VALUES(?)", name)
		if err != nil {
			return err
		}
		account, err = newAccount.LastInsertId()
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO registration_contacts(account_id,whatsapp) VALUES(?,?)", account, registrationPhone); err != nil {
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
	return nil
}

func (s *Store) StartGoogleRegistration(ctx context.Context, ticket []byte, subject, verifiedEmail, next string, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM google_customer_registrations WHERE expires_at<=?", now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO google_customer_registrations VALUES(?,?,?,?,?)", ticket, subject, verifiedEmail, next, expires); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) CompleteGoogleRegistration(ctx context.Context, ticket, session []byte, name, registrationPhone string, now, expires int64) (string, error) {
	if name = CustomerName(name); name == "" {
		return "", ErrCustomerNameRequired
	}
	if registrationPhone == "" {
		return "", ErrRegistrationPhoneRequired
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var subject, verifiedEmail, next string
	err = tx.QueryRowContext(ctx, `DELETE FROM google_customer_registrations WHERE token_hash=? AND expires_at>?
		RETURNING subject,verified_email,next_url`, ticket, now).Scan(&subject, &verifiedEmail, &next)
	if err != nil {
		return "", err
	}
	if err := s.finishGoogleLogin(ctx, tx, subject, verifiedEmail, "", "", name, registrationPhone, false, session, now, expires); err != nil {
		return next, err
	}
	return next, tx.Commit()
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
