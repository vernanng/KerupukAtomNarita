package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/posdir"
	"example.com/go-web-app/internal/sqlite"
)

type apiErrorResponse struct {
	Error string `json:"error"`
}

type apiShopInfo struct {
	Name     string `json:"name"`
	Street   string `json:"street"`
	Area     string `json:"area"`
	PlusCode string `json:"plusCode"`
	MapsURL  string `json:"mapsUrl"`
}

type apiStorefrontVariant struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Shape       string `json:"shape"`
	Description string `json:"description"`
	ImagePath   string `json:"imagePath"`
	InStock     bool   `json:"inStock"`
	InStock500g bool   `json:"inStock500g"`
	InStock1Kg  bool   `json:"inStock1Kg"`
}

type apiStorefrontResponse struct {
	Shop               apiShopInfo            `json:"shop"`
	PricePerKg         int64                  `json:"pricePerKg"`
	PricePer500g       int64                  `json:"pricePer500g"`
	OnlinePaymentReady bool                   `json:"onlinePaymentReady"`
	KantorPosMinRateKg int64                  `json:"kantorPosMinRatePerKg"`
	Variants           []apiStorefrontVariant `json:"variants"`
}

type apiPostalDestination struct {
	Village      string `json:"village"`
	District     string `json:"district"`
	City         string `json:"city"`
	Province     string `json:"province"`
	PostalCode   string `json:"postalCode"`
	ProvinceCode string `json:"provinceCode"`
	RatePerKg    int64  `json:"ratePerKg"`
	ETADays      int    `json:"etaDays"`
	Selectable   bool   `json:"selectable"`
}

type apiShippingQuoteResponse struct {
	ProvinceCode string `json:"provinceCode"`
	ProvinceName string `json:"provinceName"`
	WeightKg     int64  `json:"weightKg"`
	WeightGrams  int64  `json:"weightGrams"`
	BillableKg   int64  `json:"billableKg"`
	RatePerKg    int64  `json:"ratePerKg"`
	ShippingCost int64  `json:"shippingCost"`
	ETADays      int    `json:"etaDays"`
}

type apiAdminOrder struct {
	ID            int64  `json:"id"`
	Total         int64  `json:"total"`
	Method        string `json:"method"`
	DeliveryLabel string `json:"deliveryLabel"`
	Status        string `json:"status"`
	CustomerLabel string `json:"customerLabel"`
	Items         string `json:"items"`
	Fulfillment   string `json:"fulfillment"`
}

type apiAdminStockLine struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Kg    int64  `json:"kg"`
	Grams int64  `json:"grams"`
	Level string `json:"level"`
}

type apiAdminOverviewResponse struct {
	OrdersReady     bool                `json:"ordersReady"`
	Filter          string              `json:"filter"`
	TotalActionable int                 `json:"totalActionable"`
	PickupCount     int                 `json:"pickupCount"`
	ShippingCount   int                 `json:"shippingCount"`
	FilteredTotal   int                 `json:"filteredTotal"`
	TotalStockKg    int64               `json:"totalStockKg"`
	TotalStockGrams int64               `json:"totalStockGrams"`
	LowStockCount   int                 `json:"lowStockCount"`
	SoldOutCount    int                 `json:"soldOutCount"`
	Orders          []apiAdminOrder     `json:"orders"`
	Stock           []apiAdminStockLine `json:"stock"`
}

type apiStockEditInput struct {
	Variant       string `json:"variant"`
	PreviousGrams *int64 `json:"previousGrams"`
	DesiredGrams  *int64 `json:"desiredGrams"`
	PreviousKg    *int64 `json:"previousKg"`
	DesiredKg     *int64 `json:"desiredKg"`
}

type apiStockUpdateRequest struct {
	Edits []apiStockEditInput `json:"edits"`
}

type apiStockUpdateResponse struct {
	Saved bool                `json:"saved"`
	Stock []apiAdminStockLine `json:"stock"`
}

type apiStockConflictResponse struct {
	Error string              `json:"error"`
	Stock []apiAdminStockLine `json:"stock"`
}

func writeJSON(w http.ResponseWriter, status int, lang string, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if lang != "" {
		w.Header().Set("Content-Language", lang)
	}
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json response: %v", err)
	}
}

func etagMatches(header, etag string) bool {
	if strings.TrimSpace(header) == "*" {
		return true
	}
	for header != "" {
		// Commas inside a quoted entity tag are part of the tag.
		tag := strings.TrimPrefix(strings.TrimLeft(header, " \t,"), "W/")
		if !strings.HasPrefix(tag, `"`) {
			return false
		}
		end := strings.IndexByte(tag[1:], '"')
		if end < 0 {
			return false
		}
		tag, header = tag[:end+2], strings.TrimLeft(tag[end+2:], " \t")
		if header != "" && header[0] != ',' {
			return false
		}
		if tag == etag {
			return true
		}
	}
	return false
}

func writeCacheableJSON(w http.ResponseWriter, r *http.Request, status int, lang, cacheControl string, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("marshal cacheable json: %v", err)
		writeJSON(w, http.StatusInternalServerError, lang, apiErrorResponse{Error: "Gagal menyusun respons."})
		return
	}
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", etag)
	if lang != "" {
		w.Header().Set("Content-Language", lang)
	}
	if etagMatches(strings.Join(r.Header.Values("If-None-Match"), ","), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		log.Printf("write cacheable json response: %v", err)
	}
}

func apiSessionToken(r *http.Request) string {
	if rawAuth := strings.TrimSpace(r.Header.Get("Authorization")); rawAuth != "" {
		if fields := strings.Fields(rawAuth); len(fields) == 2 &&
			strings.EqualFold(fields[0], "Bearer") && len(fields[1]) == 64 {
			return fields[1]
		}
		// Never fall back to a browser cookie when an explicit Authorization header is malformed.
		return ""
	}
	return readCookieToken(r, sessionCookie)
}

func requireAPIOwner(w http.ResponseWriter, r *http.Request, store *sqlite.Store) bool {
	tok := apiSessionToken(r)
	if tok == "" {
		writeJSON(w, http.StatusUnauthorized, "en", apiErrorResponse{Error: "Sign in to continue."})
		return false
	}
	now := time.Now().Unix()
	tokenHash := hash(tok)
	owner, _, err := store.OwnerAccess(r.Context(), tokenHash, now, now)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, "en", apiErrorResponse{Error: "Authentication service unavailable."})
		return false
	}
	if owner {
		return true
	}
	var hasSession bool
	err = store.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM sessions WHERE token_hash=? AND expires_at>?)", tokenHash, now).Scan(&hasSession)
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, "en", apiErrorResponse{Error: "Authentication service unavailable."})
		return false
	}
	if hasSession {
		writeJSON(w, http.StatusForbidden, "en", apiErrorResponse{Error: "Verified owner access is required."})
		return false
	}
	writeJSON(w, http.StatusUnauthorized, "en", apiErrorResponse{Error: "Sign in to continue."})
	return false
}

func stockLevelLabel(grams int64) string {
	switch {
	case grams <= 0:
		return "sold_out"
	case grams <= 5000:
		return "low"
	default:
		return "ok"
	}
}

func buildAdminStockLines(available map[string]int64) ([]apiAdminStockLine, string) {
	lines := make([]apiAdminStockLine, 0, len(products))
	for _, variant := range products {
		grams, ok := available[catalog.StorageKey(variant.Key)]
		if !ok {
			return []apiAdminStockLine{}, variant.Key
		}
		lines = append(lines, apiAdminStockLine{
			Key:   variant.Key,
			Name:  variant.Name,
			Kg:    grams / 1000,
			Grams: grams,
			Level: stockLevelLabel(grams),
		})
	}
	return lines, ""
}

func readAdminStockLines(ctx context.Context, store *sqlite.Store) ([]apiAdminStockLine, error) {
	available, err := store.OnlineStockGrams(ctx)
	if err != nil {
		return nil, err
	}
	lines, missing := buildAdminStockLines(available)
	if missing != "" {
		return nil, errors.New("missing online stock for " + missing)
	}
	return lines, nil
}

func registerMobileAPI(mux *http.ServeMux, store *sqlite.Store, onlineReady, includePending bool) {
	mux.HandleFunc("GET /api/v1/storefront", func(w http.ResponseWriter, r *http.Request) {
		shop, err := store.Shop(r.Context())
		if err != nil {
			log.Printf("mobile storefront shop: %v", err)
			writeJSON(w, http.StatusInternalServerError, "id", apiErrorResponse{Error: "Katalog tidak dapat dimuat."})
			return
		}
		availableGrams, err := store.OnlineStockGrams(r.Context())
		if err != nil {
			log.Printf("mobile storefront stock: %v", err)
			writeJSON(w, http.StatusInternalServerError, "id", apiErrorResponse{Error: "Katalog tidak dapat dimuat."})
			return
		}
		variants := make([]apiStorefrontVariant, 0, len(products))
		for _, item := range products {
			grams, ok := availableGrams[catalog.StorageKey(item.Key)]
			if !ok {
				log.Printf("mobile storefront missing stock for %s", item.Key)
				writeJSON(w, http.StatusInternalServerError, "id", apiErrorResponse{Error: "Katalog tidak dapat dimuat."})
				return
			}
			// Never expose exact online stock gram/kg counts on customer storefront endpoints.
			in500 := grams >= catalog.Pack500g
			in1Kg := grams >= catalog.Pack1Kg
			variants = append(variants, apiStorefrontVariant{
				Key:         item.Key,
				Name:        item.Name,
				Color:       item.Color,
				Shape:       item.Shape,
				Description: item.Description(),
				ImagePath:   "/static/" + item.Image,
				InStock:     in500,
				InStock500g: in500,
				InStock1Kg:  in1Kg,
			})
		}
		writeCacheableJSON(w, r, http.StatusOK, "id", "public, no-cache", apiStorefrontResponse{
			Shop: apiShopInfo{
				Name:     shop.Name,
				Street:   shop.Street,
				Area:     shop.Area,
				PlusCode: shop.PlusCode,
				MapsURL:  shop.MapsURL,
			},
			PricePerKg:         pricePerKg,
			PricePer500g:       pricePer500g,
			OnlinePaymentReady: onlineReady,
			KantorPosMinRateKg: kantorPosMinRatePerKg(),
			Variants:           variants,
		})
	})

	mux.HandleFunc("GET /api/v1/shipping/destinations", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("q")
		if !utf8.ValidString(q) || utf8.RuneCountInString(q) > 80 {
			writeJSON(w, http.StatusBadRequest, "id", apiErrorResponse{Error: "Pencarian tidak valid."})
			return
		}
		results := make([]apiPostalDestination, 0)
		for _, d := range posdir.Search(q) {
			item := apiPostalDestination{
				Village:    d.Village,
				District:   d.District,
				City:       d.City,
				Province:   d.Province,
				PostalCode: d.PostalCode,
			}
			for _, p := range kantorPosProvinces {
				if p.Name == d.Province && p.matchesPostalCode(d.PostalCode) {
					item.ProvinceCode = p.Code
					item.RatePerKg = p.RatePerKg
					item.ETADays = p.ETADays
					item.Selectable = true
					break
				}
			}
			results = append(results, item)
		}
		writeCacheableJSON(w, r, http.StatusOK, "id", "public, max-age=3600", results)
	})

	mux.HandleFunc("GET /api/v1/shipping/quote", func(w http.ResponseWriter, r *http.Request) {
		gramsRaw := strings.TrimSpace(r.URL.Query().Get("grams"))
		weightRaw := strings.TrimSpace(r.URL.Query().Get("weight"))
		var weightGrams int64
		var billableKg int64
		if gramsRaw != "" {
			grams, err := strconv.ParseInt(gramsRaw, 10, 64)
			if err != nil || grams < kantorPosMinGrams || grams > kantorPosMaxGrams {
				writeJSON(w, http.StatusBadRequest, "id", apiErrorResponse{Error: kantorPosWeightError})
				return
			}
			weightGrams = grams
			billableKg = catalog.BillableKg(grams)
		} else {
			weight, err := strconv.ParseInt(weightRaw, 10, 64)
			if err != nil || weight < kantorPosMinKg || weight > kantorPosMaxKg {
				writeJSON(w, http.StatusBadRequest, "id", apiErrorResponse{Error: kantorPosWeightError})
				return
			}
			weightGrams = weight * 1000
			billableKg = weight
		}
		prov, ok := lookupKantorPosProvince(r.URL.Query().Get("province"))
		if !ok {
			writeJSON(w, http.StatusBadRequest, "id", apiErrorResponse{Error: kantorPosProvinceError})
			return
		}
		writeCacheableJSON(w, r, http.StatusOK, "id", "public, max-age=3600", apiShippingQuoteResponse{
			ProvinceCode: prov.Code,
			ProvinceName: prov.Name,
			WeightKg:     billableKg,
			WeightGrams:  weightGrams,
			BillableKg:   billableKg,
			RatePerKg:    prov.RatePerKg,
			ShippingCost: billableKg * prov.RatePerKg,
			ETADays:      prov.ETADays,
		})
	})

	mux.HandleFunc("GET /api/v1/admin/overview", func(w http.ResponseWriter, r *http.Request) {
		if !requireAPIOwner(w, r, store) {
			return
		}
		rawFilter := strings.TrimSpace(r.URL.Query().Get("filter"))
		normalizedFilter := rawFilter
		displayFilter := rawFilter
		switch rawFilter {
		case "", "all":
			normalizedFilter = ""
			displayFilter = "all"
		case "pickup", "shipping":
		default:
			writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: "Invalid queue filter."})
			return
		}
		c := readConsoleFor(r.Context(), store, includePending, normalizedFilter)
		orders := make([]apiAdminOrder, 0, len(c.Orders))
		for _, o := range c.Orders {
			orders = append(orders, apiAdminOrder{
				ID:            o.ID,
				Total:         o.Total,
				Method:        o.Method,
				DeliveryLabel: adminDeliveryLabel(o.Method),
				Status:        o.Status,
				CustomerLabel: o.CustomerLabel,
				Items:         o.Items,
				Fulfillment:   o.Fulfillment,
			})
		}
		stockMap := make(map[string]int64, len(c.Stock))
		for _, s := range c.Stock {
			stockMap[catalog.StorageKey(s.Variant)] = s.Grams
		}
		stockLines := []apiAdminStockLine{}
		if c.Stock != nil {
			stockLines, _ = buildAdminStockLines(stockMap)
		}
		writeJSON(w, http.StatusOK, "en", apiAdminOverviewResponse{
			OrdersReady:     c.OrdersReady,
			Filter:          displayFilter,
			TotalActionable: c.TotalActionable,
			PickupCount:     c.PickupCount,
			ShippingCount:   c.ShippingCount,
			FilteredTotal:   c.FilteredTotal,
			TotalStockKg:    c.TotalStockKg,
			TotalStockGrams: c.TotalStockGrams,
			LowStockCount:   c.LowStockCount,
			SoldOutCount:    c.SoldOutCount,
			Orders:          orders,
			Stock:           stockLines,
		})
	})

	mux.HandleFunc("POST /api/v1/admin/stock", func(w http.ResponseWriter, r *http.Request) {
		if !requireAPIOwner(w, r, store) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		var req apiStockUpdateRequest
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: "Invalid stock update payload."})
			return
		}
		var trailing any
		if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
			writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: "Invalid stock update payload."})
			return
		}
		if len(req.Edits) == 0 || len(req.Edits) > len(products) {
			writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: invalidStockForm})
			return
		}
		writeConflict := func(message string) {
			latest, err := readAdminStockLines(r.Context(), store)
			if err != nil {
				log.Printf("mobile admin stock reload on conflict: %v", err)
				latest = []apiAdminStockLine{}
			}
			writeJSON(w, http.StatusConflict, "en", apiStockConflictResponse{Error: message, Stock: latest})
		}
		seen := make(map[string]bool, len(req.Edits))
		edits := make([]sqlite.StockGramsEdit, 0, len(req.Edits))
		legacy := false
		for _, item := range req.Edits {
			storageKey := catalog.StorageKey(strings.TrimSpace(item.Variant))
			if !catalog.ValidStorageKey(storageKey) || seen[storageKey] {
				writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: invalidStockForm})
				return
			}
			seen[storageKey] = true
			if item.PreviousKg != nil && item.DesiredKg != nil && item.PreviousGrams == nil && item.DesiredGrams == nil {
				legacy = true
				continue
			}
			if item.PreviousGrams == nil || item.DesiredGrams == nil || item.PreviousKg != nil || item.DesiredKg != nil {
				writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: invalidStockForm})
				return
			}
			previous, desired := *item.PreviousGrams, *item.DesiredGrams
			if previous < 0 || previous%500 != 0 || desired < 0 || desired%500 != 0 || desired > max(previous, sqlite.MaxStockGrams) {
				writeJSON(w, http.StatusBadRequest, "en", apiErrorResponse{Error: invalidStockForm})
				return
			}
			edits = append(edits, sqlite.StockGramsEdit{Variant: storageKey, PreviousGrams: previous, DesiredGrams: desired})
		}
		if legacy {
			writeConflict("Update the Narita app or use the web admin to edit stock.")
			return
		}
		if err := store.SaveStockGrams(r.Context(), edits); err != nil {
			if errors.Is(err, sqlite.ErrStockChanged) {
				writeConflict(conflictStockForm)
				return
			}
			log.Printf("mobile save online stock: %v", err)
			writeJSON(w, http.StatusInternalServerError, "en", apiErrorResponse{Error: "Could not save stock. Check the latest quantities before trying again."})
			return
		}
		latest, err := readAdminStockLines(r.Context(), store)
		if err != nil {
			log.Printf("mobile admin stock reload after save: %v", err)
			writeJSON(w, http.StatusInternalServerError, "en", apiErrorResponse{Error: "Could not load stock."})
			return
		}
		writeJSON(w, http.StatusOK, "en", apiStockUpdateResponse{
			Saved: true,
			Stock: latest,
		})
	})
}
