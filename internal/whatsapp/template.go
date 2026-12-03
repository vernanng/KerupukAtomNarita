// Package whatsapp sends approved WhatsApp Business templates through Meta's Cloud API.
package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

var validVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)
var validSender = regexp.MustCompile(`^[0-9]+$`)
var client = &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func SendTemplate(ctx context.Context, phone, template, language string, components []map[string]any) error {
	token, sender, version := os.Getenv("WHATSAPP_ACCESS_TOKEN"), os.Getenv("WHATSAPP_PHONE_NUMBER_ID"), os.Getenv("WHATSAPP_GRAPH_VERSION")
	if version == "" {
		version = "v27.0"
	}
	if token == "" || !validSender.MatchString(sender) || !validVersion.MatchString(version) || template == "" || language == "" {
		return errors.New("WhatsApp template delivery is not configured")
	}
	t := map[string]any{"name": template, "language": map[string]string{"code": language}}
	if len(components) > 0 {
		t["components"] = components
	}
	payload, err := json.Marshal(map[string]any{"messaging_product": "whatsapp", "to": phone, "type": "template", "template": t})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://graph.facebook.com/"+version+"/"+sender+"/messages", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("WhatsApp returned HTTP %d", res.StatusCode)
	}
	var receipt struct{ Messages []struct{ ID string } }
	if err := json.NewDecoder(io.LimitReader(res.Body, 65536)).Decode(&receipt); err != nil {
		return err
	}
	if len(receipt.Messages) == 0 || receipt.Messages[0].ID == "" {
		return errors.New("WhatsApp omitted message ID")
	}
	return nil
}
