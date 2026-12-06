package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrAccessConflict = errors.New("privileged sign-in needs an independently verified account")
	ErrAccessDenied   = errors.New("owner session or staff entry unavailable")
)

// finishAccessGoogle runs inside the sign-in transaction. A fresh authoritative
// assertion can claim a pending role. A linked subject remains the account key.
func (s *Store) finishAccessGoogle(ctx context.Context, tx *sql.Tx, account int64, subject, verifiedEmail, ownerEmail string, now int64) (int64, bool, error) {
	var ownerAccount, staffAccount, inviteID int64
	var pinnedEmail, pinnedSubject, staffEmail, staffSubject string
	if s.adminEmail != "" {
		if verifiedEmail != s.adminEmail {
			return account, false, nil
		}
		ownerEmail = s.adminEmail
	}
	err := tx.QueryRowContext(ctx, "SELECT account_id,email,subject FROM effective_owner_access").
		Scan(&ownerAccount, &pinnedEmail, &pinnedSubject)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	wantOwner := ownerEmail != "" && verifiedEmail == ownerEmail
	if ownerAccount != 0 && (wantOwner || ownerAccount == account) {
		if wantOwner && pinnedEmail == verifiedEmail && pinnedSubject == subject && ownerAccount == account {
			return account, true, nil
		}
		return ordinaryAccess(account)
	}

	if s.adminEmail == "" {
		err = tx.QueryRowContext(ctx, `SELECT id,email,COALESCE(subject,''),COALESCE(account_id,0) FROM staff_access
			WHERE email=NULLIF(?,'') OR account_id=NULLIF(?,0)
			ORDER BY (account_id IS NOT NULL) DESC LIMIT 1`, verifiedEmail, account).
			Scan(&inviteID, &staffEmail, &staffSubject, &staffAccount)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
	}
	if staffAccount != 0 {
		if !wantOwner && staffAccount == account && staffEmail == verifiedEmail && staffSubject == subject {
			return account, true, nil
		}
		return ordinaryAccess(account)
	}
	if !wantOwner && inviteID == 0 {
		return account, false, nil
	}

	if account == 0 {
		result, err := tx.ExecContext(ctx, "INSERT INTO accounts DEFAULT VALUES")
		if err != nil {
			return 0, false, err
		}
		account, err = result.LastInsertId()
		if err != nil {
			return 0, false, err
		}
		if err := insertGoogleLink(ctx, tx, subject, account, now, nil); err != nil {
			return 0, false, err
		}
	} else {
		var clean bool
		err := tx.QueryRowContext(ctx, `SELECT phone IS NULL AND role='customer' AND NOT EXISTS(
			SELECT 1 FROM email_credentials WHERE account_id=accounts.id)
			FROM accounts WHERE id=?`, account).Scan(&clean)
		if err != nil {
			return 0, false, err
		}
		if !clean {
			return ordinaryAccess(account)
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=?", account); err != nil {
		return 0, false, err
	}
	if wantOwner && s.adminEmail != "" {
		_, err = tx.ExecContext(ctx, "INSERT INTO exclusive_admin_access(email,subject,account_id) VALUES(?,?,?)", verifiedEmail, subject, account)
	} else if wantOwner {
		_, err = tx.ExecContext(ctx, "INSERT INTO owner_access(id,email,subject,account_id) VALUES(1,?,?,?)", verifiedEmail, subject, account)
	} else {
		// A newly verified grant starts with the ordinary staff permissions.
		if _, err := tx.ExecContext(ctx, "DELETE FROM moro_delivery_delegates WHERE account_id=?", account); err != nil {
			return 0, false, err
		}
		_, err = tx.ExecContext(ctx, "UPDATE staff_access SET subject=?,account_id=? WHERE id=?", subject, account, inviteID)
	}
	return account, err == nil, err
}

// Keep an existing subject's ordinary sign-in available during a collision.
// An unlinked subject cannot displace the account that already holds a grant.
func ordinaryAccess(account int64) (int64, bool, error) {
	if account != 0 {
		return account, false, nil
	}
	return 0, false, ErrAccessConflict
}

// OwnerAccess reports whether the current session can administer access and
// whether its Google verification is recent enough to enroll a password.
func (s *Store) OwnerAccess(ctx context.Context, session []byte, now, verifiedSince int64) (admin, enroll bool, err error) {
	err = s.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM managed_owner_sessions
			WHERE token_hash=? AND expires_at>?),
		EXISTS(SELECT 1 FROM managed_owner_sessions
			WHERE token_hash=? AND expires_at>? AND google_verified_at>=?)`,
		session, now, session, now, verifiedSince).Scan(&admin, &enroll)
	return
}

func (s *Store) SetOwnerPassword(ctx context.Context, session, digest []byte, now, verifiedSince int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	var email string
	var enrolled, exclusive bool
	err = tx.QueryRowContext(ctx, `SELECT account_id,email,password_enrolled,exclusive FROM effective_owner_access
		WHERE account_id=(SELECT account_id FROM managed_owner_sessions
		WHERE token_hash=? AND expires_at>? AND google_verified_at>=?)`,
		session, now, verifiedSince).Scan(&account, &email, &enrolled, &exclusive)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccessDenied
	}
	if err != nil {
		return err
	}
	if enrolled {
		var result sql.Result
		result, err = tx.ExecContext(ctx, "UPDATE email_credentials SET password_hash=? WHERE account_id=? AND email=?", digest, account, email)
		if err == nil {
			var changed int64
			changed, err = result.RowsAffected()
			if err == nil && changed != 1 {
				return ErrEmailInUse
			}
		}
	} else {
		err = insertEmailCredential(ctx, tx, email, digest, account, nil, true)
	}
	if err != nil {
		return err
	}
	query := "UPDATE owner_access SET password_enrolled=1 WHERE account_id=?"
	if exclusive {
		query = "UPDATE exclusive_admin_access SET password_enrolled=1 WHERE account_id=?"
	}
	if _, err := tx.ExecContext(ctx, query, account); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM account_recovery_requests WHERE method='email' AND identifier=?", email); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=? AND token_hash<>?", account, session); err != nil {
		return err
	}
	return tx.Commit()
}

type StaffAccess struct {
	ID      int64
	Email   string
	Active  bool
	Legacy  bool
	Account int64
}

func (s *Store) ListStaffAccess(ctx context.Context, session []byte, now int64) ([]StaffAccess, error) {
	rows, err := s.QueryContext(ctx, `SELECT id,email,account_id IS NOT NULL,0,COALESCE(account_id,0) FROM staff_access
		WHERE EXISTS(SELECT 1 FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?)
		UNION ALL
		SELECT a.id,COALESCE(e.email,''),1,1,a.id FROM accounts a LEFT JOIN email_credentials e ON e.account_id=a.id
		WHERE a.role='staff' AND EXISTS(SELECT 1 FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?)
		ORDER BY 4,3 DESC,2,1`, session, now, session, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []StaffAccess
	for rows.Next() {
		var entry StaffAccess
		if err := rows.Scan(&entry.ID, &entry.Email, &entry.Active, &entry.Legacy, &entry.Account); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

func (s *Store) InviteStaff(ctx context.Context, session []byte, email, ownerEmail string, now int64) error {
	result, err := s.ExecContext(ctx, `INSERT INTO staff_access(email)
		SELECT ? WHERE ?<>? AND NOT EXISTS(SELECT 1 FROM owner_access WHERE email=?)
		AND EXISTS(SELECT 1 FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?)
		ON CONFLICT(email) DO NOTHING`, email, email, ownerEmail, email, session, now)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrAccessDenied
	}
	return err
}

func (s *Store) RevokeStaff(ctx context.Context, session []byte, id int64, legacy bool, now int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	if legacy {
		err = tx.QueryRowContext(ctx, `UPDATE accounts SET role='customer' WHERE id=? AND role='staff'
			AND NOT EXISTS(SELECT 1 FROM owner_access WHERE account_id=accounts.id)
			AND EXISTS(SELECT 1 FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?)
			RETURNING id`, id, session, now).Scan(&account)
	} else {
		err = tx.QueryRowContext(ctx, `DELETE FROM staff_access WHERE id=?
			AND EXISTS(SELECT 1 FROM managed_owner_sessions WHERE token_hash=? AND expires_at>?)
			RETURNING COALESCE(account_id,0)`, id, session, now).Scan(&account)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccessDenied
	}
	if err != nil {
		return err
	}
	if account != 0 {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE account_id=?", account); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM moro_delivery_delegates WHERE account_id=?", account); err != nil {
			return err
		}
	}
	return tx.Commit()
}
