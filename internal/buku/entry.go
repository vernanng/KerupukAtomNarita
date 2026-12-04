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
	source := entryText("source", "Bukti sumber (dokumen atau mutasi)", 240)
	ref := func(label string) Field { return entryText("reference", label, 128) }
	bankKind := Field{Name: "kind", Label: "Jenis kredit bank", Type: "select", Options: []Option{
		{"bon", "Transfer bon"}, {"cash", "Setoran tunai"}, {"xendit", "Pencairan Xendit"},
	}}
	return map[string]EntryForm{
		"count": {"count", "Catat hitung fisik",
			"Satu hitung tutup per hari. Isi modal dan uang yang benar-benar dihitung, termasuk 0 jika hasil hitungnya nol.",
			[]Field{entryDate("Tanggal tutup (WIB)"), entryAmount("opening", "Modal awal", 0), entryAmount("counted", "Uang fisik dihitung", 0), source}},
		"cash": {"cash", "Catat mutasi tunai di luar bon",
			"Gunakan bukti kas aktual dan referensi unik. Penerimaan tunai bon sudah masuk otomatis.",
			[]Field{entryDate("Tanggal mutasi (WIB)"), ref("Referensi bukti kas"), {Name: "kind", Label: "Jenis mutasi", Type: "select", Options: []Option{
				{"sale", "Penjualan tunai di luar bon"}, {"in", "Tambahan tunai lain"}, {"out", "Pengeluaran tunai"}, {"deposit", "Setoran tunai ke bank"},
			}}, entryAmount("amount", "Nominal", 1), source}},
		"bank": {"bank", "Catat kredit dari mutasi bank",
			"Salin kredit IDR yang telah diperiksa. Gunakan referensi mutasi unik. Isi pasangan hanya bila ada bukti yang menautkan keduanya.",
			[]Field{entryDate("Tanggal kredit (WIB)"), ref("Referensi transaksi bank"), bankKind,
				{Name: "counterpart", Label: "Referensi penerimaan, setoran, atau pencairan", Type: "text", Max: 128, Optional: true},
				entryAmount("amount", "Kredit bank", 1), source}},
		"bank-link": {"bank-link", "Tautkan kredit bank yang belum berpasangan",
			"Gunakan referensi pasangan yang ditunjukkan dalam laporan. Periksa bukti sumber sebelum menautkan.",
			[]Field{ref("Referensi transaksi bank"), entryText("counterpart", "Referensi pasangan", 128), entryText("link_source", "Bukti tautan", 240)}},
		"event": {"event", "Catat aktivitas dari bukti Xendit",
			"Satu baris per ID pembayaran atau pengembalian. Salin biaya aktual (boleh negatif jika berupa pengembalian biaya); masukkan 0 hanya jika buktinya menunjukkan bebas biaya.",
			[]Field{entryDate("Tanggal aktivitas Xendit (WIB)"), ref("ID pembayaran atau pengembalian Xendit"),
				{Name: "kind", Label: "Jenis aktivitas", Type: "select", Options: []Option{{"payment", "Pembayaran"}, {"refund", "Pengembalian dana"}}},
				{Name: "payment", Label: "ID pembayaran asal (wajib untuk pengembalian)", Type: "text", Max: 128, Optional: true},
				entryAmount("amount", "Bruto", 1), entryAmount("fee", "Biaya aktual", -maxRupiah), source}},
		"payout": {"payout", "Catat pencairan Xendit",
			"Masukkan pencairan menurut Xendit. Catat kredit bank dari mutasi bank pada formulir terpisah.",
			[]Field{entryDate("Tanggal pencairan (WIB)"), ref("ID pencairan Xendit"), entryAmount("amount", "Pencairan", 1), source}},
		"allocate": {"allocate", "Tautkan aktivitas ke pencairan",
			"Catat aktivitas dan pencairannya dahulu, lalu tautkan setiap ID sesuai rincian pencairan Xendit.",
			[]Field{ref("ID pembayaran atau pengembalian"), entryText("payout", "ID pencairan", 128)}},
		"pending": {"pending", "Catat saldo tertunda dari Xendit",
			"Salin nominal bersih untuk aktivitas ini dari bukti status akhir hari. Penyesuaian atau potongan dapat bernilai negatif.",
			[]Field{entryDate("Tanggal bukti saldo akhir hari (WIB)"), ref("ID pembayaran atau pengembalian"), {Name: "amount", Label: "Bersih tertunda (Rp)", Type: "number", Min: -2 * maxRupiah, Max: 2 * maxRupiah}, source}},
		"batch": {"batch", "Catat biaya dan hasil batch",
			"Masukkan lima biaya aktual. Isi 0 jika bukti produksi menunjukkan biaya kategori tersebut nol.",
			[]Field{entryDate("Tanggal produksi (WIB)"), ref("Kode batch unik"), entryText("name", "Produk", 120),
				entryAmount("ingredients", "Bahan baku", 0), entryAmount("oil", "Minyak", 0), entryAmount("packaging", "Kemasan", 0),
				entryAmount("labour", "Tenaga kerja", 0), entryAmount("other", "Biaya lain", 0), entryGrams("Hasil layak jual"), source}},
		"sale": {"sale", "Catat penjualan batch",
			"Gunakan bukti transaksi per batch. Jika satu dokumen memuat beberapa batch, gunakan nomor baris pada referensi.",
			[]Field{entryDate("Tanggal penjualan (WIB)"), ref("Referensi bukti penjualan"), entryText("batch", "Kode batch", 128),
				entryGrams("Berat terjual"), entryAmount("amount", "Omzet produk setelah potongan", 0), source}},
	}
}

var entryForms = forms()

func Forms(report string) []EntryForm {
	var ids []string
	switch report {
	case "kas":
		ids = []string{"count", "cash", "bank", "bank-link"}
	case "xendit":
		ids = []string{"event", "payout", "allocate", "pending", "bank", "bank-link"}
	case "hpp":
		ids = []string{"batch", "sale"}
	}
	result := make([]EntryForm, 0, len(ids))
	for _, id := range ids {
		form := entryForms[id]
		if id == "bank" {
			form.Fields = append([]Field(nil), form.Fields...)
			field := &form.Fields[2]
			if report == "xendit" {
				field.Options = field.Options[2:]
			} else {
				field.Options = field.Options[:2]
			}
		}
		result = append(result, form)
	}
	return result
}

var ErrConflict = errors.New("bukti tidak dapat ditambahkan")
var ErrInvalid = errors.New("bukti tidak valid")

func Record(ctx context.Context, db *sql.DB, staff int64, report, id string, values url.Values, today string) error {
	var form EntryForm
	for _, entry := range Forms(report) {
		if entry.ID == id {
			form = entry
			break
		}
	}
	if form.ID == "" {
		return fmt.Errorf("%w: pilih formulir sesuai laporan", ErrInvalid)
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
				return fmt.Errorf("%w: periksa %s", ErrInvalid, field.Label)
			}
		case "number":
			n, err := strconv.ParseInt(raw, 10, 64)
			if err != nil || n < field.Min || n > field.Max {
				return fmt.Errorf("%w: periksa %s dalam bilangan bulat", ErrInvalid, field.Label)
			}
			number[field.Name] = n
		case "select":
			valid := false
			for _, option := range field.Options {
				valid = valid || raw == option.Value
			}
			if !valid {
				return fmt.Errorf("%w: pilih %s", ErrInvalid, field.Label)
			}
		default:
			if int64(len(raw)) > field.Max || strings.ContainsFunc(raw, unicode.IsControl) {
				return fmt.Errorf("%w: periksa %s", ErrInvalid, field.Label)
			}
		}
		data[field.Name] = raw
	}
	ref, day, source, kind := data["reference"], data["day"], data["source"], data["kind"]
	amount := number["amount"]
	if id == "event" && (kind == "refund" && (data["payment"] == "" || data["payment"] == ref) ||
		kind == "payment" && data["payment"] != "") {
		return fmt.Errorf("%w: isi ID pembayaran asal hanya untuk pengembalian dan gunakan ID berbeda", ErrInvalid)
	}
	var query string
	var args []any
	conflict := "tanggal atau referensi sudah tercatat"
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
			WHERE reference=? AND counterpart='' AND (kind=? OR (?='kas' AND kind IN ('cash','bon')))`
		args = []any{data["counterpart"], staff, data["link_source"], ref, report, report}
		conflict = "kredit tidak ditemukan, sudah berpasangan, atau referensi pasangan sudah dipakai"
	case "event":
		query = `INSERT INTO buku_xendit_events(reference,kind,payment_reference,day,gross,fee,source,staff_id) VALUES(?,?,?,?,?,?,?,?)`
		args = []any{ref, kind, data["payment"], day, amount, number["fee"], source, staff}
	case "payout":
		query = `INSERT INTO buku_xendit_payouts(reference,day,amount,source,staff_id) VALUES(?,?,?,?,?)`
		args = []any{ref, day, amount, source, staff}
	case "allocate":
		query = `INSERT INTO buku_xendit_allocations(event_reference,payout_reference,staff_id)
			SELECT e.reference,p.reference,? FROM buku_xendit_events e JOIN buku_xendit_payouts p
			ON p.reference=? AND p.day>=e.day WHERE e.reference=?`
		args = []any{staff, data["payout"], ref}
		conflict = "aktivitas sudah ditautkan, bukti belum ada, atau tanggal pencairan mendahului aktivitas"
	case "pending":
		query = `INSERT INTO buku_xendit_pending(event_reference,day,amount,source,staff_id)
			SELECT reference,?,?,?,? FROM buku_xendit_events WHERE reference=? AND day<=?`
		args = []any{day, amount, source, staff, ref, day}
		conflict = "bukti tertunda sudah tercatat, aktivitas belum ada, atau tanggal mendahului aktivitas"
	case "batch":
		query = `INSERT INTO buku_batches(reference,day,name,ingredients,oil,packaging,labour,other,saleable_grams,source,staff_id)
			VALUES(?,?,?,?,?,?,?,?,?,?,?)`
		args = []any{ref, day, data["name"], number["ingredients"], number["oil"], number["packaging"], number["labour"], number["other"], number["grams"], source, staff}
	case "sale":
		query = `INSERT INTO buku_batch_sales(reference,batch_reference,day,grams,revenue,source,staff_id)
			SELECT ?,b.reference,?,?,?,?,? FROM buku_batches b WHERE b.reference=? AND b.day<=?
			AND ?+COALESCE((SELECT SUM(grams) FROM buku_batch_sales WHERE batch_reference=b.reference),0)<=b.saleable_grams`
		args = []any{ref, day, number["grams"], amount, source, staff, data["batch"], day, number["grams"]}
		conflict = "referensi sudah dipakai, batch belum ada, tanggal terlalu awal, atau berat melebihi hasil layak jual"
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
