package httpserver

import (
	"database/sql"
	"errors"
	"net/http"
)

type buyerResolution struct {
	ID        int64  `json:"id"`
	Message   string `json:"message"`
	WaitDate  string `json:"wait_date"`
	CanRefund bool   `json:"can_refund"`
}

func (v resolution) progress() buyerResolution {
	result := buyerResolution{ID: v.ID}
	switch {
	case v.Status == "refunded":
		result.Message = "Pengembalian dana penuh sudah dikonfirmasi."
	case v.Status == "paid":
		result.Message = "Stok pengganti sudah disisihkan untuk pesanan ini."
	case v.Choice == "refund" && v.RefundState == "FAILED":
		result.Message = "Pengembalian dana gagal. Toko akan menindaklanjuti pembayaran ini."
	case v.Choice == "refund":
		result.Message = "Permintaan tercatat. Menunggu konfirmasi pengembalian dana penuh."
	case v.Choice == "wait":
		result.Message = "Anda memilih menunggu stok hingga " + v.OfferedDate + " (WIB)."
	case v.Status == "late_paid" && v.Reference != "" && v.Choice == "":
		result.CanRefund = true
		result.Message = "Tanggal stok pengganti belum tersedia. Anda bisa meminta pengembalian dana penuh."
		if v.canWait() {
			result.WaitDate = v.OfferedDate
			result.Message = "Pilih menunggu stok pengganti atau meminta pengembalian dana penuh."
		}
	default:
		result.Message = "Hubungi toko untuk menindaklanjuti pesanan ini."
	}
	return result
}

func (a iosOrderAPI) resolution(w http.ResponseWriter, r *http.Request) {
	b, id, ok := a.orderBuyer(w, r)
	if !ok {
		return
	}
	p := orderResolution{store: a.checkout.store}
	v := resolution{ID: id, buyer: b}
	err := p.loadResolution(r, &v)
	if err == nil && r.Method == http.MethodPost {
		var input struct {
			Choice string `json:"choice"`
			Date   string `json:"date"`
		}
		if !iosOrderInput(w, r, &input) {
			return
		}
		err = p.recordChoice(r, v, input.Choice, input.Date)
		if err == nil {
			err = p.loadResolution(r, &v)
		}
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		iosOrderError(w, 404, "order_not_found", "Pesanan tidak ditemukan.", nil)
	case errors.Is(err, errResolutionConflict):
		iosOrderError(w, 409, "resolution_changed", "Perbarui status dan periksa kembali pilihan Anda.", nil)
	case err != nil:
		iosOrderFault(w, err)
	default:
		iosOrderJSON(w, 200, v.progress())
	}
}
