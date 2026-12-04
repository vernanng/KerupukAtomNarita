package sqlite

import (
	"context"
	"database/sql"
	"errors"
)

var (
	ErrEmailInUse = errors.New("email credential is unavailable")
	ErrEmailLimit = errors.New("email attempt limit reached")
)

// LimitEmailAttempt reserves a slot before expensive password verification.
func (s *Store) LimitEmailAttempt(ctx context.Context, source, email []byte, now, since int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM email_attempts WHERE attempted_at<=?", since); err != nil {
		return err
	}
	var sourceCount, emailCount int
	err = tx.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM email_attempts WHERE source_hash=?),
		(SELECT count(*) FROM email_attempts WHERE email_hash=?)`, source, email).Scan(&sourceCount, &emailCount)
	if err != nil {
		return err
	}
	if sourceCount >= 80 || emailCount >= 8 {
		return ErrEmailLimit
	}
	if _, err = tx.ExecContext(ctx, "INSERT INTO email_attempts VALUES(?,?,?)", source, email, now); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) AddEmailCredential(ctx context.Context, email string, digest, activeSession, newSession []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var account int64
	if activeSession != nil {
		err := tx.QueryRowContext(ctx, "UPDATE sessions SET expires_at=expires_at WHERE token_hash=? AND expires_at>? RETURNING account_id",
			activeSession, now).Scan(&account)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrLinkSession
		}
		if err != nil {
			return err
		}
	} else {
		result, err := tx.ExecContext(ctx, "INSERT INTO accounts DEFAULT VALUES")
		if err != nil {
			return err
		}
		account, err = result.LastInsertId()
		if err != nil {
			return err
		}
	}
	if err = insertEmailCredential(ctx, tx, email, digest, account, nil); err != nil {
		return err
	}
	if newSession != nil {
		if err = insertSession(ctx, tx, newSession, account, now, expires); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertEmailCredential(ctx context.Context, tx *sql.Tx, email string, digest []byte, account int64, request any) error {
	res, err := tx.ExecContext(ctx, `INSERT INTO email_credentials(email,account_id,password_hash,recovery_request_id)
		VALUES(?,?,?,?) ON CONFLICT DO NOTHING`, email, account, digest, request)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrEmailInUse
	}
	return nil
}

func (s *Store) StartEmailSession(ctx context.Context, email string, digest, session []byte, now, expires int64) error {
	tx, err := s.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO sessions(token_hash,account_id,expires_at)
		SELECT ?,account_id,? FROM email_credentials WHERE email=? AND password_hash=?`, session, expires, email, digest)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return sql.ErrNoRows
	}
	if _, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return err
	}
	return tx.Commit()
}

func insertSession(ctx context.Context, tx *sql.Tx, session []byte, account, now, expires int64) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at<=?", now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, "INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,?)", session, account, expires)
	return err
}
