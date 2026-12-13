# Kerupuk Atom Narita

**iOS Password AutoFill.** Akun can suggest saved Narita credentials from Apple Passwords after the signed app and website are associated. See [the iOS account guide](docs/ios-accounts.md#password-autofill).

**iOS password recovery.** From **Akun → Lupa kata sandi?**, customers with email sign-in can propose a new password. Staff must [verify ownership and approve the reference](ops/README.md#ios-password-recovery) within 24 hours. Approval signs out all sessions.

Narita sells four varieties of kerupuk atom ikan tenggiri from Moro, Kepulauan Riau. Shoppers choose quantities on the storefront and can complete pickup or available delivery as a guest or through a Narita account. The owner uses the same app to prepare orders, manage online stock, and manage staff access.

Homepage quick orders support free pickup in Moro and, when online payment is configured, nationwide **Kantor Pos (Pos Reguler)** shipping (500 g–50 kg across all 38 provinces, billed rounded up to the next whole kilogram) with direct redirect to the DOKU payment page. **Grosir** (`/grosir`) is an informational page with a WhatsApp inquiry button (`+62 812 6841 5522`) for wholesale requests (direct wholesale buying on `/grosir` is disabled). The full cart checkout still supports all paths.

Production orders can open DOKU’s hosted payment page on `checkout.doku.com` or `jokul.doku.com`. If DOKU reports `invalid_signature`, checkout stops without retrying the same credentials or marking the order paid. See [production payment checks](ops/README.md#doku-production-configuration).

Pos Reguler uses a stored rate per kilogram for the selected province. Checkout checks the postal prefix and handles district exceptions in Papua. Switching delivery methods keeps separate address drafts within the current form.

On homepage Quick Pay and checkout, **Cari daerah atau kode pos** searches a [local directory](internal/posdir/README.md) of 83,712 villages and kelurahan in all 38 provinces. Enter at least three characters and combine place names with a postcode to narrow the first 20 results. Choosing a match fills the province, city or regency and postcode. Homepage Quick Pay also includes the selected village and district in the shipping address. The street remains required. Editing province, city or postcode clears the selected area. Quick Pay shortcuts show the total with shipping or “Cek ongkir” while the rate is unavailable. Manual entry works without JavaScript. A result that conflicts with the shipping rules is shown for review with selection disabled. Verify disputed codes with Pos Indonesia. The directory does not establish carrier availability or destination-specific prices.

The server uses Go and SQLite. Laravel Go routes product detail and shopper help pages to standard Go handlers. Go templates render the Indonesian storefront and the English owner console. HTMX enhances links and forms that also work through ordinary browser navigation. [Laravel Go routing reference](https://pkg.go.dev/go.laravel.com/routing@v0.3.0)

Internal links and forms inherit HTMX navigation, including account completion, owner access and payment status checks. Quick pickup and the order popup use HTMX requests with separate queues so a late response cannot replace the page. The client checks the receipt or ticket before showing success. External sign-in, online payment launches and links to other sites use browser navigation. Swipe gestures and quantity previews run locally.

On the homepage, browsers with WebMCP can call `list_narita_products` with `{}` to read product IDs, pack sizes, IDR prices, availability and current quantities. Use `stage_narita_quantities` with e.g. `{"bulat":2,"panjang":1}` to set pack counts on the visible quick order. Zero clears a product. Omitted products stay unchanged. Wait for stock to load first. An invalid batch changes nothing. Neither tool returns contact details, reserves stock, submits orders or pays. The shopper reviews the form and finishes checkout. Run `node ops/test-webmcp.cjs` to check the integration.

To verify discovery in Codex @Browser, open the site port directly at the top of the homepage. Both WebMCP tools should appear before scrolling. The footer creates its map frame near the viewport because a native lazy frame waiting at `about:blank` can cause a stale registration error. After visiting a product and returning home, fetch fresh tool handles.

| Guide | What it covers |
| --- | --- |
| [Native iOS app](ios/README.md) | Browse featured packs, test guest pickup and receipt recovery, [simulate Apple sign-in in Debug](ios/README.md#simulate-apple-sign-in) and configure sign-in and payment returns |
| [Shopping and account guide](docs/shopping.md) | Product selection, checkout, delivery, payment, order status, account access, and buyer policies |
| [Storefront benchmark](docs/storefront-benchmark.md) | Guest checkout, responsive layout, page transfer, SEO and measurement checks |
| [Owner console guide](docs/store-operations.md) | Fulfillment, stock, payment exceptions, and customer access |
| [Development guide](docs/development.md) | MacBook previews, standalone Codex commands, verification, code layout, performance, and delivery |
| [Operations runbook](ops/README.md) | Provider configuration, recovery, Google measurement and search, and the retired GTA release |

Change pack prices in `internal/httpserver/storefront.go`. Catalog pages and current carts use those prices. Existing orders keep their saved prices.

## Order from the storefront

Customer footers open [Facebook](https://www.facebook.com/kerupukatomnarita) and [Instagram](https://www.instagram.com/kerupukatomnarita/) in a new tab.

The four pack photographs are local WebP versions of the supplied images. Each variety comes in **500 g** (`Rp 60.000`, e.g., `bulat-500g`) and **1 kg** (`Rp 120.000`, e.g., `bulat`) packs sharing one per-variety online stock balance (`1 kg = 2 × 500 g`). On `/pesan` and `/pesan/keranjang`, enter whole pack counts between the `−1` / `+1` buttons (and outer `−5` / `+5` buttons on 1 kg packs). Keep the variant keys aligned across the homepage, product metadata, cart and order lines. Refresh both image sizes and the cache version in `internal/httpserver/storefront.go` when replacing an image.

The storefront renders the [ReUI number field and shadcn/ui button ports](web/licenses/store-components.md) as Go templates. Native quantity entry works before JavaScript loads. Customer storefront views omit exact online stock kilogram counts (showing `Tersedia` or `Stok habis` while still enforcing live stock limits during ordering, and keeping exact stock counts in the Admin Console). The homepage links to the Moro journal at `/blog` and omits the posts. The journal highlights one story alongside two smaller cards and opens each story in a focused reading view. Share a story with `/blog#blog-<slug>`. Native fragments work without JavaScript. Older `/blog/<slug>` URLs redirect to the corresponding story. New stories belong in `web/posts` with matching entries in `internal/httpserver/blog.go`.

When online payment is available, Quick Pay, product links, and cart checkout default to **Kantor Pos** for `500 g–50 kg` (billed at the whole-kg ceiling). Select a province to see shipping. Editing a review keeps the chosen method.

Select **Pesan 1 kg Bulat** on the homepage for Rp 120.000 before shipping (or choose 500 g at Rp 60.000 in the catalog). For free pickup, choose **Ambil di toko Narita, Moro** and **Bayar saat ambil di toko**, enter the recipient name and WhatsApp number, check the total and select **Buat pesanan**. When items are already selected, **Lanjutkan pesanan** keeps them. A product page (`/produk/<variant>` or `/produk/<variant>-500g`) opens the same form with 1 pack of that size and variety. Opening a shortcut never reserves stock.

Choose the 500 g (Rp 60.000) or 1 kg (Rp 120.000) pack quantities for each variety under **Produk**. In **Pesanan Anda**, enter your order contact and choose free store pickup or—when online payment is available—nationwide **Kantor Pos (Pos Reguler)** shipping across all 38 Indonesian provinces (500 g–50 kg, dispatched from Kantor Pos Moro `29663`, billed rounded up per kg). Selecting Kantor Pos automatically sets payment to **Bayar online**, and submitting **Bayar online** reserves stock and redirects straight to the DOKU payment page (sending per-transaction customer contact details and itemized product/shipping or Bon installment line items without re-prompting for buyer details on DOKU). Open full cart checkout (`/pesan/checkout`) for regional 20 kg routes (Batam, Karimun, Tanjung Batu) as well as Kantor Pos, or open **Grosir** (`/grosir`) to contact Narita on WhatsApp for wholesale inquiries. Review the shipping fee and total, then select **Buat pesanan** for pickup or **Bayar online** for DOKU when available. With JavaScript enabled, the pickup confirmation appears on the storefront with a link to the private order page. With JavaScript disabled, **Tinjau pesanan** displays the server-calculated totals before confirmation. Use **Buka di keranjang** for the full cart flow or **Keranjang tersimpan** to reopen your saved selection. See the [shopping guide](docs/shopping.md#choose-products-and-review-the-cart).

Open **Kontak → Hubungi Kami**, **Grosir**, or the homepage **Chat WhatsApp** link to message Narita on WhatsApp at +62 812 6841 5522, or email `store@kerupuknarita.com`.

## Continue after sign-in

On the Blog index, **Masuk** opens `/masuk` directly. With JavaScript, selecting an article adds a return link to that story. Product, policy, order and checkout pages keep their own sign-in destinations. The enhanced storefront carries selected kilograms through sign-in and **Pesan**. **Produk** scrolls to the existing picker. Cart checkout goes straight to delivery. Choosing **Ubah pesanan** on a quick review reopens the storefront form. See [shopping and account access](docs/shopping.md#sign-in-or-recover-your-account).

New Bon credit and approvals have been retired. [Existing record handling](docs/store-operations.md#settle-existing-records) covers old balances and reserved stock.

## Store dashboards

Open **Admin Console** to work through the oldest orders needing action and review live queue and stock summaries. Select an order to open its ticket, **Prepare orders** for the full queue, **Online stock** to change availability by variety, **Moro delivery policy** for channel rules, **WhatsApp Inbox** (`/admin/whatsapp/inbox`) to read customer messages, upload images/PDFs, manage a SQLite phonebook (with `.vcf` export), insert quick replies, quote-reply or send the store location pin, and send approved templates directly inside threads alongside linked orders, **WhatsApp API** (`/admin/whatsapp`) for Cloud API & Marketing Messages API routing, campaigns, opt-ins, and webhook logs, **Meta CAPI** (`/admin/meta`) for Conversions API readiness, test events, and delivery logs, **Google Products** (`/admin/google`) for Search Console, Merchant Center, GA4, Google Ads, OAuth, and Business Profile readiness and diagnostics, or **Owner access** to manage credentials.

WhatsApp campaigns are queued in SQLite for every shopper opted in at submission. The sender checks consent again before each send. Use **Recent campaigns** to review queued, accepted, failed and unconfirmed messages. Single-recipient campaign tests require an authorized number.

Open **Akun** after signing in to see the three newest orders, manage sign-in methods, view or complete your customer name and WhatsApp contact, and opt in or out of **Promo WhatsApp**. Ordering never changes the WhatsApp marketing preference. [Customer instructions](docs/shopping.md#sign-in-or-recover-your-account) cover the empty and retry states.

On iPhone and iPad with Face ID, turn on **Aktifkan Face ID** in **Akun** to protect your saved sign-in when the app restarts. Use Face ID, your device passcode when offered, or regular sign-in to return. See the [iOS account guide](docs/ios-accounts.md#unlock-a-saved-sign-in-with-face-id).

Use **Store pickup** or **Delivery & ports** in the console and **Belum dibayar** in Akun. SQLite filters before selecting the first five or three matching orders. Each row includes the saved varieties and weights. HTMX enhances the same filter URLs used for native navigation.

Both views use local Go templates and shadcn/ui and ReUI style cards, buttons and badges. Edit the named sections in [dashboard.html](web/templates/dashboard.html) and shared tokens in [dashboard.css](web/static/dashboard.css). Payment labels come from [orders.html](web/templates/orders.html). Links and forms work without JavaScript.

Cart edits and stock saves replace the current panel. Order filters refresh the customer order list or the owner queue with its counts and stock summary. Enhanced requests opt in with `Narita-Fragment`. The server checks access as usual and uses `HX-Retarget`, `HX-Reselect` and `HX-Reswap` to identify the replacement. Direct visits, history reloads and clients without this enhancement receive the full page.

## Storefront components

The shopper header keeps Masuk or Akun and Pesan available when discovery links collapse into Menu. The native popover supports Escape and tapping outside. On phones, double taps on the storefront do not trigger smart zoom in browsers supporting `touch-action: manipulation`. Pinch zoom remains available.

In **Akun saya**, switch between **Terbaru** and **Belum dibayar**, open a receipt or view order history, and manage profile and WhatsApp preferences. The English Admin Console links fulfillment counts to the queue and shows online stock. Motion follows the device’s reduced-motion setting. Both order forms show an example WhatsApp number until typing begins.

Swipe the featured package on a phone or use the arrows on the home page to compare the four packages. The first quick order uses the displayed variant. Once quantities are selected, the shortcut returns to the current order without changing it. The catalog shows a running product subtotal before shipping. With JavaScript disabled, product links, pack quantity inputs and native order review still work.

The [vendored daisyUI guide](.agents/design-library/daisyui/SKILL.md) comes from [saadeghi/daisyui](https://github.com/saadeghi/daisyui/tree/6b542047b900ec4c5a864c8397afc7486883b8be/skills/daisyui). The Go server embeds the generated card, button, join, badge, tab and stat styles. Only regenerating the prefixed component subset requires Node. Run these commands from the repository root after changing [the component list](ops/daisyui.css).

```sh
mkdir -p .preview/ui
npm install --prefix .preview/ui --no-save --ignore-scripts --no-audit --no-fund daisyui@5.8.3 tailwindcss@4.3.5 @tailwindcss/cli@4.3.5
cp ops/daisyui.css .preview/ui/input.css
.preview/ui/node_modules/.bin/tailwindcss -i .preview/ui/input.css -o web/static/daisyui.css --minify
```

## Tests and benchmarks

Go package tests live beside the code in `cmd/`, `db/`, `internal/` and `ops/`. Operational checks are in `ops/test-*`. Run the Go suite with `go test ./...`.

HTTP tests that need a fresh file-backed store use `fixtureStore(t)`. The test process migrates an empty database once, closes it, then copies its bytes into a private temporary file per fixture. Tests of startup, migrations, admin connection setup and reopening databases still exercise those paths directly.

[Storefront tests](tests/storefront_test.go) exercise the HTTP server on loopback with temporary SQLite data. Run `go test ./tests -run TestGuestPickup -count=1` to check invalid phone recovery, 1 kg Bulat pickup (Bulat dropping from 60 kg to 59 kg for Rp 120.000), and mixed 500 g + 1 kg pickups against shared stock.

Run `go test ./tests -run '^$' -bench '^BenchmarkHomepage$' -benchtime=300x` for 30 warmups and 300 measured homepage requests. The p50 and p95 values include client, server, body read and response validation in microseconds. Compare builds under the same conditions. The [earlier storefront measurements](docs/storefront-benchmark.md) also cover browser rendering, which this HTTP benchmark skips.

Run `go test ./internal/httpserver -run '^$' -bench '^BenchmarkHTMXFragment$' -benchmem -count=3` to compare the same five handlers with full pages and fragment responses. The benchmark measures handler time, allocations and HTML bytes before compression. It excludes redirects, network latency and browser rendering.

## Develop on the MacBook

Storefront and staff tabs use [the Narita mark](web/static/narita-mark.svg). When changing it, also export 16, 32 and 48 pixel versions into [favicon.ico](web/static/favicon.ico). The server serves this fallback at `/favicon.ico`.

Use a dedicated directory under the Git-ignored `.preview/` with a disposable SQLite database. Development, feature delivery, and release verification run on the MacBook. A delivered change includes a merged PR and successful Go CI on the merged `main` revision. Follow the [MacBook setup and commands](docs/development.md#run-a-macbook-preview).

## Android app

Follow the [Android development guide](android/README.md) for Android CLI setup, JVM checks, emulator tests and previews.

The Android app always uses the light theme for shoppers, regardless of the device appearance setting. It uses a shared Material 3 shape scale, a red active tab and icon headings across cart, orders and account. The customer home uses the red poster and white surfaces from `web/static/narita.css`. Swipe the packet or use the arrows to browse. Bulat offers quick ordering at the available pack price. Other variants lead to their own pack choices. A selected pack shows its weight and price or **Stok habis**. The basket stays above navigation without covering the catalog.

Android can display its saved catalog at startup. The Go API sends `Cache-Control: public, no-cache` so online refreshes revalidate saved responses. The catalog, destination search and shipping quote endpoints return an empty `304` when a strong or weak ETag matches anywhere in the `If-None-Match` list, including repeated header lines. When the last pack sells, the next catalog refresh returns `200` with updated availability and a new ETag.

The native Android app lives in [android/](android) (`com.narita.kerupukatom`, `minSdk = 26`, `targetSdk = 37`) using Kotlin, Jetpack Compose Material 3, OkHttp (HTTP/2 + disk `Cache` with `ETag` `304 Not Modified`), Jetpack DataStore (cached catalog + persistent cart/contact draft), AndroidKeyStore AES-256-GCM customer credential encryption, R8 full minification (`1.89 MiB` release APK), Baseline Profiles, and a `:benchmark` Macrobenchmark module.

The iOS and Android apps show customer screens only, including for store owners. Use the web console for administration. Android ignores previously saved owner credentials and custom servers. It skips catalogs cached from a custom server and keeps the customer cart and contact draft.

Android release builds default to `https://kerupukatomnarita.com`. Debug builds use `http://10.0.2.2:8080` on the emulator.

The **Akun** tab supports email login, registration with a name and Indonesian WhatsApp number, and logout. Guest browsing stays available. The session token is stored encrypted. Startup verifies it with `GET /api/v1/account`. An expired session prompts login and a connection failure offers retry or local logout. Logout clears local credentials before requesting server revocation.

**Password recovery on Android.** Use **Akun → Lupa kata sandi?** to propose a new password of at least 15 characters. Show the reference to Narita staff within 24 hours. The receipt does not sign you in or confirm whether an account exists. Staff approval changes the password and revokes existing sessions. This requires the server with `POST /api/v1/auth/email/recover`.

Android autofill can suggest names and phone numbers during registration and checkout, plus the street address at checkout. Shoppers still select the shipping destination manually.

**Google and Facebook on Android.** Google uses a multicolor G on white. Facebook uses a white logo on blue. Akun shows **Masuk dengan Google** and **Masuk dengan Facebook** for providers enabled by `GET /api/v1/bootstrap?platform=android`. Configure the existing provider on the canonical HTTPS origin and register its callback at `/api/v1/auth/oauth/google/callback` or `/api/v1/auth/oauth/facebook/callback`. Set `NARITA_ANDROID_OAUTH_ENABLED=true` to enable mobile OAuth without Apple setup. The existing iOS mobile OAuth configuration also works. Android-only enablement leaves iOS discovery unchanged.

The system browser returns to `narita://auth/callback`. Android keeps the pending state and PKCE verifier encrypted across process restarts, accepts the matching return once within ten minutes, and exchanges the code on the fixed customer origin. New customers confirm their name and Indonesian WhatsApp number. If registration is interrupted, start sign-in again. Test real provider redirects with the configured HTTPS origin. Local debug builds use the emulator loopback server.

**Checkout on Android.** Guests and signed-in customers use **Keranjang → Tinjau pesanan** to see the server subtotal, freight, total and payment method. **Ubah** returns to the cart. **Konfirmasi pesanan** reserves stock using the reviewed quote key. Pickup uses payment at the store. Delivery requires online payment availability and offers the DOKU link from the receipt. The checkout uses the same fixed origin as customer login.

A shortage or invalid quote keeps the cart intact. If confirmation is interrupted, **Coba lagi** reuses the encrypted pending quote, including after restart. Reopen a dismissed retry under **Pesanan → Lanjutkan konfirmasi**. A changed cart is preserved when the earlier reservation succeeds. Guests see only receipts created on this device. For signed-in customers, opening **Pesanan** or tapping **Perbarui pesanan** loads all pages of account history from Go. If a page fails, the previous encrypted receipts and any pending confirmation remain available. In **Pesanan Saya**, review the items, delivery method and total before tapping **Bayar via DOKU** on a payable order. If the browser cannot open, close the message and retry from the same order. **Pesan lagi** copies available items into the cart. Use **Periksa status** to refresh fulfillment and payment from Go. Opening a payment link alone never marks an order paid.

See [Android performance & Apple HIG benchmark report](docs/android-benchmarks.md) for measured Go API latencies, JVM p50/p95 benchmarks, Compose compiler stability metrics, R8 APK size audit, and the HIG visual scorecard.

## Local preview toolbar

Open the storefront through Codex’s built-in @Browser and use **Lebar pratinjau** to check ordering at desktop and phone widths. Leave the requested preview available. See [toolbar setup and browser checks](docs/development.md#local-preview-toolbar).

## Request a feature

[GitHub triage](ops/README.md#github-triage) labels issues and PRs automatically. To retry a missed item, run **Actions → Triage → Run workflow** on `main` with its number. Run `python3 -IB ops/triage.py` on the Mac to preview board sorting and review suggestions.

Describe the buyer or owner action and the result you expect. Add **plan only**, **backlog only**, **check only**, or **local only** when appropriate. Agents follow the [Feature workflow](.agents/skills/feature/SKILL.md), which uses `sh ops/work-status`, `ops/claim`, `ops/check`, `ops/live-state` and `ops/finish` ([helper reference](ops/README.md#agent-workflow-helpers)).

Use `sh ops/check --plan internal/httpserver/checkout.go web/templates/home.html` to see the checks and review hints for proposed paths offline. Run `sh ops/check` on the actual changes before release. Missing tools for an affected target fail verification. [Optional model commands](docs/development.md#choosing-checks-and-models) can help with ambiguous tasks. Local planning and verification require no model credentials.

Run `python3 ops/autonomy/replay.py` offline to reproduce [the #555 comparison](https://github.com/vernanng/KerupukAtomNarita/issues/555#issuecomment-7680817947). The [fixture](ops/testdata/autonomy/replay.json) lists the latest 120 merged PRs to main by creation order at #574’s merge. It excludes 37 touching `android/` or `ios/` and #356 (100 of 111 paths returned). The 82 remaining tasks use final paths known only in hindsight. Historical claims may have changed since intake. Empty claim lists indicate unusable samples. Missing claims indicate no sample. At 2, 3 and 5 slots, assigning root README edits to one integration owner gives 42, 33 and 31 simulated batches. Utilization counts occupied slots across equal batches. The model omits integration time and cannot predict elapsed speed. Run `sh ops/test-autonomy-replay` to verify the baseline.

Run `python3 ops/bench-workflow.py [trusted-checkout] [report.json]` with GitHub CLI access. Use the same script on clean checkouts with the same tools and GitHub access. Relative report paths resolve inside the target. Compare the recorded file bytes for matching scenarios. Token estimates divide bytes by four. Pattern matches and helper presence describe source text, without measuring agent usage or commands saved.

Online and offline preflight each report three samples. A failed check or visibly degraded online preflight exits nonzero and has no median. Inspect individual steps for skips. `BENCH_SKIP_CHECKS=1` omits local checks. Go uses `-count=1` with the existing build cache. Older revisions without `ops/check` run individual checks. CI configuration reflects repository conventions, while live GitHub history and worktrees reflect the current environment. Verify actual coverage in the Actions logs for the revision.

### Mobile test slot

Run `sh ops/check --all` for repository checks including iOS unit tests and Android JVM tests. Check for skipped tools. UI suites are explicit because they can place orders or register accounts. From the repository root run one at a time:

```sh
python3 ops/mobile-slot --ios-unit
python3 ops/mobile-slot --ios-ui
python3 ops/mobile-slot --android-ui
```

Each command holds the slot through device cleanup. The UI commands start fresh loopback servers with disposable databases under `.preview/mobile/` and dummy payment settings. An occupied port fails the run. See the [iOS](ios/README.md#simulator) and [Android](android/README.md) prerequisites.

All agents on this Mac account share **one** Android emulator or iOS Simulator session across chats, clones and worktrees. Build-only and JVM checks can run separately.

- For one foreground command that exits after device cleanup, use `python3 ops/mobile-slot COMMAND [ARG ...]` from the repository root. `sh ops/check` wraps its iOS test automatically. Run it outside any manual hold. The iOS check creates and removes its own simulator. Check for a leftover simulator before starting a different device. Never infer ownership from a simulator name or shut down another agent’s device.
- For MobileBuildMCP CLI simulator work, boot, launch or several CLI steps, run `python3 ops/mobile-slot --hold` in a persistent interactive terminal (Codex: `tty=true`, short initial yield). Wait for **ACQUIRED** with a live process. Keep that terminal open while using other tools. If waiting, poll without sending input. Never nest locks.
- Check for older sessions running outside the lock. If another device test is active, wait. Run one target and one suite at a time, including retries, profiling and recording. Reuse an idle compatible device when safe. Use disposable data and preserve other sessions’ devices and app state.
- Finish or cancel the runner and shut down any device you started before pressing Enter to release. Keep the slot for a requested live device preview. If the holder exits unexpectedly, stop your work, check for orphaned runners and reacquire before continuing.

The OS releases the lock when its holder exits. Never delete `/tmp/narita-mobile-<uid>.lock` to bypass a wait. If access fails, resolve permissions before testing. Commands launched outside this workflow do not participate.

The [iOS launch guide](ios/README.md#test-coverage) explains how to measure startup and retry a failed catalog load.

For Codex on the MacBook, open an interactive terminal and run `mobilebuildmcp init --skill cli --client agents` once to install the official CLI skill in `~/.agents/skills/mobilebuildmcp-cli/`. Follow the [simulator setup](ios/README.md#simulator) and try `$mobilebuildmcp-cli preview the cart on iPad`. For Android, try `Use the Android CLI plugin to diagnose catalog scroll jank on the emulator`.

On iOS, the [checkout delivery form](ios/README.md#shopping) supports system suggestions for contact and delivery details. Kantor Pos still requires choosing an area from the postal search results.

## Request a UI design or preview

Describe the screen, behavior, and what you need to compare. Open design questions use disposable previews before implementation. The [Narita Design workflow](.agents/skills/narita-design/SKILL.md) explains when a preview becomes a delivery task.

## Public search and measurement

When `NARITA_SEARCH_INDEXING=true` on a public HTTPS Go origin, Narita publishes canonical tags, `hreflang`, optional Google Search Console verification (`NARITA_GOOGLE_SITE_VERIFICATION` meta tag and `NARITA_GOOGLE_SITE_VERIFICATION_FILE` HTML file), Open Graph and Twitter metadata, 640×640 JPEG product images (`varian-*.jpg`), Meta `product:*` Open Graph microdata on product pages, and Schema.org JSON-LD across the homepage (`Store` with `GeoCoordinates`, `sameAs`, and optional Place ID / Store Code, `WebSite`, `ItemList`, `FAQPage`), `/grosir` (`WebPage` and `BreadcrumbList`), product pages (`ProductGroup` with `OfferShippingDetails` for Moro pickup and nationwide Pos Indonesia Pos Reguler plus `MerchantReturnPolicy` and `BreadcrumbList`), `/pesan` (`CollectionPage`), `/blog` (`Blog` and `BlogPosting`), and policy pages (`ContactPage` / `WebPage`). It also serves an XML image sitemap (`/sitemap.xml`), `/sitemap.txt`, crawler rules (`/robots.txt`), live-stock machine-readable catalog feeds (`/feeds/products.xml`, `/feeds/products.csv`, `/feeds/products.json`, and `/feeds/local-inventory.csv` when `NARITA_GOOGLE_STORE_CODE` is set), `/llms.txt`, and Shopify-compatible `/cart/{id}:{qty}` Merchant Center checkout redirects. Private previews keep indexing, sitemaps, verification, and catalog feeds disabled. For pure Go public HTTPS without Nginx or Certbot, see [Pure Go public HTTPS](ops/README.md#pure-go-public-https).

Google Ads uses separate actions for landing, product views, and optional purchase conversions. Configured Google and Meta measurement starts automatically on eligible pages. Use **Privasi** to disable each separately in this browser. Google measures public page views across `/`, `/grosir`, `/produk/*`, `/pesan`, `/blog`, and `/policies/*` for the configured destinations in Google Analytics and Merchant Center, while `/`, `/grosir`, and `/produk/*` also emit Ads landing/view actions. GA4 also receives `view_item_list`, `view_item`, and `add_to_cart`. With measurement enabled and an analytics client ID, the server sends `add_to_cart` on cart imports/repeats, `view_cart` for a nonempty cart, `begin_checkout` when a new checkout quote is accepted, `add_payment_info` when starting online DOKU payment, and a deduplicated `purchase` event (with `shipping_tier` and `payment_type`) when an attributed order becomes paid. These events use server-calculated quantities, currency, shipping, and product subtotal. Keep the Measurement Protocol secret in the ignored local `.env` with mode `0600` for MacBook work, and use **Google Products** (`/admin/google`) to inspect readiness and validate payloads. See [Google measurement](ops/README.md#google-measurement) and [Google Shopping, Search Console, and Business Profile](ops/README.md#google-shopping-search-console-and-business-profile).

Narita can use the Shopify store’s existing Meta Pixel and Conversions API (`v27.0`, configurable via `NARITA_META_GRAPH_VERSION`) with its own browser preference (`PageView`, `ViewContent`, `AddToCart`, `InitiateCheckout`, `AddPaymentInfo`, paid-only `Purchase`, and `CompleteRegistration`) plus owner diagnostics and live Dataset Quality API checks at `/admin/meta`. See the [Meta measurement runbook](ops/README.md#meta-measurement).

All seven shopper events use the same event name and ID for Meta Pixel and CAPI. For redirects, the Pixel fires on the next measurement-enabled store page within 30 minutes. Paid purchases require the buyer to view the paid order for the browser event.
