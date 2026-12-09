package httpserver

import (
	"bytes"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"time"

	"example.com/go-web-app/internal/buku"
	"example.com/go-web-app/internal/sqlite"
)

const bukuPath = "/admin/buku"

type bukuLink struct {
	ID, Label, URL string
}

type bukuPage struct {
	ID, From, Through, Today string
	Message, Error, OpenForm string
	Links                    []bukuLink
	buku.Report
	Forms       []buku.EntryForm
	Values      url.Values
	Ledger      *buku.LedgerPage
	LedgerAdmin bool
	DokuSandbox bool
	FormToken   string
	FormID      string
	LineNumbers []int
	Accounts    []buku.Option
}

func (bukuPage) UMKMAmounts() []struct{ Name, Label string } { return buku.UMKMAmounts }

func (p bukuPage) UMKMValues() url.Values {
	if p.OpenForm == buku.UMKMAction && p.Error != "" {
		return p.Values
	}
	review := p.Ledger.UMKM.Latest()
	values := review.Values()
	if review.EvidenceVersion != p.Ledger.UMKM.EvidenceVersion {
		values.Del("complete")
	}
	return values
}

func (bukuPage) TaxProfileChoices() []buku.TaxProfileChoice  { return buku.TaxProfileChoices }
func (bukuPage) TaxProfileDates() []buku.TaxProfileDateField { return buku.TaxProfileDates }

func bukuURL(report string, p buku.Period) string {
	return bukuPath + "/" + report + "?" + url.Values{"dari": {p.From()}, "sampai": {p.Through()}}.Encode()
}

func registerBuku(mux *http.ServeMux, store *sqlite.Store, views *template.Template, sandbox bool) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		id := r.PathValue("report")
		if id == "" {
			id = "bon"
		}
		title, ledger := buku.Title(id), ledgerTitle(id)
		if title == "" && ledger == "" {
			pageNotFound(w)
			return
		}
		actor, role, ok := currentAccount(store, r)
		if !ok {
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				loginRedirect(w, r, r.URL.RequestURI(), "")
			} else {
				http.Error(w, "Sign in as the verified owner to record evidence.", http.StatusUnauthorized)
			}
			return
		}
		if role != "staff" && role != "owner" {
			http.Error(w, "Verified owner access is required.", http.StatusForbidden)
			return
		}
		if ledger != "" {
			serveLedger(w, r, store, views, actor, role, id, ledger, sandbox)
			return
		}
		now := time.Now()
		data := bukuPage{ID: id, DokuSandbox: sandbox, Today: now.In(buku.WIB).Format(buku.Date), Forms: buku.Forms(id)}
		query := r.URL.Query()
		data.From, data.Through = query.Get("dari"), query.Get("sampai")
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
			if err := r.ParseForm(); err != nil {
				http.Error(w, "The evidence form is invalid.", http.StatusBadRequest)
				return
			}
			data.Values = r.PostForm
			data.OpenForm = r.PathValue("form")
			data.From, data.Through = r.PostForm.Get("dari"), r.PostForm.Get("sampai")
		}
		period, err := buku.ParsePeriod(data.From, data.Through, now)
		status := http.StatusOK
		if err != nil {
			status, data.Error = http.StatusBadRequest, err.Error()
			// Keep the submitted dates visible so staff can correct the range.
			period, _ = buku.ParsePeriod("", "", now)
			data.Forms = nil
			data.Title = title
		} else {
			data.From, data.Through = period.From(), period.Through()
			if r.Method == http.MethodPost {
				err = buku.Record(r.Context(), store.DB, actor, id, data.OpenForm, r.PostForm, data.Today)
				switch {
				case err == nil:
					http.Redirect(w, r, bukuURL(id, period)+"&tersimpan=1", http.StatusSeeOther)
					return
				case errors.Is(err, buku.ErrConflict):
					status, data.Error = http.StatusConflict, err.Error()
				case errors.Is(err, buku.ErrInvalid):
					status, data.Error = http.StatusBadRequest, err.Error()
				default:
					log.Printf("buku write: %v", err)
					http.Error(w, "Could not save evidence.", http.StatusInternalServerError)
					return
				}
			} else if query.Get("tersimpan") == "1" {
				data.Message = "Evidence saved. Adjust the date filter if it falls outside this period."
			}
			data.Report, err = buku.Read(r.Context(), store.DB, id, period)
			if err != nil {
				log.Printf("buku report: %v", err)
				http.Error(w, "Could not open the report.", http.StatusInternalServerError)
				return
			}
		}
		data.Links = bukuLinks(id, period, mayAdministerLedger(store, r, role, now))
		renderBuku(w, views, status, data)
	}
	mux.HandleFunc("GET "+bukuPath, handler)
	mux.HandleFunc("GET "+bukuPath+"/{report}", handler)
	mux.HandleFunc("POST "+bukuPath+"/{report}/{form}", handler)
}

func bukuLinks(current string, p buku.Period, admin bool) []bukuLink {
	var links []bukuLink
	for _, id := range []string{"bon", "kas", "hpp", "bukti", "jurnal", "pajak"} {
		if (id == "jurnal" || id == "pajak") && !admin {
			continue
		}
		title := buku.Title(id)
		if title == "" {
			title = ledgerTitle(id)
		}
		path := bukuURL(id, p)
		if ledgerTitle(current) == "" && ledgerTitle(id) != "" {
			path = bukuPath + "/" + id
		}
		links = append(links, bukuLink{id, title, path})
	}
	return links
}

func renderBuku(w http.ResponseWriter, views *template.Template, status int, data bukuPage) {
	var rendered bytes.Buffer
	if err := views.ExecuteTemplate(&rendered, "buku", data); err != nil {
		log.Printf("buku template: %v", err)
		http.Error(w, "Could not open the report.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = rendered.WriteTo(w)
}
