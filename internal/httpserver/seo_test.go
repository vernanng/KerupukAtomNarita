package httpserver

import (
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"example.com/go-web-app/internal/catalog"
)

var ldJSONScriptPattern = regexp.MustCompile(`<script type="application/ld\+json">(.*?)</script>`)

func extractJSONLDScripts(t *testing.T, body string) []string {
	t.Helper()
	matches := ldJSONScriptPattern.FindAllStringSubmatch(body, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}

func assertStoreSameAsWhatsApp(t *testing.T, body, wantURL, oldDigits string) {
	t.Helper()
	var storeNodes []map[string]any
	var collect func(any)
	collect = func(v any) {
		switch node := v.(type) {
		case map[string]any:
			if typ, _ := node["@type"].(string); typ == "Store" {
				storeNodes = append(storeNodes, node)
			}
			for _, child := range node {
				collect(child)
			}
		case []any:
			for _, child := range node {
				collect(child)
			}
		}
	}
	for i, raw := range extractJSONLDScripts(t, body) {
		var decoded any
		if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
			t.Fatalf("JSON-LD #%d invalid JSON: %v", i, err)
		}
		collect(decoded)
	}
	if len(storeNodes) == 0 {
		t.Fatal("expected Store node in JSON-LD")
	}
	for _, store := range storeNodes {
		sameAsRaw, ok := store["sameAs"].([]any)
		if !ok {
			t.Fatalf("Store JSON-LD missing sameAs slice: %+v", store)
		}
		var sameAs []string
		for _, item := range sameAsRaw {
			if s, ok := item.(string); ok {
				if strings.Contains(s, oldDigits) {
					t.Errorf("Store JSON-LD sameAs contains old WhatsApp digits %q: %q", oldDigits, s)
				}
				sameAs = append(sameAs, s)
			}
		}
		if !slices.Contains(sameAs, wantURL) {
			t.Errorf("Store JSON-LD sameAs=%v missing %q", sameAs, wantURL)
		}
	}
}

func TestSEODisabledInPrivatePreview(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "false")
	_, browser := authFixture(t, nil)
	handler := browser().handler

	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	if w := get("/robots.txt"); w.Code != http.StatusOK || w.Body.String() != "User-agent: *\nDisallow: /\n" {
		t.Fatalf("unexpected robots.txt in preview: %d %q", w.Code, w.Body.String())
	}
	for _, path := range []string{"/sitemap.txt", "/sitemap.xml", "/feeds/products.xml", "/feeds/products.csv", "/feeds/products.json", "/llms.txt"} {
		if w := get(path); w.Code != http.StatusNotFound {
			t.Errorf("%s available in private preview: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/", "/grosir", "/produk/bulat", "/pesan", "/blog", "/policies/contact-information"} {
		w := get(path)
		body := w.Body.String()
		if w.Code != http.StatusOK || w.Header().Get("X-Robots-Tag") != "noindex" {
			t.Fatalf("%s preview status=%d X-Robots-Tag=%q", path, w.Code, w.Header().Get("X-Robots-Tag"))
		}
		if !strings.Contains(body, `<meta name="robots" content="noindex, nofollow">`) {
			t.Errorf("%s missing noindex meta tag in preview", path)
		}
		for _, forbidden := range []string{`<link rel="canonical"`, `<script type="application/ld+json">`, `og:image`} {
			if strings.Contains(body, forbidden) {
				t.Errorf("%s leaked %q in private preview", path, forbidden)
			}
		}
	}
}

func TestPublicSEOAndUniversalCatalog(t *testing.T) {
	const origin = "https://shop.example.com"
	t.Setenv("NARITA_PUBLIC_URL", origin)
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	t.Setenv("NARITA_META_EVENTS", "true")
	t.Setenv("NARITA_META_PIXEL_ID", "1131900442997359")
	store, browser := authFixture(t, nil)

	for key, kg := range map[string]int64{
		"bulat":               12,
		"warna-warna-bulat":   5,
		"panjang":             0,
		"warna-warni-panjang": 3,
	} {
		if _, err := store.Exec("UPDATE online_stock SET kg=? WHERE variant=?", kg, key); err != nil {
			t.Fatal(err)
		}
	}

	handler := browser().handler
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://untrusted.example"+path, nil))
		return w
	}

	// 1. robots.txt
	robots := get("/robots.txt")
	if robots.Code != http.StatusOK {
		t.Fatalf("robots.txt returned %d", robots.Code)
	}
	for _, want := range []string{
		"Allow: /",
		"Allow: /feeds/",
		"Disallow: /admin",
		"Disallow: /cart",
		"Disallow: /pesan/checkout",
		"Sitemap: " + origin + "/sitemap.xml",
		"Sitemap: " + origin + "/sitemap.txt",
	} {
		if !strings.Contains(robots.Body.String(), want) {
			t.Errorf("robots.txt missing %q", want)
		}
	}

	// 2. XML Image Sitemap
	sitemapRes := get("/sitemap.xml")
	if sitemapRes.Code != http.StatusOK || !strings.Contains(sitemapRes.Header().Get("Content-Type"), "application/xml") {
		t.Fatalf("sitemap.xml failed: %d %s", sitemapRes.Code, sitemapRes.Header().Get("Content-Type"))
	}
	var parsedSitemap struct {
		URLs []struct {
			Loc    string `xml:"loc"`
			Images []struct {
				Loc string `xml:"loc"`
			} `xml:"image"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(sitemapRes.Body.Bytes(), &parsedSitemap); err != nil {
		t.Fatalf("invalid sitemap.xml: %v", err)
	}
	if len(parsedSitemap.URLs) != 4+len(products)*2+len(shopInformationPages) {
		t.Fatalf("sitemap.xml URL count=%d, want %d", len(parsedSitemap.URLs), 4+len(products)*2+len(shopInformationPages))
	}
	imageChecks := map[string]bool{}
	for _, u := range parsedSitemap.URLs {
		for _, img := range u.Images {
			imgPath, ok := strings.CutPrefix(img.Loc, origin)
			if !ok {
				t.Fatalf("sitemap image not on origin: %q", img.Loc)
			}
			imageChecks[imgPath] = true
		}
	}
	if len(imageChecks) < len(products) {
		t.Fatalf("expected product images in sitemap.xml, got %v", imageChecks)
	}
	for imgPath := range imageChecks {
		imgRes := get(imgPath)
		if imgRes.Code != http.StatusOK || imgRes.Header().Get("Content-Type") != "image/jpeg" {
			t.Errorf("sitemap image %s returned %d (%s)", imgPath, imgRes.Code, imgRes.Header().Get("Content-Type"))
		}
	}

	// 3. Public pages SEO head, Open Graph, Twitter, RSS discovery, and JSON-LD
	publicPages := []string{"/", "/grosir", "/pesan", "/blog"}
	for _, info := range shopInformationPages {
		publicPages = append(publicPages, info.Path)
	}
	for _, item := range products {
		publicPages = append(publicPages, "/produk/"+item.Key)
	}
	for _, path := range publicPages {
		res := get(path)
		body := res.Body.String()
		if res.Code != http.StatusOK || res.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("%s returned %d, X-Robots-Tag=%q", path, res.Code, res.Header().Get("X-Robots-Tag"))
		}
		for _, want := range []string{
			`<meta name="robots" content="index, follow`,
			`<link rel="canonical" href="` + origin + path + `">`,
			`<link rel="alternate" hreflang="id-ID" href="` + origin + path + `">`,
			`<link rel="alternate" hreflang="x-default" href="` + origin + path + `">`,
			`<link rel="alternate" type="application/rss+xml"`,
			`href="` + origin + `/feeds/products.xml"`,
			`<meta property="og:site_name" content="Kerupuk Atom Narita">`,
			`<meta property="og:locale" content="id_ID">`,
			`<meta property="og:url" content="` + origin + path + `">`,
			`<meta property="og:image" content="` + origin + `/static/`,
			`<meta property="og:image:type" content="image/jpeg">`,
			`<meta name="twitter:card" content="summary_large_image">`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q", path, want)
			}
		}
		scripts := extractJSONLDScripts(t, body)
		if len(scripts) == 0 {
			t.Errorf("%s missing JSON-LD", path)
		}
		for i, raw := range scripts {
			var decoded map[string]any
			if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
				t.Errorf("%s JSON-LD #%d invalid JSON: %v", path, i, err)
			}
		}
	}

	// Homepage JSON-LD: Store, WebSite, ItemList, FAQPage, no BlogPosting
	homeBody := get("/").Body.String()
	price500g := rupiah(products[0].PackPrice(catalog.Pack500g))
	price1kg := rupiah(products[0].PackPrice(catalog.Pack1Kg))
	packPrices := "500 g (" + price500g + ") dan 1 kg (" + price1kg + ")"
	if !strings.Contains(homeBody, "<meta name=\"description\" content=\"Kenali varian Kerupuk Atom Narita dari Moro, Karimun, Kepulauan Riau. Kerupuk ikan tenggiri asli "+price500g+" (500 g) dan "+price1kg+" (1 kg)") {
		t.Error("homepage description does not show the catalog pack prices")
	}
	if strings.Contains(homeBody, "BlogPosting") {
		t.Fatal("homepage unexpectedly contains BlogPosting")
	}
	for _, want := range []string{
		`"@type":"Store"`, `"@type":"WebSite"`, `"@type":"ItemList"`, `"@type":"FAQPage"`,
		`"email":"store@kerupuknarita.com"`,
		`"priceRange":"` + price500g + " - " + price1kg + `"`,
		"Tersedia empat varian dalam kemasan " + packPrices,
		`"text":"Bisa. Pilih kemasan 500 g (` + price500g + ") atau 1 kg (" + price1kg + ")",
		`"text":"Foto menunjukkan kemasan 500 g. Tersedia ukuran ` + packPrices,
		"Bisa pesan beberapa varian sekaligus?",
		"Buka halaman Grosir lalu hubungi tim Narita melalui tombol WhatsApp untuk informasi stok, harga, dan pengiriman dari Moro.",
		"https://wa.me/6281268415522",
		storeFacebookURL, storeInstagramURL,
	} {
		if !strings.Contains(homeBody, want) {
			t.Errorf("homepage JSON-LD missing %q", want)
		}
	}
	if strings.Contains(homeBody, "628983703325") {
		t.Error("homepage unexpectedly contains old WhatsApp number")
	}
	assertStoreSameAsWhatsApp(t, homeBody, "https://wa.me/6281268415522", "628983703325")
	if strings.Contains(homeBody, "kerupukatomnarita@gmail.com") {
		t.Error("homepage JSON-LD still contains old email")
	}

	// Grosir JSON-LD: WebPage and BreadcrumbList
	grosirBody := get("/grosir").Body.String()
	for _, want := range []string{`"@type":"WebPage"`, `"@type":"BreadcrumbList"`, `"url":"` + origin + `/grosir"`} {
		if !strings.Contains(grosirBody, want) {
			t.Errorf("/grosir JSON-LD missing %q", want)
		}
	}

	// Blog JSON-LD
	blogBody := get("/blog").Body.String()
	for _, want := range []string{`"@type":"Blog"`, `"@type":"BlogPosting"`, `"@type":"BreadcrumbList"`} {
		if !strings.Contains(blogBody, want) {
			t.Errorf("/blog JSON-LD missing %q", want)
		}
	}

	// Contact policy JSON-LD
	contactBody := get(contactPagePath).Body.String()
	if !strings.Contains(contactBody, `"@type":"ContactPage"`) || !strings.Contains(contactBody, `"@type":"Store"`) || !strings.Contains(contactBody, "https://wa.me/6281268415522") {
		t.Error("contact page missing ContactPage, Store JSON-LD, or WhatsApp URL")
	}
	if strings.Contains(contactBody, "628983703325") {
		t.Error("contact page unexpectedly contains old WhatsApp number")
	}
	assertStoreSameAsWhatsApp(t, contactBody, "https://wa.me/6281268415522", "628983703325")
	if !strings.Contains(contactBody, `"email":"store@kerupuknarita.com"`) || strings.Contains(contactBody, "kerupukatomnarita@gmail.com") {
		t.Error("contact page JSON-LD has wrong email")
	}

	// Private routes must stay noindex
	for _, path := range []string{"/checkout", "/pesan/keranjang", "/pesan/checkout"} {
		res := get(path)
		if res.Header().Get("X-Robots-Tag") != "noindex" || !strings.Contains(res.Body.String(), `<meta name="robots" content="noindex, nofollow">`) {
			t.Errorf("private route %s is missing noindex protection", path)
		}
		if strings.Contains(res.Body.String(), `<link rel="canonical"`) {
			t.Errorf("private route %s leaked canonical link", path)
		}
	}
	if res := get("/pesan/cepat/fixture"); res.Header().Get("X-Robots-Tag") != "noindex" || strings.Contains(res.Body.String(), `<link rel="canonical"`) {
		t.Errorf("private quote route leaked indexing metadata: %d %v", res.Code, res.Header())
	}
	postQuickReq := httptest.NewRequest(http.MethodPost, "/pesan/cepat", strings.NewReader("bulat=1&method=batam&payment_method=online"))
	postQuickReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postQuickRes := httptest.NewRecorder()
	handler.ServeHTTP(postQuickRes, postQuickReq)
	if postQuickRes.Header().Get("X-Robots-Tag") != "noindex" ||
		!strings.Contains(postQuickRes.Body.String(), `<meta name="robots" content="noindex, nofollow">`) ||
		strings.Contains(postQuickRes.Body.String(), "data-store-statistics") ||
		strings.Contains(postQuickRes.Body.String(), "data-meta-statistics") {
		t.Errorf("POST /pesan/cepat error leaked indexing or analytics controls: status=%d", postQuickRes.Code)
	}
	if res := get("/feeds/missing"); res.Code != http.StatusNotFound || res.Header().Get("X-Robots-Tag") != "noindex" {
		t.Errorf("missing feed route returned %d X-Robots-Tag=%q, want 404 noindex", res.Code, res.Header().Get("X-Robots-Tag"))
	}

	// 4. Legacy storage slug 301 redirect
	legacy := get("/produk/warna-warna-bulat?gclid=abc&utm_source=meta")
	if legacy.Code != http.StatusMovedPermanently || legacy.Header().Get("Location") != "/produk/warna-warni-bulat?gclid=abc&utm_source=meta" {
		t.Fatalf("legacy slug redirect=%d loc=%q", legacy.Code, legacy.Header().Get("Location"))
	}

	// 5. Product pages: Meta microdata, sibling links, OfferShippingDetails, MerchantReturnPolicy
	for _, item := range products {
		res := get("/produk/" + item.Key)
		body := res.Body.String()
		wantAvail := "in stock"
		if item.Key == "panjang" {
			wantAvail = "out of stock"
		}
		for _, want := range []string{
			`<meta property="og:type" content="product">`,
			`<meta property="product:brand" content="Narita">`,
			`<meta property="product:availability" content="` + wantAvail + `">`,
			`<meta property="product:condition" content="new">`,
			`<meta property="product:price:amount" content="120000">`,
			`<meta property="product:price:currency" content="IDR">`,
			`<meta property="product:retailer_item_id" content="` + item.ShopifyVariant + `">`,
			`<meta property="product:item_group_id" content="` + storefrontProductGroup + `">`,
			`"productID":"` + item.ShopifyVariant + `"`,
			`"OfferShippingDetails"`,
			`"MerchantReturnPolicy"`,
			`"https://schema.org/MerchantReturnNotPermitted"`,
			`"@type":"BreadcrumbList"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("/produk/%s missing %q", item.Key, want)
			}
		}
		for _, other := range products {
			if other.Key != item.Key && !strings.Contains(body, `href="/produk/`+other.Key+`"`) {
				t.Errorf("/produk/%s missing sibling link to %s", item.Key, other.Key)
			}
		}
	}

	// 6. Universal Catalog Feeds: XML, CSV, JSON, llms.txt
	xmlFeedRes := get("/feeds/products.xml")
	if xmlFeedRes.Code != http.StatusOK || !strings.Contains(xmlFeedRes.Header().Get("Content-Type"), "application/xml") {
		t.Fatalf("/feeds/products.xml returned %d", xmlFeedRes.Code)
	}
	var parsedXML struct {
		Channel struct {
			Items []struct {
				ID               string `xml:"id"`
				ItemGroupID      string `xml:"item_group_id"`
				Title            string `xml:"title"`
				Link             string `xml:"link"`
				ImageLink        string `xml:"image_link"`
				Availability     string `xml:"availability"`
				Price            string `xml:"price"`
				IdentifierExists string `xml:"identifier_exists"`
				MinHandlingTime  int    `xml:"min_handling_time"`
				MaxHandlingTime  int    `xml:"max_handling_time"`
				MinTransitTime   int    `xml:"min_transit_time"`
				MaxTransitTime   int    `xml:"max_transit_time"`
				Shipping         []struct {
					Country string `xml:"country"`
					Service string `xml:"service"`
					Price   string `xml:"price"`
				} `xml:"shipping"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(xmlFeedRes.Body.Bytes(), &parsedXML); err != nil || len(parsedXML.Channel.Items) != len(products)*2 {
		t.Fatalf("invalid XML feed (%d items): %v", len(parsedXML.Channel.Items), err)
	}
	for i, got := range parsedXML.Channel.Items {
		want := products[i/2]
		packGrams := int64(500)
		wantPrice := "60000 IDR"
		wantLink := origin + "/produk/" + want.Key + "-500g"
		if i%2 == 1 {
			packGrams = 1000
			wantPrice = "120000 IDR"
			wantLink = origin + "/produk/" + want.Key
		}
		wantAvail := "in_stock"
		if want.Key == "panjang" {
			wantAvail = "out_of_stock"
		}
		if got.ID != want.PackID(packGrams) || got.ItemGroupID != storefrontProductGroup ||
			got.Link != wantLink || got.ImageLink != origin+"/static/"+want.FeedImage ||
			got.Availability != wantAvail || got.Price != wantPrice ||
			got.IdentifierExists != "no" || got.MaxHandlingTime != 1 || got.MinTransitTime != 4 || got.MaxTransitTime != 14 ||
			len(got.Shipping) != 2 || got.Shipping[0].Country != "ID" || got.Shipping[0].Price != "0 IDR" ||
			got.Shipping[1].Country != "ID" || got.Shipping[1].Price != "192600 IDR" {
			t.Errorf("XML item %s (%dg) mismatch: %+v", want.Key, packGrams, got)
		}
	}

	csvRes := get("/feeds/products.csv")
	if csvRes.Code != http.StatusOK || !strings.Contains(csvRes.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("/feeds/products.csv returned %d", csvRes.Code)
	}
	rows, err := csv.NewReader(strings.NewReader(csvRes.Body.String())).ReadAll()
	if err != nil || len(rows) != 1+len(products)*2 {
		t.Fatalf("invalid CSV feed (%d rows): %v", len(rows), err)
	}
	wantStockByID := map[string][3]string{
		products[0].PackID(500):  {"in stock", "24", "60000 IDR"},
		products[0].PackID(1000): {"in stock", "12", "120000 IDR"},
		products[1].PackID(500):  {"in stock", "10", "60000 IDR"},
		products[1].PackID(1000): {"in stock", "5", "120000 IDR"},
		products[2].PackID(500):  {"out of stock", "0", "60000 IDR"},
		products[2].PackID(1000): {"out of stock", "0", "120000 IDR"},
		products[3].PackID(500):  {"in stock", "6", "60000 IDR"},
		products[3].PackID(1000): {"in stock", "3", "120000 IDR"},
	}
	for _, row := range rows[1:] {
		expected, ok := wantStockByID[row[0]]
		if !ok || row[4] != expected[0] || row[16] != expected[1] || row[6] != expected[2] || !strings.HasSuffix(row[8], ".jpg") {
			t.Errorf("unexpected CSV row %v", row)
		}
	}

	jsonRes := get("/feeds/products.json")
	if jsonRes.Code != http.StatusOK || !strings.Contains(jsonRes.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("/feeds/products.json returned %d", jsonRes.Code)
	}
	var parsedJSON struct {
		ProductGroupID string `json:"productGroupID"`
		Store          struct {
			Phone    string   `json:"phone"`
			WhatsApp string   `json:"whatsapp"`
			SameAs   []string `json:"sameAs"`
		} `json:"store"`
		HasVariant []struct {
			ProductID      string `json:"productID"`
			SKU            string `json:"sku"`
			Image          string `json:"image"`
			ImageWebp      string `json:"imageWebp"`
			Price          int64  `json:"price"`
			Availability   string `json:"availability"`
			InventoryPacks int64  `json:"inventoryPacks"`
			InventoryKg    int64  `json:"inventoryKg"`
		} `json:"hasVariant"`
	}
	if err := json.Unmarshal(jsonRes.Body.Bytes(), &parsedJSON); err != nil || parsedJSON.ProductGroupID != storefrontProductGroup || len(parsedJSON.HasVariant) != len(products)*2 {
		t.Fatalf("invalid JSON catalog: %v", err)
	}
	if parsedJSON.HasVariant[0].Price != 60000 || parsedJSON.HasVariant[0].InventoryPacks != 24 ||
		parsedJSON.HasVariant[1].Price != 120000 || parsedJSON.HasVariant[1].InventoryKg != 12 ||
		parsedJSON.HasVariant[4].InventoryPacks != 0 || parsedJSON.HasVariant[5].InventoryKg != 0 ||
		parsedJSON.HasVariant[5].Availability != "https://schema.org/OutOfStock" {
		t.Fatalf("JSON catalog stock mismatch: %+v", parsedJSON.HasVariant)
	}
	if parsedJSON.Store.Phone != "+6281268415522" || parsedJSON.Store.WhatsApp != "https://wa.me/6281268415522" || !slices.Contains(parsedJSON.Store.SameAs, "https://wa.me/6281268415522") {
		t.Fatalf("JSON catalog store contact mismatch: %+v", parsedJSON.Store)
	}
	if strings.Contains(jsonRes.Body.String(), "628983703325") {
		t.Error("/feeds/products.json unexpectedly contains old WhatsApp number")
	}

	llmsRes := get("/llms.txt")
	if llmsRes.Code != http.StatusOK {
		t.Fatalf("/llms.txt returned %d", llmsRes.Code)
	}
	for _, want := range []string{
		"# Kerupuk Atom Narita",
		"Tersedia kemasan " + packPrices + ".",
		"WhatsApp: https://wa.me/6281268415522",
		origin + "/produk/bulat",
		origin + "/grosir",
		"Tersedia (12 kg)",
		"Habis",
		origin + "/feeds/products.xml",
		origin + "/feeds/products.csv",
		origin + "/feeds/products.json",
		origin + "/sitemap.xml",
	} {
		if !strings.Contains(llmsRes.Body.String(), want) {
			t.Errorf("/llms.txt missing %q", want)
		}
	}
	if strings.Contains(llmsRes.Body.String(), "628983703325") {
		t.Error("/llms.txt unexpectedly contains old WhatsApp number")
	}

	// 7. Meta ViewContent enriches catalog content_name and content_category
	m, metaEventsCh := metaFixture(t)
	m.slots = make(chan struct{}, 2)
	metaMux := http.NewServeMux()
	m.register(metaMux, store)
	metaReq := httptest.NewRequest(http.MethodGet, "/statistik/meta?"+url.Values{"page": {"/produk/bulat"}}.Encode(), nil)
	metaReq.Header.Set("Sec-Fetch-Site", "same-origin")
	metaReq.Header.Set("Sec-Fetch-Dest", "iframe")
	metaReq.AddCookie(&http.Cookie{Name: metaConsentCookie, Value: "yes"})
	metaRes := httptest.NewRecorder()
	metaMux.ServeHTTP(metaRes, metaReq)
	pixel := metaPixelValues(t, metaRes.Body.String())
	if pixel["ViewContent"].Get("cd[content_name]") != "Bulat 1 kg" || pixel["ViewContent"].Get("cd[content_category]") != "Kerupuk Atom" {
		t.Fatalf("Meta ViewContent missing content_name/category: %v", pixel["ViewContent"])
	}
	flushMetaSlots(m)
	var viewContentFound bool
	for len(metaEventsCh) > 0 {
		ev := <-metaEventsCh
		if ev.Name != "ViewContent" {
			continue
		}
		viewContentFound = true
		if ev.Data["content_name"] != pixel["ViewContent"].Get("cd[content_name]") ||
			ev.Data["content_category"] != pixel["ViewContent"].Get("cd[content_category]") {
			t.Fatalf("Meta CAPI ViewContent differs from the browser event: %#v", ev.Data)
		}
	}
	if !viewContentFound {
		t.Fatal("Meta CAPI ViewContent was not sent")
	}

	// 8. Failure case: closed SQLite returns 503 for live feeds instead of stale or out-of-stock data
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/feeds/products.xml", "/feeds/products.csv", "/feeds/products.json", "/llms.txt"} {
		if res := get(path); res.Code != http.StatusServiceUnavailable {
			t.Errorf("%s with closed DB returned %d, want 503", path, res.Code)
		}
	}
}
