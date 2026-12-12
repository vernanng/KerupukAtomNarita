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
		contactPagePath:             {">081268415522</a>", "kerupukatomnarita@gmail.com", "Jl. Jend. Sudirman"},
		"/policies/shipping-policy": {"Rp 40.000 per 20 kg", "Rp 30.000 per 20 kg", "Rp 20.000 per 20 kg", "Gratis"},
		"/policies/refund-policy":   {"cacat, rusak, atau keliru", "metode pembayaran awal"},
		"/policies/privacy-policy":  {"DOKU", "Google Maps", "kontrol statistik"},
	} {
		res := guest.request(http.MethodGet, path, nil)
		for _, want := range wants {
			accessCode(t, res, http.StatusOK, want)
		}
		if res.Header().Get("X-Robots-Tag") != "noindex" {
			t.Fatalf("%s is indexable in preview: %v", path, res.Header())
		}
	}
	for _, path := range []string{"/", "/produk/bulat", "/pesan", "/pesan/keranjang"} {
		res := guest.request(http.MethodGet, path, nil)
		for _, info := range shopInformationPages {
			accessCode(t, res, http.StatusOK, `href="`+info.Path+`"`)
		}
	}
	alias := guest.request(http.MethodGet, "/pages/contact", nil)
	if alias.Code != http.StatusMovedPermanently || alias.Header().Get("Location") != contactPagePath {
		t.Fatalf("Shopify contact alias returned %d %v", alias.Code, alias.Header())
	}
}

func TestShopifyProductGroupAndCampaignRedirect(t *testing.T) {
	t.Setenv("NARITA_PUBLIC_URL", "https://shop.example.com")
	t.Setenv("NARITA_SEARCH_INDEXING", "true")
	_, browser := authFixture(t, nil)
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
			Group string `json:"inProductGroupWithID"`
			SKU   string `json:"sku"`
		}
		if !ok || !end || json.Unmarshal([]byte(raw), &value) != nil || value.Group != storefrontProductGroup || value.SKU != item.Key {
			t.Fatalf("wrong product variant schema %s", raw)
		}
	}
	res := guest.request(http.MethodGet, "/products/"+storefrontProductGroup+"?gclid=fixture-click", nil)
	if res.Code != http.StatusMovedPermanently || res.Header().Get("Location") != "/?gclid=fixture-click#produk" {
		t.Fatalf("group redirect returned %d %v", res.Code, res.Header())
	}
	accessCode(t, guest.request(http.MethodGet, "/products/"+storefrontProductGroup+"?variant=unknown", nil), http.StatusNotFound, "")
}
