// Package buku reports operational evidence and records staff attestations.
package buku

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const Date = "2006-01-02"

var WIB = time.FixedZone("WIB", 7*60*60)

type Period struct {
	Start, End time.Time // Start inclusive, End exclusive.
}

func ParsePeriod(from, through string, now time.Time) (Period, error) {
	today := now.In(WIB).Format(Date)
	if from == "" && through == "" {
		from, through = today, today
	}
	start, e1 := time.ParseInLocation(Date, from, WIB)
	last, e2 := time.ParseInLocation(Date, through, WIB)
	end := last.AddDate(0, 0, 1)
	if e1 != nil || e2 != nil || start.Year() < 2000 || last.Before(start) ||
		end.After(start.AddDate(0, 0, 366)) || through > today {
		return Period{}, errors.New("Pilih rentang WIB yang valid hingga hari ini, maksimal 366 hari.")
	}
	return Period{Start: start, End: end}, nil
}

func (p Period) From() string    { return p.Start.Format(Date) }
func (p Period) Through() string { return p.End.AddDate(0, 0, -1).Format(Date) }
func (p Period) includes(day string) bool {
	return day >= p.From() && day <= p.Through()
}

func dayAt(seconds int64) string { return time.Unix(seconds, 0).In(WIB).Format(Date) }

func money(amount int64) string {
	raw := strconv.FormatInt(amount, 10)
	digits := strings.TrimPrefix(raw, "-")
	for i := len(digits) - 3; i > 0; i -= 3 {
		digits = digits[:i] + "." + digits[i:]
	}
	if amount < 0 {
		return "−Rp " + digits
	}
	return "Rp " + digits
}

const missing = "Belum diketahui"

type Fact struct{ Label, Value string }

type Row struct {
	Label, Value, Note, URL, Link string
	Facts                         []Fact
}

type Section struct {
	Title string
	Empty string
	Rows  []Row
}

type Report struct {
	Title, Description string
	Totals             []Fact
	Sections           []Section
}

func Title(id string) string {
	switch id {
	case "bon":
		return "Piutang bon"
	case "kas":
		return "Tutup kas"
	case "xendit":
		return "Rekonsiliasi Xendit"
	case "hpp":
		return "HPP produksi"
	}
	return ""
}

func Read(ctx context.Context, db *sql.DB, id string, period Period) (Report, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Report{}, err
	}
	defer tx.Rollback()
	var report Report
	switch id {
	case "bon":
		report, err = readBon(ctx, tx, period)
	case "kas":
		report, err = readTill(ctx, tx, period)
	case "xendit":
		report, err = readXendit(ctx, tx, period)
	case "hpp":
		report, err = readBatches(ctx, tx, period)
	default:
		return Report{}, fmt.Errorf("laporan tidak dikenal: %q", id)
	}
	report.Title = Title(id)
	return report, err
}

type bankEntry struct {
	ref, day, kind, counterpart, source string
	amount                              int64
}

func bankEntries(ctx context.Context, tx *sql.Tx, kind string) ([]bankEntry, error) {
	rows, err := tx.QueryContext(ctx, `SELECT reference,day,kind,counterpart,CASE WHEN link_source='' THEN source ELSE source||' · Tautan: '||link_source END,amount
		FROM buku_bank_entries WHERE kind=? OR (?='kas' AND kind IN ('bon','cash')) ORDER BY day,reference`, kind, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []bankEntry
	for rows.Next() {
		var entry bankEntry
		if err := rows.Scan(&entry.ref, &entry.day, &entry.kind, &entry.counterpart, &entry.source, &entry.amount); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}
