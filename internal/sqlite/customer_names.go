package sqlite

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrCustomerNameRequired = errors.New("customer name is required")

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
