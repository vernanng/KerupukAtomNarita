package httpserver

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

var fixtureSchema struct {
	sync.Once
	data []byte
	err  error
}

// Only share the closed database image. Startup and migration tests open their own stores.
func fixtureStore(t *testing.T) *sqlite.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.sqlite")
	fixtureSchema.Do(func() {
		template := filepath.Join(t.TempDir(), "template.sqlite")
		store, err := sqlite.Open(template)
		if err != nil {
			fixtureSchema.err = err
			return
		}
		if err := store.Close(); err != nil {
			fixtureSchema.err = err
			return
		}
		fixtureSchema.data, fixtureSchema.err = os.ReadFile(template)
	})
	if fixtureSchema.err != nil {
		t.Fatal(fixtureSchema.err)
	}
	if err := os.WriteFile(path, fixtureSchema.data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := sqlite.OpenExisting(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func TestFixtureStoreIsolation(t *testing.T) {
	first := fixtureStore(t)
	if _, err := first.Exec("DROP TABLE online_stock"); err != nil {
		t.Fatal(err)
	}
	second := fixtureStore(t)
	var rows int
	if err := second.QueryRow("SELECT count(*) FROM online_stock").Scan(&rows); err != nil || rows == 0 {
		t.Fatalf("fresh stock fixture: rows=%d err=%v", rows, err)
	}
}
