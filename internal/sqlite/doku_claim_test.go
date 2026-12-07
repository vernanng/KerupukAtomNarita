package sqlite

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

func TestDokuClaimLease(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "claim.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	const now int64 = 1000
	_, err = s.Exec("INSERT INTO accounts(id,phone) VALUES(1,'62811111111'); INSERT INTO orders(id,account_id,method,address,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES(1,1,'pickup','',80000,0,80000,1,1000,1900,'lease')")
	if err != nil {
		t.Fatal(err)
	}
	claim := func(at int64) (DokuAttempt, error) {
		return s.ClaimDokuAttempt(t.Context(), sql.NullInt64{Int64: 1, Valid: true}, nil, 1, 0, false, at)
	}
	first, err := claim(now)
	if err != nil || first.Ref == "" || first.RequestID == "" || first.Minutes != 15 || first.Amount != 80000 {
		t.Fatalf("first claim: %+v, %v", first, err)
	}
	for _, at := range []int64{now, now + 59} {
		if _, err := claim(at); !errors.Is(err, ErrDokuPending) {
			t.Fatalf("claim at %d: %v, want pending", at, err)
		}
	}
	retry, err := claim(now + 60)
	if err != nil || retry != first {
		t.Fatalf("retry: %+v, %v; want %+v", retry, err, first)
	}
	const url = "https://staging.doku.com/checkout-link-v2/fixture"
	if _, err := s.Exec("UPDATE doku_attempts SET checkout_url=? WHERE reference=?", url, first.Ref); err != nil {
		t.Fatal(err)
	}
	saved, err := claim(now + 61)
	first.URL = url
	if err != nil || saved != first {
		t.Fatalf("saved: %+v, %v; want %+v", saved, err, first)
	}
	var count int
	var leasedAt int64
	if err := s.QueryRow("SELECT count(*), max(creating_at) FROM doku_attempts").Scan(&count, &leasedAt); err != nil || count != 1 || leasedAt != now+60 {
		t.Fatalf("attempts=%d lease=%d error=%v", count, leasedAt, err)
	}
}
