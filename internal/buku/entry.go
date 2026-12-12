package buku

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxRupiah = 10_000_000_000
const maxGrams = 100_000_000

type Option struct{ Value, Label string }

type Field struct {
	Name, Label, Type string
	Min, Max          int64
	Optional          bool
	Options           []Option
}

type EntryForm struct {
	ID, Title, Note string
	Fields          []Field
}

func entryDate(label string) Field { return Field{Name: "day", Label: label, Type: "date"} }
func entryText(name, label string, limit int64) Field {
	return Field{Name: name, Label: label, Type: "text", Max: limit}
}
func entryAmount(name, label string, min int64) Field {
	return Field{Name: name, Label: label + " (Rp)", Type: "number", Min: min, Max: maxRupiah}
}
func entryGrams(label string) Field {
	return Field{Name: "grams", Label: label + " (gram)", Type: "number", Min: 1, Max: maxGrams}
}

func forms() map[string]EntryForm {
	source := entryText("source", "Source evidence (document or statement)", 240)
	ref := func(label string) Field { return entryText("reference", label, 128) }
	bankKind := Field{Name: "kind", Label: "Bank credit type", Type: "select", Options: []Option{
		{"bon", "Legacy receivable transfer"}, {"cash", "Cash deposits"},
	}}
	return map[string]EntryForm{
		"count": {"count", "Record physical count",
			"Record one closing count per day. Enter opening cash and the actual amount counted, including 0 when the count is zero.",
			[]Field{entryDate("Close date (WIB)"), entryAmount("opening", "Opening cash", 0), entryAmount("counted", "Cash counted", 0), source}},
		"cash": {"cash", "Record a cash movement",
			"Use actual cash evidence and a unique reference. Legacy installment receipts are included automatically.",
			[]Field{entryDate("Movement date (WIB)"), ref("Cash evidence reference"), {Name: "kind", Label: "Movement type", Type: "select", Options: []Option{
				{"sale", "Cash sales"}, {"in", "Other cash inflow"}, {"out", "Cash expenses"}, {"deposit", "Cash deposit to bank"},
			}}, entryAmount("amount", "Amount", 1), source}},
		"bank": {"bank", "Record credit from bank statement",
			"Copy the verified IDR credit. Use a unique statement reference. Enter a match only if the evidence links both records.",
			[]Field{entryDate("Credit date (WIB)"), ref("Bank transaction reference"), bankKind,
				{Name: "counterpart", Label: "Receipt or deposit reference", Type: "text", Max: 128, Optional: true},
				entryAmount("amount", "Bank credit", 1), source}},
		"bank-link": {"bank-link", "Match an unmatched bank credit",
			"Use the matching reference shown in the report. Check source evidence before linking.",
			[]Field{ref("Bank transaction reference"), entryText("counterpart", "Matching reference", 128), entryText("link_source", "Link evidence", 240)}},
		"batch": {"batch", "Record batch costs and output",
			"Enter all five actual costs. Enter 0 if the production evidence shows zero for a category.",
			[]Field{entryDate("Production date (WIB)"), ref("Unique batch code"), entryText("name", "Product", 120),
				entryAmount("ingredients", "Ingredients", 0), entryAmount("oil", "Oil", 0), entryAmount("packaging", "Packaging", 0),
				entryAmount("labour", "Labor", 0), entryAmount("other", "Other costs", 0), entryGrams("Saleable output"), source}},
		"sale": {"sale", "Record batch sale",
			"Use transaction evidence for each batch. If one document covers multiple batches, include the line number in the reference.",
			[]Field{entryDate("Sale date (WIB)"), ref("Sales evidence reference"), entryText("batch", "Batch code", 128),
				entryGrams("Weight sold"), entryAmount("amount", "Product turnover after deductions", 0), source}},
	}
}

var entryForms = forms()

func Forms(report string) []EntryForm {
	var ids []string
	switch report {
	case "kas":
		ids = []string{"count", "cash", "bank", "bank-link"}
	case "hpp":
		ids = []string{"batch", "sale"}
	}
	result := make([]EntryForm, 0, len(ids))
	for _, id := range ids {
		result = append(result, entryForms[id])
	}
	return result
}

var ErrConflict = errors.New("could not add evidence")
var ErrInvalid = errors.New("invalid evidence")

func Record(ctx context.Context, db *sql.DB, staff int64, report, id string, values url.Values, today string) error {
	var form EntryForm
	for _, entry := range Forms(report) {
		if entry.ID == id {
			form = entry
			break
		}
	}
	if form.ID == "" {
		return fmt.Errorf("%w: select a form for this report", ErrInvalid)
	}
	data := make(map[string]string)
	number := make(map[string]int64)
	for _, field := range form.Fields {
		raw := strings.TrimSpace(values.Get(field.Name))
		if len(values[field.Name]) > 1 || raw == "" && !field.Optional {
			return fmt.Errorf("%w: isi %s", ErrInvalid, field.Label)
		}
		switch field.Type {
		case "date":
			d, err := time.Parse(Date, raw)
			if err != nil || d.Year() < 2000 || raw > today {
				return fmt.Errorf("%w: check %s", ErrInvalid, field.Label)
			}
		case "number":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < field.Min || n > field.Max {
				return fmt.Errorf("%w: enter a whole number for %s", ErrInvalid, field.Label)
			}
			number[field.Name] = n
		case "select":
			valid := false
			for _, option := range field.Options {
				valid = valid || raw == option.Value
			}
			if !valid {
				return fmt.Errorf("%w: select %s", ErrInvalid, field.Label)
			}
		default:
			if int64(len(raw)) > field.Max || strings.ContainsFunc(raw, unicode.IsControl) {
				return fmt.Errorf("%w: check %s", ErrInvalid, field.Label)
			}
		}
		data[field.Name] = raw
	}
	ref, day, source, kind := data["reference"], data["day"], data["source"], data["kind"]
	amount := number["amount"]
	var query string
	var args []any
	conflict := "date or reference already recorded"
	switch id {
	case "count":
		query = `INSERT INTO buku_cash_closes(day,opening,counted,source,staff_id) VALUES(?,?,?,?,?)`
		args = []any{day, number["opening"], number["counted"], source, staff}
	case "cash":
		query = `INSERT INTO buku_cash_movements(reference,day,kind,amount,source,staff_id) VALUES(?,?,?,?,?,?)`
		args = []any{ref, day, kind, amount, source, staff}
	case "bank":
		query = `INSERT INTO buku_bank_entries(reference,day,kind,counterpart,amount,source,staff_id) VALUES(?,?,?,?,?,?,?)`
		args = []any{ref, day, kind, data["counterpart"], amount, source, staff}
	case "bank-link":
		query = `UPDATE OR IGNORE buku_bank_entries SET counterpart=?,linked_by=?,linked_at=unixepoch(),link_source=?
			WHERE reference=? AND counterpart='' AND kind IN ('cash','bon')`
		args = []any{data["counterpart"], staff, data["link_source"], ref}
		conflict = "credit unavailable, already matched or matching reference in use"
	case "batch":
		query = `INSERT INTO buku_batches(reference,day,name,ingredients,oil,packaging,labour,other,saleable_grams,source,staff_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`
		args = []any{ref, day, data["name"], number["ingredients"], number["oil"], number["packaging"], number["labour"], number["other"], number["grams"], source, staff}
	case "sale":
		query = `INSERT INTO buku_batch_sales(reference,batch_reference,day,grams,revenue,source,staff_id)
			SELECT ?,b.reference,?,?,?,?,? FROM buku_batches b WHERE b.reference=? AND b.day<=?
			AND ?+COALESCE((SELECT SUM(grams) FROM buku_batch_sales WHERE batch_reference=b.reference),0)<=b.saleable_grams`
		args = []any{ref, day, number["grams"], amount, source, staff, data["batch"], day, number["grams"]}
		conflict = "reference in use, batch missing, date too early or weight above saleable output"
	}
	if id != "bank-link" {
		query += " ON CONFLICT DO NOTHING"
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	added, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if added != 1 {
		return fmt.Errorf("%w: %s", ErrConflict, conflict)
	}
	return nil
}
