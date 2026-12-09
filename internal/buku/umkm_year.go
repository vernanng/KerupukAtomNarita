package buku

import (
	"context"
	"database/sql"
	"time"
)

type UMKMYear struct {
	Year, Previous, Next       int
	Rows                       []Row
	Gross, Due, Paid, Withheld int64
	Tax                        string
	Calculated, Reconciled     int
}

func readUMKMYear(ctx context.Context, tx *sql.Tx, selected Period, current UMKMMonth, now time.Time) (*UMKMYear, error) {
	y := &UMKMYear{Year: selected.Start.Year()}
	if y.Year > 2023 {
		y.Previous = y.Year - 1
	}
	if y.Year < now.In(WIB).Year() {
		y.Next = y.Year + 1
	}
	first := time.Date(y.Year, 1, 1, 0, 0, 0, 0, WIB)
	var tax, outside int64
	for start := first; start.Year() == y.Year && !start.After(now); start = start.AddDate(0, 1, 0) {
		m := current
		if !start.Equal(selected.Start) {
			var err error
			m, err = readUMKMMonth(ctx, tx, Period{Start: start, End: start.AddDate(0, 1, 0)}, now)
			if err != nil {
				return nil, err
			}
		}
		row := Row{Label: m.Month, URL: "/admin/buku/pajak?masa=" + m.Month + "#pph-umkm"}
		if len(m.Pending) > 0 {
			row.Value = m.Pending[0].Value
		} else if y.Calculated == len(y.Rows) && m.Latest().OutsideBefore.Int64 != outside {
			row.Value = "Check cumulative turnover outside the ledger. It differs from the previous month's total."
		} else {
			outside += m.Latest().OutsideMonth.Int64
			y.Calculated++
			y.Gross += m.Gross
			tax += m.TaxThousandths
			row.Note = "Turnover " + money(m.Gross) + " · PPh Final " + taxMoney(m.TaxThousandths)
			row.Value = m.Settlement
			if m.DueRupiah.Valid {
				y.Reconciled++
				y.Due += m.DueRupiah.Int64
				y.Paid += m.Latest().Paid.Int64
				y.Withheld += m.Latest().Withheld.Int64
				row.Value = "Remaining to remit " + money(m.DueRupiah.Int64)
			}
		}
		y.Rows = append(y.Rows, row)
	}
	y.Tax = taxMoney(tax)
	return y, nil
}
