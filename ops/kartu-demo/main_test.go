package main

import (
	"path/filepath"
	"testing"

	"example.com/go-web-app/internal/sqlite"
)

func TestWalkthroughFigures(t *testing.T) {
	db, err := sqlite.Open(filepath.Join(t.TempDir(), "sample.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(seed); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		query string
		want  int
	}{
		{"SELECT count(*) FROM online_stock WHERE kg=1000000", 4},
		{"SELECT counted-opening-(SELECT sum(CASE kind WHEN 'sale' THEN amount ELSE -amount END) FROM buku_cash_movements) FROM buku_cash_closes", -5000},
		{"SELECT count(*) FROM buku_journal_lines WHERE amount=80000 AND ((account='raw_oil' AND side='D') OR (account='cash' AND side='K'))", 2},
		{"SELECT sum(CASE side WHEN 'D' THEN amount ELSE -amount END) FROM buku_journal_lines WHERE account='raw_oil'", 40000},
		{"SELECT count(*) FROM buku_journal_lines WHERE journal_id=2 AND account='finished_goods' AND side='D' AND amount=40000", 1},
		{"SELECT count(*) FROM buku_journal_lines WHERE journal_id=2", 2},
		{"SELECT (ingredients+oil+packaging+labour+other)*1000/saleable_grams FROM buku_batches", 40000},
	} {
		var got int
		if err := db.QueryRow(check.query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != check.want {
			t.Errorf("%s: got %d, want %d", check.query, got, check.want)
		}
	}
}
