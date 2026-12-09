package buku

import (
	"context"
	"database/sql"
	"fmt"
)

type bonAmounts struct {
	opening, purchases, receipts, closing, current   int64
	unknownOpening, unknownPurchases, unknownClosing bool
}

func (a *bonAmounts) add(b bonAmounts) {
	a.opening += b.opening
	a.purchases += b.purchases
	a.receipts += b.receipts
	a.closing += b.closing
	a.current += b.current
	a.unknownOpening = a.unknownOpening || b.unknownOpening
	a.unknownPurchases = a.unknownPurchases || b.unknownPurchases
	a.unknownClosing = a.unknownClosing || b.unknownClosing
}

func amountOrMissing(amount int64, unknown bool) string {
	if unknown {
		return missing
	}
	return money(amount)
}

func (a bonAmounts) facts() []Fact {
	return []Fact{
		{"Saldo awal", amountOrMissing(a.opening, a.unknownOpening)},
		{"Barang diserahkan", amountOrMissing(a.purchases, a.unknownPurchases)},
		{"Pembayaran diterima", money(a.receipts)},
		{"Saldo akhir", amountOrMissing(a.closing, a.unknownClosing)},
		{"Sisa tagihan di Bon saya saat ini", money(a.current)},
		{"Perubahan dari saldo akhir ke saat ini", amountOrMissing(a.current-a.closing, a.unknownClosing)},
	}
}

func readBon(ctx context.Context, tx *sql.Tx, p Period) (Report, error) {
	start, end := p.Start.Unix(), p.End.Unix()
	rows, err := tx.QueryContext(ctx, `WITH receipts AS (
		SELECT pickup_id, SUM(CASE WHEN created_at<? THEN amount ELSE 0 END) AS opening,
			SUM(CASE WHEN created_at>=? AND created_at<? THEN amount ELSE 0 END) AS period
		FROM bon_receipts WHERE created_at<? GROUP BY pickup_id
	)
	SELECT b.id,b.account_id,b.total,b.due,b.created_at,h.happened_at,h.known_by,
		COALESCE(r.opening,0),COALESCE(r.period,0)
	FROM bon_balances b LEFT JOIN buku_bon_handover h ON h.pickup_id=b.id
	LEFT JOIN receipts r ON r.pickup_id=b.id WHERE b.state='collected' ORDER BY b.account_id,b.id`, start, start, end, end)
	if err != nil {
		return Report{}, err
	}
	defer rows.Close()

	customers := Section{Title: "Saldo per pelanggan", Empty: "Tidak ada aktivitas atau saldo piutang pada periode ini."}
	pickups := Section{Title: "Rincian bon", Empty: "Tidak ada pengambilan yang memengaruhi periode ini."}
	var totals, customer bonAmounts
	var previous int64
	addCustomer := func() {
		if customer == (bonAmounts{}) {
			return
		}
		customers.Rows = append(customers.Rows, Row{
			Label: fmt.Sprintf("Akun Narita #%d", previous), Value: amountOrMissing(customer.closing, customer.unknownClosing),
			Facts: customer.facts(), URL: fmt.Sprintf("/admin/bon?pelanggan=%d", previous), Link: "Buka Bon toko pelanggan",
		})
		totals.add(customer)
	}
	for rows.Next() {
		var id, account, total, due, created, paidBefore, paidDuring int64
		var at, latest sql.NullInt64
		if err := rows.Scan(&id, &account, &total, &due, &created, &at, &latest, &paidBefore, &paidDuring); err != nil {
			return Report{}, err
		}
		if at.Valid {
			created, latest = at.Int64, at
		}
		a := bonAmounts{opening: -paidBefore, receipts: paidDuring, closing: -paidBefore - paidDuring, current: due}
		switch {
		case latest.Valid && latest.Int64 < start:
			a.opening += total
		case created < start:
			a.unknownOpening = true
		}
		switch {
		case latest.Valid && latest.Int64 < end:
			a.closing += total
		case created < end:
			a.unknownClosing = true
		}
		switch {
		case created >= start && latest.Valid && latest.Int64 < end:
			a.purchases = total
		case created < end && (!latest.Valid || latest.Int64 >= start):
			a.unknownPurchases = true
		}
		if account != previous && previous != 0 {
			addCustomer()
			customer = bonAmounts{}
		}
		previous = account
		customer.add(a)
		if a.opening == 0 && a.purchases == 0 && a.receipts == 0 && a.closing == 0 && a.current == 0 &&
			!a.unknownOpening && !a.unknownClosing && !a.unknownPurchases {
			continue
		}
		note := "Diserahkan " + dayAt(at.Int64) + " WIB."
		if !at.Valid {
			note = "Tanggal serah terima lama tidak tercatat."
			if latest.Valid {
				note += fmt.Sprintf(" Bukti menetapkan rentang %s–%s WIB.", dayAt(created), dayAt(latest.Int64))
			}
		}
		pickups.Rows = append(pickups.Rows, Row{
			Label: fmt.Sprintf("Bon #%d · Akun #%d", id, account), Value: amountOrMissing(a.closing, a.unknownClosing),
			Note: note, URL: fmt.Sprintf("/bon/%d", id), Link: "Lihat barang dan riwayat pembayaran", Facts: a.facts(),
		})
	}
	if previous != 0 {
		addCustomer()
	}
	return Report{
		Description: "Saldo awal ditambah barang yang diserahkan, dikurangi pembayaran. Bon saya menunjukkan sisa tagihan saat ini; saldo akhir mengikuti periode yang dipilih.",
		Totals:      totals.facts(), Sections: []Section{customers, pickups},
	}, rows.Err()
}
