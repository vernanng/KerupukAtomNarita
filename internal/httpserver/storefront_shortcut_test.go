package httpserver

import (
	"strings"
	"testing"
)

func TestStorefrontShortcuts(t *testing.T) {
	store, browser := authFixture(t, nil)
	guest := browser()
	for _, item := range products {
		page := guest.request("GET", "/?"+item.Key+"=1", nil)
		body := page.Body.String()
		if page.Code != 200 || page.Header().Get("Cache-Control") != "private, no-store" ||
			!strings.Contains(body, `data-variant="`+item.ShopifyVariant+`"`) ||
			!strings.Contains(body, `data-pack-grams="1000" data-price="120000" value="1"`) ||
			!strings.Contains(body, `data-order-weight>1 kg`) || !strings.Contains(body, `data-order-total>Rp 120.000`) ||
			!strings.Contains(body, item.Name+" · 1 kg") || !strings.Contains(body, `name="contact_phone"`) {
			t.Errorf("incomplete shortcut %s: %d", item.Key, page.Code)
		}
	}
	for _, query := range []string{"bulat=1&bulat=1", "unknown=1", "bulat=2", "bulat=1&panjang=1"} {
		if strings.Contains(guest.request("GET", "/?"+query, nil).Body.String(), `data-private-navigation`) {
			t.Errorf("unexpected prefilled order for %s", query)
		}
	}
	var orders int
	if err := store.QueryRow("SELECT COUNT(*) FROM orders").Scan(&orders); err != nil || orders != 0 {
		t.Fatalf("GET created an order: %d %v", orders, err)
	}
}
