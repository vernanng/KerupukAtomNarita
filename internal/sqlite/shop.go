package sqlite

import (
	"context"
	"database/sql"
	"sync/atomic"

	"example.com/go-web-app/db"
	"github.com/ncruces/go-sqlite3"
	"github.com/ncruces/go-sqlite3/driver"
)

type Store struct {
	*sql.DB
	adminEmail string
}

func Open(path string) (*Store, error) {
	return OpenStorefront(path, "")
}

func OpenStorefront(path, adminEmail string) (*Store, error) {
	// Migrations rebuild tables referenced by the connection-local access views.
	var migrated atomic.Bool
	store, err := openExisting(path, adminEmail, &migrated)
	if err != nil {
		return nil, err
	}
	if err := db.Migrate(store.DB); err != nil {
		store.Close()
		return nil, err
	}
	if adminEmail != "" {
		migrated.Store(true)
		if _, err := store.Exec(exclusiveAdminViews); err != nil {
			store.Close()
			return nil, err
		}
	}
	return store, nil
}

// OpenExisting opens without running migrations. Use SQLite mode=rw for tools
// that should only operate on an explicitly selected, existing database.
func OpenExisting(path string) (*Store, error) {
	return openExisting(path, "", nil)
}

func openExisting(path, adminEmail string, migrated *atomic.Bool) (*Store, error) {
	var init func(*sqlite3.Conn) error
	if adminEmail != "" {
		init = func(conn *sqlite3.Conn) error {
			if err := conn.CreateFunction("narita_admin_email", 0, sqlite3.DETERMINISTIC, func(ctx sqlite3.Context, _ ...sqlite3.Value) {
				ctx.ResultText(adminEmail)
			}); err != nil {
				return err
			}
			if migrated.Load() {
				return conn.Exec(exclusiveAdminViews)
			}
			return nil
		}
	}
	conn, err := driver.Open(path, init)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)
	return &Store{DB: conn, adminEmail: adminEmail}, nil
}

func (s *Store) AdminEmail() string { return s.adminEmail }

func (s *Store) EngineVersion() (string, error) {
	var version string
	err := s.QueryRow("SELECT sqlite_version()").Scan(&version)
	return version, err
}

// Scope the existing authorization views to this server connection. SQLite
// resolves TEMP views first, including inside Bon and Buku write transactions.
// The driver reinstalls them on reconnect and the database keeps its grants.
const exclusiveAdminViews = `
CREATE TEMP VIEW IF NOT EXISTS effective_owner_access AS
SELECT email, subject, account_id, password_enrolled, 0 AS exclusive
FROM main.owner_access WHERE email=narita_admin_email()
UNION ALL
SELECT email, subject, account_id, password_enrolled, 1
FROM main.exclusive_admin_access WHERE email=narita_admin_email()
AND NOT EXISTS (SELECT 1 FROM main.owner_access WHERE email=narita_admin_email());

CREATE TEMP VIEW IF NOT EXISTS account_access_roles AS
SELECT a.id, a.phone, CASE WHEN g.subject IS NOT NULL THEN 'owner' ELSE 'customer' END AS role,
       (a.managed OR o.account_id IS NOT NULL) AS managed
FROM main.account_access_roles a
LEFT JOIN effective_owner_access o ON o.account_id=a.id
LEFT JOIN main.google_identities g ON g.account_id=o.account_id AND g.subject=o.subject;

CREATE TEMP VIEW IF NOT EXISTS managed_owner_sessions AS
SELECT s.token_hash, s.account_id, s.expires_at, m.google_verified_at
FROM main.sessions s
JOIN effective_owner_access o ON o.account_id=s.account_id
JOIN main.google_identities g ON g.account_id=o.account_id AND g.subject=o.subject
JOIN main.managed_access_sessions m ON m.token_hash=s.token_hash;
`

type Shop struct {
	Name, Street, Area, PlusCode, MapsURL string
}

func (s *Store) Shop(ctx context.Context) (Shop, error) {
	var shop Shop
	err := s.QueryRowContext(ctx, "SELECT name, street, area, plus_code, maps_url FROM shop WHERE id = 1").
		Scan(&shop.Name, &shop.Street, &shop.Area, &shop.PlusCode, &shop.MapsURL)
	return shop, err
}
