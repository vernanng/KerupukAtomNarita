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

func TestDokuCheckoutDetailsQueries(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "details.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })

	guestHash := make([]byte, 32)
	guestHash[0] = 0xab
	for _, stmt := range []struct {
		q    string
		args []any
	}{
		{`INSERT INTO accounts(id,phone,role,customer_name) VALUES
			(1,NULL,'customer','Dewi Pelanggan'),
			(2,'62822222222','customer',''),
			(3,NULL,'customer','Sari Tanpa WA'),
			(4,'62844444444','customer','Pemilik')`, nil},
		{`INSERT INTO registration_contacts(account_id,whatsapp) VALUES(1,'+628111111111')`, nil},
		{`INSERT INTO email_credentials(email,account_id,password_hash) VALUES
			('dewi@example.com',1,x'01'),
			('sari@example.com',3,x'02')`, nil},
		{`INSERT INTO orders(id,account_id,guest_browser_hash,guest_name,contact_phone,method,address,shipping_province,subtotal,shipping_fee,total,total_kg,created_at,expires_at,request_key) VALUES
			(1,1,NULL,'','+628111111111','kantor_pos',?,'kepulauan_riau',240000,35000,275000,3,1000,1900,'acct-pos'),
			(2,NULL,?,'Tamu Budi','628555555555','kantor_pos','Jl. Mawar No. 2','jawa_barat',80000,25000,105000,1,1000,1900,'guest-pos'),
			(3,2,NULL,NULL,NULL,'pickup','', '',80000,0,80000,1,1000,1900,'legacy-acct'),
			(4,3,NULL,NULL,'628333333333','pickup','', '',80000,0,80000,1,1000,1900,'sari-old'),
			(5,3,NULL,NULL,'628333333399','pickup','', '',80000,0,80000,1,1000,1900,'sari-new'),
			(6,1,NULL,'','+628111111111','kantor_pos','Jl. Kenanga No. 5','dki_jakarta',180000,87300,267300,2,1000,1900,'acct-mixed-500g')`, []any{"Jl. Melati No. 10\nKec. Lubuk Baja, Kota Batam", guestHash}},
		{`INSERT INTO order_lines(order_id,variant,kg,unit_price) VALUES
			(1,'bulat',2,80000),
			(1,'warna-warna-bulat',1,80000),
			(2,'panjang',1,80000),
			(3,'bulat',1,80000)`, nil},
		{`INSERT INTO order_lines(order_id,variant,kg,unit_price,pack_grams,quantity) VALUES
			(6,'bulat',0,60000,500,1),
			(6,'bulat',1,120000,1000,1)`, nil},
		{`INSERT INTO bon_pickups(id,account_id,request_key,source,state,kg,total) VALUES
			(1,1,'bon-1','counter','requested',2,160000),
			(2,2,'bon-2','counter','requested',1,80000),
			(3,3,'bon-3','counter','requested',1,80000)`, nil},
	} {
		if _, err := s.Exec(stmt.q, stmt.args...); err != nil {
			t.Fatalf("exec %q: %v", stmt.q, err)
		}
	}

	// Account order with registration contact, email, shipping fee, and sorted order lines.
	got1, err := s.DokuOrderDetails(t.Context(), 1)
	if err != nil {
		t.Fatalf("DokuOrderDetails(1): %v", err)
	}
	if got1.AccountID != 1 || got1.Method != "kantor_pos" || got1.ShippingProvince != "kepulauan_riau" ||
		got1.Subtotal != 240000 || got1.ShippingFee != 35000 || got1.Total != 275000 ||
		got1.CustomerName != "Dewi Pelanggan" || got1.ContactPhone != "+628111111111" || got1.Email != "dewi@example.com" {
		t.Fatalf("unexpected order 1 details: %+v", got1)
	}
	if len(got1.Lines) != 2 || got1.Lines[0].Variant != "bulat" || got1.Lines[0].Kg != 2 || got1.Lines[1].Variant != "warna-warna-bulat" || got1.Lines[1].Kg != 1 {
		t.Fatalf("unexpected order 1 lines: %+v", got1.Lines)
	}

	// Guest order with guest_name, contact_phone, and empty email.
	got2, err := s.DokuOrderDetails(t.Context(), 2)
	if err != nil {
		t.Fatalf("DokuOrderDetails(2): %v", err)
	}
	if got2.AccountID != 0 || got2.CustomerName != "Tamu Budi" || got2.ContactPhone != "628555555555" || got2.Email != "" || got2.ShippingProvince != "jawa_barat" {
		t.Fatalf("unexpected order 2 details: %+v", got2)
	}

	// Legacy phone-only account with blank name and no email.
	got3, err := s.DokuOrderDetails(t.Context(), 3)
	if err != nil {
		t.Fatalf("DokuOrderDetails(3): %v", err)
	}
	if got3.AccountID != 2 || got3.CustomerName != "" || got3.ContactPhone != "62822222222" || got3.Email != "" {
		t.Fatalf("unexpected order 3 details: %+v", got3)
	}

	// Bon details: registration_contacts -> accounts.phone -> latest orders.contact_phone.
	bon1, err := s.DokuBonDetails(t.Context(), 1)
	if err != nil || bon1.AccountID != 1 || bon1.CustomerName != "Dewi Pelanggan" || bon1.ContactPhone != "+628111111111" || bon1.Email != "dewi@example.com" {
		t.Fatalf("unexpected bon 1 details: %+v, err=%v", bon1, err)
	}
	bon2, err := s.DokuBonDetails(t.Context(), 2)
	if err != nil || bon2.AccountID != 2 || bon2.CustomerName != "" || bon2.ContactPhone != "62822222222" || bon2.Email != "" {
		t.Fatalf("unexpected bon 2 details: %+v, err=%v", bon2, err)
	}
	bon3, err := s.DokuBonDetails(t.Context(), 3)
	if err != nil || bon3.AccountID != 3 || bon3.CustomerName != "Sari Tanpa WA" || bon3.ContactPhone != "628333333399" || bon3.Email != "sari@example.com" {
		t.Fatalf("unexpected bon 3 details: %+v, err=%v", bon3, err)
	}

	// Missing order or pickup returns sql.ErrNoRows.
	if _, err := s.DokuOrderDetails(t.Context(), 999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows for missing order, got %v", err)
	}
	if _, err := s.DokuBonDetails(t.Context(), 999); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows for missing bon pickup, got %v", err)
	}

	// Mixed 500 g + 1 kg order lines preserve distinct pack_grams, quantity, and unit_price.
	got6, err := s.DokuOrderDetails(t.Context(), 6)
	if err != nil {
		t.Fatalf("DokuOrderDetails(6): %v", err)
	}
	if len(got6.Lines) != 2 ||
		got6.Lines[0] != (DokuOrderLine{Variant: "bulat", Kg: 0, PackGrams: 500, Quantity: 1, UnitPrice: 60000}) ||
		got6.Lines[1] != (DokuOrderLine{Variant: "bulat", Kg: 1, PackGrams: 1000, Quantity: 1, UnitPrice: 120000}) {
		t.Fatalf("unexpected mixed order 6 lines: %+v", got6.Lines)
	}
}
