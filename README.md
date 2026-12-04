# Kerupuk Atom Narita

Open the storefront (`/`) and select **Produk** to see Bulat, Panjang and Warna Warni Panjang. At viewport widths up to 720 CSS px, the gallery shows three compact thumbnails in one row with captions that wrap. Wider layouts use the full-width gallery grid. Indonesian is the default. Choose **EN** for the English showcase at `/?lang=en` or **ID** to return to Indonesian. The switch uses ordinary links and works with the keyboard and with JavaScript disabled. Blog articles, account pages and staff tools use their existing language.

Find the full Moro Timur address in the footer, and in the hero at widths of 700 px or more. **Buka Google Maps** opens the shop location. Select **QP35+5VX Moro** to copy the location code. If clipboard access is denied, the code is selected for manual copying. With JavaScript disabled, the code is visible as text and the map link still works. The Halal certification number **21410025678310823** is available as text in both languages. [Emblem source on Wikimedia Commons](https://commons.wikimedia.org/wiki/File:Halal_Indonesia.svg)

Online ordering has closed. The storefront showcases products and directs visitors to the shop in Moro. Former `/pesan` links return to the showcase and `GET /checkout` serves the showcase with HTTP 200 for bookmarked URLs and the deployment health probe. Stale quote, reservation and online Bon creation requests return HTTP 410. Use **Masuk** or **Sign in** to reach existing **Pesanan saya** and **Bon saya** records. Staff can continue their work from **Akun**.

The showcase and Blog serve WebP images. The showcase hero uses responsive image candidates and reserves space for photos while they load. Previous `/static/*.jpg` photo URLs still serve the WebP originals.

## Read Blog Narita

Select **Blog** in the main navigation and open any of the six Indonesian articles without signing in. The index pairs the storefront’s gold heading with soft-gold article cards and underlined red titles. Each article uses a gold title panel and a red **Kembali ke Blog Narita** link above the cream reading area. Each has a direct URL, plain-text source citations and a captioned, project-hosted image. Links and image sources on the index and articles stay within the site.

- **Dari mana asal kerupuk atom?** at `/blog/asal-usul-kerupuk-atom`
- **Kenapa kerupuk ikan bisa renyah?** at `/blog/kenapa-kerupuk-ikan-renyah`
- **Ke mana kulit dan tulang tenggiri di Malang Rapat?** at `/blog/kulit-dan-tulang-tenggiri-malang-rapat`
- **Berapa banyak kerupuk atom yang dibuat di Natuna?** at `/blog/produksi-kerupuk-atom-natuna-2023`
- **Menyusuri usaha kerupuk atom di Piabung dan Piasan** at `/blog/usaha-rumahan-kerupuk-atom-anambas`
- **Di balik sebungkus Kerupuk Atom Emy** at `/blog/di-balik-sebungkus-kerupuk-atom-emy`

**Kembali ke Blog Narita** returns to the index, which ends after the sixth article card. Select **Produk** to return to the showcase in the language you used when you opened the Blog. An unknown article URL returns HTTP 404.

## Request a feature

Describe the behavior in a project chat, for example “Add a new product photo to the showcase.” That one request starts delivery. You can also say “Implement #42” for an existing issue. The `$feature` prefix is optional.

Codex reuses the matching issue and open PR, records or reuses the backlog review, then implements and tests the change. After local verification it opens or updates the linked PR, reviews and fixes the diff, and merges after required checks pass. It follows push CI and the GTA rollout, reporting the active revision and a safe behavior check. If rollout stalls, the report identifies what merged, what is serving and the remaining step.

Say “plan only” for a plan in chat, “backlog only” to track an idea with an issue and linked draft PR, or “check only” for a specific inspection. Use `$feature Refresh Feature` to recheck the skill’s published sources.

To keep delivery running when your laptop disconnects, submit the request to the [detached GTA launcher](ops/README.md#submit-a-detached-feature-request) and save the run directory it prints.

## Request a UI design or preview

Start a fresh Codex chat in the Narita checkout and describe the task in English or Bahasa Indonesia. Codex loads the [Narita design skill](.agents/skills/narita-design/SKILL.md) and the relevant guide from the [local design library](.agents/design-library/CATALOG.md) automatically. A question like “Kok tombol bayarnya suka geser pas dibuka di HP?” starts a read-only diagnosis.

Say “Show me two working versions of the order page” or “Coba dua tampilan halaman Pesan, langkahnya tetap sama.” You'll get two preview URLs with the same task, example data and business rules. A visual comparison keeps the steps the same. For a usability comparison, one URL uses the current interaction and the other uses an alternative. Each uses its own port and SQLite file with disposable data. Try the same task on both URLs.

Give feedback in the same chat, for example “Yang kedua, tapi tombolnya lebih jelas.” Selecting or revising an option keeps it in preview. Say “Ship the second version” or “Terapkan versi kedua lewat Feature” to start delivery. If you already asked to ship and the design was open, choosing an option continues delivery. Approve a proposed reusable preference explicitly before Codex saves it for future chats.

## Develop on the MacBook or gta

```mermaid
flowchart TD
    Mac["MacBook checkout"] <-->|push and pull| Branch["Feature branch on GitHub"]
    GTA["gta development checkout"] <-->|push and pull| Branch
    Branch -->|merge| Main["main"]
    Main -->|push CI passes| Deploy["gta builds and activates release"]
    Deploy --> App["Deployed Go app on port 8080"]
    Phone["Phone on Tailscale"] -->|private HTTPS| Serve["Tailscale Serve on gta"]
    Serve --> App
```

Use one Git repository with a development checkout on each machine. Work on a feature branch on either machine. Before switching, commit and push your work, then open the same branch and pull on the other machine. On the MacBook, use your editor's Git controls for this workflow. Keep project files in the checkout and use Go commands for local testing and preview.

From either checkout, run the visitor tests:

```sh
go test ./...
```

For a MacBook preview, start the server from the project root:

```sh
go run ./cmd/server
```

Open [the local site](http://127.0.0.1:8080). For development on `gta`, open its development checkout through your editor's SSH connection and run the preview on a separate port:

```sh
go run ./cmd/server -addr 127.0.0.1:8081
```

Each preview uses its checkout's own `notes.db`. Press Ctrl+C in the preview terminal to stop it.

## View on your phone

After Codex merges the feature PR to `main`, you can follow the deployment on gta. The configured deployment on `gta` picks up the commit after its push CI passes. Connect your phone to Tailscale and open the VM's private Tailscale Serve HTTPS URL on port 8443. Bookmark that URL. It serves the deployed app on `gta` independently of either development checkout and the MacBook's power state.

See the [gta deployment guide](ops/README.md) for the URL lookup, service status, logs, and recovery steps.

## Project layout

```mermaid
flowchart TD
    Main["cmd/server/main.go"] -->|opens and seeds| DB[("SQLite shop record")]
    Main -->|starts| Handler["Go HTTP handler"]
    Browser["Browser"] -->|GET /| Handler
    Handler -->|reads shop details| DB
    Handler -->|renders| View["home.html"]
    View -->|ordinary navigation| Page["Full page"]
    Page --> Browser
```

Start with [the visitor handler](internal/httpserver/storefront.go). It reads the shop from [SQLite](internal/sqlite/shop.go) and builds the product showcase in [the homepage template](web/templates/home.html).

```text
cmd/server/          Server entry point and flags
db/migrations/       SQLite schema, embedded by db/schema.go
internal/httpserver/ Visitor routes, responses, and integration test
internal/sqlite/     SQLite connection and store listing
web/templates/       Page and shared templates
web/static/          Stylesheets, photos and copy-location script
web/assets.go        Embeds templates and static assets in the binary
ops/                 Deployment, release activation, and rollback test scripts
ops/systemd/         App service, deployment service, and polling timer
```

## CI

Open a feature branch and pull request against `main`. The `go-ci` GitHub Actions job checks formatting, runs vet, CGO-free tests, and race-enabled tests, builds the app, and exercises release rollback.


## Paying for a reserved order

For an existing reservation, sign in, open **Pesanan saya**, and select the order. Select **Bayar dengan Xendit** during the 15-minute hold. The hosted checkout uses the saved order total including delivery. The order keeps its original stock deadline even if Xendit still shows the payment page. Returning to the order shows its current status. A verified Xendit payment changes it to **Lunas**. After expiry, a successful payment secures available stock again or shows a stock exception for the shop to resolve.

## Staff preparation list

Sign in with an owner or staff account and open `/staff/orders`. Confirmed orders appear once with the Narita account number, WhatsApp contact when available, pickup or delivery details, quantities and total. Late payments awaiting a stock decision are marked separately.

For a WhatsApp staff alert, configure the WhatsApp Business sender, `NARITA_STAFF_WHATSAPP` (recipient number in international digits), and `WHATSAPP_PAID_TEMPLATE` (approved template with one body parameter for the order number). `WHATSAPP_ORDER_LANGUAGE` defaults to `id`. The server checks pending alerts every 15 seconds. Staff can prepare orders from the website if delivery fails. An unconfirmed send is flagged for staff to check in WhatsApp before contacting the recipient again.

In the staff order list, select **Siap diambil** after packing a pickup or **Dikirim** after handing a Moro or Batam delivery to its carrier. The action saves the fulfillment status and queues one WhatsApp Business message when the order has a contact. Existing orders use their saved WhatsApp contact or the legacy account contact. Configure `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE` as approved templates with the order number as their sole body parameter. Repeating the action leaves a single notification. Customers can also open the order from **Pesanan saya** to see its status.

## Keyboard navigation

Press Tab on the storefront to reveal **Lewati ke konten utama**. Press Enter to focus the main content. This works with JavaScript disabled.

## Sign in to Narita

Open **Masuk** or **Sign in** at `/masuk`. Use your email and password or select **Masuk dengan Google** on the main Narita address. If you opened an alternate address such as GTA’s `:8443` link, follow **buka halaman masuk utama Narita** to use Google, or sign in with email on the page you already opened. If Google is unavailable, the page says so and you can still use email. For your first Narita account, select **Buat akun baru**, then register with either available method. An email password needs at least 15 characters. Email is a sign-in identifier. Narita does not verify mailboxes or send email reset links. Google authenticates its own account separately. See [Google sign-in activation](ops/README.md#google-sign-in-activation) for setup.

If you have a Narita account from WhatsApp sign-in, open **Akun** in a browser where you are still signed in. Select **Tambahkan email dan kata sandi** or **Hubungkan akun Google** and finish the form. You can add the other method from the same page later. This keeps your account number, role, orders, Bon, delivery eligibility and existing sessions. If you are signed out, select **Pulihkan akun lama**, choose your sign-in method and show Narita the reference from your browser. After Narita verifies ownership and approves the request, sign in with the method you chose. Recovery references expire after 24 hours.

**Akun → Keluar** ends this browser’s session and returns to the homepage. Staff can use the Narita account number shown on **Akun**, or the customer's existing legacy number, for Bon and delivery lookups. The order’s saved WhatsApp contact is available for fulfillment messages. See the [sign-in setup and recovery guide](ops/README.md#account-sign-in).

## Existing orders and stock

Signed-in customers can revisit existing orders from **Pesanan saya**. Pending orders show their existing deadline in WIB. An unpaid hold releases its stock when the deadline passes, including after a server restart.

### Free delivery for regular customers in Moro

A confirmed payment credits the customer's purchased kilograms once. At 10 cumulative paid kg the account earns Moro delivery eligibility. Existing orders keep their recorded fulfillment method. Refunds keep the unlocked benefit. At `/staff/delivery` the owner can enter an existing customer's Narita account number or legacy WhatsApp number to approve them earlier, or authorize specific staff accounts to do so. Revoking a staff permission preserves approvals already given.

### Online stock

After signing in to a staff or owner account, open **Akun → Kelola stok online**. Set the available whole kilograms for each variant and choose **Simpan** for that row. Enter only unreserved kilograms. The server uses these counts to service existing orders and online Bon requests. Each variant starts at zero. If another update changed that quantity, the page displays the latest value and asks you to review it before saving.

### Bon pickup and installments

Sign in and open **Akun → Bon saya** to see existing pickups, limits, installment history and outstanding rupiah. Owners and staff use `/staf/bon` to find an account by Narita account number or legacy WhatsApp number, record an in-store pickup, or open an existing online request.

The owner can set a standing kilogram limit, grant an additional one-time allowance, or approve a specific pickup. Both channels draw on the same account limit. Approved online pickups reserve available online stock until staff confirm handover or cancel after contacting the customer. In-store pickups use the store allocation. An over-limit request waits for an owner decision and reserves nothing. The owner can approve that pickup alone or set a new standing limit.

At handover, enter the amount already received, including zero, and confirm. For example, 30 kg at Rp80,000/kg creates Rp2,400,000 due at unpaid handover. Recording a Rp1,000,000 payment leaves Rp1,400,000. Subsequent payments of Rp400,000 and Rp1,000,000 settle it. The full 30 kg stays against the limit until settlement. Only the owner can grant extra kilograms earlier. Fully settled bon pickups count toward the same lifetime 10 kg threshold for free Moro delivery as confirmed prepaid orders.

Staff record cash and verified direct bank transfers on the pickup. For an online installment, the customer enters the agreed amount and pays through the same Xendit Payment Sessions configuration and webhook as existing prepaid orders. A live payment link reserves that installment amount against the outstanding balance. Use **Periksa pembayaran Xendit** to reconcile a delayed callback or an expired link with Xendit before starting a replacement. If link creation fails, try again after one minute. A successful payment appears once in the customer's receipt history.

### Paid order with unavailable stock

When an expired reservation can no longer be filled, open **Lihat pilihan penyelesaian** on the paid order. Staff can offer a date from the order's entry in the staff queue. The customer can accept that date or request the entire payment back, including delivery. Accepted orders become available for packing when staff allocate replacement stock. A refund appears as completed after Xendit confirms the full amount.

## Account and staff navigation

The account, receipt and staff pages use locally served Patrick Hand and Inter fonts. Use **Produk** in their shared header to return to the showcase.

Open **Pesanan saya** to read payment status and totals, or **Bon saya** for pickup balances and receipts. Staff use their existing account links for stock, paid orders and Moro delivery approvals. Each staff order groups its items, fulfillment status and available action together. Errors appear beside the relevant form. Ordinary links and form submissions work with JavaScript disabled.
