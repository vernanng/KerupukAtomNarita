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

## Private preview

The current development preview runs from a locally built binary. Its systemd unit is `ops/narita-local.service`. It listens on loopback port 8080, with tailnet-only HTTPS on port 8443. It stores SQLite data outside the checkout and embeds the HTML and CSS at build time. Local edits reach the preview after rebuilding and restarting the service.

On the configured host, run:

```sh
CGO_ENABLED=0 go test ./...
CGO_ENABLED=0 go build -o /tmp/narita-preview ./cmd/server
sudo install -m 0755 /tmp/narita-preview /opt/narita-local/server.next
sudo mv -T /opt/narita-local/server.next /opt/narita-local/server
sudo systemctl restart narita-local
tailscale serve status
```

For the Xendit test checkout, use the variables in `ops/local.env.example`. Put the actual values in the root-owned, mode-0600 file `/etc/narita/local.env` on the host, then restart the service. Use the private HTTPS origin reported by Tailscale and the merchant's agreed product and unit price. Keep the Xendit test secret out of the repository. The hosted test payment page is operated by Xendit. The local service checks the result server-side.

## Optional GitHub deployment workflow

The private preview above is operated independently. The following workflow applies to the alternate GitHub deployment units in `ops/`. Run only one application unit on port 8080.


Open a feature branch and pull request against `main`. The `go-ci` GitHub Actions job checks formatting, runs vet, CGO-free tests, and race-enabled tests, builds the app, and exercises release rollback. Merge manually after it passes.

The development host polls GitHub every two minutes. A successful push run of the CI workflow for the current main SHA permits deployment. Releases live under `/opt/go-web-app/releases`. The active release is the `current` symlink. SQLite data lives separately at `/var/lib/go-web-app/notes.db`. Schema changes must remain compatible with the previous binary for rollback.

The app listens on loopback port 8080. Tailscale Serve forwards private HTTPS on port 8443. Use the HTTPS address printed by `tailscale serve status` from an authorized tailnet device.

Inspect `systemctl status go-web-deploy.timer go-web-app.service` and `journalctl -u go-web-deploy.service` for deployment state. A failed health check restores the prior release and records the rejected commit in the releases directory's `failed` file. After resolving an environmental issue, remove that marker and start `go-web-deploy.service` to retry the same commit. A different main SHA is considered automatically.
