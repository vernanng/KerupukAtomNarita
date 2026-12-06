package httpserver

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/xendit"
)

func (p *payments) confirmBon(ctx context.Context, session xendit.Session) error {
	ledger := bon.Store{DB: p.store.DB}
	err := ledger.ConfirmAttempt(ctx, session.Reference, session.ID, session.PaymentID, session.Amount)
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, bon.ErrInvalid) || errors.Is(err, bon.ErrAmount) || errors.Is(err, bon.ErrState) {
		return errPaymentMismatch
	}
	return err
}

func (p *payments) payBon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	account, _, ok := currentAccount(p.store, r)
	if !ok {
		http.Error(w, "Masuk untuk membayar.", 401)
		return
	}
	if !p.configured() {
		http.Error(w, "Pembayaran belum tersedia.", 503)
		return
	}
	id, err := bonID(r)
	if err != nil {
		bonError(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if err = r.ParseForm(); err != nil {
		bonError(w, bon.ErrInvalid)
		return
	}
	amount, err := bonNumber(r.PostForm.Get("amount"))
	if err != nil {
		bonError(w, err)
		return
	}
	nonce, err := token()
	if err != nil {
		bonError(w, err)
		return
	}
	ledger := bon.Store{DB: p.store.DB}
	a, err := ledger.StartAttempt(r.Context(), account, id, amount, "bon-"+nonce)
	if err != nil {
		bonError(w, err)
		return
	}
	if a.State == "open" {
		http.Redirect(w, r, a.URL, 303)
		return
	}
	session, err := p.client.CreateSession(r.Context(), a.Reference, amount, time.Now().Add(time.Hour), fmt.Sprintf("%s/bon/%d", p.origin, id))
	if err != nil || session.BusinessID != p.business {
		http.Error(w, "Tautan belum tersedia. Coba lagi setelah satu menit.", 502)
		return
	}
	if err = ledger.PublishAttempt(r.Context(), a.Reference, session.ID, session.URL); err != nil {
		bonError(w, err)
		return
	}
	http.Redirect(w, r, session.URL, 303)
}

func (p *payments) checkBon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	account, role, ok := currentAccount(p.store, r)
	if !ok {
		http.Error(w, "Masuk untuk memeriksa cicilan.", 401)
		return
	}
	if role == "owner" || role == "staff" {
		http.Error(w, "Pemeriksaan cicilan Xendit dari alat toko sudah dihentikan.", http.StatusGone)
		return
	}
	id, err := bonID(r)
	if err != nil {
		bonError(w, err)
		return
	}
	ledger := bon.Store{DB: p.store.DB}
	pickup, err := ledger.Pickup(r.Context(), id)
	if err != nil {
		bonError(w, err)
		return
	}
	if pickup.AccountID != account {
		pageNotFound(w)
		return
	}
	a, err := ledger.ActiveAttempt(r.Context(), id)
	if errors.Is(err, sql.ErrNoRows) {
		bonRedirect(w, r, id)
		return
	}
	if err != nil {
		bonError(w, err)
		return
	}
	if a.State != "open" {
		bonError(w, bon.ErrPending)
		return
	}
	if !p.configured() {
		http.Error(w, "Pembayaran belum tersedia.", 503)
		return
	}
	session, err := p.client.GetSession(r.Context(), a.SessionID)
	if err != nil || session.BusinessID != p.business || session.Reference != a.Reference || session.Amount != a.Amount || session.Currency != "IDR" || session.Type != "PAY" {
		http.Error(w, "Status pembayaran belum bisa dipastikan.", 502)
		return
	}
	switch session.Status {
	case "COMPLETED":
		err = p.confirmBon(r.Context(), session)
	case "EXPIRED", "CANCELED":
		err = ledger.ExpireAttempt(r.Context(), a.Reference, a.SessionID)
	case "ACTIVE":
	default:
		http.Error(w, "Status pembayaran belum bisa dipastikan.", 502)
		return
	}
	if err != nil {
		bonError(w, err)
		return
	}
	bonRedirect(w, r, id)
}
