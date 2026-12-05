# Kerupuk Atom Narita

Open the storefront (`/`) and select **Jelajahi tiga varian** on the Red poster to scroll smoothly to `#produk`. You can also Tab to the link and press Enter. With reduced motion enabled, the link takes you straight to the variants. The link works with JavaScript disabled, and you can bookmark `/#produk` or use Back and Forward as usual.

You can also reach the variants from **Produk** in the header. Tap or click anywhere on a product photo to show its name over the image. Activate the photo again to hide the name. The photos are badge-free in both states. On a keyboard, Tab to a photo and press Enter or Space. The three products stay in one row on phone and desktop. Product disclosure works with JavaScript disabled, and the animation follows the browser's reduced-motion preference.

The storefront, Blog, account and staff pages use Bahasa Indonesia, including their accessible labels and application messages. Old bookmarks such as `/?lang=en#produk` and `/blog?lang=en` still open the same pages in Bahasa Indonesia. Navigation links omit the old language setting. Sign-in return links discard it and keep the destination, other query parameters and anchors.

The Red poster uses the supplied Halal image and shows certification number **21410025678310823** as text. Find the full Moro Timur address in the footer. **Buka Google Maps** opens the shop location. Select **QP35+5VX Moro** to copy the location code. If clipboard access is denied, the code is selected for manual copying. With JavaScript disabled, the code is visible as text and the map link still works.

Online ordering has closed. The storefront showcases products and directs visitors to the shop in Moro. Former `/pesan` links return to the showcase and `GET /checkout` serves the showcase with HTTP 200 for bookmarked URLs and the deployment health probe. Stale quote, reservation and online Bon creation requests return HTTP 410. Use **Masuk** to reach existing **Pesanan saya** and **Bon saya** records. Staff can continue their work from **Akun**.

The showcase and Blog serve WebP images and reserve space for photos while they load. Previous `/static/*.jpg` photo URLs still serve the WebP originals.

## Navigation and forms

Go renders each page from the same templates for direct visits, ordinary browser requests, and HTMX. The embedded, self-hosted HTMX script updates the page for internal links and forms. The address bar follows the server’s destination after actions such as signing in and saving a staff record. Home, Blog, and account pages retain their own layout and page title. Back and Forward fetch fresh HTML, and private pages and sign-in forms use `Cache-Control: no-store` with HTMX history snapshots disabled.

Open `/?lang=en#produk`, select **Blog**, open an article, then select **Produk** to return to the Indonesian product gallery. Open **Masuk**, submit an incorrect password, and correct it on the same page. Staff can try a stock update or Bon customer lookup. Form errors appear on the current page, and a stale stock update shows the latest saved quantity. Repeated clicks while a request is pending are dropped. Successful writes redirect to a GET so refreshing shows the result without submitting the form again.

With JavaScript disabled, use the same links and submit buttons for ordinary page loads and form submissions. Google sign-in and Xendit checkout use native browser navigation in both cases. Go manages authentication and sessions, and SQLite stores the account and shop records. The login page offers email when Google is unavailable.

The app embeds HTMX 2.0.11 and its license. [Upstream release](https://github.com/bigskysoftware/htmx/releases/tag/v2.0.11) · [Vendored license](web/static/htmx.LICENSE)

## Read Blog Narita

Select **Blog** in the main navigation and open any of the six Indonesian articles without signing in. The index pairs the storefront’s gold heading with soft-gold article cards and underlined red titles. Each article uses a gold title panel and a red **Kembali ke Blog Narita** link above the cream reading area. Each has a direct URL, plain-text source citations and a captioned, project-hosted image. Links and image sources on the index and articles stay within the site.

- **Dari mana asal kerupuk atom?** at `/blog/asal-usul-kerupuk-atom`
- **Kenapa kerupuk ikan bisa renyah?** at `/blog/kenapa-kerupuk-ikan-renyah`
- **Ke mana kulit dan tulang tenggiri di Malang Rapat?** at `/blog/kulit-dan-tulang-tenggiri-malang-rapat`
- **Berapa banyak kerupuk atom yang dibuat di Natuna?** at `/blog/produksi-kerupuk-atom-natuna-2023`
- **Menyusuri usaha kerupuk atom di Piabung dan Piasan** at `/blog/usaha-rumahan-kerupuk-atom-anambas`
- **Di balik sebungkus Kerupuk Atom Emy** at `/blog/di-balik-sebungkus-kerupuk-atom-emy`

**Kembali ke Blog Narita** returns to the index, which ends after the sixth article card. Select **Produk** to return to the showcase. An unknown article URL returns HTTP 404 with `Halaman tidak ditemukan.`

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

For an isolated preview, use an explicit disposable SQLite file and a free loopback port. Run these commands from the checkout you want to preview:

```sh
preview_dir="$(mktemp -d)"
go build -o "$preview_dir/narita" ./cmd/server
env -i PATH="$PATH" "$preview_dir/narita" -addr 127.0.0.1:18478 -db "$preview_dir/preview.db"
```

On the Mac, open [the isolated preview](http://127.0.0.1:18478). If the checkout is on gta, first run `ssh -N -L 127.0.0.1:18478:127.0.0.1:18478 gta` in a Mac terminal and keep the tunnel open. This starts with an empty shop database seeded by the application and enables email sign-up. Provider integrations require separate test credentials to exercise their full flow.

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

Open **Masuk** at `/masuk`. Use your email and password or select **Masuk dengan Google** on the main Narita address. If you opened an alternate address such as GTA’s `:8443` link, follow **buka halaman masuk utama Narita** to use Google, or sign in with email on the page you already opened. If Google is unavailable, the page says so and you can still use email. For your first Narita account, select **Daftar**, then choose **Daftar dengan email** or **Daftar dengan Google** when available. An email password needs at least 15 characters. Email is a sign-in identifier. Narita does not verify mailboxes or send email reset links. Google authenticates its own account separately. See [Google sign-in activation](ops/README.md#google-sign-in-activation) for setup.

If you have a Narita account from WhatsApp sign-in, open **Akun** in a browser where you are still signed in. Select **Tambahkan email dan kata sandi** or **Hubungkan akun Google** and finish the form. You can add the other method from the same page later. This keeps your account number, role, orders, Bon, delivery eligibility and existing sessions. If you are signed out, select **Pulihkan akun lama**, choose your sign-in method and show Narita the reference from your browser. After Narita verifies ownership and approves the request, sign in with the method you chose. Recovery references expire after 24 hours.

**Akun → Keluar** ends this browser’s session and returns to the homepage. Staff can use the Narita account number shown on **Akun**, or the customer's existing legacy number, for Bon and delivery lookups. The order’s saved WhatsApp contact is available for fulfillment messages. See the [sign-in setup and recovery guide](ops/README.md#account-sign-in).

### Kelola akses staf

Pemilik membuka alamat utama Narita, memilih **Masuk dengan Google** dengan alamat pemilik yang dikonfigurasi, lalu membuka **Akun → Kelola akses staf**. Dalam sepuluh menit setelah masuk dengan Google, gunakan **Kata sandi pemilik** untuk membuat kata sandi minimal 15 karakter. Setelah disimpan, masuk dengan Google atau dengan email dan kata sandi akan membuka nomor akun pemilik yang sama. Menyimpan kata sandi mengakhiri sesi pemilik lainnya. Untuk menggantinya, keluar lalu masuk kembali dengan Google.

Masukkan alamat Gmail atau Google Workspace staf dan pilih **Tambah staf**. Beri tahu staf untuk membuka **Masuk → Masuk dengan Google** dengan alamat tersebut. Narita menampilkan **Menunggu verifikasi** sampai Google membuktikan kepemilikan alamat, lalu menampilkan **Aktif**. **Cabut akses** segera mengakhiri sesi staf dan mencabut izin alat toko. Staf lama tetap tercantum dan mempertahankan akses sampai dicabut. Akun dan catatan pelanggan tetap tersedia setelah akses staf dicabut. Tautan **Alat toko** membuka pesanan, stok, bon, buku keuangan dan Antar gratis Moro.

Jika tautan pemilik tidak muncul setelah masuk, atau alamat pemilik sudah digunakan saat menyimpan kata sandi, gunakan [panduan pemulihan akses](ops/README.md#managed-owner-and-staff-access). Untuk mencoba alur tanpa mengubah data toko, jalankan `go test ./internal/httpserver -run 'Test(OwnerAccess|StaffAccess)'`. Pengujian memakai SQLite sementara dan token Google sintetis.

## Existing orders and stock

Signed-in customers can revisit existing orders from **Pesanan saya**. Pending orders show their existing deadline in WIB. An unpaid hold releases its stock when the deadline passes, including after a server restart.

### Free delivery for regular customers in Moro

A confirmed payment credits the customer's purchased kilograms once. At 10 cumulative paid kg the account earns Moro delivery eligibility. Existing orders keep their recorded fulfillment method. Refunds keep the unlocked benefit. At `/staff/delivery` the owner can enter an existing customer's Narita account number or legacy WhatsApp number to approve them earlier, or authorize specific staff accounts to do so. Revoking a staff permission preserves approvals already given.

### Online stock

After signing in to a staff or owner account, open **Akun → Kelola stok online**. Set the available whole kilograms for each variant and choose **Simpan** for that row. Enter only unreserved kilograms. The server uses these counts to service existing orders and online Bon requests. Each variant starts at zero. If another update changed that quantity, the page displays the latest value and asks you to review it before saving.

### Bon pickup and installments

Sign in and open **Akun → Bon saya** to see existing pickups, limits, installment history and outstanding rupiah. Owners and staff use `/staf/bon` to find an account by Narita account number or legacy WhatsApp number, record an in-store pickup, or open an existing online request.

After finding the customer, enter whole kilograms for each variant under **Pengambilan langsung di toko**. Leave unselected variants at zero, then choose **Catat permintaan pengambilan** to open the saved Bon. For example, 2 kg of Bulat and 1 kg of Panjang total Rp240,000 at Rp80,000/kg. An all-zero submission is rejected before any pickup is saved.

The owner can set a standing kilogram limit, grant an additional one-time allowance, or approve a specific pickup. Both channels draw on the same account limit. Approved online pickups reserve available online stock until staff confirm handover or cancel after contacting the customer. In-store pickups use the store allocation. An over-limit request waits for an owner decision and reserves nothing. The owner can approve that pickup alone or set a new standing limit.

At handover, enter the amount already received, including zero, and confirm. For example, 30 kg at Rp80,000/kg creates Rp2,400,000 due at unpaid handover. Recording a Rp1,000,000 payment leaves Rp1,400,000. Subsequent payments of Rp400,000 and Rp1,000,000 settle it. The full 30 kg stays against the limit until settlement. Only the owner can grant extra kilograms earlier. Fully settled bon pickups count toward the same lifetime 10 kg threshold for free Moro delivery as confirmed prepaid orders.

Staff record cash and verified direct bank transfers on the pickup. For an online installment, the customer enters the agreed amount and pays through the same Xendit Payment Sessions configuration and webhook as existing prepaid orders. A live payment link reserves that installment amount against the outstanding balance. Use **Periksa pembayaran Xendit** to reconcile a delayed callback or an expired link with Xendit before starting a replacement. If link creation fails, try again after one minute. A successful payment appears once in the customer's receipt history.

### Paid order with unavailable stock

When an expired reservation can no longer be filled, open **Lihat pilihan penyelesaian** on the paid order. Staff can offer a date from the order's entry in the staff queue. The customer can accept that date or request the entire payment back, including delivery. Accepted orders become available for packing when staff allocate replacement stock. A refund appears as completed after Xendit confirms the full amount.

## Account and staff navigation

The account, receipt and staff pages use locally served Patrick Hand and Inter fonts. Use **Produk** in their shared header to return to the showcase.

Open **Pesanan saya** to read payment status and totals, or **Bon saya** for pickup balances and receipts. Staff use their existing account links for stock, paid orders and Moro delivery approvals. Each staff order groups its items, fulfillment status and available action together. Errors appear beside the relevant form. Ordinary links and form submissions work with JavaScript disabled.

## Buku keuangan staf

Masuk sebagai staf atau pemilik, lalu buka **Akun → Buku keuangan**. Pilih laporan serta tanggal awal dan akhir. Keduanya termasuk dalam periode WIB. Buka baris untuk melihat sumber dan selisihnya. Tautan, filter dan formulir berfungsi dengan papan ketik dan tanpa JavaScript.

- **Piutang bon.** Saldo awal ditambah nilai barang yang diserahkan, dikurangi penerimaan tunai, transfer dan Xendit, menghasilkan saldo akhir. Pesanan yang masih menunggu atau disisihkan belum menjadi piutang. Buka akun pelanggan atau bon untuk memeriksa sisa tagihan saat ini di **Bon saya**. Selisih dengan saldo akhir dapat berasal dari transaksi sesudah tanggal akhir. Untuk bon lama, bukti pembayaran saat serah terima dapat menetapkan tanggalnya. Jika bukti hanya menetapkan rentang, angka yang bergantung pada posisi serah terima dalam rentang itu ditandai **Belum diketahui**.
- **Tutup kas.** Catat modal awal dan hitung fisik penutupan satu kali per hari untuk laci toko. Penerimaan tunai bon masuk otomatis. Catat penjualan tunai lain, tambahan, pengeluaran dan setoran dari laci dengan referensi bukti unik. Saldo menurut catatan adalah modal ditambah penerimaan dan tambahan dikurangi pengeluaran dan setoran. Periksa selisih terhadap uang fisik. Transfer bon langsung ke bank tidak masuk laci. Masukkan kredit IDR yang sudah diperiksa dari mutasi bank, termasuk referensi unik dan sumbernya. Gunakan referensi transfer bon atau setoran yang ditampilkan di laporan sebagai pasangan jika dokumen mendukung tautan tersebut. Cocokkan tanggal dan nominal. Kredit dapat muncul pada hari berikutnya. Bukti yang belum berpasangan dapat ditautkan kemudian. Satu kredit berpasangan dengan satu transfer atau setoran.
- **Rekonsiliasi Xendit.** Catat bukti pembayaran dan pengembalian per ID Xendit, termasuk bruto, biaya aktual dan tanggal WIB. Pengembalian menyebut ID pembayaran asal. Jika bukti menunjukkan pengembalian biaya, masukkan biaya negatif. Gunakan nol hanya jika bukti menunjukkan nol. Narita mencocokkan ID, jenis, nominal dan pembayaran asal dengan catatan yang tersedia. Aktivitas tercatat sekali per ID dan tanggal bukti Xendit berlaku jika tersedia. Tanggal pencatatan Narita adalah cadangan bila diketahui. Untuk pembayaran lama tanpa tanggal, tambahkan bukti aktual untuk menetapkan periodenya. Catat pencairan dan kredit bank secara terpisah, lalu tautkan setiap aktivitas menurut rincian pencairan. Laporan membandingkan jumlah bersih aktivitas, nominal pencairan dan kredit bank. Untuk saldo tertunda, masukkan bukti nominal bersih per ID pada akhir hari yang diperiksa, lalu pilih tanggal itu sebagai akhir laporan. Saldo tertunda dan biaya yang ditampilkan hanya menjumlahkan bukti yang mendukungnya. Periksa baris tanpa pasangan, selisih nominal dan bukti yang belum tersedia. Formulir menyimpan bukti lokal dan tidak menghubungi penyedia atau memindahkan uang.
- **HPP produksi.** Catat kode batch, produk, tanggal produksi, biaya aktual bahan baku, minyak, kemasan, tenaga kerja dan biaya lain yang langsung terkait, serta berat hasil layak jual dalam gram. Simpan bukti penjualan dengan kode batch, tanggal, berat dan omzet produk aktual setelah potongan. HPP per kg adalah biaya produksi dibagi berat layak jual. Harga jual aktual per kg adalah omzet dibagi berat terjual. Laba kotor mengurangi omzet dengan bagian biaya produksi untuk berat yang terjual. Margin kotor membagi laba itu dengan omzet. Laporan memilih batch menurut tanggal produksinya dan menghitung penjualan yang sudah dicatat sampai tanggal akhir. Harga dan margin menunggu bukti penjualan. Margin persentase tidak terdefinisi jika omzet nol.

**Catat bukti** menyediakan formulir satu entri per dokumen atau baris sumber. Gunakan ID asli dan periksa isian sebelum menyimpan. Isian wajib yang kosong ditolak, begitu juga tanggal mendatang, penjualan yang melebihi hasil layak jual, dan referensi yang sudah dipakai. Pengiriman ulang mempertahankan catatan pertama. Kredit bank yang belum punya pasangan dapat ditautkan satu kali dari bukti yang diperiksa. Formulir lain tidak menimpa catatan tersimpan.

## Akuntansi dan tinjauan pajak Narita

Alur internal ini memakai rupiah bulat dan tanggal WIB untuk satu entitas Kerupuk Atom Narita. Buku keuangan operasional tetap menjadi sumber bukti. Pembukuan ini masih parsial hingga saldo awal, seluruh transaksi, rekonsiliasi dan standar pelaporan dikonfirmasi.

1. **Staf** membuka **Akun → Buku keuangan → Bukti akuntansi**. Isi tanggal, referensi dokumen atau nomor baris yang unik, lokasi arsip dan nominal tertera. Simpan berkas asli di arsip toko. Gunakan penunjuk internal tanpa kredensial atau data pajak pribadi. Untuk sumber Buku, masukkan referensi mutasi tunai, penjualan batch, aktivitas Xendit atau nomor bon dengan tanggal serah terima yang terbukti. Narita mencocokkan tanggal dan nominal antara pengajuan dan laporan sumber. Bank, HPP biaya, serta dokumen lain dapat dirujuk lewat lokasi arsip. Ajukan transaksi yang sama satu kali meskipun muncul di beberapa saluran. Staf melihat status pengajuannya sendiri.
2. **Pemilik terverifikasi** membuka **Kelola akses staf → Alat toko** atau melanjutkan dari Buku. Di **Bukti akuntansi**, periksa berkas asli, tanggal pengakuan dan kemungkinan duplikat lintas sumber. Catat jurnal sampai empat baris dengan debit sama dengan kredit. Jelaskan selisih antara total jurnal dan nominal dokumen pada catatan pemeriksaan. Kembalikan bukti yang perlu diperbaiki dengan alasan. Pengaju dapat mengirim pengganti dengan referensi baru dan nomor pengajuan yang dikembalikan. Referensi lama tetap ada dalam riwayat.
3. Buka **Jurnal dan saldo** untuk melihat saldo awal berdasarkan jurnal sebelum rentang, mutasi dalam rentang dan saldo akhir. D/K menunjukkan sisi saldo. Jurnal dan pembalik sama-sama masuk ke saldo pada tanggal masing-masing. Untuk koreksi, buat satu jurnal pembalik bertanggal pada atau setelah jurnal asal dan catat alasan. Setelah itu bukti dapat diperiksa ulang dan, jika perlu, dijurnal kembali pada atau setelah tanggal pembalik. Entri lama dan pembalik tetap tersimpan.
4. Buka **Tinjauan pajak** dan pilih masa transaksi. Narita menampilkan jurnal sesuai tanggal jurnal atau tanggal omzet pada telaah terbaru. Catat klasifikasi dan dasar telaah. Untuk omzet usaha, isi tanggal omzet dan nominal bruto sebelum potongan dari dokumen. Narita menyimpan riwayat telaah dan merangkum hanya omzet yang sudah ditelaah dengan tanggal omzet dalam periode. Jumlah ini bisa mencakup omzet nol yang terdokumentasi. Bukti belum dijurnal, pengembalian, klasifikasi tertunda, dan jurnal terkait pembalikan tampil terpisah. Pembalikan mengeluarkan telaah jurnal asal dari ringkasan saat ini. Tinjau pengaruhnya pada kedua masa berdasarkan bukti. Ringkasan bisa berubah ketika bukti ditelaah ulang dan berbeda dari omzet fiskal lengkap.
5. Dengan sesi pemilik terverifikasi, buka **Tinjauan pajak → Profil pajak Narita → Atur profil pajak**. Isi tanggal mulai berlaku (WIB), lalu pilih bentuk hukum, standar pelaporan, tahun pajak, rezim PPh dan status PKP yang sudah diketahui. Pilih **Belum diketahui** untuk jawaban yang belum ada dan kosongkan tanggal opsional yang belum diketahui. Tanggal terdaftar, penerapan standar, efektif PPh dan efektif status PKP harus pada atau sebelum tanggal mulai profil. Isi pilihan terkait sebelum memasukkan tanggal standar, PPh atau PKP. Pilih **Simpan profil pajak**.
6. Gunakan filter tanggal untuk melihat profil yang berlaku pada setiap bagian periode. Bagian sebelum catatan pertama tampil sebagai belum diketahui. Formulir berikutnya memakai profil terakhir. Untuk perubahan, masukkan tanggal yang lebih baru hingga hari ini. Gunakan kembali tanggal profil terakhir untuk koreksi dan buka **Riwayat koreksi tanggal ini** untuk melihat catatan sebelumnya. Muat ulang formulir jika pemilik lain telah menyimpan terlebih dahulu. Catatan profil menjadi konteks telaah. Kelayakan rezim, kewajiban pajak, bukti transaksi dan hasil simulasi tetap perlu ditinjau secara terpisah.

### Ruang lingkup aturan

- **Pelaporan keuangan.** Bagan kerja dan saldo debit/kredit bersifat internal. IAI menjelaskan ruang lingkup dan basis biaya historis SAK EMKM, efektif 1 Januari 2018. SAK Entitas Privat berlaku efektif 1 Januari 2025 dan merujuk kriteria pengakuan di Bab 2. Pemilik masih perlu menetapkan standar, tanggal penerapan, kebijakan pengakuan, saldo awal, serta kelengkapan persediaan, aset, utang, piutang, pendapatan dan biaya. Buku ini belum menghasilkan laporan SAK atau menutup periode. [IAI · SAK EMKM](https://web.iaiglobal.or.id/SAK-IAI/Tentang%20SAK%20EMKM) [IAI · SAK Entitas Privat](https://web.iaiglobal.or.id/SAK-IAI/Tentang%20SAK%20Entitas%20Privat%20%28EP%29)
- **Pembukuan pajak.** UU KUP Pasal 28 ayat (7) mencakup harta, kewajiban, modal, penghasilan, biaya, penjualan dan pembelian. Ayat (11) mengatur penyimpanan buku serta dokumen dasarnya selama 10 tahun di Indonesia. Rujukan arsip dalam aplikasi perlu disertai penyimpanan dokumen asli serta kebijakan arsip dan cadangan yang sesuai. [JDIH · UU KUP Pasal 28](https://www.jdih.kemenkeu.go.id/api/download/FullText/2007/28TAHUN2007UU.htm)
- **PPh final omzet tertentu.** PP 55/2022 Pasal 56 ayat (2) menentukan tarif 0,5%. Pasal 60 menentukan dasar omzet usaha bulanan sebelum potongan, termasuk fasilitas kumulatif Rp500 juta per tahun pajak untuk orang pribadi yang memenuhi syarat. Pasal 61 mengatur bahwa wajib pajak yang memenuhi syarat dan melampaui Rp4,8 miliar pada tahun berjalan tetap menggunakan tarif final hingga akhir tahun tersebut, lalu beralih ke ketentuan umum. PP 20/2026 berlaku 22 April 2026. Pasal I angka 3–6 mengubah Pasal 56–58 dan menghapus Pasal 59. Pasal 57 yang diubah membatasi kategori reguler pada orang pribadi, perseroan perorangan dan koperasi dengan syarat dan pengecualian. Pasal 58 yang diubah mencakup agregasi omzet tahun pajak lalu, termasuk pekerjaan bebas dan luar negeri serta penggabungan terkait bila berlaku. Pasal II menetapkan peralihan menurut riwayat dan bentuk wajib pajak. Registrasi, pilihan rezim, penggabungan omzet dan syarat peralihan masih perlu diperiksa untuk Narita. [JDIH · PP 55/2022 Pasal 56–63](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=54) [DJP · PP 20/2026 Pasal I–II](https://pajak.go.id/id/peraturan/2v3qBj01rD-20-tahun-2026)
- **Simulasi terpisah.** Masukkan angka fiktif untuk orang pribadi dengan tahun pajak kalender yang sudah diasumsikan memenuhi syarat. Simulasi Januari 2023 hingga Desember 2026 menggunakan kenaikan omzet kumulatif di atas Rp500 juta sebagai dasar bulan itu. Contoh dengan omzet Rp490 juta sebelum bulan berjalan dan Rp30 juta bulan ini menghasilkan dasar Rp20 juta dan ilustrasi Rp100.000 sebelum pembulatan setor. Omzet tahun sebelumnya di atas Rp4,8 miliar memblokir hasil. Omzet berjalan di atas ambang memunculkan catatan Pasal 61. Kalkulator tidak memeriksa kelayakan, peralihan, pajak dipotong, pembulatan pembayaran atau menggunakan catatan Narita. Hasil simulasi tidak disimpan dan tidak menyatakan jumlah pajak terutang. [JDIH · PP 55/2022 Pasal 60–62](https://jdih.kemenkeu.go.id/api/download/cab6ec99-3dbc-47c6-adbf-ea5f0f7117d6/55TAHUN2022PP.pdf#page=57)
- **Cakupan yang tertunda.** Konfirmasikan bentuk dan identitas wajib pajak, tanggal terdaftar, tahun pajak, rezim PPh per masa, bukti peralihan, status PKP dan tanggal efektif, serta bukti omzet lengkap. PPh umum orang pribadi/badan, PPh pemotongan/pemungutan, PPN/PPnBM, pengembalian fiskal, kredit dan kewajiban setor belum dihitung. PMK 164/2023 Bab VIII Pasal 17–20 mengatur pengukuhan PKP. PMK 131/2024 Pasal 2–5 membedakan perlakuan PPN berdasarkan jenis penyerahan dan aturan khusus. Status dan transaksi Narita tetap memerlukan pemeriksaan. Tidak ada pengiriman laporan atau pembayaran ke luar Narita. [JDIH · PMK 164/2023](https://jdih.kemenkeu.go.id/dok/pmk-164-tahun-2023) [JDIH · PMK 131/2024](https://jdih.kemenkeu.go.id/dok/pmk-131-tahun-2024)

## Private English checkout preview

For a disposable preview, run `go run ./cmd/storefront-preview -db "$(mktemp -d)/preview.db"` and open `http://127.0.0.1:8081/`. Follow **Go to checkout** to see the 1 kg pack at Rp80.000. Choose **Pay as a guest** to open the hosted Xendit test page without creating a Narita account. The button is disabled and shows an availability message until test payments are configured. **Sign in to your Narita account** opens the existing Indonesian storefront sign-in on GTA separately from the payment preview.

To exercise the test handoff in a disposable preview, forward a private HTTPS origin to the preview and set that origin and a Xendit development key using `ops/local.env.example`. If the form asks you to reload checkout, reload and try with the new form. If the return or status page shows an unconfirmed session, an operator must reconcile it before anyone starts a replacement. The return page checks the saved amount and payment status with Xendit. See the [GTA private preview release and read-only smoke](ops/README.md#release-the-private-english-checkout-preview).
