package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"example.com/go-web-app/internal/sqlite"
	"github.com/ncruces/go-sqlite3"
)

func main() {
	source := flag.String("db", "", "existing Narita SQLite file")
	destination := flag.String("out", "", "new snapshot or restore file")
	flag.Parse()
	if *source == "" || *destination == "" || flag.NArg() != 0 {
		log.Fatal("provide -db and -out")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := snapshot(ctx, *source, *destination); err != nil {
		log.Fatal(err)
	}
	fmt.Println("Verified SQLite snapshot written.")
}

func snapshot(ctx context.Context, source, destination string) error {
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("source must be an existing regular SQLite file")
	}
	destination, err = filepath.Abs(destination)
	if err != nil {
		return err
	}
	directory, err := os.Open(filepath.Dir(destination))
	if err != nil {
		return err
	}
	defer directory.Close()
	if _, err := os.Lstat(destination); !errors.Is(err, os.ErrNotExist) {
		if err == nil {
			return os.ErrExist
		}
		return err
	}
	staging, err := os.MkdirTemp(directory.Name(), ".narita-snapshot-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	copyPath := filepath.Join(staging, "snapshot.db")
	file, err := os.OpenFile(copyPath, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if err := copyDatabase(ctx, source, copyPath); err != nil {
		return fmt.Errorf("copy SQLite snapshot: %w", err)
	}
	if err := verifyDatabase(ctx, copyPath); err != nil {
		return fmt.Errorf("verify SQLite snapshot: %w", err)
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// Linking publishes the verified file atomically without replacing an existing path.
	if err := os.Link(copyPath, destination); err != nil {
		return err
	}
	return directory.Sync()
}

func copyDatabase(ctx context.Context, source, destination string) error {
	conn, err := sqlite3.OpenFlags(databaseURI(source, "ro"), sqlite3.OPEN_READONLY|sqlite3.OPEN_URI)
	if err != nil {
		return err
	}
	defer conn.Close()
	conn.SetInterrupt(ctx)
	return conn.Backup("main", databaseURI(destination, "rw"))
}

func verifyDatabase(ctx context.Context, path string) error {
	store, err := sqlite.OpenExisting(databaseURI(path, "rw"))
	if err != nil {
		return err
	}
	defer store.Close()
	// A standalone snapshot must stay usable after its staging directory is removed.
	var mode string
	if err := store.QueryRowContext(ctx, "PRAGMA journal_mode=DELETE").Scan(&mode); err != nil {
		return err
	}
	if mode != "delete" {
		return fmt.Errorf("unexpected journal mode %q", mode)
	}
	var result string
	if err := store.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return errors.New("SQLite integrity check failed")
	}
	var table string
	err = store.QueryRowContext(ctx, "SELECT `table` FROM pragma_foreign_key_check LIMIT 1").Scan(&table)
	if err != sql.ErrNoRows {
		if err == nil {
			return fmt.Errorf("foreign key check failed in %s", table)
		}
		return err
	}
	return store.QueryRowContext(ctx, "SELECT name FROM shop WHERE id = 1").Scan(&result)
}

func databaseURI(path, mode string) string {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=" + mode}
	return uri.String()
}
