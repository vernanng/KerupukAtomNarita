package httpserver

import (
	"fmt"
	"net/http"
	"strings"
)

const dokuLinkFailure = "Tautan pembayaran belum tersedia. Coba lagi dari pesanan ini."

func dokuLinkUnavailable(w http.ResponseWriter, r *http.Request, id int64) {
	if strings.Contains(r.Header.Get("Accept"), "text/html") {
		http.Redirect(w, r, fmt.Sprintf("/orders/%d?pembayaran=gagal", id), http.StatusSeeOther)
		return
	}
	http.Error(w, dokuLinkFailure, http.StatusBadGateway)
}
