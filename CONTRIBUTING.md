# Contributing to Kerupuk Atom Narita

Run commands from the repository root on the MacBook. Use the Go version in [go.mod](go.mod), a shell without production settings and synthetic customer data. The basic storefront and pay-at-pickup flow need no provider credentials.

## Repository map

| Path | Contents |
| --- | --- |
| [cmd/](cmd/) | Server, account recovery and SQLite snapshot commands |
| [internal/](internal/) | HTTP handlers, catalog, storage, postal rates, payments and WhatsApp integrations |
| [db/](db/) | SQLite schema and numbered migrations |
| [web/](web/) | Go templates, static assets and blog posts |
| [android/](android/README.md) | Android app, Android CLI setup and emulator tests |
| [ios/](ios/README.md) | iPhone and iPad app, MobileBuildMCP CLI setup and simulator tests |
| [tests/](tests/) | Storefront integration tests |
| [ops/](ops/README.md) | Preview tools, checks, backups, recovery and deployment procedures |

## Run a MacBook preview

```sh
mkdir -p .preview
preview=$(mktemp -d .preview/dev.XXXXXX)
go run ./cmd/server -addr 127.0.0.1:18479 -db "$preview/preview.db"
```

Open [the storefront](http://127.0.0.1:18479/). The server creates and migrates the database on startup. Stop it with Ctrl+C. Rerun just the last command in the same terminal to keep your data, or the whole block to start fresh.

Go embeds [templates, static assets and posts](web/assets.go) and [SQL migrations](db/schema.go) in the binary. Restart with `go run` after editing them. Refreshing the browser alone won't pick up the changes.

### Check desktop and phone layouts

With the HTTP preview running, start the width control in a second terminal:

```sh
go run ./ops/preview-width -site-port 18479 -port 18498
```

Open [the preview toolbar](http://127.0.0.1:18498/) and adjust **Lebar pratinjau**. Try the same action at desktop and phone widths. Check direct links, keyboard controls and ordinary form submission without JavaScript where supported. Open sign-in and payment flows directly on the storefront, outside the frame.

### Sign-in and payment previews

The server reads exported environment variables. For Google sign-in, configure the [private test client](ops/docs/providers.md#google-in-the-disposable-preview) in the primary checkout's ignored `.env` (mode `0600`). The [launcher](ops/local-preview) also expects a trusted loopback certificate and key at `.preview/mac/cert.pem` and `.preview/mac/key.pem` in that checkout.

```sh
sh ops/local-preview 18478
```

Open <https://127.0.0.1:18478/>. The launcher builds the current worktree but reuses `.preview/local-18478/preview.db` in the primary checkout. **Use a different port for each worktree** to avoid sharing data or overwriting another build.

For online payments, use [DOKU Sandbox](ops/docs/providers.md#doku-sandbox-preview) with test credentials. `sh ops/local-preview --doku-sandbox 19982` uses a separate `doku-sandbox.db` by default. Repeat the payment status check and verify that the receipt, stock and balance change only once.

## Verify a pickup order in SQLite

Start with a fresh HTTP preview as above. After startup, press Ctrl+C and run this in the same terminal to give Bulat 1,500 g of stock. **Only seed a disposable database.**

```sh
sqlite3 "$preview/preview.db" "UPDATE online_stock SET kg=1, grams=1500 WHERE variant='bulat';"
go run ./cmd/server -addr 127.0.0.1:18479 -db "$preview/preview.db"
```

Both [pack sizes](internal/catalog/variant.go) draw from the same stock. Try ordering one 1 kg pack and two 500 g packs. The store should prevent the 2,000 g order without reserving stock. Then [try one of each](http://127.0.0.1:18479/pesan/checkout?bulat=1&bulat-500g=1), choose pickup and **Bayar saat ambil**, and place the order.

Stop the preview and inspect the result in the same terminal:

```sh
sqlite3 -header -column "$preview/preview.db" <<'SQL'
SELECT id, status, total_grams, subtotal, shipping_fee, total FROM orders;
SELECT order_id, variant, pack_grams, quantity FROM order_lines ORDER BY pack_grams;
SELECT variant, grams FROM online_stock WHERE variant='bulat';
SQL
```

Expect one `pickup_unpaid` order, two lines with quantity 1 each and zero grams left. The total should be **Rp 180.000**: Rp 120.000 + Rp 60.000, with no pickup fee. For the automated shortage, reservation and cancellation cases, see [pricing_500g_test.go](internal/httpserver/pricing_500g_test.go).

## Choose checks for the change

`--plan` lists checks for proposed paths without running them. `sh ops/check` selects checks from the branch diff, local edits and untracked files.

```sh
sh ops/check --plan web/templates/checkout.html internal/catalog/variant.go
sh ops/check
```

For a focused run or a full Go pass:

```sh
go test ./internal/httpserver -run '^(TestGuestCheckout|TestMoroPayAtPickup|TestPricingAnd500gVariants)$'
go test ./tests
go vet ./...
go test ./...
```

The [Go CI workflow](.github/workflows/go-ci.yml) also covers formatting, race detection, security checks and operations scripts.

### Schema changes

Add a new numbered file under [db/migrations](db/migrations/). Startup tracks applied filenames, so editing a previously applied migration won't upgrade existing databases. Test both a fresh database and a [consistent snapshot](ops/docs/recovery.md#sqlite-backup-and-recovery) of the previous version. Start the candidate on the copy, compare existing orders, quotes, payment references and Bon balances, then run `PRAGMA foreign_key_check;` on the copy. Expect no rows.

## Mobile test slot

Android emulators and iOS simulators share one device slot per macOS user across clones and worktrees. Follow the [Android](android/README.md) or [iOS](ios/README.md) setup guide first. Run one suite at a time. The UI suites start disposable servers and need port 8080 for Android or 28638 for iOS.

```sh
python3 ops/mobile-slot --ios-unit
python3 ops/mobile-slot --ios-ui
python3 ops/mobile-slot --android-ui
```

For manual work, run `python3 ops/mobile-slot --hold` in a separate terminal and wait for **ACQUIRED**. Start the [HTTP preview](#run-a-macbook-preview) with the matching port:

| Debug client | Server `-addr` on the Mac | URL in the app |
| --- | --- | --- |
| iOS simulator | `127.0.0.1:28638` | `http://127.0.0.1:28638` |
| Android emulator | `127.0.0.1:8080` | `http://10.0.2.2:8080` |

Stop your preview and device, then press Enter in the holding terminal to release the slot. Automated suites acquire the slot themselves.

## Screen for existing work

Before opening an issue, claiming or drafting, run `sh ops/work-status --task "Prevent duplicate payment callbacks"`. Include an existing issue number when known, e.g. `--task "#42 payment callbacks"`. Quote the argument. This read-only mode replaces the dashboard with a short report:

| Exit | Result | Action |
| --- | --- | --- |
| 0 | CLEAR | No likely match. Continue within authorization; this does not reserve work. |
| 1 | UNKNOWN | Stop. Check GitHub access, incomplete listings or an unresolved reference. |
| 2 | REVIEW | Compare scope and acceptance criteria. Reuse equivalent issues, check the issue number before claiming and ask if ambiguous. |
| 3 | BLOCKED | An explicit reference identifies active work. Stop and coordinate with its owner. Only the verified owner may retry or extend the existing claim on the same branch. |

Screening checks open issues and PRs (including drafts), not merged work. It compares title and description words, not meaning. Different wording can miss duplicates; shared terms can flag independent work. It shows up to five candidates and refuses listings exceeding 1,000 issues or PRs. A numbered reference checks Live State, issue branches and PR lines like `Refs #42` or `Closes #42`. Use the dashboard separately for local conflicts and `ops/claim` for file ownership. Never bypass a failed claim. A different tool cannot take over an In Progress issue. Matching tool names do not prove session ownership.

## From issue to merge

1. [Screen for existing work](#screen-for-existing-work) with `sh ops/work-status --task "specific task"` before opening an issue, claiming or drafting. Use the [issue template](.github/ISSUE_TEMPLATE/feature.md) to record the expected result, failure case, acceptance criteria and shared files. Run `sh ops/work-status` to check for overlapping work and port conflicts.
2. When authorized, run `sh ops/claim <N> <slug> --files "path/a, path/b"`. It creates or reuses the issue worktree, pushes the branch and opens a draft PR against `main`. Work in that worktree. Re-run claim with the full file list before expanding scope. See the [GitHub commands](ops/docs/github.md) for reservations and project access.
3. Follow the [PR template](.github/PULL_REQUEST_TEMPLATE.md). Split or explain changes over roughly 600 non-generated lines. Use `Refs #<N>` in drafts and `Closes #<N>` once the full scope is ready.
4. Self-review routine work. Get independent review for complex or cross-platform behavior, authentication, payments, inventory, migrations, release automation or destructive tooling. A human or a fresh-context reviewer can check the diff against acceptance criteria. Record findings and resolve valid issues.
5. Use focused checks during development. For an authorized `sh ops/finish <N> --merge <reviewed-sha>`, run `sh ops/check --record` on the clean final commit with current `origin/main` in place of a duplicate affected run. Repeat if the head or base changes or affected checks fail. Record results and the full reviewed commit SHA in the PR. Use that SHA for the merge. The branch must include current main.
6. After an authorized external merge, `sh ops/finish <N>` verifies push CI and updates the issue and board before cleanup. The `--merge` path already does this. See [release verification](ops/docs/release.md#verify-a-merged-release).
