package httpserver

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Google  string     `xml:"xmlns:g,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Items       []rssItem `xml:"item"`
}

type rssShipping struct {
	Country string `xml:"g:country"`
	Service string `xml:"g:service"`
	Price   string `xml:"g:price"`
}

type rssItem struct {
	ID                     string        `xml:"g:id"`
	ItemGroupID            string        `xml:"g:item_group_id"`
	Title                  string        `xml:"g:title"`
	Description            string        `xml:"g:description"`
	Link                   string        `xml:"g:link"`
	ImageLink              string        `xml:"g:image_link"`
	Availability           string        `xml:"g:availability"`
	Condition              string        `xml:"g:condition"`
	Price                  string        `xml:"g:price"`
	Brand                  string        `xml:"g:brand"`
	MPN                    string        `xml:"g:mpn"`
	IdentifierExists       string        `xml:"g:identifier_exists"`
	Color                  string        `xml:"g:color"`
	GoogleProductCategory  string        `xml:"g:google_product_category"`
	ProductType            string        `xml:"g:product_type"`
	UnitPricingMeasure     string        `xml:"g:unit_pricing_measure"`
	UnitPricingBaseMeasure string        `xml:"g:unit_pricing_base_measure"`
	Adult                  string        `xml:"g:adult"`
	IsBundle               string        `xml:"g:is_bundle"`
	ShippingWeight         string        `xml:"g:shipping_weight"`
	ShippingLabel          string        `xml:"g:shipping_label"`
	MinHandlingTime        int           `xml:"g:min_handling_time"`
	MaxHandlingTime        int           `xml:"g:max_handling_time"`
	MinTransitTime         int           `xml:"g:min_transit_time"`
	MaxTransitTime         int           `xml:"g:max_transit_time"`
	Shipping               []rssShipping `xml:"g:shipping"`
	CustomLabel0           string        `xml:"g:custom_label_0"`
	CustomLabel1           string        `xml:"g:custom_label_1"`
	CustomLabel2           string        `xml:"g:custom_label_2"`
}

func loadCatalogStock(w http.ResponseWriter, r *http.Request, store *sqlite.Store) (map[string]int64, bool) {
	stock, err := store.OnlineStockGrams(r.Context())
	if err != nil {
		http.Error(w, "Katalog belum dapat dimuat.", http.StatusServiceUnavailable)
		return nil, false
	}
	return stock, true
}

func registerCatalogFeeds(mux *http.ServeMux, store *sqlite.Store, shop sqlite.Shop, origin string, gcfg googleConfig) {
	if origin == "" {
		return
	}

	mux.HandleFunc("GET /feeds/products.xml", func(w http.ResponseWriter, r *http.Request) {
		stock, ok := loadCatalogStock(w, r, store)
		if !ok {
			return
		}
		items := make([]rssItem, 0, len(products)*2)
		for _, item := range products {
			grams := stock[catalog.StorageKey(item.Key)]
			for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
				packKey := catalog.PackKey(item.Key, packGrams)
				availability := "out_of_stock"
				if grams >= packGrams {
					availability = "in_stock"
				}
				items = append(items, rssItem{
					ID:                     item.PackID(packGrams),
					ItemGroupID:            storefrontProductGroup,
					Title:                  item.PackTitle(packGrams),
					Description:            item.Description(),
					Link:                   origin + "/produk/" + packKey,
					ImageLink:              origin + "/static/" + item.FeedImage,
					Availability:           availability,
					Condition:              "new",
					Price:                  fmt.Sprintf("%d IDR", item.PackPrice(packGrams)),
					Brand:                  "Narita",
					MPN:                    packKey,
					IdentifierExists:       "no",
					Color:                  item.Color,
					GoogleProductCategory:  storeCategory,
					ProductType:            storeProductType,
					UnitPricingMeasure:     item.PackLabel(packGrams),
					UnitPricingBaseMeasure: "1 kg",
					Adult:                  "no",
					IsBundle:               "no",
					ShippingWeight:         item.PackLabel(packGrams),
					ShippingLabel:          "moro-pickup-kantor-pos-or-20kg-cargo",
					MinHandlingTime:        0,
					MaxHandlingTime:        1,
					MinTransitTime:         4,
					MaxTransitTime:         14,
					Shipping: []rssShipping{
						{
							Country: "ID",
							Service: "Ambil di toko Narita, Moro",
							Price:   "0 IDR",
						},
						{
							Country: "ID",
							Service: "Pos Indonesia (Pos Reguler · 500 g-50 kg seluruh Indonesia)",
							Price:   fmt.Sprintf("%d IDR", kantorPosMaxRatePerKg()),
						},
					},
					CustomLabel0: "ikan-tenggiri",
					CustomLabel1: "buatan-moro",
					CustomLabel2: strings.ToLower(item.Shape),
				})
			}
		}

		var buf bytes.Buffer
		buf.WriteString(xml.Header)
		enc := xml.NewEncoder(&buf)
		enc.Indent("", "  ")
		if err := enc.Encode(rssFeed{
			Version: "2.0",
			Google:  "http://base.google.com/ns/1.0",
			Channel: rssChannel{
				Title:       shop.Name,
				Link:        origin + "/",
				Description: "Katalog Kerupuk Atom ikan tenggiri asli buatan Narita di Moro, Kepulauan Riau.",
				Items:       items,
			},
		}); err != nil {
			http.Error(w, "Katalog XML belum dapat dibuat.", http.StatusInternalServerError)
			return
		}
		buf.WriteByte('\n')

		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /feeds/products.csv", func(w http.ResponseWriter, r *http.Request) {
		stock, ok := loadCatalogStock(w, r, store)
		if !ok {
			return
		}
		var buf bytes.Buffer
		cw := csv.NewWriter(&buf)
		_ = cw.Write([]string{
			"id", "item_group_id", "title", "description", "availability",
			"condition", "price", "link", "image_link", "brand", "color",
			"google_product_category", "product_type", "mpn", "identifier_exists",
			"shipping_weight", "inventory",
		})
		for _, item := range products {
			grams := max(stock[catalog.StorageKey(item.Key)], 0)
			for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
				packKey := catalog.PackKey(item.Key, packGrams)
				packs := grams / packGrams
				availability := "out of stock"
				if packs > 0 {
					availability = "in stock"
				}
				_ = cw.Write([]string{
					item.PackID(packGrams),
					storefrontProductGroup,
					item.PackTitle(packGrams),
					item.Description(),
					availability,
					"new",
					fmt.Sprintf("%d IDR", item.PackPrice(packGrams)),
					origin + "/produk/" + packKey,
					origin + "/static/" + item.FeedImage,
					"Narita",
					item.Color,
					storeCategory,
					storeProductType,
					packKey,
					"no",
					item.PackLabel(packGrams),
					strconv.FormatInt(packs, 10),
				})
			}
		}
		cw.Flush()
		if err := cw.Error(); err != nil {
			http.Error(w, "Katalog CSV belum dapat dibuat.", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Write(buf.Bytes())
	})

	mux.HandleFunc("GET /feeds/products.json", func(w http.ResponseWriter, r *http.Request) {
		stock, ok := loadCatalogStock(w, r, store)
		if !ok {
			return
		}
		type catalogItem struct {
			ProductID      string `json:"productID"`
			SKU            string `json:"sku"`
			Name           string `json:"name"`
			Description    string `json:"description"`
			Color          string `json:"color"`
			Shape          string `json:"shape"`
			PackGrams      int64  `json:"packGrams"`
			URL            string `json:"url"`
			Image          string `json:"image"`
			ImageWebp      string `json:"imageWebp"`
			Price          int64  `json:"price"`
			PriceCurrency  string `json:"priceCurrency"`
			Availability   string `json:"availability"`
			InventoryPacks int64  `json:"inventoryPacks"`
			InventoryKg    int64  `json:"inventoryKg"`
		}
		variants := make([]catalogItem, 0, len(products)*2)
		for _, item := range products {
			grams := max(stock[catalog.StorageKey(item.Key)], 0)
			for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
				packKey := catalog.PackKey(item.Key, packGrams)
				packs := grams / packGrams
				availability := "https://schema.org/OutOfStock"
				if packs > 0 {
					availability = "https://schema.org/InStock"
				}
				variants = append(variants, catalogItem{
					ProductID:      item.PackID(packGrams),
					SKU:            packKey,
					Name:           item.PackTitle(packGrams),
					Description:    item.Description(),
					Color:          item.Color,
					Shape:          item.Shape,
					PackGrams:      packGrams,
					URL:            origin + "/produk/" + packKey,
					Image:          origin + "/static/" + item.FeedImage,
					ImageWebp:      origin + "/static/" + item.Image,
					Price:          item.PackPrice(packGrams),
					PriceCurrency:  "IDR",
					Availability:   availability,
					InventoryPacks: packs,
					InventoryKg:    grams / 1000,
				})
			}
		}
		storeInfo := map[string]any{
			"name":     shop.Name,
			"url":      origin + "/",
			"street":   shop.Street,
			"area":     shop.Area,
			"plusCode": shop.PlusCode,
			"mapsUrl":  shop.MapsURL,
			"geo": map[string]any{
				"latitude":     shopGeoLatitude,
				"longitude":    shopGeoLongitude,
				"fullPlusCode": shopFullPlusCode,
			},
			"phone":    storePhoneE164,
			"email":    storeEmail,
			"whatsapp": storeWhatsAppURL,
			"sameAs":   []string{storeWhatsAppURL, shop.MapsURL, storeFacebookURL, storeInstagramURL},
		}
		if gcfg.StoreCode != "" {
			storeInfo["storeCode"] = gcfg.StoreCode
		}
		if gcfg.BusinessPlaceID != "" {
			storeInfo["placeId"] = gcfg.BusinessPlaceID
		}
		feedsInfo := map[string]string{
			"xml":        origin + "/feeds/products.xml",
			"csv":        origin + "/feeds/products.csv",
			"json":       origin + "/feeds/products.json",
			"sitemapXml": origin + "/sitemap.xml",
			"sitemapTxt": origin + "/sitemap.txt",
			"llms":       origin + "/llms.txt",
		}
		if gcfg.StoreCode != "" {
			feedsInfo["localInventoryCsv"] = origin + "/feeds/local-inventory.csv"
		}
		payload := map[string]any{
			"@context":       "https://schema.org",
			"@type":          "ProductGroup",
			"productGroupID": storefrontProductGroup,
			"name":           "Kerupuk Atom Narita",
			"brand":          "Narita",
			"category":       storeCategory,
			"store":          storeInfo,
			"feeds":          feedsInfo,
			"shipping": []map[string]any{
				{"method": "pickup", "label": "Ambil di toko Narita, Moro", "fee": 0, "currency": "IDR"},
				{"method": "batam", "label": "Antar ke alamat di Batam (kelipatan 20 kg)", "fee": batamDeliveryBlockFee, "blockKg": shippingBlockKg, "currency": "IDR"},
				{"method": "karimun", "label": "Ambil di pelabuhan Karimun lainnya (kelipatan 20 kg)", "fee": portShippingRate("karimun"), "blockKg": shippingBlockKg, "currency": "IDR"},
				{"method": "tanjung_batu", "label": "Ambil di pelabuhan Tanjung Batu (kelipatan 20 kg)", "fee": portShippingRate("tanjung_batu"), "blockKg": shippingBlockKg, "currency": "IDR"},
				{
					"method":           "kantor_pos",
					"label":            "Kirim via Kantor Pos (Pos Reguler · seluruh Indonesia · 500 g–50 kg)",
					"carrier":          "Pos Indonesia",
					"service":          "Pos Reguler",
					"originPostalCode": kantorPosOriginPostalCode,
					"minGrams":         kantorPosMinGrams,
					"maxGrams":         kantorPosMaxGrams,
					"minKg":            kantorPosMinKg,
					"maxKg":            kantorPosMaxKg,
					"provincesCovered": len(kantorPosProvinces),
					"minFeePerKg":      kantorPosMinRatePerKg(),
					"maxFeePerKg":      kantorPosMaxRatePerKg(),
					"currency":         "IDR",
					"provinces":        kantorPosProvinces,
				},
			},
			"returnPolicyUrl": origin + "/policies/refund-policy",
			"hasVariant":      variants,
		}
		encoded, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			http.Error(w, "Katalog JSON belum dapat dibuat.", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write(append(encoded, '\n'))
	})

	mux.HandleFunc("GET /llms.txt", func(w http.ResponseWriter, r *http.Request) {
		stock, ok := loadCatalogStock(w, r, store)
		if !ok {
			return
		}
		var b strings.Builder
		fmt.Fprintf(&b, "# %s\n\n", shop.Name)
		fmt.Fprintf(&b, "> Kerupuk atom ikan tenggiri asli buatan keluarga Narita di Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Tersedia kemasan 500 g (%s) dan 1 kg (%s).\n\n", rupiah(pricePer500g), rupiah(pricePerKg))
		b.WriteString("## Varian Produk\n\n")
		for _, item := range products {
			grams := max(stock[catalog.StorageKey(item.Key)], 0)
			for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
				packKey := catalog.PackKey(item.Key, packGrams)
				status := fmt.Sprintf("Tersedia (%s)", catalog.FormatGramsID(grams))
				if grams < packGrams {
					status = "Habis"
				}
				fmt.Fprintf(&b, "- [%s](%s/produk/%s): %s | %s | %s | ID: %s\n",
					item.PackTitle(packGrams), origin, packKey, rupiah(item.PackPrice(packGrams))+"/"+item.PackLabel(packGrams), status, item.Description(), item.PackID(packGrams))
			}
		}
		b.WriteString("\n## Lokasi & Kontak Toko\n\n")
		fmt.Fprintf(&b, "- Alamat: %s, %s (Plus Code: %s Moro)\n", shop.Street, shop.Area, shop.PlusCode)
		fmt.Fprintf(&b, "- Google Maps: %s\n", shop.MapsURL)
		fmt.Fprintf(&b, "- Telepon: %s | Email: %s | WhatsApp: %s\n\n", storePhoneDisplay, storeEmail, storeWhatsAppURL)
		b.WriteString("## Halaman Informasi & Pemesanan\n\n")
		fmt.Fprintf(&b, "- [Beranda & pesan langsung](%s/)\n", origin)
		fmt.Fprintf(&b, "- [Informasi pesanan grosir via WhatsApp](%s/grosir)\n", origin)
		fmt.Fprintf(&b, "- [Pilih kerupuk per kilogram](%s/pesan)\n", origin)
		fmt.Fprintf(&b, "- [Blog Narita · Cerita dari Moro](%s/blog)\n", origin)
		for _, info := range shopInformationPages {
			fmt.Fprintf(&b, "- [%s](%s%s): %s\n", info.Title, origin, info.Path, info.Description)
		}
		b.WriteString("\n## Katalog & Sitemap Mesin\n\n")
		fmt.Fprintf(&b, "- [Product Feed XML (Google Merchant / Meta)](%s/feeds/products.xml)\n", origin)
		fmt.Fprintf(&b, "- [Product Feed CSV (Meta Commerce / TikTok / Pinterest)](%s/feeds/products.csv)\n", origin)
		fmt.Fprintf(&b, "- [Product Catalog JSON](%s/feeds/products.json)\n", origin)
		fmt.Fprintf(&b, "- [Sitemap XML & Gambar](%s/sitemap.xml)\n", origin)
		fmt.Fprintf(&b, "- [Sitemap TXT](%s/sitemap.txt)\n", origin)

		w.Header().Set("Cache-Control", "public, max-age=300")
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(b.String()))
	})

	if gcfg.StoreCode != "" {
		mux.HandleFunc("GET /feeds/local-inventory.csv", func(w http.ResponseWriter, r *http.Request) {
			stock, ok := loadCatalogStock(w, r, store)
			if !ok {
				return
			}
			var buf bytes.Buffer
			cw := csv.NewWriter(&buf)
			_ = cw.Write([]string{
				"store_code", "id", "price", "availability", "quantity", "pickup_method", "pickup_sla",
			})
			for _, item := range products {
				grams := max(stock[catalog.StorageKey(item.Key)], 0)
				for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
					packs := grams / packGrams
					availability := "out_of_stock"
					pickupMethod := ""
					pickupSLA := ""
					if packs > 0 {
						availability = "in_stock"
						pickupMethod = "buy"
						pickupSLA = "same_day"
					}
					_ = cw.Write([]string{
						gcfg.StoreCode,
						item.PackID(packGrams),
						fmt.Sprintf("%d IDR", item.PackPrice(packGrams)),
						availability,
						strconv.FormatInt(packs, 10),
						pickupMethod,
						pickupSLA,
					})
				}
			}
			cw.Flush()
			if err := cw.Error(); err != nil {
				http.Error(w, "Feed stok lokal belum dapat dibuat.", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=60")
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Write(buf.Bytes())
		})
	}
}
