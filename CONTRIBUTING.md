# Contributing to Narita

## Run a MacBook preview

From the repository root, create the private preview files once. Each command refuses to overwrite an existing file.

```sh
sh ops/dev --init      # .env.development
sh ops/staging --init  # .env.staging
```

| Preview | Start | Storefront | SQLite database |
| --- | --- | --- | --- |
| Development | `sh ops/dev` | <http://127.0.0.1:3000> | `.preview/development/preview.db` |
| Staging | `sh ops/staging` | <http://localhost:2000> | `.preview/staging/preview.db` |

Use the hostnames shown to keep browser cookies separate. Stop with Ctrl+C and restart after edits. Both previews are local only; neither deploys anything.

Each launcher sources its own private file as shell code, not `.env`. Use trusted shell assignments and test data only. Never copy production settings into a preview. Both launchers require `NARITA_DOKU_MODE=sandbox`. Leave both sandbox credentials blank to disable online payments. Messaging, indexing and analytics are off by default.

For a fresh disposable preview without the development launcher:

```sh
mkdir -p .preview
preview=$(mktemp -d .preview/dev.XXXXXX)
go run ./cmd/server -addr 127.0.0.1:18479 -db "$preview/preview.db"
```

Open [the storefront](http://127.0.0.1:18479/). The server creates and migrates the database on startup. Stop it with Ctrl+C. Rerun just the last command in the same terminal to keep your data, or the whole block to start fresh.

Go embeds [templates, static assets and posts](web/assets.go) and [SQL migrations](db/schema.go) in the binary. Restart with `go run` after editing them. Refreshing the browser alone won't pick up the changes.

### Cloud development preview

From the repository root, run `go mod download` during setup and `sh ops/dev --cloud` at startup (Node.js 20+). Configure authenticated HTTP preview port **3000**. Use this mode only in an isolated workspace because the proxy listens on all interfaces. It creates the development profile if missing and reuses the development database. Keep credentials blank.

The watcher rebuilds Go and embedded assets, then reloads the browser page. Unsaved form entries can be lost. Compile errors leave the previous build running. The backend uses a free loopback port. Restart the watcher after changing its code or the profile.

### Check desktop and phone layouts

With the HTTP preview running, start the width control in a second terminal:

```sh
go run ./ops/preview-width -site-port 18479 -port 18498
```

Open [the preview toolbar](http://127.0.0.1:18498/) and adjust **Lebar pratinjau**. Try the same action at desktop and phone widths. Check direct links, keyboard controls and ordinary form submission without JavaScript where supported. Open sign-in and payment flows directly on the storefront, outside the frame.

Use [private HTTPS](ops/docs/providers.md) only for sign-in or payment tests. Never seed a shared database.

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

### Schema changes

Add a new numbered file under [db/migrations](db/migrations/). Startup tracks applied filenames, so editing a previously applied migration won't upgrade existing databases. Test both a fresh database and a [consistent snapshot](ops/docs/recovery.md#sqlite-backup-and-recovery) of the previous version. Start the candidate on the copy, compare existing orders, quotes, payment references and Bon balances, then run `PRAGMA foreign_key_check;` on the copy. Expect no rows.

## Mobile test slot

Android emulators and iOS simulators share one device slot per macOS user across clones and worktrees. Follow the [Android](android/README.md) or [iOS](ios/README.md) setup guide first. Run one suite at a time. The UI suites start disposable servers and need port 8080 for Android or 28638 for iOS.


Run `python3 ops/mobile-slot --hold` before manual device work. Clean up and release before running automated suites.

## From issue to merge

1. Check open issues and worktrees. Fetch `origin/main` and [check planned files](ops/docs/delivery.md#before-editing-and-before-pushing) with `python3 ops/delivery.py plan FILE ...`. Agree on file ownership, merge order and preview ports before editing shared files. Use the issue and PR templates; link drafts with `Refs #N`, completed work with `Closes #N`.
2. Use the [review queue](ops/docs/delivery.md#coordinate-the-next-decision) to agree which near-complete PR lands first. Start review alongside hosted checks. Group related fixes locally with one writer per change. Fetch `origin/main` and repeat `python3 ops/delivery.py plan` before pushing. Resolve overlaps and integrate current main before final review. Run focused tests while editing, inspect `git diff --check origin/main...HEAD` and run `sh ops/check` before pushing the batch. This covers Go, tooling, browser scripts and changed mobile platforms. Shared mobile fixtures select both platforms. Use `--portable` when native tools are unavailable and `--all` for shared changes with both toolchains. Record commands, failures and missing coverage. Push earlier when hosted evidence or collaboration is needed.
3. Self-review routine work. For cross-platform or sensitive changes (auth, payment, inventory, migrations, releases, CI or destructive tools), get independent review of the actual diff, acceptance criteria and verification evidence. Keep the PR in draft until findings are resolved and the reviewer confirms the exact head. Group fixes from each review round. After any new commit, including a merge from main, invalidate the prior decision and reassess the changed scope at the new SHA.
4. Complete the [PR review fields](.github/PULL_REQUEST_TEMPLATE.md). Run `python3 ops/delivery.py review N` before marking ready and again before merge. Only for routine self-review, append `--routine`. This read-only check compares the recorded decision to GitHub's live head. Verify the reviewer's evidence and risk classification yourself. The PR author can edit the fields.
5. Merge only with owner authorization, current main included and green required checks. Confirm both `go-ci` and **Narita verification** with `gh pr checks N --required`. Use `gh pr merge N --match-head-commit SHA` with the full reviewed SHA returned above. Verify [push CI and release](ops/docs/release.md#verify-a-merged-release) before cleanup. Deployment requires separate authorization.

### Five-PR review pilot

Keep the original five substantive changes (#660 through the completion of #661) separate from the next five starting with #671. Link corrective PRs to the original change, as with #658 and #662. Count their combined delivery once and retain each PR's CI usage. Keep one writer per change, separate worktrees for independent changes and the shared [mobile test slot](#mobile-test-slot). Request a second reviewer only for a specific unresolved risk.

For sensitive or cross-platform work, give Pi the proposed diff, relevant surrounding
code and test results for the exact head. Use an existing subscription and inspect the
input for secrets or customer data first. For example, pipe the reviewed input to
`pi --no-session --no-tools --no-extensions --no-context-files --no-skills --no-prompt-templates --no-approve --print "Identify concrete regressions and missing tests. Cite paths."`.
If Pi is unavailable, get another independent review. Recheck findings against the
code, fix confirmed defects and repeat review after changes.

Use Freehand only for a specific design question or difficult diagnosis in a
disposable sandbox with no access to the checkout, shell, deployment credentials
or messaging tools. Supply a sanitized example. Keep both tools on demand and
outside CI. Neither can authorize a merge or deployment.

Use the [PR template](.github/PULL_REQUEST_TEMPLATE.md) and [delivery measurement guide](ops/docs/delivery.md). Compare each group of five and retire the temporary reporting prompt after both groups have their 30-day follow-up.

### Narita verification

Go CI runs on every PR targeting main and every push to main. It compares the
tested tree with the PR base or previous push SHA, counting both sides of a
rename. The portable suite, server build, vulnerability scan and race tests
always run. Native checks run in parallel according to the union of these rules.

| Changed paths | Additional CI checks |
| --- | --- |
| Shared contracts in `testdata/mobile/`, `ios/docs/api-contract.md` and `docs/order-invariants.md` | Both platforms |
| `web/`, other `docs/` files, root README.md, AGENTS.md, CONTRIBUTING.md or .gitignore | None |
| `android/` or its workflow | Android unit tests and debug build |
| Other `ios/` files or the iOS workflow | iOS build and unit tests |
| Everything else, including API, schema, Go dependencies and shared CI | Both platforms |

Manual Go CI runs and initial pushes run both platforms. A failed comparison
blocks verification. The individual native workflows still support manual runs.
For shared changes use `sh ops/check --all` locally with both toolchains.
Native unit runs alone do not establish compatibility with a changed live API.
Include focused contract or integration evidence for affected customer flows.

**Narita verification** requires successful selection and Go CI. Each selected
native workflow must succeed and report completion. Each unselected workflow
must be skipped. A queued runner leaves the gate pending. Review changes to
the workflows, selector and gate independently against the exact PR revision.
The PR supplies its own verification code, so a green result alone cannot
establish that the policy was preserved. Before opting in a disposable Mac,
review the workflow and the merge tree it will execute. Treat the runner
label as routing only and keep the VM isolated.

### Mobile response fixtures

[Shared JSON](testdata/mobile) links real Go handlers to native test resources.
Run `go test ./internal/httpserver -run '^TestMobileContracts$' -count=1` with
the synthetic accounts and disposable SQLite store provided by the test. Both
apps decode bootstrap, sign-in and account responses. Android also checks
storefront availability and postage, while iOS checks product packs and a
signed-in pickup quote. Review any changed fields with the affected client
before updating a fixture. Never copy live accounts, session tokens or quotes.
