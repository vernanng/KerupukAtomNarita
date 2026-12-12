# Kerupuk Atom Narita

Open the storefront and select **Pesan sekarang** or **Produk** to reach the order form. Choose **Detail** on any product card for that variant’s price and online stock.

In **Pesan** and the shared picker at `/checkout`, each rectangular image frame shows the whole photo at its original proportions. The frame keeps the same shape when a longer name wraps.

The storefront, Blog and customer accounts use Bahasa Indonesia. The Admin Console and its owner tools use English, including their navigation, report titles and form feedback. Old bookmarks such as `/?lang=en#produk` and `/blog?lang=en` still open the same pages in Bahasa Indonesia. Navigation links omit the old language setting. Sign-in return links discard it and keep the destination, other query parameters and anchors.

The Warisan storefront uses the supplied Halal image and shows certification number **21410025678310823** as text. Find the full Moro Timur address in the footer. **Buka Google Maps** opens the shop location. Select **QP35+5VX Moro** to copy the location code. If clipboard access is denied, the code is selected for manual copying. With JavaScript disabled, the code is visible as text and the map link still works.

Open **Pesan** to choose Bulat, Warna Warni Bulat, Panjang, or Warna Warni Panjang at Rp 80.000 per kg. The progress steps appear directly beneath navigation, followed by **1 dari 5 · Pilih produk**. Each product shows its price per kg. Use **−5 kg** and **+5 kg** to change each quantity. Existing quantities below 5 kg go to zero with one decrease. Four taps on **+5 kg** select 20 kg for Rp 1.600.000. Use **Lihat keranjang** in the bottom subtotal bar to adjust quantities or use **Hapus** to remove a variant. Select **Lanjut ke pengiriman** and follow the numbered directions through payment. The same controls work with JavaScript disabled. For example, 2 kg of Bulat and 1 kg of Warna Warni Bulat total Rp 240.000 before shipping. Sign in or create an account when prompted. The checkout link carries your cart through sign-in.

In **Keranjang**, **Produk dipilih** shows each full photo at its original proportions. The thumbnails are 52 CSS pixels wide at a 615 CSS pixel viewport and scale down on smaller phones to leave room for quantities and line totals. Open `/pesan/keranjang?bulat=2&warna-warni-bulat=1` to see both photos and the Rp 240.000 subtotal.

With JavaScript enabled, use Enter or Space on a quantity button to change the quantity without losing keyboard focus. The updated quantity and subtotal are announced by assistive technology, and the visible subtotal in **Pesan** stays alongside **Lihat keranjang**. While you Tab through the product controls, the subtotal bar stays below the products so it cannot cover the focused button.

New cart and checkout links use `warna-warni-bulat`. Bookmarks and shared links with the previous spelling still open the same selection. If a link provides both spellings, remove the duplicate quantity and try again. Existing orders and Bon show the corrected product name with their recorded amounts. Staff continue to edit the same stock row under **Kelola stok online**.

Panjang uses `panjang` in URLs, forms and saved records. Try `/pesan/keranjang?bulat=2&panjang=1` for a Rp 240.000 subtotal. If a saved link or previously opened form uses a retired variant field, reopen **Pesan** or the staff page and enter the quantities again. An invalid request returns HTTP 400 before it can create a quote, order or counter Bon, or change stock. Staff can edit Panjang in **Stok online** or, when new Bon requests are enabled, enter it on a counter Bon. Saved quotes and existing orders and Bon continue to show their original quantities and amounts.

Follow the active step from **Pesan** through checkout. On the payment page, the sandbox payment button appears beneath the order total when the order is eligible for payment.

Review the quantities in **Keranjang** and select **Lanjut ke pengiriman**. Enter the recipient's name if you choose **Pesan sebagai tamu**. Use **Kembali ke keranjang** beneath **Ringkasan pesanan** to edit the quantities. For email or Google sign-in, select **Masuk** in the header to return to the same cart after signing in. **Nomor WhatsApp** is required for every new Pesan checkout for pickup or delivery. Enter a valid number such as `081234567890` or `+6281234567890`. If checkout fills in your saved account number, check it and change it for this order if needed. Checkout saves the normalized number with the order.

Choose **Ambil di toko Narita, Moro** for free pickup at any cart weight. Delivery within Kecamatan Moro has ended for new orders. Guests and signed-in buyers can choose **Antar ke alamat di Batam** when all variants in the current cart add up to exactly 20 kg, 40 kg, 60 kg, and so on. Shipping costs Rp 40.000 per 20 kg, so 20 kg costs Rp 40.000 and 40 kg costs Rp 80.000. Checkout explains the rule even when Batam delivery is unavailable. You can adjust product quantities on the shipping and review pages. If a change makes the selected delivery method unavailable, choose a new method before continuing.

Enter the full address for Batam delivery. **Lihat Pesanan** shows the contact, delivery choice, payment instructions, items, shipping fee and total. In DOKU Sandbox mode, the **Pembayaran** instructions begin with **Pilih Bayar online**. If the number is missing or invalid, correct the highlighted WhatsApp field and try again. An open quote without a valid number returns to contact entry with its cart and delivery details.

An earlier form or unreserved quote for Moro delivery asks you to choose an available method. From a saved quote, select **Ubah pilihan pengiriman** to keep the cart and review a new choice. This also refreshes an outdated Batam quote. **Bayar online** reserves the reviewed cart for 15 minutes and opens DOKU with the saved order total. **Buat pesanan** confirms a pay-at-pickup order. If stock changed, the cart identifies the items to adjust.

Regional port collection costs Rp 30.000 per 20 kg for Karimun outside Moro and Tanjung Batu (enter the destination port), or Rp 20.000 per 20 kg for Tanjung Batu. Both require whole 20 kg blocks and online payment. For free Moro shop pickup, choose **Bayar saat ambil** to reserve stock even when online payment is unavailable. Staff record payment and handover together, or cancel an unpaid pickup to release stock.

When online checkout is available, choose **Bayar dengan DOKU Sandbox**. Payment status changes after provider verification. For a guest order, bookmark the order page and reopen it in the same browser with its Narita cookie. The cookie lasts 30 days from the last guest checkout visit. The order number alone grants no access. Signing in later keeps the guest order in that browser and outside **Pesanan saya**. Signed-in buyers can use **Akun → Pesanan saya** for account orders. New Bon requests are closed by default. Existing Bon balances remain payable from **Akun → Bon saya**. Verified prepaid orders proceed to fulfillment independently of Bon approval. The checkout, payment button and status links work without JavaScript.

If payment setup is incomplete, the storefront shows **Pembayaran online sementara tidak tersedia** before prepaid checkout can create an order or reserve stock. The product picker and cart remain available for browsing. `GET /checkout` still serves HTTP 200 for bookmarks and health checks. Existing Bon records and staff tools remain available from **Akun**.

If you submit the same order review again from the same account or guest browser, checkout opens the original order and reserves stock only once. If any item is short, checkout returns to **Keranjang** so you can adjust your quantities. The failed attempt creates no order and deducts no stock. Developers can verify both cases in disposable SQLite with `go test ./internal/sqlite -run '^TestReserveQuote$'`.

## Warisan storefront

The homepage uses the Narita Shopify storefront’s hero, four product cards, shop information, FAQ and wholesale contact. Choose kilograms directly on the homepage and select **Lihat keranjang**. The server calculates prices and checks SQLite stock in the existing checkout. With JavaScript enabled, the plus and minus controls update the subtotal immediately. With JavaScript disabled, enter whole kilograms in the same form. **Keranjang tersimpan** opens the existing cart.

Each variant has a crawlable Indonesian product page under `/produk/` with current online stock and the price of 1 kg. The four Shopify variant landing URLs redirect to their matching pages. Public indexing adds their canonical URLs to the sitemap and embeds Product and Offer JSON-LD. The shop address and the two home navigation variants are rendered and gzip-compressed at server startup. Restart after editing the shop address in SQLite. Stock and prices at checkout are checked by the existing checkout handlers.

### Google measurement

For a public HTTPS deployment, configure `NARITA_PUBLIC_URL`, `NARITA_SEARCH_INDEXING=true` and `NARITA_GOOGLE_EVENTS=true`. The optional statistics control is in the homepage footer. Enabling it loads the public Google tags inside a storefront-only frame. The browser sends the Shopify store’s page-view measurement to GA4 **G-WFMQGQ7MTS**, Merchant Center **MC-EHZ6ZQGRFJ** and the existing Google Ads page-view conversion. It also sends the four Shopify variant IDs in GA4’s `view_item_list` event. The checkbox can turn measurement off again.

For server-side `view_cart`, set `NARITA_GA4_API_SECRET` in the private server environment to a Measurement Protocol secret from that same GA4 web stream. Restart the server. A consented, nonempty cart view sends the tag’s client ID, variant IDs, kilograms, currency and server-calculated product subtotal. Delivery is best effort with bounded concurrency. A failed event cannot delay checkout. Local previews keep public indexing and events disabled. Verify receipt on the public host using GA4 Realtime and the Google Ads tag diagnostics. The existing Shopify Merchant Center feed stays under Shopify’s management.

The showcase, **Pesan** and Blog reserve space for photos while they load. The original Panjang photo is served at `/static/sample-panjang.webp`. Retired Panjang image URLs return HTTP 404. Other existing photo aliases continue to serve their WebP originals.

## Navigation and forms

Use **Produk**, **Pesan**, **Blog**, and **Masuk** or **Akun** in the same header on the showcase, Blog, customer pages, staff pages, and Buku. Open **Menu** when the links need more room. With a keyboard, press Tab to reach **Lewati ke konten utama** first. The navigation indicates the current page or section.

Go renders the same markup for direct visits and htmx. The address bar and page title follow the server’s destination. Back and Forward reload the page through the browser. Private pages and sign-in forms use `Cache-Control: no-store`.

Open `/?lang=en#produk`, select **Blog**, open an article, then select **Produk** to return to the Indonesian product gallery. Open **Masuk**, submit an incorrect password, and correct it on the same page. Staff can try a stock update or Bon customer lookup. Form errors appear on the current page, and a stale stock update shows the latest saved quantity. While HTMX loads or submits, the page shows a status message. A new link can replace a pending link request. A form already submitting ignores repeated submissions. Successful writes redirect to a GET so refreshing shows the result without submitting again.

With JavaScript disabled, **Menu** opens the header links on narrow screens in browsers that support popovers. Other browsers wrap the links as needed. Links and forms work through ordinary browser navigation. Buku report navigation, filters and evidence forms use full-page navigation. Google sign-in and hosted payment forms also use native browser navigation. The login page offers email when Google is unavailable.

The app embeds htmx 4.0.2 and its license. Narita enhances ordinary links and forms through explicit attribute inheritance. An invalid form keeps its editable fields. Plain-text errors appear as Indonesian alerts on the current page. A successful action with a section link returns focus to that section. [htmx release](https://github.com/bigskysoftware/htmx/releases/tag/v4.0.2) · [Progressive enhancement](https://four.htmx.org/docs/#boosting-progressive-enhancement) · [Vendored license](web/static/htmx.LICENSE)

Open the storefront directly in a regular browser tab. Narita blocks third-party framing and sends at most its origin as the referrer on navigation. The local width toolbar can frame the storefront from `127.0.0.1` using the same HTTP or HTTPS scheme. Static assets declare their media types so browsers load scripts and styles without MIME sniffing.

Go 1.27.5 is pinned in `go.mod`. The server uses SQLite 3.54.1 through the ncruces driver with CGO disabled. The startup log reports the result of `SELECT sqlite_version()` on the app connection. Run `go test ./internal/sqlite -run TestEmbeddedEngineVersion -v` to verify it on a disposable in-memory database. [Go downloads](https://go.dev/dl/) · [SQLite release history](https://sqlite.org/changes.html) · [Go SQLite driver](https://github.com/ncruces/go-sqlite3/releases/tag/v0.38.2)

## Read Blog Narita

Select **Blog** in the main navigation and open any of the eleven Indonesian articles without signing in. The index shows five posts per page. Select **Berikutnya** to continue or **Sebelumnya** to return to the preceding page. The article cards start immediately below the navigation. Screen readers can find the list under the “Blog Narita” heading. Each article uses a gold title panel and a red **Kembali ke Blog Narita** link above the cream reading area. Each has a direct URL, plain-text source citations and a captioned, project-hosted image. Blog photos and illustrations show regional history, places, ingredients and primary records. Open a research table or the 1781 island profiles to see the full-size image. Captions identify the source, collection and date when known. Use photographs of news or government interactions with Narita only when the source identifies the product. Links and image sources on the index and articles stay within the site.

- **Mi Tarempa, dari kering sampai berkuah** at `/blog/mi-tarempa-anambas`
- **Apa isi luti gendang?** at `/blog/luti-gendang`
- **Gonggong di piring dan di kain batik Tanjungpinang** at `/blog/gonggong-tanjungpinang`
- **Apa yang membuat kuah lendot kental?** at `/blog/lendot-sagu`
- **Kacang dan ubi di balik nama mi lendir** at `/blog/mi-lendir-kuah-kacang`
- **Dari mana asal kerupuk atom?** at `/blog/asal-usul-kerupuk-atom`
- **Kenapa kerupuk ikan bisa renyah?** at `/blog/kenapa-kerupuk-ikan-renyah`
- **Ke mana kulit dan tulang tenggiri di Malang Rapat?** at `/blog/kulit-dan-tulang-tenggiri-malang-rapat`
- **Berapa banyak kerupuk atom yang dibuat di Natuna?** at `/blog/produksi-kerupuk-atom-natuna-2023`
- **Menyusuri usaha kerupuk atom di Piabung dan Piasan** at `/blog/usaha-rumahan-kerupuk-atom-anambas`
- **Di balik sebungkus Kerupuk Atom Emy** at `/blog/di-balik-sebungkus-kerupuk-atom-emy`

**Kembali ke Blog Narita** returns to the index. Select **Produk** to return to the showcase. An unknown article URL returns HTTP 404 with `Halaman tidak ditemukan.`

Edit article bodies in `web/posts/<slug>.md`. Use Markdown paragraphs and `##` section headings. Follow an existing post for a local WebP figure with its dimensions, alt text and caption, or a source paragraph with a cited title. Keep citations as plain text and article links within the site. To add a post, add its slug, title and summary to `blogArticles` in `internal/httpserver/blog.go` at the desired index position, then rebuild. The server embeds the files, renders Markdown and sanitizes the resulting HTML at startup.

Article and return links use the shared HTMX navigation shell. The server returns the same complete document for direct requests and boosted requests. HTMX selects `#narita-page` for the swap and updates the title and URL. Browser history reloads the destination. Ordinary links work with JavaScript disabled.


## Kartu admin console and order pages

Signing in with Google or a password as a verified owner opens the English **Admin Console** at `/admin`. The Narita wordmark returns to the console. Existing owner visits to `/masuk` redirect there, and sign-ins started from a specific protected page return to that page. **Needs attention** lists order, Bon and delivery queues. Open the tools from **Menu**. Every tool, form and report under `/admin/` requires a verified owner session. The former `/staff` and `/staf` paths return HTTP 404. Existing staff accounts keep their shopping history and customer access. **Menu** puts order preparation, Bon approvals, **Moro delivery policy** and online stock first. The policy page is read-only. Select **Moro deliveries** under **Needs attention** to open the staff order list. Finance tools, owner access and **Sign out** follow. **Today’s summary** shows orders, paid product sales and stock. The owner tools keep the English admin menu and Narita wordmark on their pages. Shared Bon and order resolution views use English for the owner and Indonesian for customers. Existing notes, names and other stored records are displayed as entered.

**Store orders** counts all active preparation cards across pages, including ready pickups until collection or cancellation. Pending payments count only when shown in the active staff list. Dispatched orders and history are excluded.

Select **Bon approvals** for the full queue, or a customer name to review that specific request. Up to three pending requests appear, oldest first. Opening a request leaves approval to the owner. An empty queue shows zero counts. An unavailable queue displays a status message.

The overview counts orders placed today in WIB, their paid product subtotal excluding shipping, and current online stock in kilograms. Staff use **Siapkan pesanan** for the preparation cards. Shoppers use **Pesan** for checkout and **Akun → Pesanan saya** to open a receipt. Pages use ordinary links and forms on phones and desktops.

## Request a feature

Describe the behavior in a project chat, for example “Add a new product photo to the showcase.” That one request starts delivery. You can also say “Implement #42” for an existing issue. The `$feature` prefix is optional.

Feature uses the MacBook for development and testing. Follow the [local preview toolbar guidance](#local-preview-toolbar) for browser checks. Say “local only” to stop after MacBook verification.

Codex reuses the matching issue and open PR, records or reuses the backlog review, then implements and tests the change. After local verification it opens or updates the linked PR, reviews and fixes the diff, and merges after required checks pass. Delivery finishes when push CI passes on the merged revision.

Say “plan only” for a plan in chat, “backlog only” to track an idea with an issue and linked draft PR, or “check only” for a specific inspection. Use `$feature Refresh Feature` to recheck the skill’s published sources.

## Request a UI design or preview

Start a fresh Codex chat in the Narita checkout and describe the task in English or Bahasa Indonesia. Codex loads the [Narita design skill](.agents/skills/narita-design/SKILL.md) and the relevant guide from the [local design library](.agents/design-library/CATALOG.md) automatically. A question like “Kok tombol bayarnya suka geser pas dibuka di HP?” starts a read-only diagnosis.

Say “Show me two working versions of the order page” or “Coba dua tampilan halaman Pesan, langkahnya tetap sama.” You'll get two preview URLs with the same task, example data and business rules. A visual comparison keeps the steps the same. For a usability comparison, one URL uses the current interaction and the other uses an alternative. Each uses its own port and SQLite file with disposable data. Try the same task on both URLs.

Give feedback in the same chat, for example “Yang kedua, tapi tombolnya lebih jelas.” Selecting or revising an option keeps it in preview. Say “Ship the second version” or “Terapkan versi kedua lewat Feature” to start delivery. If you already asked to ship and the design was open, choosing an option continues delivery. Approve a proposed reusable preference explicitly before Codex saves it for future chats.

Across the storefront, blog, checkout, account, staff pages and Buku, Inter is used for reading and controls, and Georgia for display headings. Cream surfaces, dark ink and red actions carry across navigation. Pressing **Lanjut ke pengiriman** or **Buat pesanan** gives a brief visual response. With reduced motion enabled, the button changes color in place.

The server embeds [Inter 4.1](https://github.com/rsms/inter/releases/tag/v4.1) as WOFF2 and the four product photos as 640 px WebP files. On a slow first visit, the browser can keep its system font for that page to avoid shifting text after the font downloads. Open **Pesan** in the resizable preview and use a cold, throttled browser load to check the font and photo transfer sizes.

Embedded static files send content-based ETags. Browsers can revalidate scripts, styles, fonts and images on repeat visits. Matching files return HTTP 304 with no response body. Replacing a file changes its ETag on the next build.

## Local preview toolbar

Use Codex’s built-in [@Browser](plugin://browser@openai-bundled) for everyday development. Open the toolbar URL there to show a preview, reproduce a UI problem, and verify the fix. For phone-width checkout, resize the toolbar and complete the shopper’s steps in that tab. A run in a separate Chromium or Playwright browser does not replace this check.

Use Chrome DevTools when a specific diagnostic requires console errors, network request details, JavaScript breakpoints, or a performance trace. When the user explicitly requests @Browser, stay there. If it cannot provide a necessary diagnostic, explain what is missing and ask before switching.

With the local storefront running, start the toolbar from the same checkout:

```sh
private=$(dirname "$(git rev-parse --path-format=absolute --git-common-dir)")
go run ./ops/preview-width -site-port 18478 -port 18498 -tls-cert "$private/.preview-mac/cert.pem" -tls-key "$private/.preview-mac/key.pem"
```

Use the storefront’s actual port for `-site-port`. Open [the resizable storefront](https://127.0.0.1:18498/) or [Pesan in the toolbar](https://127.0.0.1:18498/pesan). Other paths and query strings work the same way. While reading Blog, copy the toolbar address to share the current article on this Mac. Refresh reopens it at that address, and Back and Forward follow your reading history. Drag **Lebar pratinjau** while using the site, or use the arrow keys for one-pixel adjustments. Check each task on both sides of a layout change. Reuse the running toolbar for that storefront. For concurrent previews use a separate port pair and database per option.

For an HTTPS storefront, pass its trusted local certificate and key using `-tls-cert` and `-tls-key`, and open the HTTPS toolbar URL. External providers that require a top-level browser window may need their own tab.

## Develop on the MacBook

From the MacBook checkout, run the tests:

```sh
go test ./...
```

From the checkout you want to preview, run:

```sh
sh ops/local-preview 18478
```

The launcher builds that checkout, enables the private test Google client and uses a separate SQLite file for each storefront port. To reuse an existing preview database, pass its path as the second argument. Use a free storefront port and toolbar port for each comparison. Open the [HTTPS preview toolbar](#local-preview-toolbar) at `/masuk` and choose **Lanjutkan dengan Google**. Google opens in the top-level window and returns you to that storefront. Reopen the toolbar to continue resizing with the same session.

The preview launcher passes the configured `NARITA_ADMIN_EMAIL` and legacy `NARITA_OWNER_EMAIL` from the private `.env` to the server. Start administrator sign-in at **Masuk → Lanjutkan dengan Google**. A Google-verified admin signs in without a customer name. **Daftar** and the checkout Google button start customer registration. If the customer name form is already open, start again at **Masuk** after restarting the preview.

Set up the primary checkout once with the test web client's `NARITA_GOOGLE_CLIENT_ID` and `NARITA_GOOGLE_CLIENT_SECRET` in its private shell-compatible `.env` (mode 0600) and a trusted certificate/key for `127.0.0.1` at `.preview-mac/cert.pem` and `.preview-mac/key.pem`. Register `https://127.0.0.1:3000//masuk/google/callback` exactly, including the double slash. Linked worktrees use the primary checkout's settings. Keep port 3000 available for the shared callback or run a current Google-enabled Narita HTTPS preview there. Other preview ports acquire the callback listener automatically when it is free. Payment testing uses its separate sandbox setup.

## View on your phone

The existing GTA storefront remains available through its private Tailscale Serve URL. It serves its pinned release. New features can be previewed on the MacBook. See the [operations guide](ops/README.md) for existing service settings.

## SQLite backup and restore drill

On macOS and Linux, a direct server launch applies an owner-only creation mask to new SQLite databases and journal files. Keep the database directory private. Review permissions on older databases and sidecars in a maintenance window because startup preserves their existing modes.

Run `go run ./cmd/sqlite-snapshot -db .preview-recovery/source.db -out .preview-recovery/snapshot.db` after creating and using a disposable preview database at `source.db`. The command writes a verified SQLite snapshot to a new file with permissions `0600`. It includes committed changes even if the SQLite WAL has not been checkpointed and refuses an output path that already exists.

Run `go run ./cmd/sqlite-snapshot -db .preview-recovery/snapshot.db -out .preview-recovery/restored.db` to prepare a separate database for a restore drill. Start a loopback preview with `-db .preview-recovery/restored.db` and verify the expected records there. The [timed backup drill](ops/README.md#rehearse-timed-sqlite-backups-locally) creates and restores two snapshots locally. The [backup and recovery runbook](ops/README.md#sqlite-backup-and-recovery) covers operator setup.

## Project layout

```mermaid
flowchart TD
    Main["cmd/server/main.go"] -->|opens and seeds| DB[("SQLite shop record")]
    Main -->|starts| Handler["Go HTTP handler"]
    Browser["Browser"] -->|GET /| Handler
    Handler -->|reads shop details| DB
    Handler -->|renders| View["home.html"]
    View -->|full document or HTMX page swap| Page["Rendered page"]
    Page --> Browser
```

Start with [the visitor handler](internal/httpserver/storefront.go). It reads the shop from [SQLite](internal/sqlite/shop.go) and builds the product showcase in [the homepage template](web/templates/home.html).

```text
cmd/server/          Server entry point and flags
db/migrations/       SQLite schema, embedded by db/schema.go
internal/httpserver/ Visitor routes, responses, and integration test
internal/sqlite/     SQLite connection and store listing
web/templates/       Page and shared templates
web/static/          Stylesheets, photos, HTMX and browser enhancements
web/assets.go        Embeds templates and static assets in the binary
ops/                 Deployment, release activation, and rollback test scripts
ops/systemd/         App service, deployment service, and polling timer
```

## CI

Open a feature branch and pull request against `main`. Go CI runs race tests in parallel with formatting, vet, CGO-free tests, the server build and the release rollback check. Each runner mode restores its own Go cache. The workflow pins the published commits of the GitHub-owned Node 24 actions, with the corresponding release versions next to each pin. The required `go-ci` check passes once both jobs succeed. A newer push to `main` cancels superseded Go CI runs on that branch. Updates to a pull request cancel earlier runs for that PR only.

The standard job checks the application and its tests against the [Go vulnerability database](https://pkg.go.dev/vuln/). Run the same check locally with `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -test ./...`. A reachable advisory fails CI, and the report gives the affected module and available fix. Run `go list -m -u all` to compare resolved modules with stable versions before choosing an update.


## Paying for a reserved order

The same reservation, signed Checkout request, merchant return, notification and status-inquiry handlers serve both DOKU environments. The Mac launcher supports Sandbox. A live service requires explicit [DOKU production configuration](ops/README.md#doku-production-configuration) and its own database. Production buttons and receipts are labeled **DOKU**.

Open the reservation from **Akun → Pesanan saya** or from the guest order link in the original browser. Choose **Bayar dengan DOKU Sandbox** during the 15-minute hold. The hosted checkout uses the saved total including delivery. For both orders and Bon installments, a second click while a checkout link is being created is blocked for 60 seconds. If the provider response is lost, retry after 60 seconds to reuse the same invoice and request ID. Once a link is saved, the payment button reopens it. Returning to Narita shows the saved status. After DOKU verifies payment, the status is **Lunas**. A verified late payment uses the available stock or opens a stock exception for the shop.

If a DOKU Virtual Account installment expires, select **Periksa pembayaran DOKU** from the Bon detail. Once DOKU confirms expiration for the matching installment, **Bayar lewat DOKU Sandbox** creates a new payment attempt. The expired attempt leaves the balance unchanged.

For both orders and Bon installments, hosted Checkout opens in the current browser tab, including from the preview toolbar. On DOKU’s result page, retry or choose another method when available, or use the return button to reopen the same order or installment in Narita.

On the Mac, run `sh ops/local-preview --doku-sandbox 19982` and point the local toolbar at port 19982. The launcher reads Sandbox credentials from the private preview `.env` and uses its own disposable database. From the 5 kg order review, **Bayar online** opens hosted DOKU Checkout for the reserved total.

To rehearse an order or an installment, use the [local DOKU Sandbox preview and simulator guide](ops/README.md#doku-sandbox-preview).

## Order preparation

Sign in as the verified owner and choose **Menu → Prepare orders**. **Needs action** shows paid orders awaiting handover or dispatch, unpaid Moro pickups, late payments awaiting a stock decision, and pending payments in DOKU Sandbox. Each page shows up to 25 complete orders. **Order history** also includes completed orders, cancelled pay-at-pickup orders, and other orders with a recorded DOKU attempt in Sandbox. Use **Pesanan lebih lama** or **Pesanan lebih baru** to move between pages. Each card includes the Narita account number, WhatsApp contact when available, pickup or delivery details, quantities and total. A fulfillment action returns to the exact order.

For a prepaid pickup, select **Ready for pickup** when packed and **Record pickup** after handover. The owner sees **Picked up**. The buyer’s receipt shows **Sudah diambil**. Repeating the action leaves the original handover, payment and stock unchanged. For **Bayar saat ambil**, select **Ready for pickup** when packed, then **Record payment and pickup** after receiving the full amount and handing over the order. Use **Cancel order** to release uncollected, unpaid stock.

For a WhatsApp staff alert, configure the WhatsApp Business sender, `NARITA_STAFF_WHATSAPP` (recipient number in international digits), and `WHATSAPP_PAID_TEMPLATE` (approved template with one body parameter for the order number). `WHATSAPP_ORDER_LANGUAGE` defaults to `id`. The server checks pending alerts every 15 seconds. Staff can prepare orders from the website if delivery fails. An unconfirmed send is flagged for staff to check in WhatsApp before contacting the recipient again.

In the staff order list, select **Ready for pickup** after packing a pickup or **Dispatched** after handing a Moro or Batam delivery to its carrier. The action saves the fulfillment status and queues one WhatsApp Business message when the order has a contact. Guest orders show the recipient and WhatsApp saved at checkout. Account orders use their saved order contact or the account contact. Configure `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE` as approved templates with the order number as their sole body parameter. Repeating the action leaves a single notification. Buyers can also check their order status from the order page.

## Keyboard navigation

Press Tab on the storefront to reveal **Lewati ke konten utama**. Press Enter to focus the main content. This works with JavaScript disabled.

## Sign in to Narita

Open **Masuk** at `/masuk`. To create a customer account with email, select **Daftar**, enter your name, email, Indonesian WhatsApp number and a password of at least 8 characters, then choose **Daftar dengan email**. The registration heading appears beside the form at widths of 44rem and above, and above the fields on smaller screens. Empty registration fields show examples that disappear as you type. For the WhatsApp number, you can enter `81234567890`, `081234567890` or `+6281234567890`. Narita saves the number with one `+62` prefix and requires 11–15 digits including the country code. If the form returns a validation error, the WhatsApp number stays in the field so you can correct it.

The WhatsApp number is an unverified registration contact. Shared numbers are allowed. Sign in with **Masuk dengan email** and the same email and password. For legacy account recovery, follow **Pulihkan akun lama**. Checkout asks for the order’s WhatsApp contact as before. Narita does not verify mailboxes or send email reset links.

Select **Lanjutkan dengan Google** on the main Narita address to sign in or create a customer account. Starting again in the same browser replaces its previous sign-in link once the new flow is saved. Other browsers keep their own pending sign-ins. Each callback can be used once. After Google verifies your first customer sign-in, enter your name on **Lengkapi pendaftaran Google** and select **Buat akun Narita**. Narita then creates the account and returns you to the original destination, including your cart. Returning customers use the same account. If the verified email already has a Narita password account, sign in first and choose **Hubungkan akun Google** from **Akun**. A canceled or invalid callback returns to **Masuk** with the checkout destination. On alternate addresses such as GTA’s `:8443` link, follow **buka halaman masuk utama Narita**. Email remains available on both addresses and when Google is unavailable. See the [Google sign-in setup](ops/README.md#google-sign-in-activation).

To add a sign-in method to an existing Narita account, open **Akun** in a browser where you are still signed in. Select **Tambahkan email dan kata sandi** or **Hubungkan akun Google** and finish the form. You can add the other method from the same page later. This keeps your account number, role, orders, Bon, delivery eligibility and existing sessions. If you need to recover a legacy account, select **Pulihkan akun lama**, choose your sign-in method and show Narita the reference from your browser. After Narita verifies ownership and approves the request, sign in with the method you chose. Recovery references expire after 24 hours. Adding or recovering a sign-in with email requires a password of at least 15 characters.

If you already have an account without a name, sign in and open **Akun**. Enter your name and choose **Simpan nama**. Your account number, orders and Bon history stay with the same account. The owner sees your registered name and account number in **Siapkan pesanan** and **Kelola bon pelanggan**. Until you add a name, the account number identifies your records.

**Akun → Keluar** ends this browser’s session and returns to the homepage. The owner can use the Narita account number shown on **Akun**, or the customer's existing legacy number, for Bon and delivery lookups. The order’s saved WhatsApp contact is available for fulfillment messages. See the [sign-in setup and recovery guide](ops/README.md#account-sign-in).

### Akses pemilik dan staf

Buka **Masuk** di alamat utama Narita lalu pilih **Lanjutkan dengan Google**. Saat operator menetapkan `NARITA_ADMIN_EMAIL`, hanya akun Google dengan alamat yang telah diverifikasi oleh Google itu yang dapat membuka alat toko dan **Menu → Owner access**. Semua akun lain dapat masuk sebagai pelanggan dan tetap memiliki nomor akun dan catatan belanja mereka. Undangan staf dan pemberian izin staf tidak tersedia dalam mode ini.

Jika `NARITA_ADMIN_EMAIL` kosong, pemilik yang sudah dikonfigurasi menggunakan tombol yang sama. Buka **Menu → Owner access** untuk melihat pengaturan pemilik dan grant staf yang tersimpan. Grant staf tidak memberikan akses ke alat toko. **Cabut akses** mengakhiri sesi staf.

Dalam sepuluh menit setelah masuk dengan Google, pemilik dapat membuat atau mengganti **Kata sandi pemilik** dengan panjang minimal 15 karakter. Kata sandi tersimpan pada akun pemilik yang sudah terverifikasi, dan penyimpanannya mengakhiri sesi pemilik lain. Jika alamat sudah memiliki akun kata sandi lain, gunakan [panduan pemulihan akses](ops/README.md#managed-owner-and-staff-access).

Jalankan `go test ./internal/httpserver -run 'Test(ExclusiveAdmin|OwnerAccess|StaffAccess)'` untuk mencoba kedua pengaturan dengan SQLite sementara dan token Google bertanda tangan dari penyedia uji.

## Existing orders and stock

Signed-in customers can revisit existing orders from **Pesanan saya**. Pending orders show their existing deadline in WIB. An unpaid hold releases its stock when the deadline passes, including after a server restart.

### Existing Moro deliveries

Existing Moro delivery orders keep their recorded address, fulfillment method, shipping fee and total. A still-valid quote link for an order that was already created opens that order for its buyer. Follow the original shipping details when preparing or dispatching those orders. The verified owner can read the current policy under **Menu → Moro delivery policy** at `/admin/delivery`.

### Online stock

Sign in as the verified owner and choose **Menu → Online stock**. Enter the unreserved whole kilograms available for new online orders. Edit any of the four quantities, then choose **Save** below the fields or press Enter from a quantity field. The page confirms the save, and the form works with JavaScript disabled. All edited amounts are saved together, while quantities you left untouched keep their latest values. If another save or an order reservation changes one of the quantities you edited, the submission saves nothing and shows the latest amounts. Review those amounts and re-enter your edits before saving again. If the form flags an invalid quantity, correct the marked field and resubmit. Reopen the page before using a form left open from an older release.

### Bon pickup and installments

New online and counter Bon requests are closed by default, including submissions from previously opened forms. The owner can still approve or cancel existing requests and complete handovers, and customers can repay existing balances. To reopen both intake paths, set `NARITA_BON_REQUESTS_ENABLED=true` and restart the server.

Sign in and open **Akun → Bon saya** to see existing pickups, limits, installment history and outstanding rupiah. The owner’s **DOKU payments** and **Store Bon list** links wrap onto separate rows when space is tight. The owner uses **Menu → Customer Bon** to find an account by Narita account number or legacy WhatsApp number and manage existing pickups.

When new requests are enabled, find the customer and enter whole kilograms for each variant under **In-store pickup**. Leave unselected variants at zero, then choose **Record pickup request** to open the saved Bon. Warna Warni Bulat uses the same Rp 80.000 per kg counter price as the existing variants. For example, 2 kg of Bulat and 1 kg of Panjang total Rp 240.000. An all-zero submission is rejected before any pickup is saved.

When new requests are enabled, a signed-in customer with a standing limit or one-time allowance can select **Ajukan Bon untuk diambil di toko** from **Keranjang**, review the quantities at Rp 80.000 per kg and submit the request. Both online and in-store requests show **Menunggu izin pemilik**, even within an existing limit or allowance. A pending request holds no stock and creates no receivable.

The owner opens the individual request from **Customer Bon** and selects **Approve this pickup only** or **Change limit and approve**. Approval reserves available online stock for online requests. If stock is short, the request stays pending so the owner can try again after replenishment. Approved in-store requests use the store allocation. Staff can record handover after approval. Existing reservations, completed pickups and payment history remain available.

At handover, enter the amount already received, including zero, and confirm. For example, 30 kg at Rp80,000/kg creates Rp2,400,000 due at unpaid handover. Recording a Rp1,000,000 payment leaves Rp1,400,000. Subsequent payments of Rp400,000 and Rp1,000,000 settle it. The full 30 kg stays against the limit until settlement. Only the owner can grant extra kilograms earlier.

The owner records cash and verified direct bank transfers on the pickup. When DOKU Sandbox is ready, the customer opens the pickup from **Bon saya**, enters the agreed amount and selects **Bayar lewat DOKU Sandbox**. Select **Periksa pembayaran DOKU** to check a pending payment. A verified installment appears once in the receipt history and reduces the outstanding balance.

### Paid order with unavailable stock

When an expired DOKU reservation can no longer be filled, open **Lihat pilihan penyelesaian** on the paid order. The owner can offer a date from the order's entry in the staff queue. The customer can accept that date or request the entire payment back, including delivery. Once the customer accepts, the owner selects **Allocate replacement stock**. When stock covers every line, the order moves to the packing queue and repeating the action leaves stock at the saved quantities. If any variant is short, the order still awaits replacement stock, the customer's wait choice is retained, and all stock quantities stay as they were. A refund appears as completed after DOKU confirms the full amount.

## Account and admin navigation

The customer account and receipt pages use the storefront header. Select **Produk** to return to the showcase. The owner tools use the Admin Console header. Select **Narita** to return to the console.

Open **Pesanan saya** to read payment status and totals, or **Bon saya** for pickup balances and receipts. The owner opens stock, orders and the Moro policy through the Admin Console menu. Each staff order groups its items, fulfillment status and available action together. Errors appear beside the relevant form. Ordinary links and form submissions work with JavaScript disabled.

### Historical payments

Existing order and refund statuses are available in the order records. Bon balances include all recorded receipts. **Accounting evidence** and **Jurnal** retain existing evidence and posted amounts. Contact the shop about an unresolved payment on an older order or Bon. An upgrade carries forward unresolved payment holds to prevent duplicate collection. Fresh installations need only the settings for their active payment method.

## DOKU Sandbox checkout

Use synthetic accounts and stock to pay a prepaid order or a Bon installment through hosted Checkout and the DOKU simulator. The owner uses **Recheck with DOKU** to confirm the signed payment. The shopper’s return page shows pending until that check confirms it. Repeating the check keeps the same receipt, stock and remaining Bon balance. The [GTA setup](ops/README.md#activate-doku-sandbox-on-gta) documents the pinned installation.

Use the [private DOKU Sandbox setup](ops/README.md#doku-sandbox-preview) with a disposable SQLite database. In an entirely private loopback preview, complete the simulated DOKU VA payment and have the owner recheck its signed status.

Signed notifications and explicit status checks save the reconciliation result and its event record in one SQLite transaction. If the event record cannot be saved, the related stock, order, payment, Bon and refund changes roll back. An identical notification applies once. If a full refund was previously unconfirmed, the same notification can confirm it after the order becomes eligible. When the same source reuses a request ID with changed content, Buku records the conflict against the original invoice for review and leaves both orders as they were.

1. As a customer, choose **Bayar dengan DOKU Sandbox** on a prepaid order. Checkout uses the saved product and delivery total. For a collected Bon, enter the agreed installment under **Bon saya**. A pending link reserves that installment amount against the Bon. The return page shows the saved status. Verified DOKU evidence applies the payment once. Cash and direct transfers remain available on Bon for the amount outside an active installment.
2. As the verified owner, open **Store orders**, the relevant Bon, or **Financial ledger → DOKU Sandbox**. Find pending payments, unmatched references and amount mismatches. Use **Recheck with DOKU** for a saved reference or submit a redacted evidence location for the owner. The payment and Bon views show the invoice, method, amount, verification status and WIB time. Bon also shows the remaining balance. A late payment releases the original hold and uses available stock if possible. Otherwise, choose replacement stock or request a full refund from the order resolution page.
3. As a verified owner, open **Financial ledger → DOKU Sandbox**. Import the [normalized settlement detail](ops/README.md#doku-settlement-evidence) and record the separately sourced credit from the bank statement. Buku checks at startup and every minute. Exact matches appear in **Reconciliation history** with their fee and payout journals. **Dalam proses** identifies missing activity, fees or credit. **Perlu ditinjau** shows conflicting references, differences and journal exceptions. Open a payout to trace its evidence and amounts. To correct a bank transcription before posting, use **Koreksi bukti kredit bank** and record why. Use **Journal and balances** to reverse a posted journal. A reversal stays visible for owner review. Payment and refund activity journals still follow the existing owner posting flow.

The worked example first posts the Rp 300,000 Bon receivable as an owner-reviewed balanced journal. The Rp 100,000 installment leaves Rp 200,000 in both the Bon subledger and GL receivables. A separate Rp 80,000 prepaid order makes the fixture payout Rp 180,000 gross. A documented Rp 3,000 fee leaves Rp 177,000 expected. A next-day simulated bank credit of Rp 177,000 leaves zero variance. The opening journal, two receipts, fee and payout make five balanced journals. Callback, settlement, bank evidence and journal replays preserve the counts and balances. Sales total Rp 380,000 across the original Bon sale and the separate prepaid sale. Settlement and bank evidence in this example are synthetic.

## Financial ledger

Masuk sebagai pemilik terverifikasi, lalu buka **Menu → Financial ledger**. Pilih laporan serta tanggal awal dan akhir. Keduanya termasuk dalam periode WIB. Buka baris untuk melihat sumber dan selisihnya. Tautan, filter dan formulir berfungsi dengan papan ketik dan tanpa JavaScript.

- **Bon receivables.** Saldo awal ditambah nilai barang yang diserahkan, dikurangi penerimaan tunai, transfer, dan pembayaran online yang sudah tercatat, menghasilkan saldo akhir. Pesanan yang masih menunggu atau disisihkan belum menjadi piutang. Buka akun pelanggan atau bon untuk memeriksa sisa tagihan saat ini di **Bon saya**. Selisih dengan saldo akhir dapat berasal dari transaksi sesudah tanggal akhir. Untuk bon lama, bukti pembayaran saat serah terima dapat menetapkan tanggalnya. Jika bukti hanya menetapkan rentang, angka yang bergantung pada posisi serah terima dalam rentang itu ditandai **Belum diketahui**.
- **Cash close.** Catat modal awal dan hitung fisik penutupan satu kali per hari untuk laci toko. Penerimaan tunai bon masuk otomatis. Catat penjualan tunai lain, tambahan, pengeluaran dan setoran dari laci dengan referensi bukti unik. Saldo menurut catatan adalah modal ditambah penerimaan dan tambahan dikurangi pengeluaran dan setoran. Periksa selisih terhadap uang fisik. Transfer bon langsung ke bank tidak masuk laci. Masukkan kredit IDR yang sudah diperiksa dari mutasi bank, termasuk referensi unik dan sumbernya. Gunakan referensi transfer bon atau setoran yang ditampilkan di laporan sebagai pasangan jika dokumen mendukung tautan tersebut. Cocokkan tanggal dan nominal. Kredit dapat muncul pada hari berikutnya. Bukti yang belum berpasangan dapat ditautkan kemudian. Satu kredit berpasangan dengan satu transfer atau setoran.
- **Production cost (HPP).** Catat kode batch, produk, tanggal produksi, biaya aktual bahan baku, minyak, kemasan, tenaga kerja dan biaya lain yang langsung terkait, serta berat hasil layak jual dalam gram. Simpan bukti penjualan dengan kode batch, tanggal, berat dan omzet produk aktual setelah potongan. HPP per kg adalah biaya produksi dibagi berat layak jual. Harga jual aktual per kg adalah omzet dibagi berat terjual. Laba kotor mengurangi omzet dengan bagian biaya produksi untuk berat yang terjual. Margin kotor membagi laba itu dengan omzet. Laporan memilih batch menurut tanggal produksinya dan menghitung penjualan yang sudah dicatat sampai tanggal akhir. Harga dan margin menunggu bukti penjualan. Margin persentase tidak terdefinisi jika omzet nol.

**Record evidence** menyediakan formulir satu entri per dokumen atau baris sumber. Gunakan ID asli dan periksa isian sebelum menyimpan. Isian wajib yang kosong ditolak, begitu juga tanggal mendatang, penjualan yang melebihi hasil layak jual, dan referensi yang sudah dipakai. Pengiriman ulang mempertahankan catatan pertama. Kredit bank yang belum punya pasangan dapat ditautkan satu kali dari bukti yang diperiksa. Formulir lain tidak menimpa catatan tersimpan.

## Akuntansi dan tinjauan pajak Narita

Alur internal ini memakai rupiah bulat dan tanggal WIB untuk satu entitas Kerupuk Atom Narita. Buku keuangan operasional tetap menjadi sumber bukti. Pembukuan ini masih parsial hingga saldo awal, seluruh transaksi, rekonsiliasi dan standar pelaporan dikonfirmasi.

1. **Pemilik terverifikasi** membuka **Menu → Financial ledger → Accounting evidence**. Isi tanggal, referensi dokumen atau nomor baris yang unik, lokasi arsip dan nominal tertera. Simpan berkas asli di arsip toko. Gunakan penunjuk internal tanpa kredensial atau data pajak pribadi. Untuk sumber Buku, masukkan referensi mutasi tunai, penjualan batch atau nomor bon dengan tanggal serah terima yang terbukti. Narita mencocokkan tanggal dan nominal antara pengajuan dan laporan sumber. Bank, HPP biaya, serta dokumen lain dapat dirujuk lewat lokasi arsip. Ajukan transaksi yang sama satu kali meskipun muncul di beberapa saluran.
2. **Pemilik terverifikasi** membuka **Menu → Financial ledger** atau melanjutkan dari Buku. Di **Accounting evidence**, periksa berkas asli, tanggal pengakuan dan kemungkinan duplikat lintas sumber. Catat jurnal sampai empat baris dengan debit sama dengan kredit. Jelaskan selisih antara total jurnal dan nominal dokumen pada catatan pemeriksaan. Kembalikan bukti yang perlu diperbaiki dengan alasan. Pengaju dapat mengirim pengganti dengan referensi baru dan nomor pengajuan yang dikembalikan. Referensi lama tetap ada dalam riwayat.
3. Buka **Journal and balances** untuk melihat saldo awal berdasarkan jurnal sebelum rentang, mutasi dalam rentang dan saldo akhir. D/K menunjukkan sisi saldo. Jurnal dan pembalik sama-sama masuk ke saldo pada tanggal masing-masing. Untuk koreksi, buat satu jurnal pembalik bertanggal pada atau setelah jurnal asal dan catat alasan. Setelah itu bukti dapat diperiksa ulang dan, jika perlu, dijurnal kembali pada atau setelah tanggal pembalik. Entri lama dan pembalik tetap tersimpan.
4. Buka **Tax review** dan pilih masa transaksi. Narita menampilkan jurnal sesuai tanggal jurnal atau tanggal omzet pada telaah terbaru. Catat klasifikasi dan dasar telaah. Untuk omzet usaha, isi tanggal omzet dan nominal bruto sebelum potongan dari dokumen. Narita menyimpan riwayat telaah dan merangkum hanya omzet yang sudah ditelaah dengan tanggal omzet dalam periode. Jumlah ini bisa mencakup omzet nol yang terdokumentasi. Bukti belum dijurnal, pengembalian, klasifikasi tertunda, dan jurnal terkait pembalikan tampil terpisah. Pembalikan mengeluarkan telaah jurnal asal dari ringkasan saat ini. Tinjau pengaruhnya pada kedua masa berdasarkan bukti. Ringkasan bisa berubah ketika bukti ditelaah ulang dan berbeda dari omzet fiskal lengkap.
5. Dengan sesi pemilik terverifikasi, buka **Tinjauan pajak → Profil pajak Narita → Atur profil pajak**. Isi tanggal mulai berlaku (WIB), lalu pilih bentuk hukum, standar pelaporan, tahun pajak, rezim PPh dan status PKP yang sudah diketahui. Pilih **Belum diketahui** untuk jawaban yang belum ada dan kosongkan tanggal opsional yang belum diketahui. Tanggal terdaftar, penerapan standar, efektif PPh dan efektif status PKP harus pada atau sebelum tanggal mulai profil. Isi pilihan terkait sebelum memasukkan tanggal standar, PPh atau PKP. Pilih **Simpan profil pajak**.
6. Gunakan filter tanggal untuk melihat profil yang berlaku pada setiap bagian periode. Bagian sebelum catatan pertama tampil sebagai belum diketahui. Formulir berikutnya memakai profil terakhir. Untuk perubahan, masukkan tanggal yang lebih baru hingga hari ini. Gunakan kembali tanggal profil terakhir untuk koreksi dan buka **Riwayat koreksi tanggal ini** untuk melihat catatan sebelumnya. Muat ulang formulir jika pemilik lain telah menyimpan terlebih dahulu. Catatan profil menjadi konteks telaah. Kelayakan rezim, kewajiban pajak, bukti transaksi dan hasil simulasi tetap perlu ditinjau secara terpisah.

### PPh Final UMKM bulanan

**Tax review** menampilkan Kerupuk Atom Narita sebagai UMKM keluarga. Bentuk wajib pajak dan status PKP mengikuti fakta yang disimpan pemilik. Profil PKP dan standar pelaporan dapat tetap belum diketahui untuk penghitungan PPh Final.

1. Buka **PPh Final UMKM bulanan**, pilih bulan WIB yang sudah selesai, lalu pilih **Buka masa pajak**. Pastikan profil mencakup seluruh bulan dengan bentuk hukum, tanggal terdaftar, tahun pajak kalender, rezim PPh Final atas omzet tertentu dan tanggal efektifnya. Simpan profil sesuai tanggal berlakunya.
2. Selesaikan pengajuan, pembalikan dan klasifikasi yang ditautkan dari **Bukti yang belum tuntas**. Kelompokkan hanya omzet usaha yang memenuhi syarat ke dasar PPh Final. Gunakan tanggal dan bruto sebelum potongan dari bukti sesuai metode fiskal (stelsel kas atau akrual yang berlaku). Cocokkan seluruh saluran, cabang dan bukti di luar Buku. Satu transaksi hanya dihitung satu kali.
3. Buka **Rekonsiliasi dan simpan telaah masa**. Catat hasil telaah kelayakan untuk seluruh bulan dan penunjuk arsipnya. Periksa status wajib pajak dalam negeri, riwayat fasilitas, pilihan ketentuan umum yang pernah disampaikan, ambang periode sebelumnya, dan pengecualian yang berlaku. Isi **total uji batas tahun lalu** untuk seluruh lingkup yang diwajibkan. Masukkan omzet usaha yang memenuhi syarat di luar Buku, masing-masing untuk Januari sampai sebelum bulan pilihan dan untuk bulan pilihan. Jika aturan meminta agregat yang lebih luas, tambahkan omzet yang hanya dipakai untuk uji batas hingga akhir bulan itu. Konfirmasikan seluruh sumber sudah direkonsiliasi dan isi rujukannya. Isian kosong berarti belum diketahui. Masukkan angka 0 hanya jika ada dasar terdokumentasi untuk nihil.
4. Pilih **Simpan telaah PPh Final UMKM**. Buku menampilkan dasar bulan dan PPh bruto 0,5% jika profil, kelayakan dan bukti lengkap. Untuk orang pribadi yang layak, contoh uji Rp490 juta dari Buku dan Rp5 juta di luar Buku sebelum bulan pilihan menyisakan Rp5 juta dari fasilitas Rp500 juta. Bulan ini Rp20 juta bruto dari Buku dan Rp5 juta dari luar Buku menghasilkan dasar Rp20 juta dan PPh bruto Rp100.000. Perseroan perorangan, koperasi, dan badan lain yang memenuhi syarat tidak mendapat fasilitas Rp500 juta.
5. Untuk melihat sisa, rekonsiliasi bukti potong/pungut dan setor sendiri untuk masa yang sama, tanpa menghitung bukti yang sama dua kali. Isi kedua angka dan rujukan, termasuk bila nihil. Dalam contoh, dipotong Rp30.000 dan disetor sendiri Rp40.000 menghasilkan sisa Rp30.000. Selisih lebih bayar atau pembulatan memerlukan rekonsiliasi. Hasil bruto tetap terlihat bila penyelesaian belum diketahui. [JDIH · PP 55/2022 Pasal 60–62](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=57) [JDIH · PMK 164/2023 Pasal 6–9](https://jdih.kemenkeu.go.id/api/download/a99b8e80-9694-46ab-8de1-63c2484aa636/2023pmkeuangan164.pdf#page=8)

Catatan masa menyimpan riwayat pemilik dan rujukan. Perubahan profil yang berlaku pada bulan itu, klasifikasi, pembalikan, bukti tambahan, atau perubahan telaah bulan sebelumnya pada tahun yang sama memerlukan rekonsiliasi ulang. Buka masa terdahulu sebelum memperbarui bulan berikutnya bila omzet luar Buku yang kumulatif dikoreksi. Penghitungan memakai data terakhir yang masih sesuai dengan bukti.

- **PP 55/2022.** Untuk masa sebelum perubahan, Pasal 56–59 dan 69 mengatur usaha yang memenuhi syarat, pengecualian, total omzet usaha semua cabang tahun sebelumnya, penggabungan keluarga bila berlaku, dan masa maksimal 7 tahun untuk OP, 4 tahun untuk bentuk badan yang disebutkan dalam Pasal 59 ayat (1) huruf b, atau 3 tahun untuk PT. Periksa tahun mulai yang berlaku menurut Pasal 59 dan peralihan dari PP 23/2018 menurut Pasal 69. Pasal 60 memakai nilai sebelum potongan untuk dasar bulanan. Pasal 61 mempertahankan final hingga akhir tahun ketika wajib pajak yang memenuhi syarat melampaui batas pada tahun berjalan. Tepat Rp4,8 miliar masih dalam batas. [JDIH · PP 55/2022 Pasal 56–63](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=54) [JDIH · Pasal 69](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=62)
- **PP 20/2026 mulai 22 April 2026.** Pasal I angka 3–6 mengubah Pasal 56–58 dan menghapus Pasal 59. Rezim reguler mencakup OP dan perseroan perorangan yang memenuhi syarat tanpa batas tahun fasilitas, serta koperasi hingga empat tahun sejak tahun terdaftar. Pasal 57 ayat (2) mengecualikan pilihan tarif umum, perseroan perorangan yang memberikan jasa terkait keahlian khusus pendirinya, fasilitas badan yang disebut dalam pasal, bentuk usaha tetap, agregat terkait di atas ambang dan koperasi yang melewati jangka waktu. Uji batas memakai total usaha dan pekerjaan bebas tahun lalu sebelum potongan, termasuk final, nonfinal dan luar negeri, dengan agregasi keluarga serta perseroan perorangan terkait bila berlaku. Pisahkan lingkup uji batas dari omzet usaha yang masuk dasar PPh Final. [JDIH · PP 20/2026 Pasal I angka 3–6](https://jdih.kemenkeu.go.id/api/download/d057ff82-50e7-4127-b66b-f704a36f071d/2026pp020.pdf#page=3) [DJP · FAQ PP 20/2026, bagian 3–6](https://pajak.go.id/id/edukasi-pajak/sumber-belajar-pajak/faq-pp-nomor-20-tahun-2026-penyesuaian-pengaturan-di-bidang-pajak-penghasilan-20261020)
- **Peralihan.** Buku mendukung Pasal II angka 1 huruf a (OP yang masa lamanya berakhir 2024 atau 2025, dan perseroan perorangan yang masa lamanya berakhir 2025), huruf b (koperasi lama yang memenuhi ketentuan 2025–2029), dan huruf e untuk CV, firma dan PT lama selama sisa masa yang sudah ada. Pada April, untuk jalur reguler masukkan agregat yang mencakup dasar kedua aturan dan dokumentasikan kelayakan sebelum dan sejak 22 April. Peralihan huruf f (pengecualian pendiri profesional atau agregat kelompok di 2026), BUMDes/BUMDesma, perubahan wajib pajak atau rezim dalam tahun berjalan, bagian bulan registrasi, serta tahun pajak nonkalender perlu telaah manual. Kelayakan mencakup riwayat sebelumnya, termasuk ketika total kembali turun setelah wajib pajak kehilangan hak. [JDIH · PP 20/2026 Pasal II dan penjelasan](https://jdih.kemenkeu.go.id/api/download/d057ff82-50e7-4127-b66b-f704a36f071d/2026pp020.pdf#page=8) [DJP · FAQ PP 20/2026, bagian 6](https://pajak.go.id/id/edukasi-pajak/sumber-belajar-pajak/faq-pp-nomor-20-tahun-2026-penyesuaian-pengaturan-di-bidang-pajak-penghasilan-20261020)

### Ruang lingkup aturan

- **Pelaporan keuangan.** Bagan kerja dan saldo debit/kredit bersifat internal. IAI menjelaskan ruang lingkup dan basis biaya historis SAK EMKM, efektif 1 Januari 2018. SAK Entitas Privat berlaku efektif 1 Januari 2025 dan merujuk kriteria pengakuan di Bab 2. Pemilik masih perlu menetapkan standar, tanggal penerapan, kebijakan pengakuan, saldo awal, serta kelengkapan persediaan, aset, utang, piutang, pendapatan dan biaya. Buku ini belum menghasilkan laporan SAK atau menutup periode. [IAI · SAK EMKM](https://web.iaiglobal.or.id/SAK-IAI/Tentang%20SAK%20EMKM) [IAI · SAK Entitas Privat](https://web.iaiglobal.or.id/SAK-IAI/Tentang%20SAK%20Entitas%20Privat%20%28EP%29)
- **Pembukuan pajak.** UU KUP Pasal 28 ayat (7) mencakup harta, kewajiban, modal, penghasilan, biaya, penjualan dan pembelian. Ayat (11) mengatur penyimpanan buku serta dokumen dasarnya selama 10 tahun di Indonesia. Rujukan arsip dalam aplikasi perlu disertai penyimpanan dokumen asli serta kebijakan arsip dan cadangan yang sesuai. [JDIH · UU KUP Pasal 28](https://www.jdih.kemenkeu.go.id/api/download/FullText/2007/28TAHUN2007UU.htm)
- **Simulasi terpisah.** Masukkan angka fiktif untuk orang pribadi dengan tahun pajak kalender yang sudah diasumsikan memenuhi syarat. Simulasi Januari 2023 hingga Desember 2026 menggunakan kenaikan omzet kumulatif di atas Rp500 juta sebagai dasar bulan itu. Contoh dengan omzet Rp490 juta sebelum bulan berjalan dan Rp30 juta bulan ini menghasilkan dasar Rp20 juta dan ilustrasi Rp100.000 sebelum pembulatan setor. Omzet tahun sebelumnya di atas Rp4,8 miliar memblokir hasil. Omzet berjalan di atas ambang memunculkan catatan Pasal 61. Kalkulator tidak memeriksa kelayakan, peralihan, pajak dipotong, pembulatan pembayaran atau menggunakan catatan Narita. Hasil simulasi tidak disimpan dan tidak menyatakan jumlah pajak terutang. [JDIH · PP 55/2022 Pasal 60–62](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=57)
- **Cakupan yang tertunda.** PPh umum, kewajiban pemotong atau pemungut, PPN/PPnBM, kredit dan restitusi memerlukan penetapan tersendiri. PMK 164/2023 Pasal 17–20 mengatur pengukuhan PKP secara terpisah dan PMK 131/2024 Pasal 2–5 mengatur perlakuan PPN sesuai jenis penyerahan. Seluruh input pajak tersimpan sebagai telaah internal. Buku tidak mengubah registrasi atau pilihan rezim, mengirim laporan, melakukan pembayaran, atau menambahkan pajak ke checkout. [JDIH · PMK 164/2023](https://jdih.kemenkeu.go.id/dok/pmk-164-tahun-2023) [JDIH · PMK 131/2024](https://jdih.kemenkeu.go.id/dok/pmk-131-tahun-2024)

### Rekap SPT Tahunan UMKM

Di **Buku → Tinjauan pajak**, pemilik melihat rekap tahun kalender berjalan. Pilih tahun sebelumnya untuk menyiapkan SPT. Buka bulan untuk memeriksa omzet bruto sebelum diskon, profil wajib pajak, omzet luar Buku, bukti potong dan setoran. Buku menerapkan tarif final 0,5% pada dasar pengenaan bulan tersebut, termasuk fasilitas kumulatif Rp500 juta untuk orang pribadi yang memenuhi syarat. Rekap menjumlahkan hasil bulanan secara otomatis. Sisa setor hanya mencakup bulan yang bukti pelunasannya sudah direkonsiliasi. Bulan yang datanya kurang atau berubah ditandai untuk ditelaah. Gunakan rekap untuk bagian PPh Final dalam SPT dan laporkan melalui DJP.

When a cart line exceeds online stock and the shop has configured its public Indonesian preorder contact, **Tanya … kg via WhatsApp** opens an editable draft with the product, requested kilograms and available kilograms. The customer chooses whether to send it.

On **Pesan**, the most recent order for the signed-in account or this guest browser appears under **Pesanan terakhir**. **Lanjutkan pembayaran** rechecks the original order. **Pesan lagi** copies its kilograms at current prices. With an occupied cart, choose **Gabungkan** or **Ganti isi keranjang**. Each quantity edit saves the draft. Reopen **Pesan → Lihat keranjang** to continue. A stock shortage keeps the requested amount visible until you accept the available amount or reduce the quantity. Opening a draft creates no order or stock hold.

A guest draft uses the existing 30-day browser cookie. On Pesan after signing in, **Tambahkan ke akun** moves the guest items once. **Lewati** preserves them for the guest after sign-out. A completed reservation clears the matching draft.

## Local Kartu bookkeeping walkthrough

From the repository root, start the synthetic HTTPS storefront and the resizable toolbar in separate terminals. Use the trusted local certificate from the [preview setup](#local-preview-toolbar). Choose two free ports if these are in use, and give the toolbar the same storefront port.

```sh
go run ./ops/kartu-demo -port 18916 -cert .preview-mac/cert.pem -key .preview-mac/key.pem
```

```sh
go run ./ops/preview-width -site-port 18916 -port 18926 -tls-cert .preview-mac/cert.pem -tls-key .preview-mac/key.pem
```

Open [the demo in the toolbar](https://127.0.0.1:18926/pratinjau). Each launch creates a fresh temporary database with 1,000,000 kg for each of the four variants. The loopback demo signs you into that database as a synthetic owner. Stop the processes with Ctrl-C.

1. **Cash close.** Expand **8 December 2026** under **Kas per hari (WIB)**. Opening cash of Rp 200,000 plus the Rp 320,000 sale minus the Rp 80,000 oil payment gives Rp 440,000. Count sheet `DEMO-KAS-01` records Rp 435,000, leaving the drawer Rp 5,000 short. Expand both movements under **Bukti uang tunai**. To investigate a real difference, recount by denomination, compare the opening handover with the float, then match the cash collected after change and the oil payment to their receipts. The demo includes one count and no evidence explaining the difference. Leave it open until evidence supports a correction.
2. **Bukti akuntansi → Jurnal dan saldo.** Filter to 8 December 2026. Follow receipt `DEMO-OIL-01` to journal #1. The oil purchase debits Persediaan minyak and credits Kas by Rp 80,000 each. The journal records the same cash movement once.
3. **Production cost (HPP).** Filter to the same date and expand `DEMO-BATCH-01`. The batch consumed Rp 40,000 of the oil plus Rp 200,000 of ingredients, Rp 20,000 of packaging and Rp 60,000 of labour. Its 8 kg of saleable output cost Rp 320,000 in total, or Rp 40,000/kg.

4. **Record oil issued to a completed batch.** The demo already includes the posting for `DEMO-BATCH-01-OIL`. For a new batch, open **Bukti akuntansi → Ajukan bukti**. Use **Dokumen di arsip**, a unique issue reference, the production card location, the date, and the cost of oil consumed. As owner, expand the submitted document and choose **Catat jurnal**. Debit **Persediaan barang jadi** and credit **Persediaan minyak** for that amount, naming the batch and purchase receipt in the review note. Recording an HPP batch alone does not post this entry.
5. **Check the remaining oil.** In **Jurnal dan saldo → Saldo per akun**, expand **Persediaan minyak**. The demo shows an Rp 80,000 purchase debit, an Rp 40,000 issue credit, and an Rp 40,000 closing debit balance. **Persediaan barang jadi** shows the Rp 40,000 oil component transferred to finished goods. Existing purchases booked to the general **Persediaan** account keep their original classification. If supporting evidence identifies an oil purchase there, use a separate documented transfer from **Persediaan** into **Persediaan minyak** before recording usage.

When rolling back after posting to these inventory accounts, keep an up-to-date copy of the database and use a version that recognizes the accounts for ledger reporting. Earlier versions omit the new account balances from their reports.

## Public search indexing

Private previews default to a disallow-all `/robots.txt` and send `X-Robots-Tag: noindex`. For an approved public launch, set `NARITA_SEARCH_INDEXING=true` and `NARITA_PUBLIC_URL` to the public HTTPS origin with DOKU Sandbox disabled. Restart the server and open `/robots.txt` to find the text sitemap. It lists Beranda, each product variant, Pesan, Blog and every published article. Each has an absolute canonical HTTP Link header pointing to its clean URL. Cart, checkout, account and staff pages send noindex. Search engines determine when to crawl and index the site.
