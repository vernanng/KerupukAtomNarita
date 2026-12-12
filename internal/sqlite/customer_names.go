package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrCustomerNameRequired      = errors.New("customer name is required")
	ErrRegistrationPhoneRequired = errors.New("registration phone is required")
)

// CustomerName validates and trims a self-reported name. It never identifies
// an account or grants access to one.
func CustomerName(raw string) string {
	name := strings.TrimSpace(raw)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 100 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return ""
	}
	return name
}

func (s *Store) CompleteCustomerName(ctx context.Context, session []byte, now int64, name string) error {
	if name = CustomerName(name); name == "" {
		return ErrCustomerNameRequired
	}
	result, err := s.ExecContext(ctx, `UPDATE accounts SET customer_name=?
		WHERE customer_name='' AND id=(SELECT a.id FROM sessions s
			JOIN account_access_roles a ON a.id=s.account_id AND a.role='customer'
			WHERE s.token_hash=? AND s.expires_at>?)`, name, session, now)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrLinkSession
	}
	return err
}

// SessionCustomerProfileStatus reports whether an active non-managed customer
// session still needs a display name or registration WhatsApp contact.
func (s *Store) SessionCustomerProfileStatus(ctx context.Context, session []byte, now int64) (needsName, needsPhone bool, err error) {
	err = s.QueryRowContext(ctx, `SELECT
		r.role='customer' AND NOT r.managed AND a.customer_name='',
		r.role='customer' AND NOT r.managed AND COALESCE(a.phone,'')=''
			AND NOT EXISTS(SELECT 1 FROM registration_contacts c WHERE c.account_id=a.id)
		FROM sessions s
		JOIN account_access_roles r ON r.id=s.account_id
		JOIN accounts a ON a.id=s.account_id
		WHERE s.token_hash=? AND s.expires_at>?`, session, now).Scan(&needsName, &needsPhone)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return needsName, needsPhone, err
}

// CompleteCustomerProfile saves the customer's display name and missing
// registration WhatsApp contact for an active non-managed customer session.
func (s *Store) CompleteCustomerProfile(ctx context.Context, session []byte, now int64, name, registrationPhone string) error {
	if name = CustomerName(name); name == "" {
		return ErrCustomerNameRequired
	}
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	var savedName string
	var hasContact bool
	err = tx.QueryRowContext(ctx, `SELECT a.id, a.customer_name,
		(COALESCE(a.phone,'')<>'' OR EXISTS(SELECT 1 FROM registration_contacts c WHERE c.account_id=a.id))
		FROM sessions s
		JOIN account_access_roles r ON r.id=s.account_id AND r.role='customer' AND NOT r.managed
		JOIN accounts a ON a.id=s.account_id
		WHERE s.token_hash=? AND s.expires_at>?`, session, now).Scan(&account, &savedName, &hasContact)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkSession
	}
	if err != nil {
		return err
	}
	if savedName != "" && hasContact {
		return ErrLinkSession
	}
	if !hasContact && registrationPhone == "" {
		return ErrRegistrationPhoneRequired
	}
	if _, err = tx.ExecContext(ctx, "UPDATE accounts SET customer_name=? WHERE id=?", name, account); err != nil {
		return err
	}
	if !hasContact {
		if _, err = tx.ExecContext(ctx, "INSERT INTO registration_contacts(account_id,whatsapp) VALUES(?,?)", account, registrationPhone); err != nil {
			return err
		}
	}
	return tx.Commit()
}
