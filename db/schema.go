package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"strings"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Migrate applies embedded migrations in filename order. Older deployments used
// only 002_shop.sql, which can safely run again on an existing shop.
func Migrate(db *sql.DB) (err error) {
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// SQLite requires foreign keys to be disabled outside the transaction when
	// rebuilding a referenced table. Check all references before committing.
	var foreignKeys bool
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		return err
	}
	if foreignKeys {
		if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
			return err
		}
		defer func() {
			_, restoreErr := conn.ExecContext(ctx, "PRAGMA foreign_keys=ON")
			if err == nil {
				err = restoreErr
			}
		}()
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("CREATE TABLE IF NOT EXISTS schema_migrations (name TEXT PRIMARY KEY)"); err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if name == "001_notes.sql" {
			continue
		} // The retired notes app used a separate schema.
		// Skip applied rows before attempting the insert. The startup guard
		// in migration 021 rejects the write attempted by earlier binaries.
		res, err := tx.Exec(`INSERT INTO schema_migrations(name)
			SELECT ?1 WHERE NOT EXISTS (SELECT 1 FROM schema_migrations WHERE name=?1)`, name)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		script, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(script)); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		switch name {
		case "030_payment_holds.sql":
			if err := importPaymentHolds(tx); err != nil {
				return fmt.Errorf("importing historical payment holds: %w", err)
			}
		case "012_account_sign_in.sql", "020_panjang_product_key.sql", "022_doku_sandbox.sql", "025_guest_checkout.sql", "029_regional_checkout.sql", "034_facebook_sign_in.sql", "035_whatsapp_api.sql", "036_google_analytics_attribution.sql", "037_meta_capi.sql", "038_kantor_pos_shipping.sql", "039_whatsapp_inbox.sql", "040_500g_variant.sql", "041_ios_accounts.sql", "042_whatsapp_inbox_tools.sql":
			var table string
			err := tx.QueryRow("SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&table)
			switch {
			case err == nil:
				return fmt.Errorf("migration %s: invalid foreign key in %s", name, table)
			case err != sql.ErrNoRows:
				return fmt.Errorf("migration %s: checking foreign keys: %w", name, err)
			}
		}
	}
	return tx.Commit()
}

// The retired order provider used its migration 007 filename stem as the
// prefix for its attempts table. Only older installations have this migration.
func importPaymentHolds(tx *sql.Tx) error {
	var migration string
	err := tx.QueryRow("SELECT name FROM schema_migrations WHERE name GLOB '007_*.sql'").Scan(&migration)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if err == nil {
		table := strings.TrimSuffix(strings.TrimPrefix(migration, "007_"), ".sql") + "_attempts"
		identifier := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
		if _, err := tx.Exec("INSERT INTO order_payment_holds SELECT order_id FROM " + identifier + " WHERE payment_id IS NULL"); err != nil {
			return err
		}
	}
	var hasInstallments bool
	if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE type='table' AND name='bon_payment_attempts')").Scan(&hasInstallments); err != nil {
		return err
	}
	if hasInstallments {
		_, err := tx.Exec("INSERT INTO bon_payment_holds SELECT pickup_id,amount FROM bon_payment_attempts WHERE state IN ('creating','open')")
		return err
	}
	return nil
}
