# Develop Kerupuk Atom Narita

## Run a MacBook preview

When upgrading an existing checkout, stop its previews first. Move each root `.preview-<name>` directory to `.preview/<name>/`, including `mac` for certificates and `local-<port>` for databases. Check for destination conflicts before moving. Use `git worktree move` for linked worktrees.

Use the Go version in [go.mod](../go.mod). From the repository root, run the suite and start a disposable storefront with synthetic data.

```sh
go test ./...
mkdir -p .preview/dev
go build -o .preview/dev/narita ./cmd/server
.preview/dev/narita -addr 127.0.0.1:18478 -db .preview/dev/preview.db
```

That command binds to loopback. Open `http://127.0.0.1:18478/`. New SQLite files use owner-only permissions. Use a fresh `.preview/<name>` directory, database, and port for each independent comparison. Separate concurrent implementations with Git worktrees.

For HTTPS with the private Google sign-in test client, configure the primary checkout’s `.env` and trusted loopback certificate as described in the [Google sign-in runbook](../ops/README.md#google-sign-in-activation), then run:

```sh
sh ops/local-preview 18478
```

The launcher stores the binary and default database in `.preview/local-<port>/` and reads TLS files from `.preview/mac/` in the primary checkout. Pass a disposable SQLite file as the second argument to reuse its data. Use `sh ops/local-preview --doku-sandbox 18478` for the [DOKU Sandbox checkout rehearsal](../ops/README.md#doku-sandbox-preview). Local previews keep search indexing and Google store events disabled.

## Local preview toolbar

In a second terminal, start the width control for the site port:

```sh
go run ./ops/preview-width -site-port 18478 -port 18498
```

For the HTTPS launcher, add `-tls-cert .preview/mac/cert.pem -tls-key .preview/mac/key.pem` from the primary checkout. Use the same protocol for the site and toolbar. Open `http://127.0.0.1:18498/` or `https://127.0.0.1:18498/` in Codex’s built-in @Browser. Append the shopper route to open it directly. Drag **Lebar pratinjau** or use its arrow keys to resize. Open provider flows that require a top-level page through the preview’s direct site URL.

For storefront changes, try direct links, HTMX navigation, ordinary navigation without JavaScript, and keyboard controls. Exercise the same action above and below each affected layout change. Check the subtotal and the relevant stock or payment outcome against disposable SQLite for money or inventory changes. For a migration, test the upgrade on an older copy and run the previous binary against that upgraded copy.

## Code and request flow

| Area | Files |
| --- | --- |
| Server, startup flags, and SQLite | [cmd/server](../cmd/server), [internal/sqlite](../internal/sqlite), [db/migrations](../db/migrations) |
| HTTP entry points and storefront routes | [internal/httpserver](../internal/httpserver) |
| Server-rendered views, embedded photos, HTMX and styles | [web/templates](../web/templates), [web/static](../web/static), [web/assets.go](../web/assets.go) |
| Provider configuration and operator tools | [ops](../ops), [cmd/sqlite-snapshot](../cmd/sqlite-snapshot), [cmd/account-recovery](../cmd/account-recovery) |

Laravel Go `go.laravel.com` v0.3.0 routes the four `/produk/` detail pages, shopper policies under `/policies/` and the `/pages/contact` redirect through its standard-handler API. The application retains its existing Go handlers for the cart, checkout, accounts, admin and provider webhooks. Homepage render data reads the shop record at startup. Restart after changing that record. Each product page reads current online stock. [Laravel Go standard-handler API](https://pkg.go.dev/go.laravel.com/routing@v0.3.0#Router.Handle)

The server prepares compressed HTML for the homepage and compressed responses for embedded JavaScript and CSS at startup. Shared layout resources, the hero, Halal mark and responsive thumbnails have content-versioned URLs that browsers can cache for up to one year. Unversioned asset URLs revalidate using content-derived ETags. A matching ETag returns HTTP 304. Native navigation loads the styles for the current layout. When a boosted link opens a layout for the first time, HTMX waits for that layout’s styles before swapping the page. Compare identical request states and distinguish transfer size, server response time, and browser paint measurements.

## Verify and deliver

The [Feature workflow](../.agents/skills/feature/SKILL.md) is the single source for claiming, verifying, reviewing and releasing work. Run `sh ops/check` for the affected local checks; site changes also need the browser checks above. CI (`go-ci`) covers formatting, Go advisories, CGO-free and race tests, the production binary, the release rollback check and every `ops/test-*`; path-filtered workflows build and test the iOS and Android apps.

Run Codex directly with `sh ops/codex-run`. Use `sol` for a read-only scan, `astra --write` for edits and `review --base origin/main` for independent review. Sessions resume by branch and worktree. Use `--ephemeral` for one-off tasks or `--help` for all options.

### Choosing checks and models

Start with `sh ops/check --plan PATH...` when the files are known. Confirm the hints in the code. Handle routine questions in the current session. For short drafts use `sh ops/codex-run luna --ephemeral "…"`. For visual follow-up use `terra --ephemeral`. Both use low reasoning effort.

For ambiguous tasks, `sh ops/decide-run --preset route "approved summary"` combines intake and skill selection. This optional command sends the supplied text, custom questions, files and images to OpenRouter. Piped input is included only with `--stdin`. Only use approved, sanitized material. Keep private code, personal information and credentials out of the input. Check the model and cost before use. Credentials come from `OPENROUTER_API_KEY` in the environment or the primary checkout’s private `.env`.

Use `--model` or `OPENROUTER_DECISION` to select a model. The default is `typesafe/jev-1.14`. No second model runs unless configured with `--fallback` or `OPENROUTER_DECISION_FALLBACK`. Use `--no-fallback` to override that setting. With a distinct fallback, the helper retries once on transport failure, HTTP 408, 429 or 5xx. A failed or incomplete answer exits nonzero. Continue with local inspection.

The [presets](../ops/decisions.json) also cover pre-review, PR readiness, UI checks, fix verification, collisions and Go failure triage. Use `--raw` to include reported usage. Model advice cannot authorize a merge, waive independent review or replace `sh ops/check`.

Use only disposable records for test purchases, provider events, backups and restores. The [SQLite recovery guide](../ops/README.md#sqlite-backup-and-recovery) covers backup verification and restore.

### Verify the inline pickup receipt

In a preview with disposable stock, select 2 kg of Bulat and 1 kg of Panjang. Enter synthetic contact details and choose **Buat pesanan** once. Confirm the homepage stays open and the order panel shows the receipt number, 3 kg, and Rp 240.000 due on pickup. Use **Lihat status pesanan** to open the private status page. Open the same status URL in a browser without the ordering session and check that access is refused. A repeated submission with the same checkout key must return the same receipt and deduct stock once. With JavaScript disabled, **Tinjau pesanan** opens the server-calculated review before the final action.
