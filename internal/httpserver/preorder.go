package httpserver

import (
	"fmt"
	"net/url"
	"os"
	"strings"

	"example.com/go-web-app/internal/catalog"
)

func (line cartLine) PreorderURL() string {
	if !line.IsShort() {
		return ""
	}
	phone := normalizedPhone(os.Getenv("NARITA_PREORDER_WHATSAPP"))
	if !strings.HasPrefix(phone, "62") || !registrationMobile.MatchString(strings.TrimPrefix(phone, "62")) {
		return ""
	}
	message := fmt.Sprintf("Halo Narita, apakah %s %s tersedia untuk preorder? Stok online saat ini %s.", line.QuantityLabel(), line.Name, catalog.FormatGramsID(line.AvailableGrams))
	return "https://wa.me/" + phone + "?" + url.Values{"text": {message}}.Encode()
}
