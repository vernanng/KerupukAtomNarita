package httpserver

import (
	"database/sql"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"time"

	"example.com/go-web-app/internal/bon"
	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const bonPricePerKg int64 = 80000

func bonRequestsOpen() bool { return os.Getenv("NARITA_BON_REQUESTS_ENABLED") == "true" }

type bonQuantity struct {
	Key, Name string
	Kg        int64
}

type bonPage struct {
	Staff, Owner             bool
	RequestsOpen             bool
	Key, Phone, CustomerName string
	AccountID, Next          int64
	Limit                    bon.Limit
	Quantities               []bonQuantity
	Pickups                  []bon.Pickup
	Pickup                   bon.Pickup
	Receipts                 []bon.Receipt
	PaymentHeld              bool
	Sandbox, DokuReady       bool
	Doku                     []paymentDetails
	PendingDoku              paymentDetails
}

type bonHTTP struct {
	db      *sqlite.Store
	ledger  bon.Store
	views   *template.Template
	sandbox *dokuPayments
}

type bonHandler func(http.ResponseWriter, *http.Request, int64, string) error

func registerBon(mux *http.ServeMux, db *sqlite.Store, views *template.Template, sandbox *dokuPayments) {
	b := bonHTTP{db, bon.Store{DB: db.DB}, views, sandbox}
	b.route(mux, "GET /bon", false, b.customer)
	b.route(mux, "POST /bon", false, b.online)
	b.route(mux, "GET /bon/{id}", false, b.detail)
	b.route(mux, "GET /admin/bon", true, b.staff)
	b.route(mux, "POST /admin/bon/pelanggan", true, b.findCustomer)
	b.route(mux, "POST /admin/bon/izin", true, b.authorization)
	b.route(mux, "POST /admin/bon", true, b.counter)
	b.route(mux, "POST /admin/bon/{id}/setujui", true, b.approve)
	b.route(mux, "POST /admin/bon/{id}/batal", true, b.cancel)
	b.route(mux, "POST /admin/bon/{id}/serahkan", true, b.handover)
	b.route(mux, "POST /admin/bon/{id}/cicilan", true, b.repay)
}

func (b bonHTTP) route(mux *http.ServeMux, pattern string, staff bool, handler bonHandler) {
	mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		actor, role, ok := currentAccount(b.db, r)
		if !ok {
			if r.Method == http.MethodGet {
				loginRedirect(w, r, r.URL.RequestURI(), "")
			} else {
				http.Error(w, "Masuk untuk mengelola bon.", http.StatusUnauthorized)
			}
			return
		}
		if staff && role != "owner" && role != "staff" {
			http.Error(w, adminWording(w, bon.ErrPermission.Error(), "This account does not have permission."), 403)
			return
		}
		if r.Method == http.MethodPost {
			r.Body = http.MaxBytesReader(w, r.Body, 16384)
			if err := r.ParseForm(); err != nil {
				http.Error(w, adminWording(w, "Formulir tidak valid.", "The form is invalid."), 400)
				return
			}
		}
		if err := handler(w, r, actor, role); err != nil {
			bonError(w, err)
		}
	})
}
func bonError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		http.Error(w, adminWording(w, "Bon atau akun tidak ditemukan.", "Bon or account not found."), 404)
	case errors.Is(err, bon.ErrPermission):
		http.Error(w, adminWording(w, bon.ErrPermission.Error(), "This account does not have permission."), 403)
	case errors.Is(err, bon.ErrInvalid):
		http.Error(w, adminWording(w, bon.ErrInvalid.Error(), "The Bon details are invalid."), 400)
	case errors.Is(err, bon.ErrState), errors.Is(err, bon.ErrCapacity), errors.Is(err, bon.ErrAmount), errors.Is(err, bon.ErrPending), errors.Is(err, bon.ErrStock):
		text := err.Error()
		if w.Header().Get("Content-Language") == "en" {
			switch {
			case errors.Is(err, bon.ErrState):
				text = "This action is unavailable in the current Bon state."
			case errors.Is(err, bon.ErrCapacity):
				text = "The customer's Bon limit is too low."
			case errors.Is(err, bon.ErrAmount):
				text = "The amount exceeds the available balance."
			case errors.Is(err, bon.ErrPending):
				text = "A previous payment is still pending."
			case errors.Is(err, bon.ErrStock):
				text = "There is insufficient online stock."
			}
		}
		http.Error(w, text, 409)
	default:
		log.Printf("bon: %v", err)
		http.Error(w, adminWording(w, "Bon belum bisa diproses.", "Could not process this Bon."), 500)
	}
}
func bonNumber(raw string) (int64, error) {
	i, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || i < 0 {
		return 0, bon.ErrInvalid
	}
	return i, nil
}

func readBonQuantities(values url.Values, controls ...string) ([]bonQuantity, error) {
	if !validQuantityFields(values, controls...) {
		return nil, bon.ErrInvalid
	}
	quantities := make([]bonQuantity, 0, len(products))
	for _, product := range products {
		quantity := bonQuantity{Key: product.Key, Name: product.Name}
		input := quantityValues(values, product)
		if len(input) > 1 {
			return nil, bon.ErrInvalid
		}
		if len(input) == 1 && input[0] != "" {
			kg, err := strconv.ParseUint(input[0], 10, 32)
			if err != nil {
				return nil, bon.ErrInvalid
			}
			quantity.Kg = int64(kg)
		}
		quantities = append(quantities, quantity)
	}
	return quantities, nil
}

func bonID(r *http.Request) (int64, error) {
	id, e := bonNumber(r.PathValue("id"))
	if e != nil || id == 0 {
		return 0, sql.ErrNoRows
	}
	return id, nil
}
func bonRedirect(w http.ResponseWriter, r *http.Request, id int64) {
	http.Redirect(w, r, fmt.Sprintf("/bon/%d", id), http.StatusSeeOther)
}
func (b bonHTTP) render(w http.ResponseWriter, name string, data bonPage) error {
	key, err := token()
	if err != nil {
		return err
	}
	data.Key = key
	data.Sandbox = b.sandbox != nil
	data.DokuReady = data.Sandbox && b.sandbox.ready
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	return b.views.ExecuteTemplate(w, name, data)
}
func (b bonHTTP) customer(w http.ResponseWriter, r *http.Request, actor int64, role string) error {
	return b.account(w, r, actor, false, role)
}
func (b bonHTTP) staff(w http.ResponseWriter, r *http.Request, actor int64, role string) error {
	var customer int64
	var err error
	if raw := r.URL.Query().Get("pelanggan"); raw != "" {
		customer, err = bonNumber(raw)
		if err != nil {
			return err
		}
	}
	return b.account(w, r, customer, true, role)
}
func (b bonHTTP) account(w http.ResponseWriter, r *http.Request, id int64, staff bool, role string) error {
	data := bonPage{Staff: staff, Owner: role == "owner", AccountID: id, RequestsOpen: bonRequestsOpen()}
	var err error
	if data.RequestsOpen && (staff || id > 0) {
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return bon.ErrInvalid
		}
		data.Quantities, err = readBonQuantities(query, "pelanggan", "sebelum", "lang")
		if err != nil {
			return err
		}
	}
	if id > 0 {
		data.Limit, err = b.ledger.Limit(r.Context(), id)
		if err != nil {
			return err
		}
		if err = b.db.QueryRowContext(r.Context(), "SELECT COALESCE(phone,''),customer_name FROM accounts WHERE id=?", id).Scan(&data.Phone, &data.CustomerName); err != nil {
			return err
		}
	}
	var before int64
	if raw := r.URL.Query().Get("sebelum"); raw != "" {
		before, err = bonNumber(raw)
		if err != nil {
			return err
		}
	}
	data.Pickups, err = b.ledger.List(r.Context(), id, before)
	if err != nil {
		return err
	}
	if len(data.Pickups) == 50 {
		data.Next = data.Pickups[49].ID
	}
	return b.render(w, "bon-account", data)
}
func (b bonHTTP) findCustomer(w http.ResponseWriter, r *http.Request, _ int64, _ string) error {
	id, err := findAccount(r.Context(), b.db, r.PostForm.Get("account_id"), r.PostForm.Get("phone"), "")
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/bon?pelanggan=%d", id), 303)
	return nil
}
func (b bonHTTP) authorization(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	customer, err := bonNumber(r.PostForm.Get("customer"))
	if err != nil {
		return err
	}
	kg, err := bonNumber(r.PostForm.Get("kg"))
	if err != nil {
		return err
	}
	switch r.PostForm.Get("mode") {
	case "standing":
		err = b.ledger.SetLimit(r.Context(), actor, customer, kg)
	case "once":
		err = b.ledger.AllowOnce(r.Context(), actor, customer, kg)
	default:
		return bon.ErrInvalid
	}
	if err != nil {
		return err
	}
	http.Redirect(w, r, fmt.Sprintf("/admin/bon?pelanggan=%d", customer), 303)
	return nil
}
func (b bonHTTP) counter(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	customer, err := bonNumber(r.PostForm.Get("customer"))
	if err != nil {
		return err
	}
	return b.request(w, r, actor, customer, "counter", bonPricePerKg, "customer")
}

func (b bonHTTP) online(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	return b.request(w, r, actor, actor, "online", pricePerKg)
}

func (b bonHTTP) request(w http.ResponseWriter, r *http.Request, actor, customer int64, source string, unitPrice int64, controls ...string) error {
	if !bonRequestsOpen() {
		http.Error(w, adminWording(w, "Pengajuan bon baru ditutup.", "New Bon requests are closed."), http.StatusForbidden)
		return nil
	}
	if r.URL.RawQuery != "" {
		return bon.ErrInvalid
	}
	quantities, err := readBonQuantities(r.PostForm, append(controls, "key")...)
	if err != nil {
		return err
	}
	var lines []bon.Line
	for _, quantity := range quantities {
		if quantity.Kg > 0 {
			lines = append(lines, bon.Line{Variant: catalog.StorageKey(quantity.Key), Kg: quantity.Kg, UnitPrice: unitPrice})
		}
	}
	id, err := b.ledger.Create(r.Context(), actor, customer, source, r.PostForm.Get("key"), lines)
	if err == nil {
		bonRedirect(w, r, id)
	}
	return err
}
func (b bonHTTP) detail(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	id, err := bonID(r)
	if err != nil {
		return err
	}
	owner, err := verifiedOwner(b.db, r)
	if err != nil {
		return err
	}
	if owner {
		w.Header().Set("Content-Language", "en")
	}
	data := bonPage{Staff: owner, Owner: owner}
	data.Pickup, err = b.ledger.Pickup(r.Context(), id)
	if err != nil {
		return err
	}
	if !data.Staff && actor != data.Pickup.AccountID {
		return sql.ErrNoRows
	}
	data.AccountID = data.Pickup.AccountID
	data.Receipts, err = b.ledger.Receipts(r.Context(), id)
	if err != nil {
		return err
	}
	data.PaymentHeld, err = b.ledger.HistoricalPaymentPending(r.Context(), id)
	if err != nil {
		return err
	}
	data.Doku, data.PendingDoku, err = bonDokuDetails(r.Context(), b.db, id)
	if err != nil {
		return err
	}
	if len(data.Doku) != 0 {
		data.Receipts = slices.DeleteFunc(data.Receipts, func(receipt bon.Receipt) bool { return receipt.Channel == "doku" })
	}
	return b.render(w, "bon-detail", data)
}
func (b bonHTTP) approve(w http.ResponseWriter, r *http.Request, actor int64, role string) error {
	if role != "owner" {
		return bon.ErrPermission
	}
	id, err := bonID(r)
	if err != nil {
		return err
	}
	var limit *int64
	switch r.PostForm.Get("mode") {
	case "once":
	case "standing":
		n, err := bonNumber(r.PostForm.Get("kg"))
		if err != nil {
			return err
		}
		limit = &n
	default:
		return bon.ErrInvalid
	}
	if err = b.db.ExpireOrders(r.Context(), time.Now().Unix()); err != nil {
		return err
	}
	if err = b.ledger.Approve(r.Context(), actor, id, limit); err != nil {
		return err
	}
	bonRedirect(w, r, id)
	return nil
}
func (b bonHTTP) cancel(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	id, err := bonID(r)
	if err != nil {
		return err
	}
	if err = b.ledger.Cancel(r.Context(), actor, id); err != nil {
		return err
	}
	bonRedirect(w, r, id)
	return nil
}
func (b bonHTTP) handover(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	id, err := bonID(r)
	if err != nil {
		return err
	}
	paid, err := bonNumber(r.PostForm.Get("paid"))
	if err != nil {
		return err
	}
	if err = b.ledger.Handover(r.Context(), actor, id, paid, r.PostForm.Get("channel")); err != nil {
		return err
	}
	bonRedirect(w, r, id)
	return nil
}
func (b bonHTTP) repay(w http.ResponseWriter, r *http.Request, actor int64, _ string) error {
	id, err := bonID(r)
	if err != nil {
		return err
	}
	amount, err := bonNumber(r.PostForm.Get("amount"))
	if err != nil {
		return err
	}
	if err = b.ledger.RecordPayment(r.Context(), actor, id, amount, r.PostForm.Get("channel"), r.PostForm.Get("key")); err != nil {
		return err
	}
	bonRedirect(w, r, id)
	return nil
}
