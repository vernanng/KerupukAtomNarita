# Narita operations

Develop, test and preview on the MacBook. A feature release is the reviewed merge on GitHub and passing push CI on `main`. GTA serves its pinned private installation. See the project guide for branch workflow and the local browser toolbar. [Development and preview](../README.md#develop-on-the-macbook)

## Agent workflow helpers

Use POSIX `sh`, Python 3, Git and authenticated GitHub CLI. Set `NARITA_AGENT='<tool> / <model-name>'` for attribution.

| Command | Does |
| --- | --- |
| `sh ops/work-status [--offline] [--verbose]` | Preflight. Runs GitHub queries in parallel and prints each open issue with its status on the configured board, PRs (files only when they overlap or are on the current branch), active worktrees, listeners and collision warnings. Merged stale worktrees are folded into a count. `--verbose` prints full detail and the board list. |
| `sh ops/claim <N> <slug> [--here] [--port P] [--files "a, b"]` | Checks declared dependencies and ownership first. New claims require paths here or on the issue. Creates or reuses `issue-<N>-<slug>` in `${NARITA_WORKTREE_ROOT:-<primary-parent>/KerupukAtomNarita-worktrees}` (or the current clean worktree with `--here`). Adds an empty start commit, pushes, opens a Draft PR from the template, moves the card to In Progress and fills `Live State`. Safe to re-run. |
| `sh ops/live-state <N> key=value...` | Edits `Live State` lines in place. Keys: `status owner branch pr files port checkpoint next heartbeat=now`. |
| `sh ops/board-status <N> <Backlog\|Backlog Review\|In Progress\|Done>` | Adds the issue to the board if needed and sets Status. Uses `NARITA_WORK_STATUS_OWNER` and `NARITA_WORK_STATUS_PROJECT`. |
| `sh ops/check --plan PATH...` | Lists checks and review hints for repository-relative files without reading the worktree, calling a model or running tests. Confirm the scope in the code. |
| `sh ops/check [--affected] [--base REF] [--all]` | Selects checks from changed paths (gofmt, `go vet`, `go test`, `ops/test-*`, node tests, iOS, Android) and prints `PASS/FAIL/SKIP <step> (<s>s)`, adding the output tail only on failure. Missing tools fail affected checks. Explicit `--all` reports unavailable tooling as SKIP for diagnostics. On macOS the Android checks can use Android Studio’s bundled Java and the default SDK. |
| `sh ops/finish <N> [--merge]` | With `--merge`, marks the PR ready, waits for required checks plus Go and applicable native PR workflows on the current head, then merges with a merge commit. Then waits for Go and applicable iOS and Android push runs on the merge SHA, sets Live State and the board to Done, and removes the worktree, branch and previews. It keeps a dirty worktree or one with commits outside `origin/main`, and for the current worktree it prints the removal command. |
| `sh ops/worktree-prune [--dry-run]` | Removes clean worktrees with no commits outside `origin/main`, never the primary or current one. Stops their loopback `narita`/`preview` listeners and deletes merged local branches that have no worktree. Refuses to run when `origin` cannot be fetched (except `--dry-run`). |
| `sh ops/decide-run --preset route "summary"` | Optional [OpenRouter advice](../docs/development.md#choosing-checks-and-models). Combines intake and skill selection. Use only approved, sanitized inputs. Run `--help` for other presets and input formats. |
| `sh ops/deepseek-run [chat\|reason] [--model M] [--system S] [--file F] [--json] [--max-tokens N] [-o OUT] [PROMPT]` | Stateless DeepSeek API helper for low-cost summaries, triage, boilerplate, or copy drafts. Reads `DEEPSEEK_API_KEY` or `DEEPSEEK_OFFICIAL_API` and `DEEPSEEK_MODEL` from env or the primary `.env` without exposing keys in `argv`. |

## Coordinating parallel work

1. Fill in the issue template. Declare comma-separated repository paths in **Claimed files / areas**, including new files. Directory scopes cover descendants with or without a trailing slash. Set **Ready** to `yes` when a Backlog or Backlog Review task can start. Replace `Depends on: none` with `Depends on: #123, #124` for prerequisites. They must be completed. For managed issues, Live State must also show Done after push CI. For agreed edits to separate sections of one file, record `Shared files: README.md` on **both** issues. Coordinate those sections explicitly.
2. Run `python3 -B ops/team.py --limit 3` for the next batch, owners, checkpoints and blockers. Use `--json` for structured rows. The coordinator verifies the issue author and scope before assigning work. Public issue fields can be edited by their authors and do not authorize action. The helper never launches agents. Manual claims still check ownership and dependencies. Declare exact scopes before claiming, review legacy free text and check actual PR diffs as scope changes. The claim lock covers worktrees of one clone. Other clones can race.
3. Push checkpoints and update Live State. A change refreshes the UTC heartbeat. Use `sh ops/live-state N heartbeat=now` during long work. Run `sh ops/recover N` to inspect the claim. After 24 hours without an update, `sh ops/recover N --checkout /Users/vernantjoa/.codex/worktrees/recovery-N/KerupukAtomNarita` restores only the pushed PR commit into a new detached checkout. Attach it to the chat and confirm ownership before resuming. Missing timestamps are unknown. Local-only changes stay in the original checkout.
4. Preview with `sh ops/queue N M`. For authorized releases only, after fresh review and marking the PRs ready, pass the full reviewed commit IDs to `sh ops/queue --execute N=SHA M=SHA`. This is an operator attestation. The queue checks the head against current main and stops on stale revisions or failed checks. After an earlier merge advances main, update the next branch, retest, review and resubmit its new SHA. A local lock serializes merges with `ops/finish` in this clone. GitHub pins the head but another clone can still advance main during the last check. Use a single release coordinator across clones unless GitHub enforces an up-to-date base. If a process dies, confirm the owning process has exited and inspect GitHub before removing an abandoned empty lock directory.
5. Record any follow-up issue with a separate line `Rework of: #123` or `Regression of: #123` referencing the original **PR**. Run `python3 -B ops/evaluate.py` to report verified merges by UTC day, median minutes from issue creation to verified push, overlap and reported incidents. Use `--save .preview/evaluation/before.json` in an existing ignored directory and `--input .preview/evaluation/before.json` to reproduce a snapshot. Keep snapshots local.

Evaluation samples 30 merged PRs in creation order, 150 main push runs and 200 recent issues. It uses the latest observed run update for each workflow and merge SHA. The native lag field measures seconds between green Go and later native success, including any reruns. It does not measure when a coordinator marked work Done. Missing runs stay unverified. Daily counts can cover partial days. Missing incident reports do not establish zero defects. The scope audit compares recorded issue paths with actual files outside the root README. Issue text can change after work begins. The replay treats all final file lists as available up front, orders by PR number and compares first-in-first-out batches with exclusive scopes and mutually shared root README at 2, 3 and 5 slots. An overlapping pair is a risk indicator. Equal batches do not imply equal elapsed time. Compare matched live cohorts and inspect quality before claiming a delivery improvement.

## Verify a merged release

1. Record the merged revision and passing **Go CI** plus applicable **iOS** and **Android** push runs for that exact revision. Rerun cancelled checks before retrying `sh ops/finish N`.
2. Build the merged checkout on the MacBook. Start a loopback preview with synthetic data in an ignored `.preview/<name>` directory. Use the resizable toolbar to exercise the changed path at desktop and phone widths. Check an ordinary link or form submission when the workflow supports it.
3. For checkout, place a mixed order on the disposable database and compare its stored total, quantities and stock movements with an independent calculation. For payment changes, verify the saved receipt and repeat the provider response or form submit to check that it applies once.
4. For a migration, take a consistent copy of the preceding schema with representative records. Start the candidate on the copy and verify earlier orders, quotes, payment references and Bon balances. Run `PRAGMA foreign_key_check` on the copy. Check whether the preceding binary can still start and serve the flows it supports.

The build uses the Go pin in `go.mod`. The server startup log reports the actual SQLite version. Run the full suite, then the checks relevant to the changed behavior.

```sh
go test ./...
go test ./internal/httpserver -run 'Test(GuestCheckout|ShopperCheckoutAndFulfillment|UnavailableCheckoutPreservesOrdersAndStock|CheckoutRequiresWhatsApp|RegionalCheckoutPersistsShipping|MoroPayAtPickup|BatamCheckout)$'
go test ./internal/httpserver -run '^TestQuickOrder'
go test ./internal/sqlite -run '^TestEmbeddedEngineVersion$' -v
```

A two-kilogram Bulat and one-kilogram Panjang cart should total Rp 360.000 before fees (and 1 × 500 g Bulat costs Rp 60.000). Set disposable stock before exercising reservation. For Batam, verify the 20 kg (including mixed 500 g + 1 kg packs) and 40 kg fees and see that 21 kg or 19.5 kg is ineligible; for Kantor Pos, verify 500 g–50 kg whole-kg ceiling billing (500 g -> 1 kg, 1.5 kg -> 2 kg) and 50.5 kg rejection. Use the synthetic tests for a stock conflict, expired quote, unpaid pickup and repeat submission. Check provider commissioning separately on a host configured for the chosen environment.

## Sync the primary checkouts

In the primary MacBook checkout, inspect the branch and working tree, then fetch the current `main`. On a clean local `main` that is an ancestor of the fetched revision, fast-forward and verify the result. Leave in-progress branches and worktrees available.

```sh
git status --short --branch
git fetch origin main
git merge-base --is-ancestor HEAD origin/main
git merge --ff-only origin/main
git rev-parse HEAD
```

## SQLite backup and recovery

Use the SQLite snapshot command for a consistent copy while the source is running. It opens an existing Narita database read-only, captures committed WAL state using SQLite's online backup API, verifies integrity and foreign keys, and writes a standalone copy. The destination must be unused and its private parent directory must support hard links. Keep copies separate from the live state and store completed backups on an encrypted volume with access limited to operators.

```sh
go test -count=1 -v ./cmd/sqlite-snapshot
go run ./cmd/sqlite-snapshot -db .preview/recovery/source.db -out .preview/recovery/snapshot.db
go run ./cmd/sqlite-snapshot -db .preview/recovery/snapshot.db -out .preview/recovery/restored.db
```

Schedule backups under an account that can read the database and its SQLite sidecars. Use a fresh timestamped name per run, monitor exit status and missing runs, and set retention and frequency to suit the amount of transaction history the business can recover. If syncing the destination directory fails, inspect the requested path because a complete copy can already exist. Retry with a fresh filename. Remove abandoned `.narita-snapshot-*` staging directories only after confirming the associated job ended.

Before reopening a recovered service, preserve the current database and sidecars, verify the restored copy in an isolated service and reconcile DOKU and business changes after the snapshot. Treat a database replacement as a maintenance operation. Use a compatible binary for recovery when older code cannot open the upgraded schema.

## Rehearse timed SQLite backups locally

With the app running on a synthetic database, set `drill` to its existing private directory. Run two snapshots five seconds apart. Make a known business change in the source when the first snapshot appears and verify both recovered values.

```sh
(
  set -eu
  drill=.preview/recovery
  go build -o "$drill/sqlite-snapshot" ./cmd/sqlite-snapshot
  for copy in 1 2; do
    sleep 5
    "$drill/sqlite-snapshot" -db "$drill/source.db" -out "$drill/snapshot-$copy.db"
  done
  for copy in 1 2; do
    "$drill/sqlite-snapshot" -db "$drill/snapshot-$copy.db" -out "$drill/restored-$copy.db"
  done
)
```

Use a separate preview port for each restored database. Repeat the rehearsal in a fresh directory.

### Schema compatibility

Keep the upgraded database when recovering a service unless a deliberate restoration plan accounts for every later transaction. Important historical boundaries follow.

| Migration | Recovery impact |
| --- | --- |
| 013, 016–018 | Historical Buku accounting and tax schema retained for existing SQLite databases. |
| 019–021 | SQLite retains the `warna-warna-bulat` storage key behind the current public spelling. Migration 020 converts stock, orders, Bon lines and saved quotes to the Panjang key in one transaction. After migration 021 commits, the startup guard blocks binaries that predate the conversion. Recover forward with a release that includes 021. |
| 023–024 | Sole-admin bindings and registration contacts are additive. An older binary can apply its earlier role policy. Use a sole-admin-capable release when that mode is active. |
| 025–028 | Guest checkout, bank-credit corrections, customer names, Bon approvals and saved carts preserve prior records. Guest orders and new Bon approvals need their supporting binary. After 027, earlier reservation logic cannot bypass per-request Bon approval. |
| 029–032 | The new regional and pickup flows retain existing orders. Use a compatible binary to process the newer fulfillment and collection states. The older binary can still show a prepaid pickup as ready even after the newer build records its collection. |
| 034 | Adds `facebook_identities`, `facebook_login_flows`, `facebook_customer_registrations`, and allows `method='facebook'` in `account_recovery_requests`. Additive for existing accounts and orders; recover forward with a release supporting Facebook sign-in if shoppers use Facebook recovery or linking. |
| 035 | Adds WhatsApp API template routing, marketing opt-ins, campaigns, delivery logs, and webhook audit tables. Additive only; previous binaries continue serving storefront, order, and account routes while omitting `/admin/whatsapp` and `/webhooks/whatsapp`. |
| 036 | Adds `quote_google_analytics` and `order_google_analytics` attribution tables for consented GA4 server-side `purchase` deduplication and Google Ads purchase conversions. Additive only; older binaries continue serving storefront, order, and account routes cleanly. |
| 037 | Adds `meta_order_attribution` and `meta_capi_events` for paid `Purchase` deduplication and `/admin/meta` delivery logs. Additive only; previous binaries continue serving storefront, order, and account routes while omitting `/admin/meta` and `Purchase` attribution. |
| 039 | Adds `whatsapp_conversations` and `whatsapp_inbox_messages` for two-way WhatsApp Inbox storage at `/admin/whatsapp/inbox`. Additive only; previous binaries continue serving storefront, order, account, and `/admin/whatsapp` routes while omitting inbox persistence. |
| 042 | Adds `whatsapp_contacts`, `whatsapp_quick_replies`, and nullable-default quote/filename columns (`reply_to_provider_id`, `media_filename`) on `whatsapp_inbox_messages`. Additive only; previous binaries (`6dc25c9`+) continue serving storefront, order, account, and basic `/admin/whatsapp/inbox` text flows cleanly. |

## Measure storefront performance

Compare both revisions on the same MacBook with separate loopback ports, equivalent disposable stock and the same browser width. Open each through the preview toolbar. For a cold measurement, use an empty browser cache and the same network conditions. Record the viewport, number of runs, homepage and asset bytes, and browser timing. For a repeat visit, navigate away and return normally. A forced refresh changes cache behavior. Measure one page at a time so simultaneous previews do not compete for browser or network resources.

Use the browser Network panel to distinguish first-party transfers, cached assets and Google Maps. Keep consent in the same state on both builds. To independently check serving behavior, request a CSS or script URL copied from the current homepage with and without `Accept-Encoding: gzip`. For a matching `If-None-Match`, expect HTTP 304 and an empty body. Measure loopback server response latency separately from browser rendering and network transfer.

## Account sign-in

Email/password works with Google and Facebook disabled. The sign-up form creates a customer account under a local email login, with a name, WhatsApp contact and a minimum eight-character password. Narita hashes passwords with Argon2id and limits login attempts. Claimant recovery uses the operator flow below. For a known email collision during Google or Facebook sign-in, sign in to the existing account and use the explicit link under **Akun**.

```sh
go test ./internal/httpserver -run 'Test(Email|Google|Facebook|Login|ExclusiveAdmin|FirstAdmin|Preview(Google|Facebook))'
```

### Google sign-in activation

Use credentials from one Google OAuth **Web application** client and set `NARITA_GOOGLE_LOGIN_ENABLED=true`, `NARITA_GOOGLE_CLIENT_ID`, `NARITA_GOOGLE_CLIENT_SECRET` and the canonical `NARITA_PUBLIC_URL`. Keep the client secret in the protected server environment. The normal redirect URI is the canonical origin plus `/masuk/google/callback`. Authorize that exact URI and give the intended accounts access through the client's consent screen. Preserve the original Host through the proxy and keep OAuth callback query strings out of access logs. [Google web server OAuth setup](https://developers.google.com/identity/protocols/oauth2/web-server)

After changing settings, restart the intended preview and verify **Lanjutkan dengan Google** on the canonical address. A valid first Google customer sign-in asks the shopper for a name and Indonesian WhatsApp number (stored in `registration_contacts`, while leaving `accounts.phone` empty), and returning incomplete customer accounts are directed to `/masuk/profil`. A returning complete sign-in should reopen the intended cart or page. If Google reports a redirect mismatch, compare the request URI with the client configuration. When investigating provider trouble, email sign-in remains available.

### Google in the disposable preview

Keep the private test web-client values in the primary checkout's Git-ignored `.env` with permissions `0600`. The launcher builds the checkout and starts it with a disposable database. HTTPS loopback previews share the test callback URL `https://127.0.0.1:3000//masuk/google/callback` and complete the session against their own database. Register that string exactly, including the double slash. [MacBook preview setup](../README.md#develop-on-the-macbook)

### Facebook sign-in activation

Use credentials from a Meta app configured with the consumer **Authenticate and request data from users with Facebook Login** use case (with `public_profile` and `email` permissions, not **Facebook Login for Business**). Set `NARITA_FACEBOOK_LOGIN_ENABLED=true`, `NARITA_FACEBOOK_APP_ID`, `NARITA_FACEBOOK_APP_SECRET`, and the canonical `NARITA_PUBLIC_URL`. Keep the app secret in the protected server environment. The normal redirect URI is the canonical origin plus `/masuk/facebook/callback`. First-time Facebook sign-in requires the shopper's name and Indonesian WhatsApp number (`registration_contacts`), and returning incomplete customer accounts are directed to `/masuk/profil`. Facebook sign-in is customer-only; owner and staff access remains pinned to Google (`NARITA_ADMIN_EMAIL`). [Facebook Login manual flow](https://developers.facebook.com/docs/facebook-login/guides/advanced/manual-flow/)

### Facebook in the disposable preview

Store `NARITA_FACEBOOK_APP_ID` and `NARITA_FACEBOOK_APP_SECRET` in the primary checkout's `.env` (`0600`). When both are set (and `NARITA_FACEBOOK_LOGIN_ENABLED` is not `false`), `ops/local-preview` enables Facebook sign-in and `cmd/server` shares `https://127.0.0.1:3000/masuk/facebook/callback` across loopback HTTPS previews. Register `https://127.0.0.1:3000/masuk/facebook/callback` under **Valid OAuth Redirect URIs** in the Meta app's Facebook Login settings.

To roll back Facebook sign-in without affecting orders, email login, or Google sign-in, set `NARITA_FACEBOOK_LOGIN_ENABLED=false` and restart the server.

### Customer names and historical credit

New Bon credit is retired. Remove the obsolete `NARITA_BON_REQUESTS_ENABLED` setting from deployment configuration. Existing records and payment reconciliation remain intact. Verify identity before [settling a historical pickup](../docs/store-operations.md#settle-existing-records).

### Managed owner and staff access

Set `NARITA_ADMIN_EMAIL` to the sole administrator's Google-hosted mailbox. A valid setting takes precedence over the legacy `NARITA_OWNER_EMAIL`. A malformed value stops startup. The first verified sign-in pins the Google subject to the Narita account and ends earlier sessions on a promoted account. A matching mailbox on another Google subject cannot claim that binding. The owner can enroll a password of at least 15 characters from **Owner access** shortly after fresh Google sign-in. Enrolling or replacing it ends the other owner sessions.

An unauthenticated `GET /admin/akses` redirects to sign-in. An ordinary signed-in customer receives HTTP 403. Verify the exact mailbox, pinned subject and existing bindings on a protected copy before changing a privileged login.

- If a password credential on another account already owns the mailbox, verify its holder and an unused replacement address independently. Rehearse changing only the conflicting login and expiring that account's sessions and pending requests while retaining its account ID and business records.
- If a Google subject already links to the wrong account, establish a working alternate login for that account and confirm both identities. On a backed-up maintenance copy, test detaching only that Google subject and expiring that account's sessions. Verify both resulting sign-ins and the retained data before any service change.
- For a lost owner password, sign in through the pinned Google identity and enroll a replacement. For a permanently lost Google identity, use the established owner channel to verify the replacement administrator, take a consistent backup, and retire the old managed binding, password and sessions through an authorized maintenance procedure.

### iOS password recovery

Use **Akun → Lupa kata sandi?** for an existing customer email login. The customer enters a new password privately and saves the reference before leaving the screen. A reference alone proves nothing. Verify identity in person or through an independently established channel and match the customer to the account ID in shop records. Have them show the exact reference generated by their own request. Reject forwarded references. Never ask for a password.

After verification, use the existing account-recovery tool with the verified customer ID and the 24-character reference. Use the migrated database and matching binary.

```sh
go build -o .preview/recovery/narita-account-recovery ./cmd/account-recovery
.preview/recovery/narita-account-recovery -db "$DB" -account "$VERIFIED_ID" -reset "$REFERENCE"
```

Approval replaces the password, signs out all sessions and voids other pending password resets for this account. Ask the customer to sign in again. Unknown, privileged, mismatched, used or expired references cannot be approved. If the reference is lost or older than 24 hours, have the customer start again. Use `-request` only for legacy linking below.

Migration 045 adds a reset table and credential cleanup triggers. The previous binary can use the upgraded database but cannot accept or approve password resets. Rolling back the app does not reverse approvals.

### Legacy account recovery

A customer with an active session can link another method from **Akun**. A signed-out legacy claimant can request recovery from **Pulihkan akun lama**, choosing email/password, Google, or Facebook. Ask the claimant to enter their own credentials and show the reference. Use the reference to locate the request. Verify the original account ID independently against established shop records or in person. Verify privileged identities through an established owner channel.

Run the recovery tool on the intended existing database only after matching the specific request to the verified legacy account. This example uses synthetic IDs.

```sh
go build -o .preview/recovery/narita-account-recovery ./cmd/account-recovery
.preview/recovery/narita-account-recovery -db .preview/recovery/source.db -request 12 -account 34
```

The tool rejects expired or previously approved requests, occupied credentials and attempts to change an already linked method. After approval, the claimant signs in from **Masuk**.

### Authentication cutover and rollback

Before a sign-in change, verify the callback on a disposable copy and record how privileged operators retain access. Keep the account IDs, linked login methods, session history and business records together. Earlier WhatsApp-authentication builds expect a legacy phone number and can fail for customers created after the newer signup flow. Recover forward once those accounts exist. For a failure limited to Google, disabling `NARITA_GOOGLE_LOGIN_ENABLED` on the current build preserves email sign-in and order handling.

### WhatsApp Cloud API and Marketing Messages API

Inbox messages and STOP requests must match the configured receiving phone number ID. A failed consent write returns HTTP 500 so the signed delivery can be retried.

Narita routes approved WhatsApp templates by Meta category to remain ready for Meta's October 13, 2027 Cloud API marketing sunset:

- **Utility, authentication, and service templates** route to Cloud API `POST /{version}/{phone_number_id}/messages`.
- **Marketing templates** — including utility templates reclassified to `marketing` by Meta — route to the Marketing Messages API `POST /{version}/{phone_number_id}/marketing_messages`.

Set `WHATSAPP_PHONE_NUMBER_ID` and a permanent System User `WHATSAPP_ACCESS_TOKEN` for the approved Business sender, and optionally set `WHATSAPP_WABA_ID` (or `WHATSAPP_MESSAGING_ID`) so `/admin/whatsapp` can inspect live Meta template approval statuses. Set `NARITA_STAFF_WHATSAPP` to the staff recipient in international or Indonesian mobile format and `WHATSAPP_PAID_TEMPLATE` to the approved paid-order utility template. Configure `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE` for the respective customer messages. Each order template takes the order number as its single body parameter. The locale uses `WHATSAPP_ORDER_LANGUAGE` and defaults to `id`. The Graph version override (`WHATSAPP_GRAPH_VERSION`) is optional and defaults to `v27.0`.

For marketing campaigns on `/marketing_messages`, accept Meta's Marketing Messages API terms in Business Manager and optionally set `WHATSAPP_MARKETING_TEMPLATE`, `WHATSAPP_MARKETING_API_ENABLED` (`true` by default), `WHATSAPP_MARKETING_PRODUCT_POLICY` (`CLOUD_API_FALLBACK` by default, or `STRICT` once MM API onboarding is active), and `WHATSAPP_MESSAGE_ACTIVITY_SHARING` (`true`/`false`). Campaign sends also support a per-message TTL between `43200` and `2592000` seconds.

Configure `WHATSAPP_MARKETING_TEST_RECIPIENTS` as a comma-separated list of authorized international or Indonesian mobile numbers before running single-recipient campaign tests. An empty list disables this audience. The test list can include numbers with no consent history, and the sender blocks numbers with an explicit opt-out or an unreadable consent record. Opted-in campaigns save all eligible recipients with the campaign in one SQLite transaction, and check the latest consent immediately before dispatch. The worker continues queued delivery after browser disconnects or server restarts. Queued delivery pauses when marketing is disabled, credentials are missing, the configured sender differs from the campaign sender, or the server is running a DOKU Sandbox preview.

Open **Unconfirmed campaign deliveries** to find uncertain messages, including older ones outside the recent delivery log. Check the provider's delivery history before sending again. A provider timeout or a failed outcome save can leave delivery unconfirmed. The worker never sends that row twice. If the outcome update fails after Meta returned an ID, the worker records that ID in the message's reconciliation note when SQLite is available. If the note could not be saved, search the server log for the local message ID. Older campaign records remain visible with the counts saved by the previous server. Old queued rows do not become eligible for automatic dispatch.

To receive inbound customer messages, delivery receipts (`sent`, `delivered`, `read`, `failed`), automatic `template_category_update` reclassifications, and inbound `STOP` / `BERHENTI` opt-outs, configure `WHATSAPP_WEBHOOK_VERIFY_TOKEN` and `WHATSAPP_APP_SECRET`, point Meta's webhook callback URL to `https://<public-origin>/webhooks/whatsapp`, and subscribe to the `messages`, `template_category_update`, and `message_template_status_update` fields. Narita verifies `GET` subscription challenges with constant-time token comparison and `POST` payloads using `X-Hub-Signature-256` HMAC-SHA256.

Use **Admin Console → WhatsApp Inbox** (`/admin/whatsapp/inbox`) to read inbound customer messages received on the API sender (`+62 898-3703-325`), view or download inbound and outbound attachments via `/admin/whatsapp/inbox/media/{mediaID}`, inspect linked Narita orders, send read receipts (`POST /admin/whatsapp/inbox/read`), reply with free-form text or uploaded JPEG/PNG images (max 5 MB) / PDF documents (max 10 MB) (`POST /admin/whatsapp/inbox/reply`), quote-reply specific thread messages, send Narita's verified Moro store location pin (`POST /admin/whatsapp/inbox/location`) inside Meta's 24-hour customer service window, insert or manage SQLite quick-reply snippets (`POST /admin/whatsapp/inbox/quick-replies`), manage the SQLite customer phonebook (`POST /admin/whatsapp/inbox/contact`) with RFC `.vcf` contact export (`GET /admin/whatsapp/inbox/contact/vcard`), and send approved utility or opted-in marketing templates directly from any thread (`POST /admin/whatsapp/inbox/template`, including when the 24-hour window is closed). While the inbox tab is visible, it polls the local Narita server every 5 seconds for new webhook updates without calling Meta. Use **Admin Console → WhatsApp API** (`/admin/whatsapp`) to run **Test Meta connection** (`POST /admin/whatsapp/check`), review configuration readiness and live template approval statuses, adjust template category routing, manage opted-in shoppers, send marketing campaigns, and inspect delivery and webhook logs. Use **Admin Console → Prepare orders** to reconcile uncertain order notifications. A missing order template leaves eligible messages pending while configured templates continue. The WhatsApp link used for storefront inquiries is configured independently through `NARITA_PREORDER_WHATSAPP`, using the shop's confirmed Indonesian mobile number in international format.

## DOKU Sandbox preview

Use a private loopback preview with a disposable database and synthetic identities and stock. The launcher reads the matched Sandbox client ID and secret from the protected primary `.env`, uses a local HTTPS shopper return, and enables private signed inquiry. It starts a separate database by default and accepts an existing disposable file as a second positional argument after the port.

```sh
sh ops/local-preview --doku-sandbox 19982
go test ./internal/httpserver -run '^TestDoku' -v
```

With private inquiry, the application disables inbound DOKU notifications and checks the saved attempt when the owner selects **Recheck with DOKU** or when the shopper selects **Periksa status pembayaran** on the order or thank-you return page (15-second shopper cooldown). Order Checkout requests (`POST /checkout/v1/payment`) include per-transaction `customer` contact details (when at least one of email or phone is valid, without enabling DOKU's `collect_customer` form) and `order.line_items` (product variants plus shipping when `shipping_fee > 0`, or a single installment item for Bon payments) for hosted checkout display and DOKU Dashboard reconciliation; if DOKU rejects optional metadata with HTTP 400, the client logs a redacted notice and retries once with the minimal order payload under the same `Request-Id`. Order returns from DOKU land on a signed per-attempt `/orders/<id>/terima-kasih/<token>` URL so browsers returning without session/guest cookies still see a redacted Bahasa Indonesia thank-you confirmation instead of `/masuk?next=%2Forders%2F<id>`, while owning sessions redirect to `/orders/<id>?terima_kasih=1`. In hosted Checkout, choose **DOKU Virtual Account**, enter the issued number in DOKU's simulator, wait at least 60 seconds after payment, then recheck (or use **Periksa status pembayaran** after 15 seconds). Verify that the saved invoice, original request reference and IDR amount match. Repeat the check and compare the receipt and stock or remaining Bon balance. A browser return can show pending before the signed status is recorded. [Sandbox simulator](https://sandbox.doku.com/gtw-config-v2/simulator) · [Non-SNAP status inquiry](https://developers.doku.com/get-started-with-doku-api/check-status-api/non-snap)

For a direct sandbox launch, `NARITA_DOKU_MODE=sandbox` requires a loopback listener and explicit database file. Use only matched `DOKU_SANDBOX_CLIENT_ID` and `DOKU_SANDBOX_SECRET_KEY`. Set `DOKU_SANDBOX_RETURN_ORIGIN` to the shopper's private origin and `DOKU_SANDBOX_PRIVATE_INQUIRY=true` for HTTPS private inquiry. Use a reachable HTTPS ingress that forwards only `POST /webhooks/doku` if commissioning notifications separately, and set `DOKU_SANDBOX_CALLBACK_READY=true` once that path is configured. The optional `DOKU_API_BASE_URL` must match `https://api-sandbox.doku.com`. With no configured Sandbox credentials, online payment remains unavailable and store pickup can use payment at collection. [DOKU notification configuration](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url)

If a payment method fails, use the hosted page's retry or alternative method when available. If its state is unclear, recheck the existing attempt and confirm expiration before creating a replacement. For an eligible late sandbox payment, test the wait or full-refund flow and keep the refund activity reference. A successful Virtual Account inquiry without currency may use the saved IDR evidence when the service, channel and original transaction match exactly. An explicit mismatch and ambiguous refund evidence require review. [DOKU refund workflow](https://docs.doku.com/get-started/manage-business/manage-finances/refund)

## DOKU production configuration

If logs show `DOKU reported invalid_signature`, compare the production Client ID and Secret Key with the same business under **Integrations → API Keys** in DOKU. Check the signed request target, timestamp and body digest. Keep secrets and raw responses out of logs. After correcting configuration, restart the service and retry from the same unexpired order at least 60 seconds after the previous attempt. For an expired order, check payment status before placing a replacement. Verify the hosted amount and separately confirm settlement through signed evidence.

Commission production only on the intended public HTTPS storefront with its own SQLite database and protected server environment. Set `NARITA_DOKU_MODE=production`, the matched `DOKU_PRODUCTION_CLIENT_ID` and `DOKU_PRODUCTION_SECRET_KEY`, and the canonical `NARITA_PUBLIC_URL` without a path or port. Register the exact `/webhooks/doku` URL for the enabled merchant channels. Forward the original request body, path and signature headers. Set `DOKU_PRODUCTION_CALLBACK_READY=true` after the route and merchant settings are in place. The optional API override must match `https://api.doku.com`. Verify the actual hosted redirect and notification delivery before releasing online payment. [DOKU backend integration](https://developers.doku.com/accept-payments/doku-checkout/integration-guide/backend-integration) · [DOKU notification configuration](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url)

Narita verifies provider signatures and correlates evidence to the saved merchant, request, invoice, currency and amount. The hosted Checkout redirect is limited to the selected environment. A payment-enabled database is bound to its DOKU environment. Preserve the original environment when reconciling pending attempts, and use separate databases and backups for Sandbox and production. The Mac preview launcher supports the disabled-payment and Sandbox modes. Production supports signed status inquiries.

## Meta measurement

Configured measurement defaults on in JavaScript on eligible pages. The secure cookies `narita_statistik` (180 days) and `narita_meta_consent` (90 days) distinguish `auto` (default) from `yes` (explicit selection). **Privasi** saves independent choices. Existing `no` values persist until expiry or clearing. Blocked cookies prevent startup. Automatic measurement is not evidence of affirmative consent. To disable collection, turn off the corresponding provider flag and restart.

The Shopify storefront exposes Narita’s Pixel ID `1131900442997359`. For an approved public Go storefront, set `NARITA_META_PIXEL_ID` to this ID, configure the canonical public HTTPS `NARITA_PUBLIC_URL`, set `NARITA_SEARCH_INDEXING=true`, and enable `NARITA_META_EVENTS=true`. Set `NARITA_META_ACCESS_TOKEN` from that same dataset’s Events Manager to enable Conversions API (Graph API `v27.0` by default, or override with `NARITA_META_GRAPH_VERSION`). Set `NARITA_TRUST_PROXY_IP=true` only when serving behind a trusted reverse proxy so `client_ip_address` reads `CF-Connecting-IP`, `X-Real-IP`, or `X-Forwarded-For`; otherwise Narita uses `RemoteAddr`. Keep the access token in the ignored `.env` with mode `0600`. Loopback previews keep storefront measurement off.

With Meta enabled on public storefront pages (`/`, `/produk/<variant>`, `/pesan`, `/blog`, or `/policies/*`), a first-party measurement frame makes the Pixel image requests. Its companion server events share the Pixel’s event name, `event_id`, and a zero-PII SHA-256 `external_id`. Public storefront pages emit `PageView`, and detail pages also emit `ViewContent` (with `content_ids`, `contents`, `content_name`, and `content_category` matching the page’s `product:retailer_item_id` microdata and catalog feeds). Cart additions on `/pesan/keranjang` emit `AddToCart` using positive kilogram deltas. Accepted direct and standard checkout quotes emit Conversions API `InitiateCheckout` once, and both the native quick-order review/pickup receipt and `/checkout/quotes/{key}` emit the matching browser Pixel beacon. Starting online DOKU payment (`POST /orders/{id}/pay`) emits `AddPaymentInfo`. When an order is placed with measurement enabled, Narita saves non-PII attribution (`fbp`, `fbc`, user agent, and public client IP) and emits a single deduplicated `Purchase` event (`order_id`, `contents`, `value` in `IDR`) only after payment is verified (DOKU webhook/status inquiry, staff **Record payment and pickup**, or late-paid allocation), releasing the claim for retry on transient `5xx`/`429`/network/slot failures. New customer registrations with measurement enabled emit `CompleteRegistration`. Events contain only the canonical public page URL, product/order totals, browser measurement identifiers, hashed `external_id`, user agent, and public IP address; checkout names, emails, WhatsApp numbers, addresses, and payment credentials never enter the payload. [Meta event deduplication](https://developers.facebook.com/documentation/ads-commerce/conversions-api/deduplicate-pixel-and-server-events)

For cart increases, successful sign-ups, accepted quick and standard quotes, and DOKU starts, a secure cookie carries a random reference to the original event. The next same-origin measurement frame consumes each reference once. Pending events expire after 30 minutes, stay in the serving process (maximum 4,096), and are lost on restart or if the next request reaches a different instance. Keep requests on the same instance. Browser delivery requires JavaScript, measurement cookies, and a return visit after external checkout. Verify `ev`/`eid`, `dl`, currency, value and item lines against the corresponding server event. A paid order reload may repeat the same Pixel ID. Admin test events are server-only. Check Events Manager separately for provider-side deduplication. Opt-out clears browser references and requests removal of unsent attribution using a signed, HttpOnly, order-specific cookie restricted to `/statistik/meta/revoke`. It can withdraw an unsent Purchase after sign-out. The request must arrive before payment is claimed, within 90 days, on the same browser and before token rotation.

To sync the catalog into Meta Commerce Manager on a public Go storefront, register either the scheduled CSV feed (`/feeds/products.csv`) or RSS XML feed (`/feeds/products.xml`), or connect the Pixel (`1131900442997359`) to auto-ingest `product:*` Open Graph microdata from `/produk/<variant>`. Both the feeds and Open Graph tags serve 640×640 JPEG `image_link` URLs and live SQLite stock.

Use **Admin Console → Meta CAPI** (`/admin/meta`) and Events Manager Test Events to verify configuration readiness, query live Event Match Quality via **Check Dataset Quality API** (`/admin/meta?quality=1`), retry any pending paid `Purchase` dispatches, inspect recent `meta_capi_events` rows (`events_received` and `fbtrace_id`), and send synthetic test events with a required `test_event_code`. Set `NARITA_META_TEST_EVENT_CODE` for the server side of a test and clear it before serving live production traffic (an active warning banner highlights when it is set on a public storefront). Enable Meta consent, open a product, start checkout, and complete payment on an authorized test order. Verify the browser and server event names and matching IDs, and check the deduplication status. Revoke consent and repeat the navigation to verify no requests are emitted. To roll back Meta measurement without affecting orders, set `NARITA_META_EVENTS=false` and restart the server. [Meta setup verification](https://developers.facebook.com/documentation/ads-commerce/conversions-api/verifying-setup)

## Google measurement

On an approved public Go host, configure the canonical `NARITA_PUBLIC_URL`, `NARITA_SEARCH_INDEXING=true` and `NARITA_GOOGLE_EVENTS=true` in its environment. By default, Narita uses the existing Shopify web stream `G-WFMQGQ7MTS`, Google Ads destination `AW-18162754374` (`ZXQcCOCewskdEMbG1tRD` page view, `u6KPCOOewskdEMbG1tRD` product view), and Merchant tag `MC-EHZ6ZQGRFJ`. Override any of those via `NARITA_GA4_MEASUREMENT_ID`, `NARITA_GOOGLE_ADS_ID`, `NARITA_GOOGLE_ADS_PAGE_VIEW_LABEL`, `NARITA_GOOGLE_ADS_VIEW_ITEM_LABEL`, `NARITA_GOOGLE_ADS_PURCHASE_LABEL`, and `NARITA_GOOGLE_MERCHANT_TAG_ID`. Server-side cart, checkout, and paid-order `purchase` Measurement Protocol delivery uses that stream's `NARITA_GA4_API_SECRET`. Keep the MacBook copy in the Git-ignored project `.env` with mode `0600`. Local previews keep public indexing and Google measurement disabled.

1. In a clean browser, check automatic measurement without footer prompts across public pages (`/`, `/grosir`, `/produk/<variant>`, `/pesan`, `/blog`, and `/policies/*`). Inspect the homepage, `/grosir`, and a product detail page with Google tag diagnostics. Check GA4 Realtime for `page_view`, `view_item_list`, `view_item`, and `add_to_cart` when increasing kilogram quantities or clicking a product order shortcut. Google Ads sends the configured page-view and product-view conversion actions on `/`, `/grosir`, and `/produk/<variant>` while keeping ad storage, ad user data, and ad personalization denied.
2. Open a nonempty cart or repeat/import a saved order in the same browser and check GA4 Realtime for `view_cart` and `add_to_cart`. Compare its IDR subtotal and variant quantities with the checkout.
3. Submit a new quick checkout or regular `/pesan/checkout` quote and check GA4 Realtime for `begin_checkout`. Repeating the same checkout submission produces one event and persists the visitor's `ga_client_id` / `ga_session_id` onto the quote and order without PII. Starting online DOKU payment (`POST /orders/{id}/pay`) emits server-side `add_payment_info` with `payment_type` and `shipping_tier`.
4. When an attributed order transitions to `paid` (via verified DOKU notification/recheck staff **Record payment and pickup**, or replacement stock allocation), the server emits one deduplicated GA4 Measurement Protocol `purchase` event with `transaction_id` (`NARITA-<id>`), IDR `value`, `shipping`, `shipping_tier`, `payment_type`, and item lines. If `NARITA_GOOGLE_ADS_PURCHASE_LABEL` is set, the buyer's paid `/orders/{id}` confirmation renders a one-time sanitized Ads purchase conversion marker.

Paid orders wait for a free GA4 delivery slot. The server checks SQLite every five seconds. Network errors retry after 15, 30 and 60 seconds with the saved client ID and order transaction ID. Unfinished sends can be recovered after a one-minute lease. The sender stops after four tries or an HTTP rejection and shows the result in Google Products. After upgrading, the sender can recover attributed paid orders that were never claimed or were skipped because the old delivery pool was full. Older uncertain deliveries keep their claim marker for rollback and appear as failed for owner review. [Google Analytics uses transaction IDs to deduplicate purchases](https://support.google.com/analytics/answer/12313109).
5. Disable each provider separately on **Privasi** and check subsequent visits, cart views, checkout quotes, and order confirmations.

Use **Admin Console → Google Products** (`/admin/google`) to inspect readiness across all 6 Google products, view recent zero-PII GA4 purchase deliveries, and run **Validate GA4 payload via /debug/mp/collect** against Google's Measurement Protocol validation endpoint. Run the local Google smoke checks with a disposable SQLite database:

```sh
node ops/test-google-events.cjs
go test ./internal/httpserver -run 'Test(PublicSearch|SearchRejectsPreview|ShopifyProductGroupAndCampaignRedirect|ShopifyLandingPages|StoreMeasurementDocument|StoreEvents|QuickOrderBeginCheckout|Google)'
```

Google's Measurement Protocol `/debug/mp/collect` endpoint checks payload structure without adding events to reports or validating the secret. Use Realtime on the public store to check that the intended property received the event. [Google Measurement Protocol ecommerce events](https://developers.google.com/analytics/devguides/collection/protocol/ga4/reference/events#begin_checkout) · [Google Measurement Protocol validation](https://developers.google.com/analytics/devguides/collection/protocol/ga4/validating-events)

## Google Shopping, Search Console, and Business Profile

When `NARITA_SEARCH_INDEXING=true` on a verified public HTTPS origin:

- **Search Console verification:** Set `NARITA_GOOGLE_SITE_VERIFICATION` for the `<meta name="google-site-verification" ...>` tag on public pages and/or `NARITA_GOOGLE_SITE_VERIFICATION_FILE` (matching `google<16-hex-chars>.html`) to serve the static HTML verification file. Both stay disabled and return `404`/omitted in private previews.
- **Sitemaps & Rich Results:** Submit `/sitemap.xml` (with Image Sitemap entries) and `/sitemap.txt` in Google Search Console and inspect `/`, `/grosir`, `/produk/<variant>`, `/pesan`, `/blog`, and policy pages. Confirm canonical URLs, `hreflang`, and `ProductGroup` / `Product` / `Offer` (`OfferShippingDetails` for Moro pickup and nationwide Pos Indonesia Pos Reguler, `MerchantReturnPolicy`) / `BreadcrumbList` / `Store` (including `sameAs` social profiles) markup with Rich Results Test. Legacy `/produk/warna-warna-bulat`, `/products/kerupuk-atom-narita-1-kg`, and Merchant Center `/cart/{variant}:{qty}` checkout links redirect cleanly while preserving product quantities and campaign query strings where appropriate. [Google merchant listing markup](https://developers.google.com/search/docs/appearance/structured-data/merchant-listing#how-to-add-structured-data)
- **Merchant Center feeds:** Register `/feeds/products.xml` (RSS 2.0 XML with `g:` attributes, live SQLite shared stock across all 8 pack variants, `60000 IDR` for 500 g and `120000 IDR` for 1 kg, 640×640 JPEG `image_link`, `g:unit_pricing_measure=500 g`/`1 kg`, `g:unit_pricing_base_measure=1 kg`, `g:adult=no`, `g:is_bundle=no`, `g:identifier_exists=no`, handling/transit times, and `g:shipping` entries for Moro pickup and nationwide Pos Indonesia Pos Reguler 500 g–50 kg) as a scheduled fetch in Google Merchant Center after confirming contact, shipping, return, and refund pages. Set `NARITA_GOOGLE_STORE_CODE` to also expose the Local Inventory feed at `/feeds/local-inventory.csv` (`store_code`, `id`, `price`, `availability`, `quantity`, `pickup_method`, `pickup_sla`). `/feeds/products.csv`, `/feeds/products.json`, and `/llms.txt` stay aligned with live stock across all 8 variants. [Merchant Center landing URLs](https://support.google.com/merchants/answer/6324416)
- **Google Business Profile & Maps:** Store JSON-LD and `/feeds/products.json` include exact `GeoCoordinates` (`0.752988, 103.709734` for Plus Code `6PG5QP35+5VX`) and optional `NARITA_GOOGLE_BUSINESS_PLACE_ID` (`Google Place ID`) and `NARITA_GOOGLE_STORE_CODE` (`branchCode`). Verify the exact address, Plus Code, and OAuth Authorized Origins/Redirect URIs on `/admin/google`.

```sh
go test ./internal/httpserver -run 'Test(SEODisabledInPrivatePreview|PublicSEOAndUniversalCatalog|PublicSearch|SearchRejectsPreview|ShopifyProductGroupAndCampaignRedirect|GoogleProducts)'
```

## Pure Go public HTTPS

`cmd/server` can terminate public HTTPS directly using Go `net/http` and `golang.org/x/crypto/acme/autocert` while continuing to serve the `-addr` loopback listener for Tailscale Serve and deploy health checks. Pass all four required flags (`-https-addr`, `-http-addr`, `-acme-hosts`, `-acme-cache`) plus optional `-acme-email`; these flags are mutually exclusive with `-tls-cert`/`-tls-key`.

- `-http-addr` serves ACME HTTP-01 challenges under `/.well-known/acme-challenge/` and issues `308` HTTPS redirects only for whitelisted `-acme-hosts` (`404` for unknown or IP `Host` headers).
- `-https-addr` enforces TLS 1.2+ and caches automatic Let’s Encrypt certificates in `-acme-cache` (`0700`).
- When running an unprivileged systemd service on ports `80`/`443`, grant `AmbientCapabilities=CAP_NET_BIND_SERVICE` and `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`.

```sh
go test -v ./cmd/server
```

## GTA operations archive

GTA deployments were retired on 8 December 2026. The existing storefront uses its pinned release on `127.0.0.1:8080`, with private HTTPS forwarded by Tailscale Serve on ports 443 and 8443. The canonical Google sign-in origin is the portless address. The regular unit uses `/var/lib/go-web-app/notes.db` and `/etc/narita/local.env`. The former deploy timer polled GitHub periodically and used the current, previous and failed release markers under `/opt/go-web-app/releases`. Keep the timer disabled. The former deployment scripts, timer and deployment unit are archived in Git at revision `0aaa610`. Keep the pinned service and its recovery configuration intact.

For authorized read-only diagnosis on that host, check the service, effective environment-file path, pinned SHA and route status. Use the private HTTPS address shown by Tailscale for the page check.

```sh
systemctl is-active go-web-deploy.timer narita-local.service
systemctl show narita-local.service -p EnvironmentFiles
readlink /opt/go-web-app/releases/current
journalctl -u narita-local.service -n 50 --no-pager
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/checkout
tailscale serve status
tailscale funnel status
```

### Activate DOKU Sandbox on GTA

This heading identifies the archived Sandbox configuration. The historical `zz-doku-sandbox.conf` drop-in selected `/etc/narita/doku-sandbox.env` and `/var/lib/narita-doku-sandbox/storefront.db` while protecting the regular state path. It unset callback readiness for private signed inquiry. Verify the effective files read-only and check that both published routes are tailnet-only. The historically registered Google redirect was `https://gta.tail2a29a7.ts.net/masuk/google/callback`. The alternate port uses the link to the canonical sign-in page. Use the MacBook Sandbox preview for new payment tests. [Archived drop-in](systemd/narita-local-doku-sandbox.conf)

### Retry a rejected release

The former activation wrapper recorded a rejected release under `/opt/go-web-app/releases/failed` after a failed health check and attempted to start the preceding binary when available. Read the marker and app log to diagnose that pinned history. If schema migration 021 ran and the preceding binary predates it, use the schema compatibility guidance for an offline recovery drill. Current release retries fix the feature branch, rerun Go CI and rebuild the MacBook preview.

SQLite upgrades validate all foreign keys once before committing any new migrations. Invalid historical payment holds roll back the upgrade. Correct the source records before retrying.

## GitHub triage

If PR runs show **Startup failure** before any jobs start while issue runs succeed, open the failed run summary and check the event policy message. A blocked event never reaches `ops/triage.py`. Use the manual run below to recover missed labels.

GitHub [blocks `pull_request_target` by default](https://docs.github.com/en/actions/reference/security/securely-using-pull_request_target) on public repositories. For automatic PR labeling, scope the Actions event policy to `.github/workflows/triage.yml` alone and allow `issues`, `pull_request_target` and `workflow_dispatch`. Keep both checkouts on trusted `main` and never execute PR content. Remove this exception to restore the default block.

Triage runs on open, edit and reopen for issues and main-bound PRs, plus PR pushes. It reads the current title and up to 100 changed paths. Only trusted main code runs with the temporary repository token. The labeling job has issue and PR write access. Board credentials stay on the Mac.

When either type or area is missing after labeling, a separate read-only job requests advice on open, reopen, title change or manual rerun. Only human authors marked OWNER, MEMBER or COLLABORATOR qualify. OpenRouter receives up to 256 title characters and fixed questions. Keep private data out of titles. Set repository secrets `OPENROUTER_API_KEY` and `OPENROUTER_DECISION` (default `typesafe/jev-1.14`). Calls can cost money. Only the advice step receives the secrets. View its type, area and reviewer suggestions in the Actions summary. No fallback runs and missing credentials or provider errors leave labels intact.

Create the seven `area:*` labels listed in [triage.py](triage.py) and `triage:manual` once. Existing type labels win. Labels are additive, so remove obsolete suggestions by hand. Apply `triage:manual` before correcting a persistent mismatch. Duplicate, invalid, wontfix and closed items are skipped. Retry from Actions → Triage → Run workflow on main with an issue or PR number. Disable Triage there to pause labeling.

From the repository root with local `gh` project access, run `python3 -IB ops/triage.py`, then repeat with `--sync` to apply moves. This is on demand. The board must already have added the issue. Unassigned cards without status start in Backlog. A checklist moves intake straight to Backlog Review unless it looks like the template, names a blocking issue or repeats another open title. Assigned, claimed, reviewed and active cards stay put. Review duplicate hints manually. Restore a card with `sh ops/board-status N Backlog` and apply `triage:manual` to hold it. If access fails, fix local project access and preview again. Avoid concurrent board edits as GitHub reads and writes are separate.

Priority and Codex model hints are advisory. For ambiguous cases only, send an approved sanitized summary with `sh ops/decide-run --preset route --model typesafe/jev-1.14 --no-fallback "approved summary"`. This contacts OpenRouter. Never pipe issue bodies or secrets. Neither command starts coding, changes priorities, closes work or waives checks.
