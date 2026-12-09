package httpserver

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/sqlite"
)

func ledgerTitle(id string) string {
	switch id {
	case "bukti":
		return "Bukti akuntansi"
	case "jurnal":
		return "Jurnal dan saldo"
	case "pajak":
		return "Tinjauan pajak"
	default:
		return ""
	}
}

func mayAdministerLedger(store *sqlite.Store, r *http.Request, role string, now time.Time) bool {
	if role != "owner" {
		return false
	}
	admin, _, err := store.OwnerAccess(r.Context(), hash(readCookieToken(r, sessionCookie)), now.Unix(), now.Unix())
	if err != nil {
		log.Printf("buku owner session: %v", err)
	}
	return admin
}

func ledgerFormToken(session string) string {
	return hex.EncodeToString(hash("narita:buku-ledger:" + session))
}

var ledgerActions = map[string]string{
	"bukti": "bukti", "jurnal": "bukti", "kembalikan": "bukti", "balik": "jurnal", "tinjau": "pajak",
	buku.TaxProfileAction: "pajak", buku.UMKMAction: "pajak",
}

func serveLedger(w http.ResponseWriter, r *http.Request, store *sqlite.Store, views *template.Template, actor int64, role, id, title string, sandbox bool) {
	now := time.Now()
	admin := mayAdministerLedger(store, r, role, now)
	if id != "bukti" && !admin {
		http.Error(w, "Halaman ini memerlukan sesi pemilik terverifikasi.", http.StatusForbidden)
		return
	}
	w.Header().Set("Referrer-Policy", "same-origin")
	session := readCookieToken(r, sessionCookie)
	today := now.In(buku.WIB).Format(buku.Date)
	query := r.URL.Query()
	data := bukuPage{
		ID: id, DokuSandbox: sandbox, Today: today, Values: url.Values{}, LedgerAdmin: admin, Accounts: buku.LedgerAccounts,
		FormToken: ledgerFormToken(session), Report: buku.Report{Title: title},
	}
	if id == "jurnal" {
		data.Description = "Pembukuan belum lengkap. Saldo hanya mencakup jurnal yang dimasukkan di Buku. Saldo awal resmi, rekonsiliasi dan standar pelaporan Narita masih perlu dikonfirmasi."
	}
	if id == "pajak" {
		data.Description = "Kerupuk Atom Narita adalah UMKM keluarga. Gunakan profil dan bukti masa pajak untuk meninjau PPh Final UMKM."
	}
	for i := 1; i <= buku.JournalLineCount; i++ {
		data.LineNumbers = append(data.LineNumbers, i)
	}

	action := r.PathValue("form")
	if r.Method == http.MethodPost {
		if ledgerActions[action] != id {
			pageNotFound(w)
			return
		}
		if action != "bukti" && !admin {
			http.Error(w, "Tindakan ini memerlukan sesi pemilik terverifikasi.", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "Formulir tidak valid.", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
			subtle.ConstantTimeCompare([]byte(data.FormToken), []byte(r.PostForm.Get("form_token"))) != 1 {
			http.Error(w, "Buka kembali halaman Buku keuangan dan coba lagi.", http.StatusForbidden)
			return
		}
		query, data.Values = r.PostForm, r.PostForm
		data.OpenForm, data.FormID = action, query.Get("id")
	}
	data.From, data.Through = query.Get("dari"), query.Get("sampai")
	var month buku.Period
	var monthErr error
	if id == "pajak" && query.Get("masa") != "" {
		month, monthErr = buku.UMKMPeriod(query.Get("masa"), now)
		if monthErr == nil && data.From == "" && data.Through == "" {
			data.From, data.Through = month.From(), min(today, month.Through())
		}
	}
	if data.From == "" && data.Through == "" {
		data.From, data.Through = today[:8]+"01", today
	}
	period, err := buku.ParsePeriod(data.From, data.Through, now)
	if err != nil {
		period, _ = buku.ParsePeriod(today[:8]+"01", today, now)
		data.Links = bukuLinks(id, period, admin)
		data.Error = err.Error()
		renderBuku(w, views, http.StatusBadRequest, data)
		return
	}
	data.Links = bukuLinks(id, period, admin)
	status := http.StatusOK
	if id == "pajak" && month.Start.IsZero() {
		month, _ = buku.UMKMPeriod(period.From()[:7], now)
	}
	if monthErr != nil {
		status, data.Error = http.StatusBadRequest, monthErr.Error()
	}
	if r.Method == http.MethodPost {
		err := buku.SaveLedger(r.Context(), store.DB, hash(session), action, query, now)
		switch {
		case err == nil:
			day := query.Get("day")
			if (action == "bukti" || action == "balik") && (day < period.From() || day > period.Through()) {
				period, _ = buku.ParsePeriod(day, day, now)
			}
			target := bukuURL(id, period) + "&tersimpan=" + action + "#hasil-buku"
			if action == buku.UMKMAction {
				target = "/admin/buku/pajak?masa=" + month.From()[:7] + "&tersimpan=" + action + "#pph-umkm"
			}
			http.Redirect(w, r, target, http.StatusSeeOther)
			return
		case errors.Is(err, buku.ErrLedgerAccess):
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		case errors.Is(err, buku.ErrInvalid):
			status, data.Error = http.StatusBadRequest, err.Error()
		case errors.Is(err, buku.ErrConflict):
			status, data.Error = http.StatusConflict, err.Error()
			if action == buku.UMKMAction {
				data.OpenForm = ""
			}
		default:
			log.Printf("buku ledger write: %v", err)
			http.Error(w, "Catatan belum dapat disimpan.", http.StatusInternalServerError)
			return
		}
	} else {
		data.Message = map[string]string{
			"bukti": "Bukti diajukan.", "jurnal": "Jurnal disimpan.", "kembalikan": "Bukti dikembalikan.",
			"balik": "Jurnal pembalik disimpan.", "tinjau": "Telaah pajak disimpan.",
			buku.TaxProfileAction: "Profil pajak disimpan.", buku.UMKMAction: "Telaah PPh Final UMKM disimpan.",
		}[query.Get("tersimpan")]
	}
	result, err := buku.ReadLedger(r.Context(), store.DB, id, actor, admin, period, month, now)
	if err != nil {
		log.Printf("buku ledger read: %v", err)
		http.Error(w, "Laporan belum dapat dibuka.", http.StatusInternalServerError)
		return
	}
	if id == "pajak" && r.Method != http.MethodPost && query.Get("simulasi") == "1" {
		data.Values = query
		example, err := buku.SimulateFinalTax(query, now)
		if err == nil {
			result.TaxExample = &example
		} else {
			data.Error, status = err.Error(), http.StatusBadRequest
		}
	}
	data.Ledger, data.Totals = &result, result.Totals
	renderBuku(w, views, status, data)
}
