//go:build unix

package main

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestNewStateFilesArePrivate(t *testing.T) {
	dir := os.Getenv("NARITA_TEST_STATE_DIRECTORY")
	if dir == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestNewStateFilesArePrivate$")
		cmd.Env = append(os.Environ(), "NARITA_TEST_STATE_DIRECTORY="+t.TempDir())
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("test under a separate process umask: %v\n%s", err, output)
		}
		return
	}

	syscall.Umask(0o022)
	legacy := filepath.Join(dir, "legacy.db")
	old, err := sqlite.OpenStorefront(legacy, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := old.Exec("CREATE TABLE permission_probe (value TEXT); INSERT INTO permission_probe VALUES ('existing')"); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}
	protectNewStateFiles()

	checkMode := func(path string, want os.FileMode) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %04o, want %04o", filepath.Base(path), got, want)
		}
	}
	plain := filepath.Join(dir, "plain.db")
	wal := filepath.Join(dir, "wal.db")
	dsn := url.URL{Scheme: "file", Path: wal, RawQuery: "_pragma=journal_mode(WAL)"}
	for _, path := range []string{legacy, plain, dsn.String(), ":memory:"} {
		store, err := sqlite.OpenStorefront(path, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { store.Close() })
	}
	checkMode(legacy, 0o644)
	checkMode(plain, 0o600)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		checkMode(wal+suffix, 0o600)
	}
	readOnly := url.URL{Scheme: "file", Path: legacy, RawQuery: "mode=ro"}
	store, err := sqlite.OpenExisting(readOnly.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	var value string
	if err := store.QueryRow("SELECT value FROM permission_probe").Scan(&value); err != nil || value != "existing" {
		t.Fatalf("existing record = %q, %v", value, err)
	}
	syscall.Umask(0o122)
	protectNewStateFiles()
	if got := syscall.Umask(0o077); got != 0o177 {
		t.Errorf("stricter inherited creation mask = %04o, want 0177", got)
	}
}
