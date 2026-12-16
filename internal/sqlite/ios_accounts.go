package sqlite

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrIOSIdentityConflict  = errors.New("Apple identity is unavailable")
	ErrIOSAccountProtected  = errors.New("account is protected")
	ErrIOSAccountOpenOrders = errors.New("account has active orders")
	ErrIOSConsentConflict   = errors.New("WhatsApp consent belongs to another account")
)

type IOSAppleIdentity struct {
	Subject, Email, SuggestedName string
	PrivateEmail                  bool
	EncryptedRefreshToken         []byte
}

func iosCustomer(ctx context.Context, tx *sql.Tx, session []byte, now int64) (int64, error) {
	var id int64
	var managed bool
	var role string
	err := tx.QueryRowContext(ctx, `SELECT a.id,a.role,a.managed FROM sessions s
		JOIN account_access_roles a ON a.id=s.account_id
		WHERE s.token_hash=? AND s.expires_at>?`, session, now).Scan(&id, &role, &managed)
	if err != nil {
		return 0, err
	}
	if managed || role != "customer" {
		return 0, ErrIOSAccountProtected
	}
	return id, nil
}

func (s *Store) UpdateIOSProfile(ctx context.Context, session []byte, now int64, name, phone *string) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	account, err := iosCustomer(ctx, tx, session, now)
	if err != nil {
		return err
	}
	if name != nil {
		if _, err = tx.ExecContext(ctx, "UPDATE accounts SET customer_name=? WHERE id=?", *name, account); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE whatsapp_marketing_consents SET customer_name=? WHERE account_id=?", *name, account); err != nil {
			return err
		}
	}
	if phone != nil {
		// A subscription applies only to the number that was supplied when opting in.
		if _, err := tx.ExecContext(ctx, `UPDATE whatsapp_marketing_consents
			SET opted_in=0,source='account',updated_at=unixepoch()
			WHERE account_id=? AND phone<>ltrim(?,'+') AND opted_in`, account, *phone); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO registration_contacts(account_id,whatsapp) VALUES(?,?)
			ON CONFLICT(account_id) DO UPDATE SET whatsapp=excluded.whatsapp`, account, *phone); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) UpdateIOSConsent(ctx context.Context, session []byte, now int64, optedIn bool) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	account, err := iosCustomer(ctx, tx, session, now)
	if err != nil {
		return err
	}
	var phone, name string
	err = tx.QueryRowContext(ctx, `SELECT a.customer_name,
		ltrim(COALESCE(NULLIF(c.whatsapp,''),NULLIF(a.phone,''),''),'+')
		FROM accounts a LEFT JOIN registration_contacts c ON c.account_id=a.id WHERE a.id=?`, account).Scan(&name, &phone)
	if err != nil {
		return err
	}
	if phone == "" {
		return ErrRegistrationPhoneRequired
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO whatsapp_marketing_consents(phone,account_id,customer_name,opted_in,source)
		VALUES(?,?,?,?,'account')
		ON CONFLICT(phone) DO UPDATE SET account_id=excluded.account_id,customer_name=excluded.customer_name,
			opted_in=excluded.opted_in,source='account',updated_at=unixepoch()
		WHERE whatsapp_marketing_consents.account_id IS NULL
			OR whatsapp_marketing_consents.account_id=excluded.account_id`, phone, account, name, optedIn)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrIOSConsentConflict
	}
	return tx.Commit()
}

func appleRegistrationAllowed(ctx context.Context, tx *sql.Tx, identity IOSAppleIdentity, now int64) error {
	var conflict, recovery bool
	err := tx.QueryRowContext(ctx, `SELECT
		EXISTS(SELECT 1 FROM email_credentials WHERE email=NULLIF(?,'')) OR
		EXISTS(SELECT 1 FROM effective_owner_access WHERE email=NULLIF(?,'')),
		EXISTS(SELECT 1 FROM account_recovery_requests WHERE method='apple' AND identifier=? AND expires_at>?)`,
		identity.Email, identity.Email, identity.Subject, now).Scan(&conflict, &recovery)
	if err != nil {
		return err
	}
	if conflict {
		return ErrEmailInUse
	}
	if recovery {
		return ErrAccountRecoveryDenied
	}
	return nil
}

// StartIOSAppleSession issues either a session or a short-lived registration ticket.
func (s *Store) StartIOSAppleSession(ctx context.Context, identity IOSAppleIdentity, digest []byte, now, sessionExpires, ticketExpires int64) (bool, string, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return false, "", err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM apple_customer_registrations WHERE expires_at<=?", now); err != nil {
		return false, "", err
	}
	var account int64
	err = tx.QueryRowContext(ctx, `UPDATE apple_identities SET email=COALESCE(NULLIF(?,''),email),
		is_private_email=CASE WHEN ?='' THEN is_private_email ELSE ? END,encrypted_refresh_token=?
		WHERE subject=? RETURNING account_id`, identity.Email, identity.Email, identity.PrivateEmail,
		identity.EncryptedRefreshToken, identity.Subject).Scan(&account)
	if err == nil {
		if err = insertSession(ctx, tx, digest, account, now, sessionExpires); err != nil {
			return false, "", err
		}
		return false, "", tx.Commit()
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, "", err
	}
	if err = appleRegistrationAllowed(ctx, tx, identity, now); err != nil {
		return false, "", err
	}
	var suggestedName string
	err = tx.QueryRowContext(ctx, `INSERT INTO apple_customer_registrations
		(token_hash,subject,email,is_private_email,suggested_name,encrypted_refresh_token,expires_at)
		VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(subject) DO UPDATE SET token_hash=excluded.token_hash,
			email=COALESCE(NULLIF(excluded.email,''),apple_customer_registrations.email),
			is_private_email=CASE WHEN excluded.email='' THEN apple_customer_registrations.is_private_email ELSE excluded.is_private_email END,
			suggested_name=COALESCE(NULLIF(excluded.suggested_name,''),apple_customer_registrations.suggested_name),
			encrypted_refresh_token=excluded.encrypted_refresh_token,expires_at=excluded.expires_at
		RETURNING suggested_name`, digest, identity.Subject, identity.Email, identity.PrivateEmail, identity.SuggestedName,
		identity.EncryptedRefreshToken, ticketExpires).Scan(&suggestedName)
	if err != nil {
		return false, "", err
	}
	return true, suggestedName, tx.Commit()
}

func (s *Store) CompleteIOSAppleRegistration(ctx context.Context, ticket, session []byte, name, phone string, now, expires int64) error {
	if name = CustomerName(name); name == "" {
		return ErrCustomerNameRequired
	}
	if phone == "" {
		return ErrRegistrationPhoneRequired
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var identity IOSAppleIdentity
	err = tx.QueryRowContext(ctx, `DELETE FROM apple_customer_registrations WHERE token_hash=? AND expires_at>?
		RETURNING subject,email,is_private_email,encrypted_refresh_token`, ticket, now).
		Scan(&identity.Subject, &identity.Email, &identity.PrivateEmail, &identity.EncryptedRefreshToken)
	if err != nil {
		return err
	}
	if err = appleRegistrationAllowed(ctx, tx, identity, now); err != nil {
		return err
	}
	var account int64
	if err = tx.QueryRowContext(ctx, "INSERT INTO accounts(customer_name) VALUES(?) RETURNING id", name).Scan(&account); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO registration_contacts(account_id,whatsapp) VALUES(?,?)", account, phone); err != nil {
		return err
	}
	if err = linkIOSApple(ctx, tx, account, identity, now); err != nil {
		return err
	}
	if err = insertSession(ctx, tx, session, account, now, expires); err != nil {
		return err
	}
	return tx.Commit()
}

func linkIOSApple(ctx context.Context, tx *sql.Tx, account int64, identity IOSAppleIdentity, now int64) error {
	result, err := tx.ExecContext(ctx, `INSERT INTO apple_identities
		(subject,account_id,email,is_private_email,encrypted_refresh_token,linked_at)
		VALUES(?,?,?,?,?,?)
		ON CONFLICT(subject) DO UPDATE SET email=COALESCE(NULLIF(excluded.email,''),apple_identities.email),
			is_private_email=CASE WHEN excluded.email='' THEN apple_identities.is_private_email ELSE excluded.is_private_email END,
			encrypted_refresh_token=excluded.encrypted_refresh_token WHERE apple_identities.account_id=excluded.account_id
		ON CONFLICT(account_id) DO NOTHING`, identity.Subject, account, identity.Email, identity.PrivateEmail, identity.EncryptedRefreshToken, now)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrIOSIdentityConflict
	}
	_, err = tx.ExecContext(ctx, "DELETE FROM apple_customer_registrations WHERE subject=?", identity.Subject)
	return err
}

func (s *Store) LinkIOSAppleIdentity(ctx context.Context, session []byte, identity IOSAppleIdentity, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	account, err := iosCustomer(ctx, tx, session, now)
	if err != nil {
		return err
	}
	if err = linkIOSApple(ctx, tx, account, identity, now); err != nil {
		return err
	}
	return tx.Commit()
}

type IOSDeletion struct {
	Account             int64
	AppleSubject        string
	EncryptedAppleToken []byte
}

func iosDeletion(ctx context.Context, tx *sql.Tx, session []byte, now int64) (IOSDeletion, error) {
	var profile IOSDeletion
	var err error
	if profile.Account, err = iosCustomer(ctx, tx, session, now); err != nil {
		return profile, err
	}
	var openOrders bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM orders o WHERE o.account_id=? AND (
		o.status IN ('pickup_unpaid','late_paid') OR (o.status='pending' AND o.expires_at>?)
		OR (o.status IN ('pending','expired') AND EXISTS(SELECT 1 FROM doku_attempts d WHERE d.order_id=o.id AND d.state='pending'))
		OR (o.status='paid' AND o.payment_method='online'
			AND NOT EXISTS(SELECT 1 FROM order_pickup_collections p WHERE p.order_id=o.id)
			AND NOT EXISTS(SELECT 1 FROM order_alerts f WHERE f.order_id=o.id AND f.kind='dispatched'))))
		OR EXISTS(SELECT 1 FROM bon_balances b WHERE b.account_id=a.id AND b.used_kg>0),
		COALESCE(i.subject,''),i.encrypted_refresh_token
		FROM accounts a LEFT JOIN apple_identities i ON i.account_id=a.id WHERE a.id=?`,
		profile.Account, now, profile.Account).Scan(&openOrders, &profile.AppleSubject, &profile.EncryptedAppleToken)
	if err != nil {
		return profile, err
	}
	if openOrders {
		return profile, ErrIOSAccountOpenOrders
	}
	return profile, nil
}

func (s *Store) PrepareIOSDeletion(ctx context.Context, session []byte, now int64) (IOSDeletion, error) {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return IOSDeletion{}, err
	}
	defer tx.Rollback()
	return iosDeletion(ctx, tx, session, now)
}

func (s *Store) CommitIOSDeletion(ctx context.Context, session []byte, now int64, approved IOSDeletion) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	current, err := iosDeletion(ctx, tx, session, now)
	if err != nil {
		return err
	}
	if current.Account != approved.Account || current.AppleSubject != approved.AppleSubject ||
		!bytes.Equal(current.EncryptedAppleToken, approved.EncryptedAppleToken) {
		return ErrIOSIdentityConflict
	}
	clear := []string{
		"DELETE FROM account_recovery_requests WHERE (method='email' AND identifier IN (SELECT email FROM email_credentials WHERE account_id=?))",
		"DELETE FROM account_recovery_requests WHERE (method='apple' AND identifier IN (SELECT subject FROM apple_identities WHERE account_id=?))",
		"DELETE FROM account_recovery_requests WHERE (method='google' AND identifier IN (SELECT subject FROM google_identities WHERE account_id=?))",
		"DELETE FROM account_recovery_requests WHERE (method='facebook' AND identifier IN (SELECT subject FROM facebook_identities WHERE account_id=?))",
		"DELETE FROM apple_customer_registrations WHERE subject IN (SELECT subject FROM apple_identities WHERE account_id=?)",
		"DELETE FROM google_customer_registrations WHERE subject IN (SELECT subject FROM google_identities WHERE account_id=?)",
		"DELETE FROM facebook_customer_registrations WHERE subject IN (SELECT subject FROM facebook_identities WHERE account_id=?)",
		"DELETE FROM ios_oauth_exchanges WHERE provider='google' AND subject IN (SELECT subject FROM google_identities WHERE account_id=?)",
		"DELETE FROM ios_oauth_exchanges WHERE provider='facebook' AND subject IN (SELECT subject FROM facebook_identities WHERE account_id=?)",
		"DELETE FROM apple_identities WHERE account_id=?",
		"DELETE FROM google_identities WHERE account_id=?",
		"DELETE FROM facebook_identities WHERE account_id=?",
		"DELETE FROM email_credentials WHERE account_id=?",
		"DELETE FROM sessions WHERE account_id=?",
		"DELETE FROM registration_contacts WHERE account_id=?",
		"DELETE FROM whatsapp_marketing_consents WHERE account_id=?",
		"DELETE FROM saved_carts WHERE owner='a'||?",
		"DELETE FROM delivery_quotes WHERE account_id=? AND NOT EXISTS(SELECT 1 FROM orders WHERE request_key=delivery_quotes.id)",
		// Settled invoices and orders still reference the account ID.
		"UPDATE accounts SET phone=NULL,customer_name='' WHERE id=?",
	}
	for _, query := range clear {
		if _, err = tx.ExecContext(ctx, query, approved.Account); err != nil {
			return fmt.Errorf("clear iOS account: %w", err)
		}
	}
	return tx.Commit()
}
