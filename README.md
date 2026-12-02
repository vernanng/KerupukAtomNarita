# Field Notes

A small Go, SQLite, and htmx website for saving notes. It uses Go 1.22.2 or later. The Go process runs an embedded SQLite WebAssembly module with wazero and stores notes in a standard SQLite database file. Build the server with `CGO_ENABLED=0 go build ./cmd/server`.

Run `go run ./cmd/server` and open http://127.0.0.1:8080. The first run creates `notes.db` in the working directory. Use `-db` and `-addr` after the package name to change the database path or listen address. Run `go test ./...` to check both htmx and ordinary form submissions.

```text
cmd/server/          Server entry point and flags
db/migrations/       SQLite schema, embedded by db/schema.go
internal/httpserver/ Routes, form validation, responses, and integration test
internal/sqlite/     SQLite connection and note queries
web/templates/       Full page and reusable note fragment
web/static/          Stylesheet and vendored htmx
web/assets.go        Embeds templates and static assets in the binary
```

## Internal development

Open a feature branch and pull request against `main`. The `go-ci` GitHub Actions job checks formatting, runs vet, CGO-free tests, and race-enabled tests, builds the app, and exercises release rollback. Merge manually after it passes.

The development host polls GitHub every two minutes. A successful push run of the CI workflow for the current main SHA permits deployment. Releases live under `/opt/go-web-app/releases`. The active release is the `current` symlink. SQLite data lives separately at `/var/lib/go-web-app/notes.db`. Schema changes must remain compatible with the previous binary for rollback.

The app listens on loopback port 8080. Tailscale Serve forwards private HTTPS on port 8443. Use the HTTPS address printed by `tailscale serve status` from an authorized tailnet device. The shared notebook is visible to everyone granted access to this endpoint.

Inspect `systemctl status go-web-deploy.timer go-web-app.service` and `journalctl -u go-web-deploy.service` for deployment state. A failed health check restores the prior release and records the rejected commit in the releases directory's `failed` file. After resolving an environmental issue, remove that marker and start `go-web-deploy.service` to retry the same commit. A different main SHA is considered automatically.
