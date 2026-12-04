# Kerupuk Atom Narita

Open the homepage (`/`) for the Kerupuk Atom Narita packaging concept and Halal certification number. Choose variants directly below the hero. The full Moro Timur address is in the footer at every width and also appears in the hero on screens 700 px and wider. In the footer, the map to the left of the shop address opens Google Maps. Select **QP35+5VX Moro** to copy the location code. The page confirms the copy and skips the confirmation animation when reduced motion is enabled. If clipboard access is denied, the code is selected for manual copying. With JavaScript disabled, the code is visible as text and the map link still opens.

The shared header on the storefront, checkout, account and staff pages links to **Order** (`/pesan`), **Blog** (`/blog`) and **Login** (`/masuk`). After signing in, **Akun** opens your account, including **Bon saya**, **Pesanan saya**, and the staff tools available to your role. If you have selected quantities on the storefront, the header carries them to Order and Blog and keeps them available when you open Login or Akun. For example, open `/?bulat=2&lonjong=1`, then select **Blog** and **Order** to return to a 3 kg cart.

In the homepage hero, look below the pointed red Halal emblem for **No. 21410025678310823**. The number is selectable text on mobile and desktop. [Emblem source on Wikimedia Commons](https://commons.wikimedia.org/wiki/File:Halal_Indonesia.svg)

The homepage, Order and Blog load the packaging photos, product thumbnails and Halal emblem as WebP. You can still open the previous `/static/*.jpg` photo URLs from a bookmark or a shared link. They serve the same WebP bytes as the new URLs. The photos are embedded in the app, and converting them requires no catalog or order data migration.

## Read Blog Narita

Select **Blog** in the main navigation and open any of the six Indonesian articles without signing in. The index pairs the storefront’s gold heading with soft-gold article cards and underlined red titles. Each article uses a gold title panel and a red **Kembali ke Blog Narita** link above the cream reading area. Each has a direct URL, plain-text source citations and a captioned, project-hosted image. Links and image sources on the index and articles stay within the site.

- **Dari mana asal kerupuk atom?** at `/blog/asal-usul-kerupuk-atom`
- **Kenapa kerupuk ikan bisa renyah?** at `/blog/kenapa-kerupuk-ikan-renyah`
- **Ke mana kulit dan tulang tenggiri di Malang Rapat?** at `/blog/kulit-dan-tulang-tenggiri-malang-rapat`
- **Berapa banyak kerupuk atom yang dibuat di Natuna?** at `/blog/produksi-kerupuk-atom-natuna-2023`
- **Menyusuri usaha kerupuk atom di Piabung dan Piasan** at `/blog/usaha-rumahan-kerupuk-atom-anambas`
- **Di balik sebungkus Kerupuk Atom Emy** at `/blog/di-balik-sebungkus-kerupuk-atom-emy`

**Kembali ke Blog Narita** returns to the index, which ends after the sixth article card. To check that the cart travels with you, open `/?bulat=2&lonjong=1`, select **Blog**, read any article and return to the list. Then select **Order** to see the same 3 kg cart. An unknown article URL returns HTTP 404.

## Request a feature

Describe the behavior in a project chat, for example “Let shoppers change quantities in their cart before checkout.” That one request starts delivery. You can also say “Implement #42” for an existing issue. The `$feature` prefix is optional.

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
    View -->|htmx quantity link| Section["Picker and header cart"]
    Page --> Browser
    Section -->|updates quantities and weight| Browser
```

Start with [the visitor handler](internal/httpserver/server.go). It reads the shop from [SQLite](internal/sqlite/shop.go) and builds the homepage and cart review in [the homepage template](web/templates/home.html).

```text
cmd/server/          Server entry point and flags
db/migrations/       SQLite schema, embedded by db/schema.go
internal/httpserver/ Visitor routes, responses, and integration test
internal/sqlite/     SQLite connection and store listing
web/templates/       Full page and location details fragment
web/static/          Stylesheet and vendored htmx
web/assets.go        Embeds templates and static assets in the binary
ops/                 Deployment, release activation, and rollback test scripts
ops/systemd/         App service, deployment service, and polling timer
```

## Review a cart and continue to checkout

On the homepage, use **Tambah**, **+** or **−** to choose whole kilograms of Bulat, Panjang and Warna Warni Panjang. Each selection shows the line amount and contributes to the subtotal at Rp 80.000/kg. Select the Narita logo to jump to the top while keeping the selected quantities. Open the red cart in the sticky header to review your items. Close the sheet or use the Narita link on the standalone cart page to return to the picker. **Lanjut Pembayaran** carries the same quantities into checkout, where you can sign in and choose how to receive the order. The separate **Pesan** picker is available at `/pesan`, where the logo opens the homepage.

Quantities travel in the URL. Reload, use Back or Forward, or open `/?bulat=2&lonjong=1` to restore 3 kg and a Rp 240.000 subtotal. Panjang keeps the existing `lonjong` URL key. With JavaScript, quantity clicks update the picker in place without scrolling. Rapid clicks are applied in order, and the cart opens as a sheet. With JavaScript disabled, the links load full pages. An empty cart links back to the picker, and invalid quantities show a correction message while retaining valid selections. Opening `/checkout` directly starts at the Pesan picker. Choosing quantities and reviewing the cart create no order or stock reservation.

## Preview a Xendit test order

In the Xendit dashboard, switch to Test Mode and create a Payment Link for one Kerupuk Atom Narita at the IDR amount you want to test. Copy the hosted checkout URL, then start the preview in the same terminal:

```sh
read -r XENDIT_TEST_PAYMENT_LINK
export XENDIT_TEST_PAYMENT_LINK
go run ./cmd/server
```

Paste the link at the `read` prompt. Visit `/pesan/checkout` directly to open the isolated fixed-price demo. Each visit opens the same hosted test order. After payment or expiry, create a fresh test link and restart the preview. Product details, amount and simulated payment status are managed in Xendit.

## CI

Open a feature branch and pull request against `main`. The `go-ci` GitHub Actions job checks formatting, runs vet, CGO-free tests, and race-enabled tests, builds the app, and exercises release rollback.


## Paying for a reserved order

Sign in, confirm the cart and open the order. Select **Bayar dengan Xendit** during the 15-minute hold. The hosted checkout uses the saved order total including delivery. The order keeps its original stock deadline even if Xendit still shows the payment page. Returning to the order shows its current status. A verified Xendit payment changes it to **Lunas**. After expiry, a successful payment secures available stock again or shows a stock exception for the shop to resolve.

## Staff preparation list

Sign in with an owner or staff account and open `/staff/orders`. Confirmed orders appear once with the Narita account number, WhatsApp contact when available, pickup or delivery details, quantities and total. Late payments awaiting a stock decision are marked separately.

For a WhatsApp staff alert, configure the WhatsApp Business sender, `NARITA_STAFF_WHATSAPP` (recipient number in international digits), and `WHATSAPP_PAID_TEMPLATE` (approved template with one body parameter for the order number). `WHATSAPP_ORDER_LANGUAGE` defaults to `id`. The server checks pending alerts every 15 seconds. Staff can prepare orders from the website if delivery fails. An unconfirmed send is flagged for staff to check in WhatsApp before contacting the recipient again.

In the staff order list, select **Siap diambil** after packing a pickup or **Dikirim** after handing a Moro or Batam delivery to its carrier. The action saves the fulfillment status and queues one WhatsApp Business message when the order has a contact. For new accounts, checkout offers an optional WhatsApp field for that order. Older orders continue to use the legacy account contact. Configure `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE` as approved templates with the order number as their sole body parameter. Repeating the action leaves a single notification. Customers can also open the order from **Pesanan saya** to see its status.

## Keyboard navigation

Press Tab on the storefront or ordering page to reveal **Lewati ke konten utama**. Press Enter to focus the main content, then Tab to reach its first control. This works with JavaScript disabled.

## Sign in to Narita

Open **Login** at `/masuk` or select **Masuk untuk memesan** at checkout. Use your email and password or select **Masuk dengan Google** when Google is configured. For your first Narita account, select **Buat akun baru**, then register with either method. An email password needs at least 15 characters. Email is a sign-in identifier. Narita does not verify mailboxes or send email reset links. Google authenticates its own account separately. When you entered from checkout, signing in returns you to the same cart.

If you have a Narita account from WhatsApp sign-in, open **Akun** in a browser where you are still signed in. Select **Tambahkan email dan kata sandi** or **Hubungkan akun Google** and finish the form. You can add the other method from the same page later. This keeps your account number, role, orders, Bon, delivery eligibility and existing sessions. If you are signed out, select **Pulihkan akun lama**, choose your sign-in method and show Narita the reference from your browser. After Narita verifies ownership and approves the request, sign in with the method you chose. Recovery references expire after 24 hours.

**Akun → Keluar** ends this browser’s session and carries your selected cart back to the homepage. Staff can use the Narita account number shown on **Akun**, or the customer's existing legacy number, for Bon and delivery lookups. A WhatsApp contact entered at checkout is kept with the order for fulfillment messages. See the [sign-in setup and recovery guide](ops/README.md#account-sign-in).

## Checkout delivery quote

Open a cart, continue to checkout, sign in, and choose how to receive it. Store pickup is free. Approved customers can select free delivery within Kecamatan Moro. Delivery to a Batam address costs Rp50,000 for orders above 20 kg, including first orders. Enter the destination address for delivery, then select **Tinjau total pesanan** to review the items, fee, and total. A quote does not reserve stock or charge the customer. Unconfirmed quotes expire after one day.

## Reserve a cart

After reviewing the complete checkout quote, choose **Konfirmasi dan tahan stok 15 menit** to reserve every line together. The order page shows the deadline in WIB. A shortage identifies the affected variants and links back to the editable quantities. Reopening the same order does not reserve stock twice. An unpaid reservation releases all its stock after 15 minutes, including after a server restart. Signed-in customers can revisit their orders from **Pesanan saya**.

### Free delivery for regular customers in Moro

A confirmed payment credits the customer's purchased kilograms once. At 10 cumulative paid kg their next order can select free delivery anywhere in Moro. The order that reaches 10 kg keeps its original fulfillment method. Refunds keep the unlocked benefit. At `/staff/delivery` the owner can enter an existing customer's Narita account number or legacy WhatsApp number to approve them earlier, or authorize specific staff accounts to do so. Revoking a staff permission preserves approvals already given.

### Online stock

After signing in to a staff or owner account, open **Akun → Kelola stok online**. Set the available whole kilograms for each variant and choose **Simpan** for that row. Enter only unreserved kilograms set aside for new online sales. Each variant starts at zero. If another update changed that quantity, the page displays the latest value and asks you to review it before saving.

### Bon pickup and installments

Sign in, choose **Ambil di toko**, then **Bon untuk ambil di toko**. Customers can also open **Akun → Bon saya** to see their limit, pickups, installment history and outstanding rupiah. Owners and staff use `/staf/bon` to find an account by Narita account number or legacy WhatsApp number, record an in-store pickup, or open an online request before the customer arrives.

The owner can set a standing kilogram limit, grant an additional one-time allowance, or approve a specific pickup. Both channels draw on the same account limit. Approved online pickups reserve available online stock until staff confirm handover or cancel after contacting the customer. In-store pickups use the store allocation. An over-limit request waits for an owner decision and reserves nothing. The owner can approve that pickup alone or set a new standing limit.

At handover, enter the amount already received, including zero, and confirm. For example, 30 kg at Rp80,000/kg creates Rp2,400,000 due at unpaid handover. Recording a Rp1,000,000 payment leaves Rp1,400,000. Subsequent payments of Rp400,000 and Rp1,000,000 settle it. The full 30 kg stays against the limit until settlement. Only the owner can grant extra kilograms earlier. Fully settled bon pickups count toward the same lifetime 10 kg threshold for free Moro delivery as confirmed prepaid orders.

Staff record cash and verified direct bank transfers on the pickup. For an online installment, the customer enters the agreed amount and pays through the same Xendit Payment Sessions configuration and webhook as prepaid checkout. A live payment link reserves that installment amount against the outstanding balance. Use **Periksa pembayaran Xendit** to reconcile a delayed callback or an expired link with Xendit before starting a replacement. If link creation fails, try again after one minute. A successful payment appears once in the customer's receipt history.

### Paid order with unavailable stock

When an expired reservation can no longer be filled, open **Lihat pilihan penyelesaian** on the paid order. Staff can offer a date from the order's entry in the staff queue. The customer can accept that date or request the entire payment back, including delivery. Accepted orders become available for packing when staff allocate replacement stock. A refund appears as completed after Xendit confirms the full amount.

## Responsive paper interface

The storefront, account, checkout, receipts and staff tools share a grayscale layout based on Method’s [Paper Wireframe Kit](https://www.figma.com/design/P5dSHgAXLMm0wNlB0dV2Fb/Paper-Wireframe-Kit--Community-). Headings use Patrick Hand and body text uses Inter. Both fonts are served locally. Use **Lokasi**, **Pesan** or **Akun** (shown as **Masuk** to signed-out shoppers) in the header. The order flow marks the current step above the form. At desktop widths, quantities or checkout actions sit alongside the introduction or subtotal. On phones they follow it in reading order.

Open **Pesanan saya** to read payment status and totals, or **Bon saya** for pickup balances and receipts. Staff use their existing account links for stock, paid orders and Moro delivery approvals. Each staff order groups its items, fulfillment status and available action together. Errors appear beside the relevant form. Ordinary links and form submissions work with JavaScript disabled.
