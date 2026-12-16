package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestSnapshotAndRestore(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	source := filepath.Join(dir, "source ?#.db")
	backup := filepath.Join(dir, "backup.db")
	restore := filepath.Join(dir, "restored.db")
	store, err := sqlite.Open(databaseURI(source, "rwc"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	var mode string
	if err := store.QueryRow("PRAGMA journal_mode=WAL").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("WAL mode = %q, err = %v", mode, err)
	}
	_, err = store.Exec(`BEGIN;
		INSERT INTO accounts(id,customer_name,role) VALUES(101,'Synthetic Recovery','customer'),(102,'Synthetic Owner','owner');
		UPDATE online_stock SET kg=8 WHERE variant='bulat';
		INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key)
			VALUES(10,101,'pickup','',160000,0,160000,2,1000,2000,'test-order');
		INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES(10,'bulat',2,80000);
		INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total)
			VALUES(11,101,'test-bon','counter','requested',3,240000);
		INSERT INTO bon_lines VALUES(11,'panjang',3,80000);
		INSERT INTO bon_pickup_approvals(pickup_id,owner_id) VALUES(11,102);
		UPDATE bon_pickups SET state='reserved',approved_by=102 WHERE id=11;
		UPDATE bon_pickups SET state='collected' WHERE id=11;
		INSERT INTO bon_receipts(id,pickup_id,amount,channel,reference,staff_id) VALUES(12,11,80000,'cash','test-installment',102);
		INSERT INTO buku_documents(id,day,reference,source,amount,origin,origin_reference,origin_source,submitted_by)
			VALUES(13,'2026-12-08','test-ledger','synthetic',40000,'document','','',101);
		INSERT INTO buku_journals(id,document_id,day,note,actor_id) VALUES(14,13,'2026-12-08','test stock cost',101);
		INSERT INTO buku_journal_lines(journal_id,line,account,side,amount)
			VALUES(14,1,'finished_goods','D',40000),(14,2,'raw_oil','K',40000);
		COMMIT;`)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(source + "-wal"); err != nil || info.Size() <= 32 {
		t.Fatalf("expected committed WAL frames, got %v, %v", info, err)
	}
	tx, err := store.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec("UPDATE online_stock SET kg=1 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	if err := snapshot(ctx, source, backup); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := snapshot(ctx, source, backup); !errors.Is(err, os.ErrExist) {
		t.Fatalf("overwrite returned %v", err)
	}
	if err := snapshot(ctx, backup, restore); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{backup, restore} {
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
			t.Fatalf("expected mode 0600, got %v, %v", info, err)
		}
		if _, err := os.Stat(path + "-wal"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("snapshot requires WAL: %v", err)
		}
	}
	restored, err := sqlite.Open(databaseURI(restore, "rw"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT kg FROM online_stock WHERE variant='bulat'", 8},
		{"SELECT total FROM orders WHERE id=10", 160000},
		{"SELECT total - (SELECT SUM(amount) FROM bon_receipts WHERE pickup_id=11) FROM bon_pickups WHERE id=11", 160000},
		{"SELECT SUM(amount) FROM buku_journal_lines WHERE journal_id=14 AND side='D'", 40000},
		{"SELECT SUM(amount) FROM buku_journal_lines WHERE journal_id=14 AND side='K'", 40000},
	} {
		var got int
		if err := restored.QueryRow(check.query).Scan(&got); err != nil || got != check.want {
			t.Fatalf("%s: got %d, want %d, err = %v", check.query, got, check.want, err)
		}
	}
}

func TestSnapshotRejectsInvalidInput(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.db")
	backup := filepath.Join(dir, "backup.db")
	if err := snapshot(t.Context(), source, backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing source returned %v", err)
	}
	store, err := sqlite.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := snapshot(ctx, source, backup); err == nil {
		t.Fatal("cancelled snapshot succeeded")
	}
	if err := snapshot(t.Context(), source, filepath.Join(dir, "missing", "backup.db")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing destination directory returned %v", err)
	}
	_, err = store.Exec(`PRAGMA foreign_keys=OFF;
		INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(x'1234',999,2000000000)`)
	if err != nil {
		t.Fatal(err)
	}
	if err := snapshot(t.Context(), source, backup); err == nil {
		t.Fatal("snapshot with broken references succeeded")
	}
	if _, err := os.Stat(backup); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("published an invalid snapshot: %v", err)
	}
	staging, err := filepath.Glob(filepath.Join(dir, ".narita-snapshot-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("snapshot staging directories = %v, err = %v", staging, err)
	}
}
