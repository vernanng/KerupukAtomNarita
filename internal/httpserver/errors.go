package httpserver

import "net/http"

func pageNotFound(w http.ResponseWriter) {
	http.Error(w, "Halaman tidak ditemukan.", http.StatusNotFound)
}

// Localize errors produced by net/http itself while retaining headers like Allow
// and Content-Range. Application handlers supply their own messages.
func localizeHTTPError(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(&httpErrorWriter{ResponseWriter: w}, r)
	})
}

type httpErrorWriter struct {
	http.ResponseWriter
	localized bool
}

func (w *httpErrorWriter) WriteHeader(status int) {
	var message string
	switch status {
	case http.StatusBadRequest:
		message = "Permintaan tidak valid."
	case http.StatusForbidden:
		message = "Akses ditolak."
	case http.StatusNotFound:
		message = "Halaman tidak ditemukan."
	case http.StatusMethodNotAllowed:
		message = "Metode permintaan tidak diizinkan."
	case http.StatusRequestedRangeNotSatisfiable:
		message = "Rentang data yang diminta tidak tersedia."
	case http.StatusInternalServerError:
		message = "Halaman belum dapat dimuat. Silakan coba lagi."
	default:
		w.ResponseWriter.WriteHeader(status)
		return
	}
	w.localized = true
	w.Header().Set("Content-Language", "id")
	http.Error(w.ResponseWriter, message, status)
}

func (w *httpErrorWriter) Write(body []byte) (int, error) {
	if w.localized {
		return len(body), nil
	}
	return w.ResponseWriter.Write(body)
}
