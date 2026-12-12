package buku

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

type cashDay struct {
	bon, sales, in, out, deposit, opening, counted int64
	countedOK                                      bool
	source                                         string
}

type bankMatch struct {
	kind, ref, day string
	amount         int64
}

func readTill(ctx context.Context, tx *sql.Tx, p Period) (Report, error) {
	days := make(map[string]*cashDay)
	for date := p.Start; date.Before(p.End); date = date.AddDate(0, 0, 1) {
		days[date.Format(Date)] = &cashDay{}
	}
	bon, err := tx.QueryContext(ctx, `SELECT reference,created_at,amount,channel,pickup_id FROM bon_receipts
		WHERE channel='transfer' OR (channel='cash' AND created_at>=? AND created_at<?) ORDER BY created_at,id`, p.Start.Unix(), p.End.Unix())
	if err != nil {
		return Report{}, err
	}
	till := Section{Title: "Daily cash (WIB)"}
	records := Section{Title: "Cash evidence", Empty: "No cash receipts or movements recorded."}
	var expected []bankMatch
	for bon.Next() {
		var ref, channel string
		var ts, amount, pickup int64
		if err := bon.Scan(&ref, &ts, &amount, &channel, &pickup); err != nil {
			bon.Close()
			return Report{}, err
		}
		day := dayAt(ts)
		if channel == "transfer" {
			expected = append(expected, bankMatch{"bon", ref, day, amount})
		} else {
			days[day].bon += amount
			records.Rows = append(records.Rows, Row{
				Label: day + " · Bon cash · " + ref, Value: money(amount),
				URL: fmt.Sprintf("/bon/%d", pickup), Link: "View Bon",
			})
		}
	}
	if err := bon.Close(); err != nil {
		return Report{}, err
	}
	if err := bon.Err(); err != nil {
		return Report{}, err
	}
	moves, err := tx.QueryContext(ctx, `SELECT reference,day,kind,amount,source FROM buku_cash_movements
		WHERE kind='deposit' OR day BETWEEN ? AND ? ORDER BY day,reference`, p.From(), p.Through())
	if err != nil {
		return Report{}, err
	}
	labels := map[string]string{"sale": "Cash sales", "in": "Cash inflows", "out": "Cash expenses", "deposit": "Cash deposits"}
	for moves.Next() {
		var ref, day, kind, source string
		var amount int64
		if err := moves.Scan(&ref, &day, &kind, &amount, &source); err != nil {
			moves.Close()
			return Report{}, err
		}
		if kind == "deposit" {
			expected = append(expected, bankMatch{"cash", ref, day, amount})
		}
		if d := days[day]; d != nil {
			switch kind {
			case "sale":
				d.sales += amount
			case "in":
				d.in += amount
			case "out":
				d.out += amount
			case "deposit":
				d.deposit += amount
			}
			records.Rows = append(records.Rows, Row{Label: day + " · " + labels[kind] + " · " + ref, Value: money(amount), Note: "Evidence: " + source})
		}
	}
	if err := moves.Close(); err != nil {
		return Report{}, err
	}
	if err := moves.Err(); err != nil {
		return Report{}, err
	}
	sort.SliceStable(records.Rows, func(i, j int) bool { return records.Rows[i].Label < records.Rows[j].Label })
	counts, err := tx.QueryContext(ctx, `SELECT day,opening,counted,source FROM buku_cash_closes WHERE day BETWEEN ? AND ?`, p.From(), p.Through())
	if err != nil {
		return Report{}, err
	}
	for counts.Next() {
		var day, source string
		var opening, counted int64
		if err := counts.Scan(&day, &opening, &counted, &source); err != nil {
			counts.Close()
			return Report{}, err
		}
		d := days[day]
		d.countedOK, d.opening, d.counted, d.source = true, opening, counted, source
	}
	if err := counts.Close(); err != nil {
		return Report{}, err
	}
	if err := counts.Err(); err != nil {
		return Report{}, err
	}
	var receiptTotal int64
	var countedDays, differences int
	for date := p.Start; date.Before(p.End); date = date.AddDate(0, 0, 1) {
		day := date.Format(Date)
		d := days[day]
		receiptTotal += d.bon + d.sales
		expectedClose := d.opening + d.bon + d.sales + d.in - d.out - d.deposit
		row := Row{
			Label: day, Value: "Physical cash count unrecorded",
			Facts: []Fact{
				{"Opening cash", amountOrMissing(d.opening, !d.countedOK)}, {"Legacy installments", money(d.bon)},
				{"Other cash sales", money(d.sales)}, {"Cash inflows", money(d.in)},
				{"Cash expenses", money(d.out)}, {"Till deposits", money(d.deposit)},
				{"Recorded cash balance", amountOrMissing(expectedClose, !d.countedOK)},
				{"Cash counted", amountOrMissing(d.counted, !d.countedOK)},
				{"Count less recorded amount", amountOrMissing(d.counted-expectedClose, !d.countedOK)},
			},
		}
		if d.countedOK {
			countedDays++
			if d.counted != expectedClose {
				differences++
				row.Value = "Difference " + money(d.counted-expectedClose)
			} else {
				row.Value = "Cash matched"
			}
			row.Note = "Count evidence: " + d.source
		}
		till.Rows = append(till.Rows, row)
	}
	entries, err := bankEntries(ctx, tx)
	if err != nil {
		return Report{}, err
	}
	bank, matched, exceptions := tillBank(p, expected, entries)
	return Report{
		Description: "Balances by till and date. Legacy receivable transfers go directly to the bank and cash deposits reduce till cash. Bank matching uses references and amounts.",
		Totals: []Fact{
			{"Recorded cash receipts", money(receiptTotal)},
			{"Days with physical counts", fmt.Sprintf("%d of %d", countedDays, len(days))},
			{"Counted days with differences", fmt.Sprint(differences)},
			{"Matched bank entries", fmt.Sprint(matched)}, {"Bank exceptions", fmt.Sprint(exceptions)},
		},
		Sections: []Section{till, bank, records},
	}, nil
}

func tillBank(p Period, expected []bankMatch, entries []bankEntry) (Section, int, int) {
	report := Section{Title: "Legacy receivable transfers and cash deposits to bank", Empty: "No transfers, deposits or bank evidence recorded this period."}
	type key struct{ kind, ref string }
	byRef, used := make(map[key]bankEntry), make(map[string]bool)
	for _, bank := range entries {
		if bank.counterpart != "" {
			byRef[key{bank.kind, bank.counterpart}] = bank
		}
	}
	var matched, exceptions int
	for _, item := range expected {
		entry, found := byRef[key{item.kind, item.ref}]
		if !p.includes(item.day) && (!found || !p.includes(entry.day)) {
			continue
		}
		label := "Bon transfer"
		if item.kind == "cash" {
			label = "Cash deposits"
		}
		row := Row{Label: item.day + " · " + label + " · " + item.ref, Value: "Bank evidence missing",
			Facts: []Fact{{"Recorded amount", money(item.amount)}}}
		if found {
			used[entry.ref] = true
			row.Facts = append(row.Facts, Fact{"Amount at bank", money(entry.amount)}, Fact{"Bank entry", entry.day + " · " + entry.ref})
			row.Note = "Bank evidence: " + entry.source
			switch {
			case entry.amount != item.amount:
				row.Value = "Amount mismatch"
				row.Facts = append(row.Facts, Fact{"Bank less recorded amount", money(entry.amount - item.amount)})
			case item.kind == "cash" && entry.day < item.day:
				row.Value = "Bank entry predates deposit"
			default:
				row.Value = "Matched"
				matched++
			}
		}
		if row.Value != "Matched" {
			exceptions++
		}
		report.Rows = append(report.Rows, row)
	}
	for _, entry := range entries {
		if p.includes(entry.day) && !used[entry.ref] {
			report.Rows = append(report.Rows, Row{
				Label: entry.day + " · Bank · " + entry.ref, Value: "No match found",
				Note:  "Bank evidence: " + entry.source,
				Facts: []Fact{{"Bank amount", money(entry.amount)}, {"Matching reference", textOrMissing(entry.counterpart)}},
			})
			exceptions++
		}
	}
	sort.SliceStable(report.Rows, func(i, j int) bool { return report.Rows[i].Label < report.Rows[j].Label })
	return report, matched, exceptions
}

func textOrMissing(s string) string {
	if s == "" {
		return missing
	}
	return s
}
