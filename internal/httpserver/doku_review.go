package httpserver

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/doku"
)

const dokuReviewPath = "/admin/buku/doku"

type dokuReviewPage struct {
	Reference, Filter, Batch, Token, Message  string
	Admin, Production                         bool
	Payments                                  []dokuReviewPayment
	Events                                    []dokuReviewEvent
	Evidence                                  []dokuEvidenceNote
	Exceptions, PendingPayouts, PayoutHistory []buku.DokuPayout
	Conflicts, ReviewedConflicts              []buku.DokuConflict
}

type dokuReviewPayment struct {
	Journal                                                    buku.DokuJournal
	Order, Pickup, Due, Amount, At                             int64
	Reference, State, Channel, Kind, ProviderReference, Payout string
}

type dokuReviewEvent struct {
	Reference, ProviderReference, Outcome, Status, Currency string
	Order, Pickup, Due, Amount, At                          int64
}

type dokuEvidenceNote struct {
	ID, Actor, At, Reviewer, ReviewedAt int64
	Reference, Note, Review             string
}

func (p *dokuPayments) registerReview(mux *http.ServeMux, views *template.Template) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		_, role, ok := currentAccount(p.store, r)
		if !ok || (role != "staff" && role != "owner") {
			http.Error(w, "Akses staf diperlukan.", 403)
			return
		}
		now := time.Now()
		session := readCookieToken(r, sessionCookie)
		data := dokuReviewPage{Production: p.client.Production, Admin: mayAdministerLedger(p.store, r, role, now), Token: ledgerFormToken(session)}
		if r.Method == http.MethodPost {
			action := r.PathValue("form")
			if data.Production && action != "recheck" && action != "evidence" && action != "review" {
				http.Error(w, "Bukti pencairan simulasi hanya tersedia dalam mode Sandbox.", 403)
				return
			}
			if action != "recheck" && action != "evidence" && !data.Admin {
				http.Error(w, "Sesi pemilik terverifikasi diperlukan.", 403)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
			if err := r.ParseForm(); err != nil {
				http.Error(w, "Bukti tidak valid.", 400)
				return
			}
			if r.Header.Get("Sec-Fetch-Site") == "same-site" ||
				subtle.ConstantTimeCompare([]byte(data.Token), []byte(r.PostForm.Get("form_token"))) != 1 {
				http.Error(w, "Buka kembali Buku dan coba lagi.", 403)
				return
			}
			var err error
			if action == "recheck" {
				err = p.recheck(r.Context(), r.PostForm.Get("reference"))
			} else {
				err = buku.SaveDoku(r.Context(), p.store.DB, hash(session), action, r.PostForm, now)
			}
			switch {
			case err == nil:
				query := url.Values{"saved": {action}}
				anchor := ""
				if action == "recheck" || action == "evidence" {
					query.Set("ref", r.PostForm.Get("reference"))
				}
				if action == "bank" || action == "bank-correction" || action == "import" || action == "conflict" {
					anchor = "#pencairan"
				}
				http.Redirect(w, r, dokuReviewPath+"?"+query.Encode()+anchor, 303)
			case errors.Is(err, buku.ErrLedgerAccess):
				http.Error(w, err.Error(), 403)
			case errors.Is(err, buku.ErrInvalid), errors.Is(err, bon.ErrInvalid):
				http.Error(w, "Referensi atau bukti belum valid.", 400)
			case errors.Is(err, buku.ErrConflict), errors.Is(err, bon.ErrPending):
				http.Error(w, err.Error(), 409)
			default:
				http.Error(w, "Bukti DOKU belum dapat diproses.", 502)
			}
			return
		}
		data.Reference, data.Filter, data.Batch = r.URL.Query().Get("ref"), r.URL.Query().Get("status"), r.URL.Query().Get("batch")
		if (data.Reference != "" && !doku.ValidReference(data.Reference)) || (data.Batch != "" && !doku.ValidReference(data.Batch)) {
			http.Error(w, "Referensi tidak valid.", 400)
			return
		}
		data.Message = map[string]string{
			"recheck": "Hasil pemeriksaan DOKU diperbarui.", "evidence": "Bukti diajukan ke pemilik.",
			"review": "Telaah bukti disimpan.", "import": "Impor diproses. Pencairan yang cocok dijurnal otomatis.",
			"bank": "Bukti bank diproses. Pencairan yang cocok dijurnal otomatis.", "post": "Jurnal ditinjau dan diposkan.",
			"bank-correction": "Koreksi bukti bank disimpan dalam riwayat.",
			"conflict":        "Telaah konflik disimpan.",
		}[r.URL.Query().Get("saved")]
		if err := p.readReview(r, &data); err != nil {
			http.Error(w, "Laporan DOKU belum dapat dibuka.", 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.ExecuteTemplate(w, "buku-doku", data)
	}
	mux.HandleFunc("GET "+dokuReviewPath, handler)
	for _, action := range []string{"recheck", "evidence", "review", "import", "bank", "bank-correction", "post", "conflict"} {
		// Exact paths take precedence over the existing generic Buku route.
		mux.HandleFunc("POST "+dokuReviewPath+"/"+action, func(w http.ResponseWriter, r *http.Request) {
			r.SetPathValue("form", action)
			handler(w, r)
		})
	}
}

func readDokuRows(rows *sql.Rows, scan func() error) error {
	defer rows.Close()
	for rows.Next() {
		if err := scan(); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (p *dokuPayments) readReview(r *http.Request, page *dokuReviewPage) error {
	ctx := r.Context()
	rows, err := p.store.QueryContext(ctx, `SELECT a.reference,a.state,COALESCE(a.order_id,0),COALESCE(a.pickup_id,0),
		COALESCE(b.due,0),a.amount,COALESCE(d.happened_at,0),COALESCE(d.channel,''),COALESCE(d.kind,''),
		COALESCE(d.provider_reference,a.request_id),COALESCE(i.payout,''),COALESCE(j.id,0),COALESCE(j.day,'')
		FROM doku_attempts a LEFT JOIN bon_balances b ON b.id=a.pickup_id LEFT JOIN doku_activity d ON d.reference=a.reference
		LEFT JOIN doku_payout_items i ON i.provider_reference=d.provider_reference
		LEFT JOIN buku_journals j ON j.id=(SELECT candidate.id FROM doku_journal_documents l
			JOIN buku_journals candidate ON candidate.document_id=l.document_id WHERE l.kind=d.kind AND l.reference=d.provider_reference
			AND candidate.reverses IS NULL AND NOT EXISTS(SELECT 1 FROM buku_journals r WHERE r.reverses=candidate.id))
		WHERE (?='' OR a.reference=? OR d.provider_reference=? OR a.request_id=?) AND (?<>'pending' OR a.state='pending')
		AND (? NOT IN ('unmatched','amount_mismatch') OR EXISTS(
			SELECT 1 FROM doku_events e WHERE e.reference=a.reference AND e.outcome=?))
		ORDER BY a.created_at DESC,a.reference,d.id LIMIT 200`, page.Reference, page.Reference, page.Reference, page.Reference, page.Filter, page.Filter, page.Filter)
	if err != nil {
		return err
	}
	err = readDokuRows(rows, func() error {
		var v dokuReviewPayment
		if err := rows.Scan(&v.Reference, &v.State, &v.Order, &v.Pickup, &v.Due, &v.Amount, &v.At, &v.Channel, &v.Kind, &v.ProviderReference, &v.Payout, &v.Journal.ID, &v.Journal.Day); err != nil {
			return err
		}
		page.Payments = append(page.Payments, v)
		return nil
	})
	if err != nil {
		return err
	}
	rows, err = p.store.QueryContext(ctx, `SELECT e.reference,e.provider_reference,e.outcome,e.status,e.currency,e.amount,e.received_at,
		COALESCE(a.order_id,0),COALESCE(a.pickup_id,0),COALESCE(b.due,0)
		FROM doku_events e LEFT JOIN doku_attempts a ON a.reference=e.reference LEFT JOIN bon_balances b ON b.id=a.pickup_id
		WHERE (?='' OR e.reference=? OR e.provider_reference=?) AND e.outcome NOT IN ('verified','duplicate','observed')
		AND (? NOT IN ('unmatched','amount_mismatch') OR e.outcome=?) ORDER BY e.id DESC LIMIT 200`,
		page.Reference, page.Reference, page.Reference, page.Filter, page.Filter)
	if err != nil {
		return err
	}
	err = readDokuRows(rows, func() error {
		var v dokuReviewEvent
		if err := rows.Scan(&v.Reference, &v.ProviderReference, &v.Outcome, &v.Status, &v.Currency, &v.Amount, &v.At, &v.Order, &v.Pickup, &v.Due); err != nil {
			return err
		}
		page.Events = append(page.Events, v)
		return nil
	})
	if err != nil {
		return err
	}
	rows, err = p.store.QueryContext(ctx, `SELECT id,reference,evidence,actor_id,created_at,COALESCE(reviewed_by,0),COALESCE(reviewed_at,0),COALESCE(review,'')
		FROM doku_review_evidence WHERE ?='' OR reference=? ORDER BY id DESC LIMIT 200`, page.Reference, page.Reference)
	if err != nil {
		return err
	}
	err = readDokuRows(rows, func() error {
		var v dokuEvidenceNote
		if err := rows.Scan(&v.ID, &v.Reference, &v.Note, &v.Actor, &v.At, &v.Reviewer, &v.ReviewedAt, &v.Review); err != nil {
			return err
		}
		page.Evidence = append(page.Evidence, v)
		return nil
	})
	if err != nil || !page.Admin {
		return err
	}
	payouts, conflicts, err := buku.ReadDokuPayouts(ctx, p.store.DB, page.Batch)
	if err != nil {
		return err
	}
	for _, payout := range payouts {
		switch payout.Status {
		case "exception":
			page.Exceptions = append(page.Exceptions, payout)
		case "pending":
			page.PendingPayouts = append(page.PendingPayouts, payout)
		case "history":
			page.PayoutHistory = append(page.PayoutHistory, payout)
		}
	}
	for _, conflict := range conflicts {
		if conflict.Review == "" {
			page.Conflicts = append(page.Conflicts, conflict)
		} else {
			page.ReviewedConflicts = append(page.ReviewedConflicts, conflict)
		}
	}
	return nil
}

func (p dokuReviewPayment) Entity() string { return dokuEntity(p.Order, p.Pickup) }
func (e dokuReviewEvent) Entity() string   { return dokuEntity(e.Order, e.Pickup) }
func (p dokuReviewPayment) OrderURL() string {
	if p.Pickup != 0 {
		return fmt.Sprintf("/bon/%d", p.Pickup)
	}
	return staffOrderURL(p.Order)
}
func (p dokuReviewPayment) Verification() string {
	switch {
	case p.Kind == "refund":
		return "Pengembalian terverifikasi"
	case p.Kind == "payment":
		return "Pembayaran terverifikasi"
	case p.State == "expired":
		return "Kedaluwarsa"
	default:
		return "Menunggu verifikasi"
	}
}
func dokuOutcome(code string) string {
	if label := map[string]string{"unmatched": "Referensi belum cocok", "amount_mismatch": "Nominal berbeda",
		"currency_unconfirmed": "Mata uang belum terkonfirmasi", "currency_mismatch": "Mata uang berbeda", "reference_mismatch": "Referensi DOKU berbeda", "request_conflict": "Isi notifikasi berbeda",
		"balance_mismatch": "Sisa Bon tidak mencukupi", "state_mismatch": "Status pesanan berbeda", "refund_unconfirmed": "Pengembalian penuh belum terbukti",
		"unsupported_activity": "Jenis aktivitas perlu diperiksa", "time_missing": "Waktu DOKU belum diketahui", "channel_missing": "Kanal belum diketahui"}[code]; label != "" {
		return label
	}
	return code
}
func knownRupiah(amount sql.NullInt64) string {
	if !amount.Valid {
		return "Belum diketahui"
	}
	return rupiah(amount.Int64)
}
