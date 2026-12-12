package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var ErrFacebookAccountLinked = errors.New("Facebook account is already linked")

type FacebookLoginFlow struct {
	StateHash, BrowserHash, SessionHash []byte
	Intent, NextURL                     string
	ExpiresAt                           int64
}

// ReplaceFacebookLoginFlow retains the previous flow if saving its replacement fails.
func (s *Store) ReplaceFacebookLoginFlow(ctx context.Context, previousBrowserHash []byte, now int64, flow FacebookLoginFlow) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM facebook_login_flows WHERE expires_at<=? OR browser_hash=?", now, previousBrowserHash); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO facebook_login_flows(state_hash,browser_hash,intent,next_url,session_hash,expires_at) VALUES(?,?,?,?,?,?)",
		flow.StateHash, flow.BrowserHash, flow.Intent, flow.NextURL, flow.SessionHash, flow.ExpiresAt); err != nil {
		return err
	}
	return tx.Commit()
}

// FinishFacebookLogin signs into an existing Facebook-linked customer account
// or reports ErrCustomerNameRequired for a new customer registration.
func (s *Store) FinishFacebookLogin(ctx context.Context, subject, email string, sessionHash []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.finishFacebookLogin(ctx, tx, subject, email, "", "", sessionHash, now, expires); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) finishFacebookLogin(ctx context.Context, tx *sql.Tx, subject, email, name, registrationPhone string, sessionHash []byte, now, expires int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return err
	}
	var account int64
	err := tx.QueryRowContext(ctx, "SELECT account_id FROM facebook_identities WHERE subject=?", subject).Scan(&account)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if account == 0 && email != "" {
		var exists bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM email_credentials WHERE email=?)", email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrEmailInUse
		}
	}
	if account == 0 {
		var pending bool
		if err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_recovery_requests WHERE method='facebook' AND identifier=? AND expires_at>?)", subject, now).Scan(&pending); err != nil {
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
		if _, err = tx.ExecContext(ctx, "INSERT INTO facebook_identities(subject,account_id,linked_at) VALUES(?,?,?)", subject, account, now); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,?)", sessionHash, account, expires)
	return err
}

// StartFacebookRegistration stores a short-lived registration ticket until the
// shopper confirms their customer name.
func (s *Store) StartFacebookRegistration(ctx context.Context, ticket []byte, subject, email, suggestedName, next string, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM facebook_customer_registrations WHERE expires_at<=?", now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO facebook_customer_registrations(token_hash,subject,email,suggested_name,next_url,expires_at) VALUES(?,?,?,?,?,?)",
		ticket, subject, email, CustomerName(suggestedName), next, expires); err != nil {
		return err
	}
	return tx.Commit()
}

// CompleteFacebookRegistration creates the new customer account and session from
// a pending registration ticket once a valid customer name and WhatsApp contact are submitted.
func (s *Store) CompleteFacebookRegistration(ctx context.Context, ticket, session []byte, name, registrationPhone string, now, expires int64) (string, error) {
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
	var subject, email, next string
	err = tx.QueryRowContext(ctx, `DELETE FROM facebook_customer_registrations WHERE token_hash=? AND expires_at>?
		RETURNING subject,email,next_url`, ticket, now).Scan(&subject, &email, &next)
	if err != nil {
		return "", err
	}
	if err := s.finishFacebookLogin(ctx, tx, subject, email, name, registrationPhone, session, now, expires); err != nil {
		return next, err
	}
	return next, tx.Commit()
}

// LinkFacebookAccount attaches a Facebook identity to an active non-managed customer session.
func (s *Store) LinkFacebookAccount(ctx context.Context, subject string, sessionHash []byte, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	err = tx.QueryRowContext(ctx, `UPDATE sessions SET expires_at=expires_at WHERE token_hash=? AND expires_at>?
		AND EXISTS(SELECT 1 FROM account_access_roles WHERE id=sessions.account_id AND role='customer' AND NOT managed) RETURNING account_id`,
		sessionHash, now).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkSession
	}
	if err != nil {
		return err
	}
	var linkedAccount int64
	err = tx.QueryRowContext(ctx, "SELECT account_id FROM facebook_identities WHERE subject=?", subject).Scan(&linkedAccount)
	if err == nil && linkedAccount == account {
		return nil
	}
	if err == nil {
		return ErrFacebookAccountLinked
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err = insertFacebookLink(ctx, tx, subject, account, now, nil); err != nil {
		return err
	}
	return tx.Commit()
}

func insertFacebookLink(ctx context.Context, tx *sql.Tx, subject string, account, now int64, request any) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO facebook_identities(subject,account_id,linked_at,recovery_request_id)
		VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, subject, account, now, request)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrFacebookAccountLinked
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM account_recovery_requests WHERE method='facebook' AND identifier=?", subject)
	return err
}
