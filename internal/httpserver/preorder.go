package httpserver

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

func (line cartLine) PreorderURL() string {
	if line.Kg <= line.Available {
		return ""
	}
	phone := normalizedPhone(os.Getenv("NARITA_PREORDER_WHATSAPP"))
	if !strings.HasPrefix(phone, "62") || !registrationMobile.MatchString(strings.TrimPrefix(phone, "62")) {
		return ""
	}
	message := fmt.Sprintf("Halo Narita, apakah %d kg %s tersedia untuk preorder? Stok online saat ini %d kg.", line.Kg, line.Name, line.Available)
	return "https://wa.me/" + phone + "?" + url.Values{"text": {message}}.Encode()
}
