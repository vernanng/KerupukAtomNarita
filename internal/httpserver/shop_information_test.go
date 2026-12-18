package httpserver

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestShopInformationNavigation(t *testing.T) {
	_, browser := authFixture(t, nil)
	guest := browser()
	for path, wants := range map[string][]string{
		contactPagePath:             {`class="shop-policy__back" href="/">‹ Kembali ke toko</a>`, `<h1>Hubungi Kami</h1>`, `href="tel:+6281268415522">081268415522</a>`, "sertakan nomor pesanan", `href="mailto:store@kerupuknarita.com">store@kerupuknarita.com</a>`, "Jl. Jend. Sudirman", `href="https://wa.me/6281268415522" target="_blank" rel="noopener noreferrer" hx-boost="false">Chat via WhatsApp`, `target="_blank" rel="noopener noreferrer" hx-boost="false">Buka lokasi di Google Maps</a>`},
		"/policies/shipping-policy": {`class="shop-policy__back" href="/">‹ Kembali ke toko</a>`, "Rp 40.000 per 20 kg", "Rp 30.000 per 20 kg", "Rp 20.000 per 20 kg", "Gratis"},
		"/policies/refund-policy":   {`class="shop-policy__back" href="/">‹ Kembali ke toko</a>`, "cacat, rusak, atau keliru", "metode pembayaran awal", `<a href="/policies/contact-information">Hubungi Narita</a> untuk menanyakan status pengembalian dana.`},
		"/policies/privacy-policy":  {`class="shop-policy__back" href="/">‹ Kembali ke toko</a>`, "DOKU", "Google Maps", "kontrol statistik"},
	} {
		res := guest.request(http.MethodGet, path, nil)
		if path == contactPagePath && strings.Contains(res.Body.String(), "628983703325") {
			t.Errorf("%s unexpectedly contains old WhatsApp number", path)
		}
		for _, want := range wants {
			accessCode(t, res, http.StatusOK, want)
		}
		if path == contactPagePath && strings.Contains(res.Body.String(), "kerupukatomnarita@gmail.com") {
			t.Fatalf("%s still contains old email address", path)
		}
		if res.Header().Get("X-Robots-Tag") != "noindex" {
			t.Fatalf("%s is indexable in preview: %v", path, res.Header())
		}
	}
	for _, path := range []string{"/", "/produk/bulat", "/pesan", "/pesan/keranjang"} {
		res := guest.request(http.MethodGet, path, nil)
		if path == "/" && strings.Contains(res.Body.String(), "628983703325") {
			t.Errorf("%s unexpectedly contains old WhatsApp number", path)
		}
		for _, info := range shopInformationPages {
			accessCode(t, res, http.StatusOK, `href="`+info.Path+`"`)
		}
		if path != "/produk/bulat" {
			accessCode(t, res, http.StatusOK, `href="https://www.facebook.com/kerupukatomnarita" target="_blank" rel="noopener noreferrer" hx-boost="false"`)
			accessCode(t, res, http.StatusOK, `href="https://www.instagram.com/kerupukatomnarita/" target="_blank" rel="noopener noreferrer" hx-boost="false"`)
			_, links, found := strings.Cut(res.Body.String(), `class="footer-shortcuts">`)
			shortcuts, _, closed := strings.Cut(links, "</nav>")
			if !found || !closed || strings.Contains(shortcuts, `href="/#produk"`) || strings.Contains(shortcuts, "Menu</a>") {
				t.Errorf("%s: expected social shortcuts without the Menu link", path)
			}
			for _, name := range []string{"Facebook", "Instagram"} {
				if !strings.Contains(shortcuts, `aria-label="`+name+`"`) || strings.Contains(shortcuts, name+"</a>") {
					t.Errorf("%s: expected an icon-only %s link with an accessible name", path, name)
				}
			}
		}
	}
	alias := guest.request(http.MethodGet, "/pages/contact", nil)
	if alias.Code != http.StatusMovedPermanently || alias.Header().Get("Location") != contactPagePath {
		t.Fatalf("Shopify contact alias returned %d %v", alias.Code, alias.Header())
	}
}

func TestContactPageUnavailableWhenStoreClosed(t *testing.T) {
	store, browser := authFixture(t, nil)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	res := browser().request(http.MethodGet, contactPagePath, nil)
	accessCode(t, res, http.StatusServiceUnavailable, "Informasi toko belum tersedia.")
	if strings.Contains(res.Body.String(), "mailto:store@kerupuknarita.com") {
		t.Fatalf("unavailable contact page unexpectedly rendered contact email: %s", res.Body.String())
	}
}

func TestShopifyProductGroupAndCampaignRedirect(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	store, browser := authFixture(t, nil)
	if _, err := store.Exec("UPDATE online_stock SET kg=7 WHERE variant='bulat'"); err != nil {
		t.Fatal(err)
	}
	guest := browser()
	for _, item := range products {
		query := url.Values{
			"variant":      {item.ShopifyVariant},
			"gclid":        {"fixture-click"},
			"utm_campaign": {"narita redirect"},
		}
		redirect := guest.request(http.MethodGet, "/products/"+storefrontProductGroup+"?"+query.Encode(), nil)
		target, err := url.Parse(redirect.Header().Get("Location"))
		query.Del("variant")
		if redirect.Code != http.StatusMovedPermanently || err != nil || target.IsAbs() || target.Path != "/produk/"+item.Key || target.RawQuery != query.Encode() {
			t.Fatalf("variant redirect returned %d %v", redirect.Code, redirect.Header())
		}
		res := guest.request(http.MethodGet, target.RequestURI(), nil)
		if res.Code != http.StatusOK || strings.Contains(res.Header().Get("Link"), "?") {
			t.Fatalf("variant campaign affected indexing: %d %v", res.Code, res.Header())
		}
		_, rest, ok := strings.Cut(res.Body.String(), `<script type="application/ld+json">`)
		raw, _, end := strings.Cut(rest, "</script>")
		var value struct {
			Type     string `json:"@type"`
			Group    string `json:"productGroupID"`
			Variants []struct {
				Group string   `json:"inProductGroupWithID"`
				SKU   string   `json:"sku"`
				Color string   `json:"color"`
				URL   string   `json:"url"`
				Image []string `json:"image"`
				Offer struct {
					URL             string `json:"url"`
					Price           int64  `json:"price"`
					Currency        string `json:"priceCurrency"`
					Availability    string `json:"availability"`
					ShippingDetails []struct {
						Type                string `json:"@type"`
						ShippingDestination struct {
							Country    string `json:"addressCountry"`
							PostalCode string `json:"postalCode"`
						} `json:"shippingDestination"`
						ShippingRate struct {
							Value    int64  `json:"value"`
							Currency string `json:"currency"`
						} `json:"shippingRate"`
					} `json:"shippingDetails"`
				} `json:"offers"`
			} `json:"hasVariant"`
		}
		if !ok || !end || json.Unmarshal([]byte(raw), &value) != nil || value.Type != "ProductGroup" ||
			value.Group != storefrontProductGroup || len(value.Variants) != len(products)*2 {
			t.Fatalf("wrong product group schema %s", raw)
		}
		primary := value.Variants[0]
		landing := "https://shop.example.com" + target.Path
		wantAvailability := "https://schema.org/OutOfStock"
		if item.Key == "bulat" {
			wantAvailability = "https://schema.org/InStock"
		}
		if primary.Group != storefrontProductGroup || primary.SKU != item.Key || primary.Color != item.Color ||
			primary.URL != landing || len(primary.Image) < 2 ||
			primary.Image[0] != "https://shop.example.com/static/"+item.FeedImage ||
			primary.Image[1] != "https://shop.example.com/static/"+item.Image ||
			primary.Offer.URL != landing || primary.Offer.Price != pricePerKg || primary.Offer.Currency != "IDR" ||
			primary.Offer.Availability != wantAvailability ||
			len(primary.Offer.ShippingDetails) != 2 ||
			primary.Offer.ShippingDetails[0].ShippingRate.Value != 0 ||
			primary.Offer.ShippingDetails[0].ShippingDestination.PostalCode != kantorPosOriginPostalCode ||
			primary.Offer.ShippingDetails[1].ShippingRate.Value != kantorPosMaxRatePerKg() ||
			primary.Offer.ShippingDetails[1].ShippingDestination.Country != "ID" {
			t.Fatalf("wrong active product and offer %s", raw)
		}
		seen := map[string]bool{landing: true}
		for _, sibling := range value.Variants[1:] {
			if seen[sibling.URL] || sibling.SKU != "" || sibling.Offer.URL != "" {
				t.Fatalf("expected an unfilled link for a sibling variant, got %s", raw)
			}
			seen[sibling.URL] = true
		}
		for _, sibling := range products {
			if !seen["https://shop.example.com/produk/"+sibling.Key] {
				t.Errorf("missing sibling variant %s", sibling.Key)
			}
		}
	}
	res := guest.request(http.MethodGet, "/products/"+storefrontProductGroup+"?gclid=fixture-click", nil)
	if res.Code != http.StatusMovedPermanently || res.Header().Get("Location") != "/?gclid=fixture-click#produk" {
		t.Fatalf("group redirect returned %d %v", res.Code, res.Header())
	}
	accessCode(t, guest.request(http.MethodGet, "/products/"+storefrontProductGroup+"?variant=unknown", nil), http.StatusNotFound, "")
}
