package sqlite

import "testing"

func TestEmbeddedEngineVersion(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	version, err := store.EngineVersion()
	if err != nil || version != "3.54.1" {
		t.Fatalf("SELECT sqlite_version() = %q, error %v; want 3.54.1", version, err)
	}
	t.Logf("SELECT sqlite_version() = %s", version)
}
