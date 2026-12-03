# Kerupuk Atom Narita

A visitor page for Kerupuk Atom Narita in Moro, Karimun. Go renders the store address from SQLite running as embedded WebAssembly. htmx expands the location code in place. The same link works without JavaScript.

Run `go run ./cmd/server` and open http://127.0.0.1:8080. Use `-db` to select the SQLite file. Run `CGO_ENABLED=0 go test ./...` to check the visitor flow.

```text
cmd/server/          Server entry point and flags
db/migrations/       SQLite schema, embedded by db/schema.go
internal/httpserver/ Visitor routes, responses, and integration test
internal/sqlite/     SQLite connection and store listing
web/templates/       Full page and location details fragment
web/static/          Stylesheet and vendored htmx
web/assets.go        Embeds templates and static assets in the binary
```

## Review a cart and continue to checkout

Open **Pesan (uji coba)**, enter whole kilograms for Bulat, Lonjong, or Warna Warni Panjang, then select **Tinjau keranjang**. Leave a variant at zero to skip it. Review the line amounts and subtotal at Rp 80,000/kg. **Ubah jumlah** reopens the picker with your quantities. **Lanjut ke checkout** carries the reviewed items to checkout. Opening `/checkout` directly starts at the quantity picker. The cart travels in the URL, so reloading the page preserves it. This step does not create an order or reserve stock.

## Preview a Xendit test order

In the Xendit dashboard, switch to Test Mode and create a Payment Link for one Kerupuk Atom Narita at the IDR amount you want to test. Copy the hosted checkout URL, then start the preview in the same terminal:

```sh
read -r XENDIT_TEST_PAYMENT_LINK
export XENDIT_TEST_PAYMENT_LINK
go run ./cmd/server
```

Paste the link at the `read` prompt. After reviewing a cart, continue to checkout and select **Buka demo Xendit**. This optional link appears only when configured. Each visit opens the same hosted order. After payment or expiry, create a fresh test link and restart the preview. Product details, amount and simulated payment status are managed in Xendit.

## Internal development

Open a feature branch and pull request against `main`. The `go-ci` GitHub Actions job checks formatting, runs vet, CGO-free tests, and race-enabled tests, builds the app, and exercises release rollback. Merge manually after it passes.

The development host polls GitHub every two minutes. A successful push run of the CI workflow for the current main SHA permits deployment. Releases live under `/opt/go-web-app/releases`. The active release is the `current` symlink. SQLite data lives separately at `/var/lib/go-web-app/notes.db`. Schema changes must remain compatible with the previous binary for rollback.

The app listens on loopback port 8080. Tailscale Serve forwards private HTTPS on port 8443. Use the HTTPS address printed by `tailscale serve status` from an authorized tailnet device.

Inspect `systemctl status go-web-deploy.timer go-web-app.service` and `journalctl -u go-web-deploy.service` for deployment state. A failed health check restores the prior release and records the rejected commit in the releases directory's `failed` file. After resolving an environmental issue, remove that marker and start `go-web-deploy.service` to retry the same commit. A different main SHA is considered automatically.
