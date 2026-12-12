# Develop Kerupuk Atom Narita

## Run a MacBook preview

Use the Go version in [go.mod](../go.mod). From the repository root, run the suite and start a disposable storefront with synthetic data.

```sh
go test ./...
mkdir -p .preview-dev
go build -o .preview-dev/narita ./cmd/server
.preview-dev/narita -addr 127.0.0.1:18478 -db .preview-dev/preview.db
```

That command binds to loopback. Open `http://127.0.0.1:18478/`. New SQLite files use owner-only permissions. Use a fresh `.preview-*` directory, database, and port for each independent comparison. Separate concurrent implementations with Git worktrees.

For HTTPS with the private Google sign-in test client, configure the primary checkout’s `.env` and trusted loopback certificate as described in the [Google sign-in runbook](../ops/README.md#google-sign-in-activation), then run:

```sh
sh ops/local-preview 18478
```

Pass a disposable SQLite file as the second argument to reuse its data. Use `sh ops/local-preview --doku-sandbox 18478` for the [DOKU Sandbox checkout rehearsal](../ops/README.md#doku-sandbox-preview). Local previews keep search indexing and Google store events disabled.

## Local preview toolbar

In a second terminal, start the width control for the site port:

```sh
go run ./ops/preview-width -site-port 18478 -port 18498
```

For the HTTPS launcher, add `-tls-cert .preview-mac/cert.pem -tls-key .preview-mac/key.pem` from the primary checkout. Use the same protocol for the site and toolbar. Open `http://127.0.0.1:18498/` or `https://127.0.0.1:18498/` in Codex’s built-in @Browser. Append the shopper route to open it directly. Drag **Lebar pratinjau** or use its arrow keys to resize. Open provider flows that require a top-level page through the preview’s direct site URL.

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

Before claiming or editing work, run `sh ops/work-status` (or `sh ops/work-status --offline` without network access) to inspect open GitHub issues, active board items, open PRs with changed files, local worktrees, active loopback preview listeners, and collision/hygiene warnings (overlapping PR files, stale merged worktrees, and high listener counts). Open or claim an issue with a `Live State` block before branching, work in an isolated worktree on `issue-<N>-<short-slug>`, open a linked Draft PR (`Refs #<N>`) before editing code, and keep the issue's `Live State` block current across status changes and session pauses. Agents must state their authoring tool and human-readable model name on every GitHub issue (`Owner / Tool / Model` in `Live State`), pull request (`Author / Model`), comment, and peer review they create.

To collaborate across Antigravity and Codex CLI (`gpt-6.3-astra` medium and `gpt-6.2-sol` medium) with warm per-branch sessions, contract-first parallelism, and cross-model reviews, use `sh ops/codex-run` (`sol`, `astra`, `review`, `queue`, `session`) and the [Codex collaboration skill](../.agents/skills/codex-collab/SKILL.md). Run `go test ./...`, `go vet ./...`, `sh ops/test-work-status`, and `sh ops/test-codex-run` before review. Site changes also need the browser checks above. Before marking a PR ready, run a fresh-context, read-only peer reviewer pass (for example `sh ops/codex-run review --base origin/main`) against the diff and acceptance criteria, resolve findings, and switch `Refs #<N>` to `Closes #<N>` only for completed scope. The standard CI job covers formatting, Go advisories, CGO-free tests, the production binary, a release rollback check, `ops/test-work-status`, and `ops/test-codex-run`. A separate job runs the race suite. Merge after the PR satisfies its acceptance criteria, review blockers are resolved, and required checks pass on its latest revision. Record the merged SHA, verify the Go CI push run on `main`, and remove the finished worktree and merged local branch. The [project workflow](../AGENTS.md) and [operations runbook](../ops/README.md) describe release boundaries.

Use only disposable records for test purchases, provider events, backups and restores. The [SQLite recovery guide](../ops/README.md#sqlite-backup-and-recovery) covers backup verification and restore. The [Buku demo](buku.md#rehearse-with-synthetic-data) is a separate owner preview.

### Verify the inline pickup receipt

In a preview with disposable stock, select 2 kg of Bulat and 1 kg of Panjang. Enter synthetic contact details and choose **Buat pesanan** once. Confirm the homepage stays open and the order panel shows the receipt number, 3 kg, and Rp 240.000 due on pickup. Use **Lihat status pesanan** to open the private status page. Open the same status URL in a browser without the ordering session and check that access is refused. A repeated submission with the same checkout key must return the same receipt and deduct stock once. With JavaScript disabled, **Tinjau pesanan** opens the server-calculated review before the final action.
