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
	if _, err := conn.Exec(db.Schema + "\n" + db.Orders); err != nil {
		conn.Close()
		return nil, err
	}
	return &Store{conn}, nil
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
