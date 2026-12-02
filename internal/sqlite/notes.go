package sqlite

import (
	"context"
	"database/sql"

	"example.com/go-web-app/db"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

type Store struct{ *sql.DB }

func Open(path string) (*Store, error) {
	conn, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	if _, err := conn.Exec(db.Schema); err != nil {
		conn.Close()
		return nil, err
	}
	return &Store{conn}, nil
}

func (s *Store) Add(ctx context.Context, body string) error {
	_, err := s.ExecContext(ctx, "INSERT INTO notes(body) VALUES (?)", body)
	return err
}

func (s *Store) List(ctx context.Context) ([]string, error) {
	rows, err := s.QueryContext(ctx, "SELECT body FROM notes ORDER BY id DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var notes []string
	for rows.Next() {
		var body string
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		notes = append(notes, body)
	}
	return notes, rows.Err()
}
