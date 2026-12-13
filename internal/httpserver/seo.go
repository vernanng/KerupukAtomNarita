package httpserver

import (
	"strconv"
	"strings"

	"example.com/go-web-app/internal/catalog"
	"example.com/go-web-app/internal/sqlite"
)

const (
	storePhoneDisplay = "081268415522"
	storePhoneE164    = "+6281268415522"
	storeEmail        = "store@kerupuknarita.com"
	storeWhatsAppURL  = "https://wa.me/6281268415522"
	storeFacebookURL  = "https://www.facebook.com/kerupukatomnarita"
	storeInstagramURL = "https://www.instagram.com/kerupukatomnarita/"
	storeCategory     = "Food, Beverages & Tobacco > Food Items > Snack Foods"
	storeProductType  = "Makanan Ringan > Kerupuk Ikan > Kerupuk Atom"
)

type seoProductMeta struct {
	Brand          string
	Availability   string
	Condition      string
	PriceAmount    string
	PriceCurrency  string
	RetailerItemID string
	ItemGroupID    string
	Category       string
}

type seoMeta struct {
	PublicOrigin  string
	CanonicalPath string
	Title         string
	Description   string
	OGType        string
	ImagePath     string
	ImageAlt      string
	ImageWidth    int
	ImageHeight   int
	Product       *seoProductMeta
	Schemas       []any
}

func feedAssetPath(asset string) string {
	return strings.TrimSuffix(asset, ".webp") + ".jpg"
}

func storeOrganizationSchema(origin string, shop sqlite.Shop) map[string]any {
	gcfg, _ := loadGoogleConfig()
	node := map[string]any{
		"@type":              "Store",
		"@id":                origin + "/#store",
		"name":               shop.Name,
		"url":                origin + "/",
		"description":        "Produsen dan toko Kerupuk Atom ikan tenggiri asli dari Pulau Moro, Kabupaten Karimun, Kepulauan Riau. Tersedia empat varian dalam kemasan 500 g (Rp 60.000) dan 1 kg (Rp 120.000).",
		"image":              origin + "/static/" + products[0].FeedImage,
		"logo":               origin + "/static/narita-mark.svg",
		"telephone":          storePhoneE164,
		"email":              storeEmail,
		"priceRange":         "Rp 60.000 - Rp 120.000",
		"currenciesAccepted": "IDR",
		"paymentAccepted":    "Cash, Bank Transfer, QRIS, Virtual Account, Credit Card",
		"hasMap":             shop.MapsURL,
		"geo": map[string]any{
			"@type":     "GeoCoordinates",
			"latitude":  shopGeoLatitude,
			"longitude": shopGeoLongitude,
		},
		"address": map[string]any{
			"@type":           "PostalAddress",
			"streetAddress":   "Jl. Jend. Sudirman, RT 004/RW 002, Kelurahan Moro Timur",
			"addressLocality": "Moro",
			"addressRegion":   "Kepulauan Riau",
			"postalCode":      "29663",
			"addressCountry":  "ID",
		},
		"areaServed": []string{"Moro", "Tanjung Batu", "Karimun", "Batam", "Kepulauan Riau", "Indonesia"},
		"contactPoint": map[string]any{
			"@type":             "ContactPoint",
			"contactType":       "customer service",
			"telephone":         storePhoneE164,
			"email":             storeEmail,
			"availableLanguage": []string{"id"},
		},
		"sameAs": []string{storeWhatsAppURL, shop.MapsURL, storeFacebookURL, storeInstagramURL},
	}
	if gcfg.StoreCode != "" {
		node["branchCode"] = gcfg.StoreCode
	}
	if gcfg.BusinessPlaceID != "" {
		node["identifier"] = map[string]any{
			"@type":      "PropertyValue",
			"propertyID": "Google Place ID",
			"value":      gcfg.BusinessPlaceID,
		}
	}
	return node
}

func catalogItemListSchema(origin, id string) map[string]any {
	elements := make([]map[string]any, 0, len(products)*2)
	pos := 1
	for _, item := range products {
		for _, packGrams := range []int64{catalog.Pack500g, catalog.Pack1Kg} {
			packKey := catalog.PackKey(item.Key, packGrams)
			elements = append(elements, map[string]any{
				"@type":    "ListItem",
				"position": pos,
				"name":     item.PackTitle(packGrams),
				"url":      origin + "/produk/" + packKey,
				"image":    origin + "/static/" + item.FeedImage,
			})
			pos++
		}
	}
	return map[string]any{
		"@type":           "ItemList",
		"@id":             id,
		"name":            "Varian Kerupuk Atom Narita 500 g dan 1 kg",
		"numberOfItems":   len(elements),
		"itemListElement": elements,
	}
}

func breadcrumbListSchema(items ...[2]string) map[string]any {
	elements := make([]map[string]any, 0, len(items))
	for i, item := range items {
		elements = append(elements, map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"name":     item[0],
			"item":     item[1],
		})
	}
	return map[string]any{
		"@type":           "BreadcrumbList",
		"itemListElement": elements,
	}
}

func homeSEO(origin string, shop sqlite.Shop) seoMeta {
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: "/",
		Title:         "Narita · Kerupuk Atom dari Moro",
		Description:   "Kenali varian Kerupuk Atom Narita dari Moro, Karimun, Kepulauan Riau. Kerupuk ikan tenggiri asli Rp 60.000 (500 g) dan Rp 120.000 (1 kg) untuk pengambilan di Moro atau pengiriman tersedia.",
		OGType:        "website",
		ImagePath:     "/static/" + products[0].FeedImage,
		ImageAlt:      products[0].Alt,
		ImageWidth:    640,
		ImageHeight:   640,
	}
	if origin == "" {
		return seo
	}
	faqs := []map[string]any{
		{
			"@type": "Question",
			"name":  "Bisa pesan beberapa varian sekaligus?",
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  "Bisa. Pilih kemasan 500 g (Rp 60.000) atau 1 kg (Rp 120.000) untuk setiap varian. Semua pilihan masuk ke satu pesanan.",
			},
		},
		{
			"@type": "Question",
			"name":  "Bagaimana pengemasannya?",
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  "Foto menunjukkan kemasan 500 g. Tersedia ukuran 500 g (Rp 60.000) dan 1 kg (Rp 120.000). Kerupuk disegel rapat dan dilindungi kardus tebal untuk pengiriman.",
			},
		},
		{
			"@type": "Question",
			"name":  "Bagaimana cara menyimpan kerupuk?",
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  "Setelah kemasan dibuka, simpan kerupuk dalam stoples kedap udara di tempat kering agar tetap renyah.",
			},
		},
		{
			"@type": "Question",
			"name":  "Bagaimana cara memesan grosir?",
			"acceptedAnswer": map[string]any{
				"@type": "Answer",
				"text":  "Buka halaman Grosir lalu hubungi tim Narita melalui tombol WhatsApp untuk informasi stok, harga, dan pengiriman dari Moro.",
			},
		},
	}
	seo.Schemas = []any{
		map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				storeOrganizationSchema(origin, shop),
				map[string]any{
					"@type":      "WebSite",
					"@id":        origin + "/#website",
					"url":        origin + "/",
					"name":       shop.Name,
					"inLanguage": "id-ID",
					"publisher":  map[string]string{"@id": origin + "/#store"},
				},
				catalogItemListSchema(origin, origin+"/#catalog"),
				map[string]any{
					"@type":      "FAQPage",
					"@id":        origin + "/#faq",
					"mainEntity": faqs,
				},
			},
		},
	}
	return seo
}

func variantSEO(origin string, item product, packGrams, availableGrams int64) seoMeta {
	availability := "out of stock"
	if availableGrams >= packGrams {
		availability = "in stock"
	}
	packKey := catalog.PackKey(item.Key, packGrams)
	packLabel := item.PackLabel(packGrams)
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: "/produk/" + packKey,
		Title:         "Kerupuk Atom " + item.Name + " " + packLabel + " · Narita",
		Description:   item.Description(),
		OGType:        "product",
		ImagePath:     "/static/" + item.FeedImage,
		ImageAlt:      item.Alt,
		ImageWidth:    640,
		ImageHeight:   640,
		Product: &seoProductMeta{
			Brand:          "Narita",
			Availability:   availability,
			Condition:      "new",
			PriceAmount:    strconv.FormatInt(item.PackPrice(packGrams), 10),
			PriceCurrency:  "IDR",
			RetailerItemID: item.PackID(packGrams),
			ItemGroupID:    storefrontProductGroup,
			Category:       storeCategory,
		},
	}
	if origin == "" {
		return seo
	}
	breadcrumb := breadcrumbListSchema(
		[2]string{"Beranda", origin + "/"},
		[2]string{"Produk", origin + "/#produk"},
		[2]string{item.Name + " " + packLabel, origin + "/produk/" + packKey},
	)
	breadcrumb["@context"] = "https://schema.org"
	seo.Schemas = []any{
		productGroupSchema(origin, item, packGrams, availableGrams),
		breadcrumb,
	}
	return seo
}

func grosirSEO(origin string, shop sqlite.Shop) seoMeta {
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: "/grosir",
		Title:         "Grosir · Kerupuk Atom Narita",
		Description:   "Ingin informasi lebih lanjut tentang pesanan grosir Kerupuk Atom Narita dari Moro? Hubungi tim Narita langsung melalui WhatsApp untuk cek stok, harga grosir, dan pengiriman.",
		OGType:        "website",
		ImagePath:     "/static/" + products[0].FeedImage,
		ImageAlt:      products[0].Alt,
		ImageWidth:    640,
		ImageHeight:   640,
	}
	if origin == "" {
		return seo
	}
	seo.Schemas = []any{
		map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				map[string]any{
					"@type":       "WebPage",
					"url":         origin + "/grosir",
					"name":        "Informasi Pesanan Grosir Kerupuk Atom Narita",
					"description": seo.Description,
					"inLanguage":  "id-ID",
					"publisher":   map[string]string{"@id": origin + "/#store"},
				},
				breadcrumbListSchema(
					[2]string{"Beranda", origin + "/"},
					[2]string{"Grosir", origin + "/grosir"},
				),
			},
		},
	}
	return seo
}

func catalogPickerSEO(origin string) seoMeta {
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: "/pesan",
		Title:         "Pesan Kerupuk Atom · Narita",
		Description:   "Pilih varian Kerupuk Atom Narita dan jumlah per kilogram untuk pesanan Anda dari Moro.",
		OGType:        "website",
		ImagePath:     "/static/" + products[0].FeedImage,
		ImageAlt:      products[0].Alt,
		ImageWidth:    640,
		ImageHeight:   640,
	}
	if origin == "" {
		return seo
	}
	seo.Schemas = []any{
		map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				map[string]any{
					"@type":       "CollectionPage",
					"url":         origin + "/pesan",
					"name":        "Pilih Kerupuk Atom Narita",
					"description": seo.Description,
					"inLanguage":  "id-ID",
					"mainEntity":  catalogItemListSchema(origin, origin+"/pesan#catalog"),
				},
				breadcrumbListSchema(
					[2]string{"Beranda", origin + "/"},
					[2]string{"Pesan", origin + "/pesan"},
				),
			},
		},
	}
	return seo
}

func blogSEO(origin string, entries []journalEntry) seoMeta {
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: "/blog",
		Title:         "Blog Narita · Cerita dari Moro",
		Description:   "Cerita dari Moro tentang kerupuk atom, oleh-oleh, dan toko Narita di Moro Timur.",
		OGType:        "website",
		ImageWidth:    640,
		ImageHeight:   640,
	}
	if len(entries) > 0 {
		seo.ImagePath = "/" + feedAssetPath(entries[0].Image)
		seo.ImageAlt = entries[0].Title
	} else {
		seo.ImagePath = "/static/" + products[0].FeedImage
		seo.ImageAlt = products[0].Alt
	}
	if origin == "" {
		return seo
	}
	posts := make([]map[string]any, 0, len(entries))
	publisher := map[string]any{
		"@type": "Organization",
		"name":  "Kerupuk Atom Narita",
		"url":   origin + "/",
	}
	for _, entry := range entries {
		posts = append(posts, map[string]any{
			"@type":            "BlogPosting",
			"headline":         entry.Title,
			"description":      entry.Summary,
			"url":              origin + "/blog#blog-" + entry.Slug,
			"mainEntityOfPage": origin + "/blog#blog-" + entry.Slug,
			"image":            origin + "/" + feedAssetPath(entry.Image),
			"inLanguage":       "id-ID",
			"author":           publisher,
			"publisher":        publisher,
		})
	}
	seo.Schemas = []any{
		map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				map[string]any{
					"@type":       "Blog",
					"url":         origin + "/blog",
					"name":        "Blog Narita · Cerita dari Moro",
					"description": seo.Description,
					"inLanguage":  "id-ID",
					"publisher":   publisher,
					"blogPost":    posts,
				},
				breadcrumbListSchema(
					[2]string{"Beranda", origin + "/"},
					[2]string{"Blog", origin + "/blog"},
				),
			},
		},
	}
	return seo
}

func policySEO(origin string, info shopInformation, shop sqlite.Shop) seoMeta {
	seo := seoMeta{
		PublicOrigin:  origin,
		CanonicalPath: info.Path,
		Title:         info.Title + " · Kerupuk Atom Narita",
		Description:   info.Description,
		OGType:        "website",
		ImagePath:     "/static/" + products[0].FeedImage,
		ImageAlt:      products[0].Alt,
		ImageWidth:    640,
		ImageHeight:   640,
	}
	if origin == "" {
		return seo
	}
	pageType := "WebPage"
	pageNode := map[string]any{
		"@type":       pageType,
		"url":         origin + info.Path,
		"name":        info.Title,
		"description": info.Description,
		"inLanguage":  "id-ID",
	}
	if info.Path == contactPagePath {
		pageNode["@type"] = "ContactPage"
		pageNode["mainEntity"] = storeOrganizationSchema(origin, shop)
	}
	seo.Schemas = []any{
		map[string]any{
			"@context": "https://schema.org",
			"@graph": []any{
				pageNode,
				breadcrumbListSchema(
					[2]string{"Beranda", origin + "/"},
					[2]string{info.Title, origin + info.Path},
				),
			},
		},
	}
	return seo
}
