# Database recovery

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

### Reconcile a restored database

Use an isolated copy upgraded with the candidate release, with provider delivery disabled. From the repository root, run the [read-only report](../../db/reconcile.sql) against that copy, not the original backup:

```sh
sqlite3 -readonly -bail -header -column .preview/recovery/restored.db < db/reconcile.sql
```

Expect exit code zero **and no rows**. A SQL error is not a clean report. Rows identify local keys to investigate, not instructions to repair records. Compare order lines with saved prices, shipping and weight, check stock against physical counts, and match DOKU attempts to settlement evidence, refund resolutions and Bon installments. Verify each Bon total and weight against its lines before trusting the outstanding balance. Check imported records separately: a legacy order with no lines may appear, and a payment without a DOKU attempt cannot be confirmed from the attempt ledger. The report does not prove provider settlement or reconstruct stock history. Reconcile transactions after the snapshot independently.

Rehearse with `go test -count=1 ./cmd/sqlite-snapshot -run '^TestReconcileRestoredDatabase$'`. This snapshots synthetic databases through 039, through 044 and at the current schema. It upgrades only restored copies, checks foreign keys, payment references and Bon balances, exercises mixed-pack expiry where available, and injects discrepancies to test the report. It does not certify older binaries for rollback.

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
| 040 | Mixed packs require a gram-aware release. A 500 g line has `kg=0`; older expiry code summing `kg` can retire the hold without returning those grams. Recover forward and verify exact stock before reopening. |
| 041 | Adds Apple identities, registrations and iOS OAuth state and rebuilds recovery requests to include Apple. Preserve the recovery sequence and use a release supporting the active identity methods. |
| 042 | Adds `whatsapp_contacts`, `whatsapp_quick_replies`, and nullable-default quote/filename columns (`reply_to_provider_id`, `media_filename`) on `whatsapp_inbox_messages`. Additive only; previous binaries (`6dc25c9`+) continue serving storefront, order, account, and basic `/admin/whatsapp/inbox` text flows cleanly. |
| 043 | Adds campaign sender IDs and a queued-message index. Keep senders stopped until queued and previously submitted messages have been reconciled. |
| 044 | Purchase retries track attempts and due times. Previously sending purchases become unconfirmed; reconcile them before resuming delivery, rather than clearing claim markers. |
| 045 | Adds password resets and triggers that clear outstanding resets when credentials change. Use a reset-aware release and review outstanding requests after restoring credentials. |
