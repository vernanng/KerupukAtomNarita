package httpserver

import (
	"fmt"
	"net/http"
	"strings"
)

const (
	dokuLinkFailure    = "Tautan pembayaran belum tersedia. Coba lagi dari pesanan ini."
	dokuPaymentPending = "Permintaan pembayaran sebelumnya masih diproses. Tunggu sebentar lalu coba lagi."
	dokuBonLinkFailure = "Tautan belum tersedia. Periksa status sebelum mencoba lagi."
)

// The resolution describes the next step, never a change in settlement.
// A completed refund or replacement is represented by the order status.
func paymentFollowUp(status string, held bool, choice, refundState string) string {
	if held && (status == "pending" || status == "expired") {
		return "contact_store"
	}
	if status == "late_paid" {
		switch choice {
		case "wait":
			return "awaiting_stock"
		case "refund":
			if refundState == "FAILED" {
				return "refund_failed"
			}
			return "refund_pending"
		}
	}
	return ""
}

func acceptsHTML(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "text/html")
}

func dokuLinkUnavailable(w http.ResponseWriter, r *http.Request, id int64) {
	if acceptsHTML(r) {
		http.Redirect(w, r, fmt.Sprintf("/orders/%d?pembayaran=gagal", id), http.StatusSeeOther)
		return
	}
	http.Error(w, dokuLinkFailure, http.StatusBadGateway)
}

func dokuBonLinkUnavailable(w http.ResponseWriter, r *http.Request, id int64) {
	if acceptsHTML(r) {
		http.Redirect(w, r, fmt.Sprintf("/bon/%d?pembayaran=gagal", id), http.StatusSeeOther)
		return
	}
	http.Error(w, dokuBonLinkFailure, http.StatusBadGateway)
}
