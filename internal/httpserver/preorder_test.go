package httpserver

import (
	"net/url"
	"testing"

	"example.com/go-web-app/internal/catalog"
)

func TestPreorderDraft(t *testing.T) {
	line := cartLine{product: product{Name: "Panjang"}, PackGrams: catalog.Pack1Kg, Qty: 7, Grams: 7000, VarietyRequestedGrams: 7000, AvailableGrams: 4000}
	for _, invalid := range []string{"", "+62", "+6581234567"} {
		t.Setenv("NARITA_PREORDER_WHATSAPP", invalid)
		if line.PreorderURL() != "" {
			t.Fatal("unexpected draft for invalid destination")
		}
	}
	t.Setenv("NARITA_PREORDER_WHATSAPP", "+62 812 3456 7890")
	u, err := url.Parse(line.PreorderURL())
	if err != nil || u.Host != "wa.me" || u.Path != "/6281234567890" || u.Query().Get("text") != "Halo Narita, apakah 7 kg Panjang tersedia untuk preorder? Stok online saat ini 4 kg." {
		t.Fatalf("draft = %v, %v", u, err)
	}
	line.AvailableGrams = 7000
	if line.PreorderURL() != "" {
		t.Fatal("unexpected shortage draft")
	}
}
