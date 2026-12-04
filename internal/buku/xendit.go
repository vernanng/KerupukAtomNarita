package buku

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

type providerEvent struct {
	ref, kind, payment, day, source, payout, pending string
	gross, fee                                       int64
	pendingAmount                                    sql.NullInt64
}

func (e providerEvent) net() int64 {
	if e.kind == "refund" {
		return -e.gross - e.fee
	}
	return e.gross - e.fee
}

type appEvent struct {
	ref, kind, payment, day, earliest, label, url string
	amount                                        int64
}

type providerPayout struct {
	ref, day, source string
	amount           int64
	net              int64
	items            int
}

func xenditAppEvents(ctx context.Context, tx *sql.Tx) (map[string][]appEvent, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.payment_id,'payment','',e.happened_at,o.created_at,'orders',o.id,o.total
		FROM xendit_attempts a JOIN orders o ON o.id=a.order_id
		LEFT JOIN buku_order_events e ON e.order_id=o.id AND e.kind='payment' WHERE a.payment_id<>''
		UNION ALL
		SELECT r.reference,'payment','',r.created_at,r.created_at,'bon',r.pickup_id,r.amount
		FROM bon_receipts r WHERE r.channel='xendit'
		UNION ALL
		SELECT r.refund_id,'refund',a.payment_id,e.happened_at,o.created_at,'orders',o.id,o.total
		FROM payment_resolutions r JOIN orders o ON o.id=r.order_id JOIN xendit_attempts a ON a.order_id=o.id
		LEFT JOIN buku_order_events e ON e.order_id=o.id AND e.kind='refund'
		WHERE r.refund_state='SUCCEEDED' AND r.refund_id<>'' AND a.payment_id<>''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make(map[string][]appEvent)
	for rows.Next() {
		var e appEvent
		var at sql.NullInt64
		var created, id int64
		var flow string
		if err := rows.Scan(&e.ref, &e.kind, &e.payment, &at, &created, &flow, &id, &e.amount); err != nil {
			return nil, err
		}
		e.earliest = dayAt(created)
		if at.Valid {
			e.day = dayAt(at.Int64)
		}
		if flow == "bon" {
			e.label, e.url = fmt.Sprintf("Bon #%d", id), fmt.Sprintf("/bon/%d", id)
		} else {
			e.label, e.url = fmt.Sprintf("Pesanan #%d", id), fmt.Sprintf("/staff/orders#pesanan-%d", id)
		}
		events[e.ref] = append(events[e.ref], e)
	}
	return events, rows.Err()
}

func xenditProviderEvents(ctx context.Context, tx *sql.Tx, p Period) (map[string]providerEvent, error) {
	rows, err := tx.QueryContext(ctx, `SELECT e.reference,e.kind,e.payment_reference,e.day,e.source,e.gross,e.fee,
		COALESCE(a.payout_reference,''),COALESCE(n.source,''),n.amount
		FROM buku_xendit_events e LEFT JOIN buku_xendit_allocations a ON a.event_reference=e.reference
		LEFT JOIN buku_xendit_pending n ON n.event_reference=e.reference AND n.day=?`, p.Through())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	events := make(map[string]providerEvent)
	for rows.Next() {
		var e providerEvent
		if err := rows.Scan(&e.ref, &e.kind, &e.payment, &e.day, &e.source, &e.gross, &e.fee, &e.payout, &e.pending, &e.pendingAmount); err != nil {
			return nil, err
		}
		events[e.ref] = e
	}
	return events, rows.Err()
}

func xenditPayouts(ctx context.Context, tx *sql.Tx) (map[string]providerPayout, error) {
	rows, err := tx.QueryContext(ctx, `SELECT reference,day,source,amount FROM buku_xendit_payouts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	payouts := make(map[string]providerPayout)
	for rows.Next() {
		var item providerPayout
		if err := rows.Scan(&item.ref, &item.day, &item.source, &item.amount); err != nil {
			return nil, err
		}
		payouts[item.ref] = item
	}
	return payouts, rows.Err()
}

func readXendit(ctx context.Context, tx *sql.Tx, p Period) (Report, error) {
	app, err := xenditAppEvents(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	provider, err := xenditProviderEvents(ctx, tx, p)
	if err != nil {
		return Report{}, err
	}
	payouts, err := xenditPayouts(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	bank, err := bankEntries(ctx, tx, "xendit")
	if err != nil {
		return Report{}, err
	}
	refs := make(map[string]bool)
	for ref := range app {
		refs[ref] = true
	}
	for ref, e := range provider {
		refs[ref] = true
		if item, ok := payouts[e.payout]; ok {
			item.net += e.net()
			item.items++
			payouts[e.payout] = item
		}
	}

	activity := Section{Title: "Pembayaran dan pengembalian dana", Empty: "Tidak ada pembayaran atau pengembalian dana yang tercatat pada periode ini."}
	var gross, refunds, fees, pending int64
	var paymentCount, refundCount, feeCount, incompleteFees, pendingCount, pendingUnknown int
	for ref := range refs {
		events := app[ref]
		e, verified := provider[ref]
		day, kind, amount := e.day, e.kind, e.gross
		if !verified {
			day, kind, amount = events[0].day, events[0].kind, events[0].amount
		}
		within := p.includes(day)
		relevant := within
		for _, a := range events {
			relevant = relevant || p.includes(a.day) || !verified && a.day == "" && a.earliest <= p.Through()
		}
		row := Row{Label: ref, Value: "Bukti Xendit belum ada"}
		if day != "" {
			row.Label = day + " · " + ref
		}
		if kind == "refund" {
			row.Label += " · Pengembalian"
		} else {
			row.Label += " · Pembayaran"
		}
		switch {
		case len(events) > 1:
			row.Value = "Referensi ganda di Narita"
		case verified && len(events) == 0:
			row.Value = "Tidak ditemukan di Narita"
		case verified:
			a := events[0]
			switch {
			case a.kind != kind || a.amount != amount || a.payment != e.payment:
				row.Value = "Bukti berbeda dari catatan Narita"
			default:
				row.Value = "Narita dan Xendit cocok"
			}
		}
		for _, a := range events {
			row.Facts = append(row.Facts, Fact{"Catatan " + a.label, money(a.amount) + " · " + textOrMissing(a.day)})
			row.URL, row.Link = a.url, "Buka catatan Narita"
		}
		if verified {
			row.Facts = append(row.Facts, Fact{"Bruto di Xendit", money(e.gross)}, Fact{"Biaya di Xendit", money(e.fee)})
			row.Note = "Bukti Xendit: " + e.source
			if kind == "refund" {
				row.Facts = append(row.Facts, Fact{"Pembayaran asal", e.payment})
			}
		}
		if within && (verified || len(events) == 1) {
			if kind == "refund" {
				refunds += amount
				refundCount++
			} else {
				gross += amount
				paymentCount++
			}
			if verified {
				fees += e.fee
				feeCount++
			}
		}
		if relevant && !verified {
			incompleteFees++
		}

		payout := payouts[e.payout]
		pendingLabel := "Status pencairan belum terbukti"
		switch {
		case payout.day != "" && payout.day <= p.Through():
			pendingLabel = "Tercantum pada pencairan " + payout.ref + " · " + payout.day
			if e.pendingAmount.Valid {
				pendingLabel = "Bukti tertunda bertentangan dengan pencairan " + payout.ref
				pendingUnknown++
				relevant = true
			}
		case e.pendingAmount.Valid:
			relevant = true
			pendingLabel = "Tertunda " + money(e.pendingAmount.Int64) + " · " + e.pending
			if e.pendingAmount.Int64 != e.net() {
				pendingLabel += " · berbeda dari bersih " + money(e.net())
				pendingUnknown++
			} else {
				pending += e.pendingAmount.Int64
				pendingCount++
			}
		case day != "" && day <= p.Through() || day == "" && relevant:
			pendingUnknown++
			relevant = true
		}
		row.Facts = append(row.Facts, Fact{"Pencairan per " + p.Through(), pendingLabel})
		if relevant {
			activity.Rows = append(activity.Rows, row)
		}
	}
	sort.Slice(activity.Rows, func(i, j int) bool { return activity.Rows[i].Label < activity.Rows[j].Label })

	payoutSection, payoutFacts := xenditPayoutReport(p, payouts, bank)
	totals := []Fact{
		{"Pembayaran bruto tercatat", amountOrMissing(gross, paymentCount == 0)},
		{"Pengembalian dana tercatat", amountOrMissing(refunds, refundCount == 0)},
		{"Biaya dengan bukti Xendit", amountOrMissing(fees, feeCount == 0)},
		{"Aktivitas tanpa bukti biaya", fmt.Sprint(incompleteFees)},
		{"Saldo bersih tertunda dengan bukti per " + p.Through(), amountOrMissing(pending, pendingCount == 0)},
		{"Aktivitas dengan status pencairan belum terbukti", fmt.Sprint(pendingUnknown)},
	}
	return Report{
		Description: "Tanggal aktivitas mengikuti bukti Xendit jika tersedia. Baris tanpa bukti Xendit memakai tanggal pencatatan Narita jika diketahui. Total tercatat dapat berubah ketika bukti dilengkapi.",
		Totals:      append(totals, payoutFacts...), Sections: []Section{activity, payoutSection},
	}, nil
}

func xenditPayoutReport(p Period, payouts map[string]providerPayout, entries []bankEntry) (Section, []Fact) {
	section := Section{Title: "Pencairan Xendit dan uang masuk bank", Empty: "Belum ada bukti pencairan atau kredit bank pada periode ini."}
	var payoutTotal, bankTotal, verifiedBankTotal int64
	var payoutCount, bankCount, verifiedCount int
	banks, used := make(map[string]bankEntry), make(map[string]bool)
	for _, entry := range entries {
		if entry.counterpart != "" {
			banks[entry.counterpart] = entry
		}
		if p.includes(entry.day) {
			bankTotal += entry.amount
			bankCount++
		}
	}
	for ref, item := range payouts {
		entry, found := banks[ref]
		if !p.includes(item.day) && (!found || !p.includes(entry.day)) {
			continue
		}
		if p.includes(item.day) {
			payoutCount++
			payoutTotal += item.amount
		}
		row := Row{
			Label: item.day + " · " + ref,
			Note:  "Bukti pencairan: " + item.source,
			Facts: []Fact{
				{"Pencairan menurut Xendit", money(item.amount)},
				{"Bersih dari aktivitas yang ditautkan", amountOrMissing(item.net, item.items == 0)},
			},
		}
		if found {
			used[entry.ref] = true
			row.Facts = append(row.Facts, Fact{"Kredit bank", money(entry.amount)}, Fact{"Entri bank", entry.day + " · " + entry.ref + " · " + entry.source})
		} else {
			row.Facts = append(row.Facts, Fact{"Kredit bank", missing})
		}
		switch {
		case item.items == 0:
			row.Value = "Rincian pencairan belum ditautkan"
		case item.net != item.amount:
			row.Value = "Rincian tidak cocok dengan pencairan"
		case !found:
			row.Value = "Bukti bank belum ada"
		case entry.amount != item.amount:
			row.Value = "Nominal bank berbeda"
		case entry.day < item.day:
			row.Value = "Bank tercatat sebelum pencairan"
		default:
			row.Value = "Rincian, pencairan dan bank cocok"
			if p.includes(entry.day) {
				verifiedCount++
				verifiedBankTotal += entry.amount
			}
		}
		if found && entry.amount != item.amount {
			row.Facts = append(row.Facts, Fact{"Selisih bank − pencairan", money(entry.amount - item.amount)})
		}
		section.Rows = append(section.Rows, row)
	}
	for _, entry := range entries {
		if p.includes(entry.day) && !used[entry.ref] {
			section.Rows = append(section.Rows, Row{
				Label: entry.day + " · Bank · " + entry.ref, Value: "Bukti pencairan belum ada", Note: "Bukti bank: " + entry.source,
				Facts: []Fact{{"Kredit bank", money(entry.amount)}, {"Referensi pencairan", textOrMissing(entry.counterpart)}},
			})
		}
	}
	sort.Slice(section.Rows, func(i, j int) bool { return section.Rows[i].Label < section.Rows[j].Label })
	return section, []Fact{
		{"Pencairan menurut Xendit", amountOrMissing(payoutTotal, payoutCount == 0)},
		{"Kredit bank tercatat", amountOrMissing(bankTotal, bankCount == 0)},
		{"Kredit bank cocok dengan rincian pencairan", amountOrMissing(verifiedBankTotal, verifiedCount == 0)},
	}
}
