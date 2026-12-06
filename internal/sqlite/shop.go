package sqlite

import (
	"context"
	"database/sql"

	"example.com/go-web-app/db"
	_ "github.com/ncruces/go-sqlite3/driver"
)

type Store struct{ *sql.DB }

func Open(path string) (*Store, error) {
	store, err := OpenExisting(path)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(store.DB); err != nil {
		store.Close()
		return nil, err
	}
	return store, nil
}

// OpenExisting opens without running migrations. Use SQLite mode=rw for tools
// that should only operate on an explicitly selected, existing database.
func OpenExisting(path string) (*Store, error) {
	conn, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	return &Store{conn}, nil
}

func (s *Store) EngineVersion() (string, error) {
	var version string
	err := s.QueryRow("SELECT sqlite_version()").Scan(&version)
	return version, err
}

type Shop struct {
	Name, Street, Area, PlusCode, MapsURL string
}

func (s *Store) Shop(ctx context.Context) (Shop, error) {
	var shop Shop
	err := s.QueryRowContext(ctx, "SELECT name, street, area, plus_code, maps_url FROM shop WHERE id = 1").
		Scan(&shop.Name, &shop.Street, &shop.Area, &shop.PlusCode, &shop.MapsURL)
	return shop, err
}
