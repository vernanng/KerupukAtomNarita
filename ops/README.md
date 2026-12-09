# SQLite backup and recovery

Use a private directory on a filesystem that supports hard links. The snapshot command opens the source read-only, uses the SQLite online backup API, checks database integrity and foreign keys, and publishes a standalone file at the end. The source must be an existing Narita database. The new path must be unused. Both backup and restore use the same command. A failure reported while syncing the destination directory can leave a complete file at the requested path. Recheck it and use a new name for a retry.

Rehearse on synthetic data before recovery. Run `go test -count=1 -v ./cmd/sqlite-snapshot` to copy a database with committed WAL frames and an open stock transaction, restore it to a fresh file, and read its order, stock, Bon and ledger values. Start a loopback preview using a separate restored file to verify expected workflow data. Use a build compatible with the restored schema. A binary rollback normally keeps the database; the recovery procedure for a migration that blocks earlier binaries is to activate a compatible release.

For a scheduled run, invoke the built command under an account with access to the database and its SQLite sidecar files. Give each run a fresh timestamped destination, capture its exit status, alert on any failure or missing run, and store completed copies on a separate encrypted volume with access limited to operators. Keep the protected environment configuration and credentials separately and rehearse restores regularly. Choose backup frequency and retention to match the acceptable loss of recent transactions. After an unclean interruption, discard leftover `.narita-snapshot-*` staging directories only after confirming no snapshot job is still running. A snapshot contains customer and business records. Keep it out of Git and public artifact storage.

Online backup can run while the app is open. Production recovery requires an approved maintenance window, preserving the current database and its sidecars, verifying the restored file on an isolated service, and reconciling DOKU and business changes since the snapshot before reopening writes.

## Rehearse timed SQLite backups locally

From the project root, create a fresh private directory with `mktemp -d .preview-recovery-XXXXXX`. Start a loopback preview backed by `source.db` inside that directory and seed synthetic records. Substitute that directory for `.preview-recovery-XXXXXX` below. The foreground job fires twice and exits. It installs no scheduler and can be stopped with Ctrl+C.

```sh
(
  set -eu
  drill=.preview-recovery-XXXXXX
  go build -o "$drill/sqlite-snapshot" ./cmd/sqlite-snapshot
  for tick in 1 2; do
    sleep 5
    "$drill/sqlite-snapshot" -db "$drill/source.db" -out "$drill/snapshot-$tick.db"
  done
  for tick in 1 2; do
    "$drill/sqlite-snapshot" -db "$drill/snapshot-$tick.db" -out "$drill/restored-$tick.db"
  done
)
```

Run each restored file on its own loopback preview. To check different recovery points, make a known change in the source after `snapshot-1.db` appears. Verify the old value in `restored-1.db` and the new value in `restored-2.db`. Check the second run on a fresh directory so output paths remain unused.

# GTA operations archive

GTA deployment was retired on 8 December 2026. Keep `go-web-deploy.timer` disabled. The existing storefront continues to use its installed release and database. The procedures below describe the former deployment and its service configuration. For current development and preview, follow the [MacBook guide](../README.md#develop-on-the-macbook).

# Deployment on gta

The existing GTA app listens on `127.0.0.1:8080`. Tailscale Serve forwards private HTTPS on ports 443 and 8443 to that app. Google sign-in uses the portless HTTPS URL as its canonical origin. Use the archived commands to understand or diagnose the pinned installation. Current Feature delivery ends with MacBook verification and successful Go CI on GitHub `main`.

## Submit a detached feature request

Only when the user explicitly requests a detached run for this task, send the complete request on standard input and wait for the launcher to print the GTA run directory:

```sh
ssh gta '~/.local/bin/narita-feature --detach' <<'REQUEST'
Review issue #42 and verify the acceptance criteria in a disposable environment.
REQUEST
```

Replace the example with your feature description or issue number. On GTA itself, use the same heredoc with `~/.local/bin/narita-feature --detach` directly. Blank input exits with an error. The launcher fetches main, creates a private run directory and a dedicated Git worktree and branch, and starts Codex in detached tmux. Once the path appears you can close SSH. Keep that path to inspect the same run after reconnecting:

```sh
cd ~/.local/state/narita-features/run-XXXXXXXX  # substitute the printed path
tail -n 40 log
cat exit-code result                           # after the worker exits
```

The directory also holds the original `request` and the `checkout`. The exit code describes the worker process. Read `result` for the issue, PR, release evidence or access blocker.

Use an interactive project chat for [comparing UI previews and giving feedback](../README.md#request-a-ui-design-or-preview). Use the detached launcher only when specifically requested for the task. Keep the retired deployment timer disabled.

## Sync the primary checkouts

After each Feature merge, use GitHub's `main` as the source of truth. Run the following in the primary MacBook checkout at `/Users/vernantjoa/projects/KerupukAtomNarita`. If the checkout is still on the just-merged delivery branch, first verify that it is clean, its tip is included in GitHub main, and the session owns it before switching back to `main`. Leave other active branches and linked worktrees alone.

```sh
(
  set -e
  git fetch origin refs/heads/main:refs/remotes/origin/main
  branch=$(git symbolic-ref --short HEAD)
  changes=$(git status --porcelain=v1 --untracked-files=all)
  test "$branch" = main && test -z "$changes" || exit 1
  git merge-base --is-ancestor HEAD origin/main
  git merge --ff-only origin/main
  git rev-parse HEAD
)
```

Compare the printed SHA with `git ls-remote --exit-code origin refs/heads/main`. If GitHub advanced during sync, repeat against the new tip. If the checkout is offline, dirty, ahead, diverged or on another branch, report its state and preserve its work.

## Verify a merged release

Record the PR merge SHA and verify the **Go CI** push run for that SHA on main. If a newer main push cancels the run, verify that the later successful revision includes the merge. The rest of this section describes the retired GTA deployment. Its timer used to poll every two minutes and activate a candidate after push CI and a disposable `/checkout` probe. The installed unit's regular database is `/var/lib/go-web-app/notes.db`. The [archived DOKU Sandbox setup](#activate-doku-sandbox-on-gta) uses separate state.

For authorized diagnosis of the existing GTA service, these read-only checks report the pinned revision and service state:

```sh
systemctl is-active go-web-deploy.timer narita-local.service
readlink /opt/go-web-app/releases/current
journalctl -u go-web-deploy.service -n 50 --no-pager
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/checkout
tailscale serve status
```

Record the installed SHA and confirm `/checkout` returns the Indonesian order picker with HTTP 200. Use the private HTTPS URL shown for the port 8080 backend to check the affected read-only behavior. Exercise writes, payments and messages only in a disposable environment.

For the DOKU quote review copy, run the released binary on a separate loopback port with a fresh SQLite file and synthetic DOKU settings. Follow **Pesan → Keranjang → Pengiriman → Lihat Pesanan** with synthetic stock and contact details. Under **Pembayaran**, expect the paragraph to start with **Bayar total dari halaman pesanan** and end with the 15-minute stock reservation instruction. Stop at quote review. Use the live storefront only for the read-only health checks above.

For guest checkout, use a fresh browser or cookie jar on the canonical private HTTPS storefront. With online checkout ready, GET `/pesan/checkout?bulat=1` and confirm **Pesan sebagai tamu**, optional sign-in and free pickup. GET `/pesan/checkout?bulat=6` and `/checkout?bulat=6` and confirm free store pickup is the only fulfillment choice. At 20 kg, expect free pickup and paid Batam delivery. A signed-out GET `/orders` redirects to sign-in. Test stale Moro forms, saved quotes, order creation and historical order fulfillment with a disposable database. The Moro delivery closure requires no database migration. The provider's configured return origin should use the same hostname as checkout so the browser sends the guest cookie on return.

For the Batam rule, use read-only GETs to `/pesan/checkout?bulat=19&panjang=1`, `/pesan/checkout?bulat=39&panjang=1` and `/pesan/checkout?bulat=21`. All three should explain the Rp 40.000 per 20 kg rule. When online checkout is ready, expect **Antar ke alamat di Batam** at Rp 40.000 for 20 kg and Rp 80.000 for 40 kg. At 21 kg the page says Batam delivery is unavailable. Verify prior quotes, order totals and stock with `go test ./internal/httpserver -run 'Test(BatamCheckout|ShopperCheckoutAndFulfillment|GuestCheckout)$'`, which uses disposable data. This release requires no database migration.

Migration `025_guest_checkout.sql` preserves existing quotes, orders and dependent payment and fulfillment records. A rollback to the immediately previous binary can still open the migrated database and serve account orders. Guest checkout, guest status and guest fulfillment in the staff list require this release, so restore a guest-aware binary to resume those flows. Keep the migrated database when recovering the service.

The Go version in `go.mod` is the build pin for local development, Go CI and GTA. The deploy script runs the build as `go-web-build` with that exact toolchain and CGO disabled. GTA's earlier installed wrapper also honors the pin when its bootstrap Go uses `GOTOOLCHAIN=auto` and is older than the pin. Check the released binary and the app's SQLite startup log without opening its database:

```sh
GOTOOLCHAIN=local go version -m /opt/go-web-app/releases/current/server
journalctl -u narita-local.service -b --grep 'SQLite ' -n 5 --no-pager
curl -fsS http://127.0.0.1:8080/static/htmx.min.js | sha256sum
```

For the staff stock form release, use an existing authorized staff or owner session, if available, to open **Akun → Kelola stok online**. Verify one **Simpan** button after four labeled kilogram fields and leave the page without submitting. A signed-out GET to `/staf/stok` returns HTTP 403. Exercise saves, validation and reservation conflicts on a disposable database. The release requires no migration. If activation rolls back, reload the staff page to get the previous form and keep the existing SQLite database.

For late-paid stock allocation, a signed-out GET to `/orders/1/resolution` returns HTTP 401. If an authorized staff session and a suitable existing order are available, open its resolution page from **Pesanan toko** and leave without submitting. Run `go test ./internal/sqlite ./internal/httpserver -run 'Test(AllocateLatePaidStock|ReplacementStock|DokuLatePaidStockRollback)$'` to verify allocation, shortages and DOKU rollback against disposable SQLite databases. This release requires no migration.

For DOKU event reconciliation, use the live checkout and signed-out DOKU review page for GET health checks and confirm the private Sandbox drop-in and state path. Run `go test ./internal/sqlite ./internal/httpserver -run 'Test(DokuLatePaidStockRollback|DokuSandboxWorkedExample|PrivateSandboxStatusOnly)$'` to exercise signed status and notification fixtures, rollback, replay, refund confirmation and request conflicts in disposable SQLite. Use the existing release procedure. This change requires no database migration.

For the stack upgrade, expect Go 1.27.4, SQLite 3.54.1 from the app connection, and the htmx 4.0.2 release asset SHA-256 `fd25ba3fe5e44768756f23862a6daa4f928192199a121e825e882e719bc8aabd`. Check **Produk → Blog → Pesan** and the signed-out **Masuk** page with a browser. Visit the mixed cart and confirm the Rp 240.000 subtotal. [Go checksums](https://go.dev/dl/) · [SQLite 3.54.1](https://sqlite.org/changes.html#version_3_54_1) · [htmx 4.0.2](https://github.com/bigskysoftware/htmx/releases/tag/v4.0.2)

For a Buku PPh Final UMKM release, verify the active binary revision and migration 018. Open **Tinjauan pajak** with an existing verified owner session, if available, and read a month without saving. The signed-out request to `/staf/buku/pajak?masa=2026-11` should return HTTP 303 to sign-in. Run profile, evidence, calculation and settlement writes against a disposable SQLite copy. Migration 018 adds an empty review table and index. Keep the database if activation restores the earlier binary.

For Buku DOKU reconciliation, confirm the Sandbox service retains its existing private configuration and separate state path. A signed-out GET to `/staf/buku/doku` returns HTTP 403. With an existing verified owner session, open **Buku keuangan → DOKU Sandbox** and read **Perlu ditinjau**, **Dalam proses**, and **Riwayat rekonsiliasi**. Rehearse evidence and journals only on a disposable copy. Migration 026 adds the bank correction history. The previous binary can read the current credit and existing journals after the upgrade. Keep the upgraded database if rolling back the binary. Corrections and automatic posting resume on the new binary.

For a showcase release, open `/?lang=en#produk` on the private HTTPS URL. Verify the Indonesian product names, navigation and labels, and confirm that the language switch is gone. Check the Red poster, Halal mark and certificate number, four product images, footer address and map link on phone and desktop widths. Select **Blog**, open an article and select **Produk** to return to the showcase. Follow **Masuk** and check the Indonesian login form. Verify `/blog?lang=en` and `/checkout?lang=en` still return HTTP 200, and an unknown article returns HTTP 404 with `Halaman tidak ditemukan.` With JavaScript disabled, follow the same links and open and close a product image with the keyboard. Use a disposable instance to exercise sign-in, customer and staff pages, form failures and payment handoffs.

For a shared header release, check **Produk**, **Pesan**, **Blog**, and **Masuk** on the showcase, Blog and sign-in page over private HTTPS. Verify the signed-out redirect from `/staf/buku`. If an existing staff session is available, open **Akun → Buku keuangan**, read a report and use **Blog** in the shared header to leave it. Exercise account and evidence form submissions only in a disposable instance.

For changes to the hero link, open `/` at 554 × 756 CSS pixels and activate **Jelajahi varian**. Watch the page scroll to the variants heading below the sticky header and confirm the URL ends in `#produk`. Repeat with Enter and with reduced motion enabled. Reduced motion should take you directly to the heading.

For an order release, open **Pesan**, then load `/pesan/keranjang?bulat=2&panjang=1` and verify the Rp 240.000 subtotal. Visit `/pesan/checkout?bulat=2&panjang=1` while signed out. Expect **Pesan sebagai tamu** when payments are ready, or **Pemesanan online sementara tidak tersedia** when setup is incomplete. Check stock conflicts, expired quotes, repeat submissions, provider failures and successful payments in a disposable database. `POST /bon` still returns HTTP 410. Use `go test ./internal/httpserver -run 'Test(GuestCheckout|ShopperCheckoutAndFulfillment|UnavailableCheckout)'` for simulated provider, persisted total and stock checks.

For the checkout WhatsApp requirement, open **Pesan**, add 5 kg of **Bulat**, and go through **Lihat keranjang → Lanjut ke pengiriman**. With checkout ready, expect a Rp 400.000 subtotal, free pickup, and a telephone field labeled **Nomor WhatsApp** with the native `required` attribute. Use GET navigation for the live check and leave the form unsubmitted. Exercise errors, old quote recovery, and persisted order contact and stock in a disposable database with `go test ./internal/httpserver -run '^TestCheckoutRequiresWhatsApp$'`. This release requires no migration. Keep the SQLite database if activation restores the previous binary.

Test regional collection and unpaid pickup with `go test ./internal/httpserver -run "Test(RegionalCheckoutPersistsShipping|MoroPayAtPickup)"`. Migration 029 preserves existing orders and quotes. A previous binary can read existing orders, but processing new regional and unpaid orders requires the updated build.

For the Panjang release, use the canonical cart and signed-out checkout checks above. Repeat with a retired quantity field and expect HTTP 400, even when the request also has a valid Bulat quantity. Check `/static/sample-panjang.webp` for HTTP 200, `Content-Type: image/webp` and SHA-256 `dd479ac03381f26eabdbf00547681a3a99d95c1e24115cd4fe7aeeb296103c6c`. Retired Panjang image paths return HTTP 404. With an existing staff session, open **Stok online** and a saved Bon with Panjang. Without a session, confirm `/staf/stok` returns HTTP 403. Verify stock edits, pending quotes, order expiry and Bon cancellation on a disposable upgraded database.

Migration `020_panjang_product_key.sql` converts stock, order and Bon lines, and saved quote quantities in one transaction at startup. Migration `021_panjang_startup_guard.sql` applies on both freshly converted and previously converted databases. A failure before commit leaves the database as it was when activation began. If only 020 has committed, use a binary that supports the canonical key. After 021 commits, every earlier binary fails at startup, including when the activation wrapper tries the previous release. Keep the database and recover forward to a known-good build that includes 021. A backup taken before deployment can be used to rehearse recovery on a copy. Replacing the live database with that backup would lose any later orders, payments, stock changes or Bon updates.

For the Warna Warni Bulat spelling correction, open the image under **Produk** and find the same label in `/checkout`. Load `/pesan/keranjang?bulat=2&warna-warni-bulat=1` and the older `/pesan/keranjang?bulat=2&warna-warna-bulat=1`. Both show Rp 240.000 and generate links with `warna-warni-bulat`. A cart with both spellings returns HTTP 400. The two previous WebP URLs still serve the images. Check the signed-out delivery step against the current payment readiness message. Verify stock edits, reservations and counter Bon on a disposable database.

The spelling correction requires no migration. SQLite retains the `warna-warna-bulat` key first created by migration 019 in stock, quote carts, order lines and Bon lines. Keep the database if activation rolls back. The preceding binary can read records written by either release and accepts checkout links using its original spelling. Forward activation restores support for both link spellings.

For an image or Blog release, verify the showcase photos, Blog index and article images on the private HTTPS URL. The poster uses `/static/halal-mark.webp` with the certification number rendered as text. The remaining JPEG aliases serve the same bytes as their `.webp` counterparts with `Content-Type: image/webp`. A missing image or article returns 404.

For the variant photos, open `/#produk` on the private HTTPS URL. Confirm the four cards have matching warm off-white backgrounds and visible shadows. Their `/static/` URLs should use `varian-bulat.webp`, `varian-panjang.webp`, `varian-warna-warni-panjang.webp` and `varian-warna-warni-bulat.webp` in that order, each ending in `?v=2` to bypass earlier browser caches. Open and close a product label, then check that `/pesan` and `/pesan/keranjang?bulat=1&panjang=1&warna-warni-panjang=1&warna-warni-bulat=1` show those same four versions. Fetch each versioned URL and expect HTTP 200 with `Content-Type: image/webp`. Compare their hashes with the files in the active revision. Confirm the Blog article `/blog/kulit-dan-tulang-tenggiri-malang-rapat` uses the credited tenggiri illustration, `blog-tenggiri.webp`. These checks require only GET requests.

For a Pesan picker layout release, open **Pesan** from the showcase and load `/checkout` directly on the private HTTPS URL. At 615 CSS pixels, a narrow phone width, and a desktop width, verify that all four photos fit in their rectangular frames with their edges visible, with the shared image enhancement note above the product list. Check for horizontal overflow and repeat navigation with JavaScript disabled.

For the cart thumbnails, open `/pesan/keranjang?bulat=2&warna-warni-bulat=1` on the private HTTPS URL. At 615 CSS pixels, check that the two full photos under **Produk dipilih** are 52 CSS pixels wide and the subtotal is Rp 240.000. At 320 CSS pixels, check that the quantity controls, line totals and **Hapus** links fit within the panel. The cart URL can be opened directly with JavaScript disabled. These checks use GET requests.

## Retry a rejected release

If the health check fails, activation tries the previous release when available. It records the rejected SHA in `/opt/go-web-app/releases/failed` after a successful rollback or when there is no previous release. When migration 021 has committed and the previous binary predates it, the app log reports the database compatibility error and activation may exit before recording a marker. Read the deployment logs above and the app logs before retrying:

```sh
journalctl -u narita-local.service -n 50 --no-pager
cat /opt/go-web-app/releases/failed
```

The retired timer used to consider each new `main` SHA automatically. The command below records the former manual retry procedure. Running it changes the installed release and requires separate deployment authorization:

```sh
sudo rm /opt/go-web-app/releases/failed
sudo systemctl start go-web-deploy.service
```

Check the deployment log and reload the bookmarked page on your phone.

## Activate DOKU Sandbox on GTA

This archived setup applies to the pinned GTA release. For new sandbox testing, use the [MacBook DOKU Sandbox preview](#doku-sandbox-preview). When diagnosing the existing installation, confirm both port 8080 storefront routes show **tailnet only** in `tailscale serve status` and that `tailscale funnel status` shows no public storefront route. Keep the canonical shopper return URL on that tailnet. The existing `narita-local.service` continues to serve the normal Indonesian storefront from `releases/current`.

1. Prepare `/etc/narita/doku-sandbox.env` as a root-owned mode 0600 file. Transfer only the existing authorized Sandbox client ID and secret into it. Use the portless tailnet HTTPS origin for `DOKU_SANDBOX_RETURN_ORIGIN`, set `NARITA_DOKU_MODE=sandbox` and `DOKU_SANDBOX_PRIVATE_INQUIRY=true`, and leave `DOKU_SANDBOX_CALLBACK_READY` unset. The private inquiry setting enables hosted Checkout and uses the **Periksa ulang di DOKU** staff action to confirm each payment in the storefront. It disables the inbound DOKU webhook. The existing integration uses only the official Sandbox API host.
2. The archived drop-in replaced the regular environment file and SQLite path for this service. It sets mode 0700 for `/var/lib/narita-doku-sandbox`, with a separate `storefront.db`. The original SQLite directory is inaccessible to the sandbox service. The sandbox settings and database persisted across binary changes and service restarts.

```sh
sudo install -m 0644 ops/systemd/narita-local-doku-sandbox.conf /etc/systemd/system/narita-local.service.d/zz-doku-sandbox.conf
sudo systemd-analyze verify narita-local.service
sudo systemctl daemon-reload
sudo systemctl restart narita-local.service
systemctl is-active narita-local.service
sudo stat -c '%a %U %n' /etc/narita/doku-sandbox.env /var/lib/narita-doku-sandbox /var/lib/narita-doku-sandbox/storefront.db
```

Open the canonical tailnet storefront, add a stocked synthetic variant and go through the saved order total to hosted DOKU Checkout. For a collected synthetic Bon, pay a partial amount from **Bon saya**. Choose **DOKU Virtual Account** on each hosted page and pay each issued account in the official simulator. A browser return before confirmation shows a pending status. After at least 60 seconds, use **Periksa ulang di DOKU** as staff, then repeat the inquiry. Check the order, stock movement, Bon receipt and remaining balance in the disposable database. Each signed success applies once. For example, a Rp100.000 installment on Rp300.000 leaves Rp200.000, including after replay. After a service restart, verify checkout still offers DOKU Sandbox and retains the same disposable state. See [DOKU’s simulator](https://sandbox.doku.com/gtw-config-v2/simulator) and [Non-SNAP Check Status](https://developers.doku.com/get-started-with-doku-api/check-status-api/non-snap).

Leave the notification readiness setting unset while using private inquiry. A future callback activation requires a merchant-configured notification URL, an ingress limited to the webhook path, and verified signed delivery. Keep the storefront tailnet-only. See [DOKU’s notification setup](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url).

To roll back sandbox activation, move `zz-doku-sandbox.conf` out of the unit's drop-in directory, run `sudo systemctl daemon-reload` and `sudo systemctl restart narita-local.service`, then check `/checkout` over private HTTPS and confirm the effective SQLite path is `/var/lib/go-web-app/notes.db`. Keep the disposable database and protected sandbox environment file for evidence or reactivation.

## DOKU production configuration

Activate DOKU Checkout and the intended Non-SNAP payment channels in the production merchant dashboard. Configure the notification URL for each enabled channel to the public storefront’s HTTPS origin plus `/webhooks/doku`. The route must accept DOKU’s POST with its signature headers and original body. The storefront’s shopper return goes to the saved order or Bon. Only verified provider evidence changes payment status. [Dashboard setup](https://docs.doku.com/get-started/manage-business/set-up-integration/webhook-payment-notification) · [Notification requirements](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url)

Run the standard server with a dedicated production SQLite file and a private service environment (mode 0600). Set these values only in that environment:

| Setting | Value |
| --- | --- |
| `NARITA_DOKU_MODE` | `production` |
| `DOKU_PRODUCTION_CLIENT_ID`, `DOKU_PRODUCTION_SECRET_KEY` | Matched Non-SNAP credentials issued by the production merchant dashboard |
| `NARITA_PUBLIC_URL` | The canonical public HTTPS storefront origin, without a path or explicit port |
| `DOKU_PRODUCTION_CALLBACK_READY` | `true` after the public route and merchant notification settings are in place |

Leave Sandbox settings empty or disabled. Omit `DOKU_API_BASE_URL`; if set, it must match the selected fixed API origin. Production sends Checkout and status requests to `api.doku.com`. The application checks the provider signature, merchant, request ID, invoice, IDR and saved amount. It follows hosted Checkout links only on the selected environment’s allowlist. Production accepts HTTPS on `jokul.doku.com`, with one token under `/checkout/link/` or `/checkout-link-v2/`. An unfamiliar hosted origin requires verification with DOKU before use. [Checkout API](https://developers.doku.com/accept-payments/doku-checkout/integration-guide/backend-integration) · [Hosted checkout](https://developers.doku.com/accept-payments/doku-checkout/integration-guide/frontend-integration) · [Signed status inquiry](https://developers.doku.com/get-started-with-doku-api/check-status-api/non-snap)

Each enabled database is bound to its payment environment. Upgrades classify historical DOKU attempts as Sandbox. Keep separate databases and backups. To suspend new online payments, stop the payment-enabled service and restart with payment mode and the API override unset. Reconcile pending attempts in their original environment. Restore production only with a production-capable binary. The Mac launcher strips live credentials and supports only disabled payments or Sandbox.

Production supports signed payment inquiries and payment/refund evidence review. Buku’s simulated payout import and bank-credit workflows are Sandbox-only. Live merchant activation, notification delivery, channel availability, and the merchant’s actual hosted redirect require a production commissioning check.

## DOKU Sandbox preview

For the MacBook HTTPS toolbar, run `sh ops/local-preview --doku-sandbox 19982` from the checkout. Supply the Sandbox client ID and secret in the primary checkout’s mode-0600 preview `.env`. This uses `.preview-local-19982/doku-sandbox.db`, a loopback merchant return and private signed inquiry. An optional second positional argument after the port selects an existing disposable database.

The Indonesian storefront server has an opt-in DOKU Sandbox mode. Run it on loopback with a disposable SQLite file. Use synthetic accounts and stock. Start from a clean environment independently of the GTA service. In sandbox mode, the storefront server skips the outgoing order-alert worker. Keep any test sign-in or callback proxy credentials in private configuration.

```sh
preview=$(mktemp -d "/Users/vernantjoa/projects/KerupukAtomNarita/.preview-XXXXXX") &&
mkdir -p "$preview/narita-doku-sandbox" &&
go build -o "$preview/narita" ./cmd/server &&
env -i PATH="$PATH" NARITA_DOKU_MODE=sandbox "$preview/narita" -addr 127.0.0.1:18088 -db "$preview/narita-doku-sandbox/storefront.db"
```

Open `http://127.0.0.1:18088/pesan` for the storefront. With credentials absent, prepaid reservations and hosted payments are unavailable. Moro store pickup with payment at collection still works. Existing order, Bon and Buku views can still be exercised with disposable records. The example below uses an in-process provider fixture and does not require network access, an export or credentials.

```sh
go test ./internal/httpserver -run '^TestDoku' -v
go test ./...
```

For an authenticated rehearsal, supply these variables through a private environment file or secret manager with the official Sandbox merchant credentials. Keep the file outside the checkout. For an entirely private rehearsal, set the return origin to the loopback preview and leave the callback-ready flag unset. After completing the DOKU VA payment in the simulator, staff can use **Periksa ulang di DOKU** to confirm its signed status. No inbound route is needed.

New Checkout links keep DOKU’s result page visible. Its return button opens the saved order or installment. When DOKU declines a payment method, use the retry or change-method option on the same hosted checkout. If that page offers no retry or its result is unclear, staff can run **Periksa ulang di DOKU** for the existing attempt. Wait for DOKU to confirm expiration before starting a replacement order or installment. A failed method can still be followed by a successful payment under the same checkout. [DOKU Checkout notification guidance](https://developers.doku.com/get-started-with-doku-api/notification/best-practice)

| Variable | Value |
| --- | --- |
| `NARITA_DOKU_MODE` | `sandbox` |
| `DOKU_SANDBOX_CLIENT_ID` | Sandbox merchant Client ID |
| `DOKU_SANDBOX_SECRET_KEY` | Sandbox secret key |
| `DOKU_SANDBOX_RETURN_ORIGIN` | Private shopper origin without a path, for example `http://127.0.0.1:18088`. HTTPS is required outside loopback. |
| `DOKU_SANDBOX_PRIVATE_INQUIRY` | `true` for private HTTPS checkout with staff-initiated signed status inquiry and inbound webhook disabled |
| `DOKU_SANDBOX_CALLBACK_READY` | `true` after the sandbox notification path is configured |
| `DOKU_API_BASE_URL` | Optional assertion. If set, it must equal `https://api-sandbox.doku.com`. |

The sandbox uses [DOKU Checkout](https://developers.doku.com/accept-payments/doku-checkout/integration-guide/backend-integration) and [Non-SNAP Check Status](https://developers.doku.com/get-started-with-doku-api/check-status-api/non-snap). Set the merchant's [notification URL](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url) to an HTTPS ingress that forwards **only** `POST /webhooks/doku` to the loopback preview. Preserve the path exactly for [signature verification](https://developers.doku.com/get-started-with-doku-api/notification/best-practice). Keep the shopper, staff and owner preview pages private. Without a reachable notification URL, DOKU cannot send the live callback. Keep the preview database disposable through callback retries, including rechecks after uncertain link creation. After the first 60 seconds, use **Periksa ulang di DOKU** on a saved reference to query the provider.

For both a sandbox prepaid order and a Bon installment, select **DOKU Virtual Account** in hosted Checkout and copy the issued virtual account number. Enter it in the [official DOKU Virtual Account simulator](https://sandbox.doku.com/gtw-config-v2/simulator). After the simulator reports success, wait at least 60 seconds and select **Periksa ulang di DOKU** in Narita. Confirm the signed notifications and status responses match the merchant, order invoice, original request reference, IDR, and saved total or installment. If a Non-SNAP notification omits currency, Buku records **Mata uang belum terkonfirmasi** and applies no funds. Use **Periksa ulang di DOKU**. For the Indonesian DOKU Virtual Account channel, the signed inquiry can omit currency. For a successful or expired status, Narita matches the exact service and channel, original request, invoice and amount to the saved Checkout whose signed response confirmed IDR. The raw inquiry keeps its missing currency in the audit trail. A matching expired status releases the pending installment without creating a receipt. Other channels and refunds require explicit currency evidence. See [DOKU payment-channel limits](https://docs.doku.com/accept-payments/payment-methods/requirements-and-limitations). An explicit currency mismatch goes to review. Check that a browser return before confirmation leaves the order pending. Replay the notification and check the saved receipt and allocations. For an out-of-stock late payment, exercise the existing wait or full-refund choice. Submit an eligible sandbox refund through the [DOKU refund workflow](https://docs.doku.com/get-started/manage-business/manage-finances/refund) and retain the refund activity reference. Narita applies a signed confirmation that identifies a full refund for the matching late order and amount. If the notification omits the refund type, use Check Status to obtain the full-refund evidence. Channel eligibility and the payload returned by the merchant's sandbox remain live checks.

### Google in the disposable preview

Use the [MacBook preview launcher](../README.md#develop-on-the-macbook) for real Google sign-in with the private test web client. Every HTTPS loopback preview shares the registered callback at `https://127.0.0.1:3000//masuk/google/callback` and completes sign-in against its own database.

Build a cart and choose **Masuk** in the header, then **Lanjutkan dengan Google**. Check that one submission opens Google, cancellation returns to **Masuk** with the cart, and successful first and repeat sign-in resume the same checkout account. An existing password account must sign in first and explicitly link Google. The registration Google form keeps customer access. The main **Masuk → Lanjutkan dengan Google** form is also the entry for managed access. To reproduce the signed OAuth fixture and interruption cases without real Google credentials, run `go test ./internal/httpserver -run 'Test(CheckoutGoogle|GoogleCallback)' -v`.

### DOKU settlement evidence

In **Buku keuangan → DOKU Sandbox**, a verified owner imports one normalized JSON object per payout. Include every payment and refund from the batch. Use the DOKU-confirmed original request reference shown in Buku for `provider_reference`, and the invoice from Checkout for `invoice`. Use whole positive rupiah for `amount`. The `kind` field determines whether it adds to gross or counts as a refund. Use `null` for a missing fee and zero for a documented zero. Import the same activity list with the newly documented fee to supplement it. Record the source location and keep original statements in the merchant's records.

```json
{
  "reference": "FIXTURE-PAYOUT",
  "day": "2025-08-19",
  "source": "Simulated settlement evidence",
  "evidence_kind": "fixture",
  "items": [
    {"provider_reference":"FIXTURE-ORDER-REQUEST","invoice":"FIXTURE-ORDER","kind":"payment","amount":80000,"fee":3000},
    {"provider_reference":"FIXTURE-BON-REQUEST","invoice":"FIXTURE-BON","kind":"payment","amount":100000,"fee":0}
  ]
}
```

The references in this illustration are synthetic. Use `sandbox_export` for evidence transcribed from a redacted Sandbox export and `fixture` for simulations. Open **Catat kredit bank** and enter the independently checked bank statement line for Rp 177,000 on 2025-08-20, with its own reference and source location. The settlement source and bank source must be distinct. Keep the original records and use the bank credit reference only once. The expected net is Rp 80,000 + Rp 100,000 − Rp 3,000 = Rp 177,000. The variance is actual credit minus expected net.

Buku reviews stored evidence on Sandbox server startup and every minute. When all settlement lines match signed, verified IDR activity and the documented net equals the separate bank credit, Buku posts both applicable journals in one transaction. Fees debit expense and credit clearing on the settlement date. A documented zero fee needs no journal. The payout debits bank and credits clearing on the bank date. The journal identifies the bank evidence and attributes the action to the verified owner who last saved the credit. An already posted journal is retained. Reversed journals stay visible for owner review and require a deliberate owner action to repost. Replay leaves the existing documents and balances intact.

Open **Dalam proses** for missing verified activity, fees or the credit. Open **Perlu ditinjau** for a variance or conflicting evidence. Compare the listed references against the original settlement and bank statements. An owner may reject a conflicting submission with an audit note. Use **Koreksi bukti kredit bank** to correct a transcription before any payout or fee journal exists for that batch. The original bank row and correction reason remain in the audit history. Use **Jurnal dan saldo** and the existing verified owner reversal flow for an error in a posted journal. A bank difference confirmed in the original statements stays open for investigation. The existing import supports filling missing fees with the same activity list. A different settled activity list needs investigation against the source records.

Payment and refund activity journals retain their existing owner step. For the worked example, post the Rp 300,000 Bon handover through **Bukti akuntansi** as debit receivables and credit sales. The prepaid receipt debits clearing and credits sales. The Rp 100,000 Bon installment debits clearing and credits receivables, leaving Rp 200,000 in GL receivables and the Bon subledger. A verified full refund debits sales and credits clearing. With the two automatic journals for the worked example, there are five journals and ten lines including the opening journal. Run `go test ./internal/httpserver -run TestDokuSandboxWorkedExample -v` for the worked example, refunds, exceptions and replays.

Unattended evidence intake still requires a merchant settlement export with stable payout and activity references and documented fees, plus an independently delivered bank statement feed carrying a stable credit reference and a verified link to the payout. The current flow uses owner-imported normalized JSON and a separately entered bank statement line. It does not configure merchant delivery, fetch statements, or enable production DOKU.

To rehearse an upgrade, stop the previous build on synthetic data, copy the database with SQLite backup, then start the candidate on the disposable copy. Run `PRAGMA foreign_key_check` and compare order statuses, payment evidence, Bon balances and journal totals. Restart the previous build against the copy and check the pages it supports.

Migration 032 adds the prepaid pickup handover table. On the upgraded copy, mark a prepaid pickup ready, record collection, and confirm that repeating the action keeps the original handover, payment and stock. The previous binary still reads the paid order and shows **Siap diambil**. Keep the upgraded database on rollback so the handover remains available when the new binary is restored.

## Account sign-in

Email/password is available without a provider. Email sign-up creates a customer account with a required name, requires at least eight password characters in Go and treats the normalized address as a local login identifier. There is no mailbox verification, automatic email-based identity linking or email reset endpoint. Passwords use salted Argon2id and request limits by email and network peer. Run the account sign-in smoke tests in a disposable database with `go test ./internal/httpserver -run 'Test(Email|Google|Login)'`. They verify the signup boundary and use locally signed mock Google responses to test the required name step before account creation and repeat sign-in.

### Google sign-in activation

The Mac coordinator owns the existing Google OAuth **Web application** client. In Google Auth Platform, confirm that the client’s authorized redirect URIs include `https://gta.tail2a29a7.ts.net/masuk/google/callback` exactly, and that the consent screen audience includes the intended users. The known local callback entries are `http://127.0.0.1:19481/masuk/google/callback` and `http://127.0.0.1:19482/masuk/google/callback`. See [Google’s web server OAuth setup](https://developers.google.com/identity/protocols/oauth2/web-server).

On GTA, use the active protected environment file for `narita-local.service`. Find its path with `systemctl show narita-local.service -p EnvironmentFiles`. The regular service uses `/etc/narita/local.env` and the DOKU Sandbox drop-in uses `/etc/narita/doku-sandbox.env`. Set `NARITA_GOOGLE_LOGIN_ENABLED=true`, `NARITA_PUBLIC_URL=https://gta.tail2a29a7.ts.net` with no trailing slash, and `NARITA_GOOGLE_CLIENT_ID` and `NARITA_GOOGLE_CLIENT_SECRET` from the same web client. Keep the secret in the service environment. Restart the service after changing its environment. Preserve the original Host through the proxy and keep callback query strings out of access logs. Narita keys Google sign-in by the verified subject. The existing managed access flow can verify a configured mailbox or an approved invitation. A collision with a local email account in shopper sign-in requires an explicit account link.

For a read-only release check, verify that the portless `/masuk` shows one **Lanjutkan dengan Google** button and the email form, `/masuk?mode=register` shows the required **Nama pelanggan** and **Nomor WhatsApp** fields, the eight-character minimum and the same Google action, and `:8443/masuk` links to the portless page while retaining the email form. Exercise signup and Google callbacks only with a disposable database. If Google reports `redirect_uri_mismatch`, check the authorized URI against `NARITA_PUBLIC_URL` plus `/masuk/google/callback`. The `:8443` address uses the link to the canonical page and needs no callback of its own. Google is off by default. With Google disabled or either credential missing, `/masuk` explains that Google is unavailable and email remains usable. Exercise that path in a disposable instance.

### Customer names and Bon approval

Migration `027_customer_names_bon_approval.sql` adds a blank name for existing accounts and records owner approvals for individual Bon requests. It preserves historical reservations, payments, quantities and account numbers. Use GETs to verify the registration form and the signed-out redirect from `/staf/bon`. With an existing verified owner session, use GETs to check the account identity and approval controls on existing requests. Use a disposable database to submit requests, approve them, hand them over or perform any payment checks.

The previous binary can start against an upgraded database and serve existing orders and handovers. The database rejects its Bon reservation attempts without a recorded per-request approval. Keep the database and recover forward to a build that supports 027 when new Bon approvals are needed.

### Managed owner and staff access

Set `NARITA_ADMIN_EMAIL` to the sole admin mailbox in the local server environment or the active protected GTA environment file. On GTA, confirm **Go CI** and the active revision include this feature before changing the setting. Use `sudoedit` on the file reported by `systemctl show narita-local.service -p EnvironmentFiles`. Add or replace only the admin setting, preserve all payment and Google settings and restart `narita-local.service`. Keep the mailbox and credentials out of log output. A malformed configured address stops startup. A configured mailbox takes precedence over `NARITA_OWNER_EMAIL`.

Only the exact address Google verifies and hosts, either Gmail or Workspace with the matching hosted domain, can enroll through **Masuk → Lanjutkan dengan Google**. Narita pins the Google subject to the Narita account ID. A Google-only customer account can keep its ID and records, and its earlier sessions end when it becomes the admin. An existing owner binding for the same mailbox keeps its subject, account and enrolled password. A matching email/password account, explicit Google linking from an existing session, and legacy recovery keep their ordinary account behavior.

While `NARITA_ADMIN_EMAIL` is set, the previous owner and staff sessions of other accounts have customer privileges, including on direct requests to the store, Bon and Buku tools. Invitations and delegation are disabled. Historical grants and customer records stay in SQLite. With the setting empty, the existing `NARITA_OWNER_EMAIL` and owner/staff access workflow resume. Approved staff and the configured legacy owner use the same Google button. An admin enrolled only in sole-admin mode has customer privileges when that mode is off.

- **Owner email already taken.** The verified Google owner can still administer access. Password enrollment stops while a different account owns that email login, and its existing records and access are preserved. In the restricted operator environment, identify both accounts by ID. Independently verify the existing account holder and control of an unused replacement sign-in address. On a backed-up copy first, change only that credential's address, preserve its account ID and records, and expire its sessions and any pending request for the old address. Verify the holder can sign in using the replacement address. The owner can then sign in freshly with Google and enroll a new password. For disputed or abandoned credentials, confirm account ownership or disposition with the operations owner before changing the login.
- **Google subject linked to an account with another login or a legacy phone.** Ordinary sign-in remains available and the role stays unchanged. Confirm the intended account and the Google claimant independently. Verify that the existing account has a working alternate sign-in that preserves its ID and records. In a backed-up maintenance transaction, an authorized operator can detach that exact Google subject from the existing account and expire that account's sessions. Have the claimant sign in again with Google to establish the managed access on a separate account. Keep both sets of records intact. Rehearse on a disposable copy before touching the live database.
- **Lost owner password.** Sign in with the pinned Google account and save a replacement from **Akses pemilik** or **Kelola akses staf**, depending on the server mode. This expires the other owner sessions. If Google is unavailable, an enrolled password continues to work. If the pinned Google identity is lost, recover it with Google and verify control through the established owner channel. A matching email on a different Google subject cannot take over a pinned binding. For a permanent owner change, use an authorized maintenance procedure and a consistent backup. Verify the new owner independently, expire the old owner's sessions, retire the previous managed binding and enrolled password, then have the new owner prove the configured mailbox with fresh Google sign-in. Keep account and business records intact.

Migration 023 adds a table for sole-admin bindings and a view. Legacy access and business tables are preserved. The previous binary can start on the upgraded database, but it applies its legacy role policy. If sole-admin mode is active, use a binary that supports it for rollback or recovery. Leave the data in place. Rehearse with a disposable database.

For a new release, verify the login pages, the signed-out redirect from `/staf/akses`, the Indonesian `/pesan` picker, cart and sign-in step in a MacBook preview. Exercise password enrollment, role changes, OAuth callbacks and payments only with disposable data. On the pinned GTA installation, confirm the active service uses its expected database and the DOKU Sandbox drop-in if enabled.

### Legacy account recovery

Ask anyone who still has a session to link a method from **Akun**. For a signed-out account, have the claimant open **Pulihkan akun lama**, choose email/password or Google, then show you the reference in their browser. Confirm ownership independently against the established legacy contact and your customer records, or in person using established records. Verify staff and owners through an established administrator channel. Treat the reference as a lookup only. A claimed phone number, email address, order number, or a forwarded screenshot alone is insufficient. The claimant creates and enters their own password or signs in to Google in their browser.

After verifying the original account ID and the exact request from the claimant's browser, use the account-recovery executable with a restricted operator account and the intended existing SQLite file. The tool prints only the reference and target account ID. For example, on a disposable copy containing an unexpired request 12 for account 34:

```sh
go build -o /tmp/narita-account-recovery ./cmd/account-recovery
/tmp/narita-account-recovery -db /tmp/narita-preview.db -request 12 -account 34
```

The same reference cannot be approved twice. Expired requests, occupied login identities, and changes to an already linked method are rejected. After approval, ask the claimant to return to **Masuk** and sign in. For privileged access, use the managed Google sign-in and staff console above.

### Authentication cutover and rollback

Before merging, confirm the exact Google callback works, inventory privileged accounts and agree how they retain access. Rehearse linking and recovery on a disposable database and take a consistent SQLite backup before activation. The migration copies the original account IDs, numbers, roles and references. Existing sessions and the old challenge table stay in the database for the pre-cutover binary. The current server does not create or redeem WhatsApp authentication challenges.

The previous binary can restart against the upgraded legacy database before new accounts are created. After sign-up creates accounts without a legacy number, the previous binary cannot sign those users in, and its staff/WhatsApp readers do not support missing legacy phone values or order-specific contacts. Use a data-preserving forward fix after sign-ups. If Google alone is failing, set `NARITA_GOOGLE_LOGIN_ENABLED=false` on the new binary to retain email sign-in, linked accounts, active sessions and order handling while the coordinator corrects the callback. Never restore an earlier database over post-cutover orders.

Migration 024 adds the `registration_contacts` table. These unverified numbers belong to manual registrations. Continue using established legacy contacts for recovery and account lookups. A rollback to the preceding release keeps the new table and its rows, and the preceding release can sign in to accounts created after migration 024. The preceding release accepts manual registrations without a WhatsApp number. Leave the table in place.

### Order and fulfillment notifications

For paid-order alerts, configure the WhatsApp Business sender using `WHATSAPP_PHONE_NUMBER_ID` and `WHATSAPP_ACCESS_TOKEN` in the protected environment. `WHATSAPP_GRAPH_VERSION` is optional. Configure the staff recipient in international format in `NARITA_STAFF_WHATSAPP`, an approved utility template name in `WHATSAPP_PAID_TEMPLATE`, and its locale in `WHATSAPP_ORDER_LANGUAGE` (defaults to `id`). The template takes one body parameter, the order number. Staff can always open **Akun → Siapkan pesanan** and reconcile an uncertain delivery against WhatsApp Business.

Customer fulfillment messages use the same sender and locale. Configure approved utility templates in `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE`, each accepting the order number as its single body parameter. A missing template leaves its alerts pending while configured templates continue sending. Orders without a WhatsApp contact remain visible in the account and staff order lists. They do not block the notification queue.

## Verify Buku keuangan

Buku requires no additional provider credentials or configuration. The additive `013_buku.sql` migration runs on application startup. It retains existing orders, Bon and payments, records future events through SQLite triggers, and uses only existing evidence to bound older Bon handovers.

After the normal release checks, request `/staf/buku` and the three operational report links over private HTTPS. A signed-out request must redirect to `/masuk` and a signed-in customer must receive HTTP 403. With an existing staff or owner session, open **Akun → Buku keuangan**, follow **Piutang bon**, **Tutup kas** and **HPP produksi**, and check that the selected date range and reports load. Use an existing session for these live checks. Exercise submissions and monetary comparisons only on a disposable database.

Migration `016_narita_ledger.sql` creates the provisional accounting tables without posting any historical activity. With existing sessions, check `/staf/buku/bukti` as staff and owner, and `/staf/buku/jurnal` and `/staf/buku/pajak` as the verified owner. Ordinary staff and legacy-only owner sessions receive HTTP 403 on the last two routes. Signed-out GETs redirect, and authenticated customers receive HTTP 403. Verify the official references on **Tinjauan pajak**.

Migration `017_narita_tax_profile.sql` adds the profile history table at startup with zero rows and requires no provider credentials. With an existing verified owner session, open **Tinjauan pajak → Profil pajak Narita**, inspect the selected period and confirm that **Atur profil pajak** is available. A period before the first profile shows **Belum ada profil**. Without an existing owner session, record the signed-out redirect and the authenticated verification limit. Exercise saves, corrections, simulations and balance checks on a disposable database. Keep the database through rollback. The previous binary serves the earlier Buku reports, and the profile entries become visible again on reactivation.

For public preorder inquiries, set `NARITA_PREORDER_WHATSAPP` in the active storefront environment file to the shop's confirmed Indonesian WhatsApp mobile number, including +62 and all subscriber digits. Restart the service after changing the environment. A missing or invalid destination hides the inquiry link. This setting is separate from staff alerts.

Migration 028 adds a saved-cart table and a guest-order lookup index. A rollback binary ignores the added schema. Verify the release with a fresh browser at /pesan and check the quantity buttons and private response headers. Exercise repeat, merge, stock recovery and cart transfer on a disposable SQLite database.
