# Kerupuk Atom Narita — iOS UI Design Specification

This document translates Narita's warm Moro heritage identity (`web/static/brand.css`, `web/static/home.css`) into a native iOS SwiftUI experience following Apple Human Interface Guidelines, **Liquid Glass** system chrome, and fluid physical motion (`.agents/design-library/apple-design/SKILL.md`).

---

## 1. Design Philosophy: "Warm Warisan Meets Native iOS"

Narita should **not** look like a generic white-and-blue e-commerce template, nor like a website squeezed into a phone:

- **Brand warmth on the content canvas:** Keep the signature sunlit Moro warmth—cream paper surfaces, rich espresso ink, vibrant Narita red actions, and sunlit golden hero highlights showcasing crisp pack photography.
- **Native iOS chrome on navigation & controls:** Use standard SwiftUI `TabView`, `NavigationStack`, sheets, native steppers/menus, and iOS **Liquid Glass** floating bars and controls so the app feels unmistakably native and effortless with one thumb.
- **Zero clutter, honest feedback:** Match the web storefront's rules—customer views show `Tersedia` / `Stok habis` (never raw online stock counts), display clear per-kilogram pricing (`Rp 80.000/kg`, noting 500 g packaging), and preserve every buyer's cart/draft across sign-in and delivery switches.

---

## 2. Visual System & Tokens

### Color Palette (mapped from `web/static/brand.css` & `home.css`)

Define semantic color sets in `Assets.xcassets` with Light Mode as the signature Warisan look and a warm espresso Dark Mode adaptation (never cold pure-black):

| Token | Light Mode | Dark Mode (Warm Adaptation) | Usage |
| :--- | :--- | :--- | :--- |
| `naritaPaper` | `#FFF9EC` | `#1C1512` | Primary scroll canvas background |
| `naritaSurface` | `#FFFDF9` | `#271E1A` | Product cards, order cards, form cards |
| `naritaSoft` | `#EFE4CC` | `#332721` | Highlight callouts, Grosir card, badges |
| `naritaLine` | `#DACDB4` | `#4A3A31` | Hairline strokes and subtle dividers |
| `naritaInk` | `#411C13` | `#F8EFE2` | Primary text and headings |
| `naritaMuted` | `#735D4E` | `#B8A596` | Secondary labels, helper copy, metadata |
| `naritaRed` | `#AC2015` | `#D93B2B` | Primary CTA tint, active accents, prices |
| `naritaRedPressed` | `#90271E` | `#B82D20` | Pressed CTA state |
| `naritaSun` | `#FFBE27` | `#E0A31A` | Hero sunlit backdrop & featured tags |
| `naritaGoldSoft` | `#F4D675` | `#5C4716` | Subtle promotional / Moro origin accents |
| `naritaWhatsApp` | `#087548` | `#129A61` | WhatsApp inquiry & support buttons |
| `naritaFocus` | `#225A91` | `#5FA0DC` | Info / in-progress payment states |

### Typography

- **Display accent (`Lilita One`, bundled `.ttf`/`.otf`):** Used sparingly for the `Narita.` wordmark and the hero display headline on `Beranda`—matching `brand.css` (`--display`) while keeping body and controls crisp.
- **UI & body (`SF Pro` via SwiftUI semantic styles):** Use `.largeTitle`, `.title2`, `.headline`, `.body`, `.subheadline`, and `.caption` so **Dynamic Type** scales automatically from Extra Small to Accessibility XXL.
- **Numbers & prices:** Apply `.monospacedDigit()` on all Rupiah totals (`Rp 80.000`), kilogram steppers (`1 kg`, `5 kg`), and order numbers so digits never jitter during live subtotal updates.

### Materials, Depth & Liquid Glass

- **Floating chrome uses Liquid Glass:** Let SwiftUI's native tab bar, navigation bar, and floating cart/checkout bars adopt iOS Liquid Glass translucency over scrolling cream/photo content instead of heavy opaque headers or 1 px borders.
- **Never stack glass on glass:** Keep product and order cards on solid `naritaSurface` (`#FFFDF9` / `#271E1A`) with subtle `naritaLine` borders and soft warm shadows, letting glass live exclusively on floating navigation, toolbars, and confirmation pills.
- **Safe-area awareness:** Hero sunlight gradients bleed cleanly behind the status bar; sticky checkout totals sit cleanly above the home indicator and floating tab bar.

---

## 3. Navigation Architecture

### Customer App — 4 Tabs (Bahasa Indonesia)

Use a native SwiftUI `TabView` (4 focused destinations—every core buyer task is 1 tap away):

| Tab | Label (ID) | SF Symbol | Root Screen |
| :--- | :--- | :--- | :--- |
| 1 | **Beranda** | `house` | Sunlit hero showcase, 4-variant carousel/grid, quick 1 kg order CTA, Cerita Moro & Blog link, Grosir WhatsApp card |
| 2 | **Pesan** | `bag` | Live kg picker for all 4 variants, running product subtotal, badge showing total kg in cart, one-tap entry to Checkout |
| 3 | **Pesanan** | `receipt` (or `list.bullet.clipboard`) | Active & past orders, filter pills (`Semua`, `Belum dibayar`), live payment status & receipt detail |
| 4 | **Akun** | `person.crop.circle` | Sign-in hub (Apple, Google, Facebook, Email) or signed-in profile, customer name, WhatsApp contact, Promo WhatsApp toggle, Hubungi Kami / Kebijakan, Hapus Akun |

> **Optional Owner/Staff Role:** When the signed-in account has verified owner/staff access, surface a 5th tab (**Admin**, `tray.full`, in English) with `Prepare Orders`, `Online Stock`, and `Delivery Policy`—keeping the storefront experience completely clean for shoppers.

---

## 4. Screen-by-Screen Blueprints

### A. Beranda (Storefront Showcase)
- **Sunlit Hero Card:** Warm radial gold gradient (`#FFCF47` → `#FFB522`), interactive swipeable 4-pack carousel (`Bulat`, `Warna Warni Bulat`, `Panjang`, `Warna Warni Panjang`) with tactile spring snap and subtle parallax, `Rp 80.000 / kg` badge, and primary pill CTA **Pesan 1 kg Bulat** (or **Lanjutkan pesanan** when items are already in the cart).
- **4-Variant Grid:** 2×2 grid of cards showing crisp pack imagery, variant name, color/shape note, `Tersedia` / `Stok habis` status badge, and quick `+1 kg` button that animates directly into the `Pesan` tab badge.
- **Moro Heritage & Links:** Compact card linking to **Cerita & Blog Moro** (native reader) and **Grosir** (informational sheet with direct green **Chat WhatsApp** button to `+62 812 6841 5522`).

### B. Pesan (Quantity Picker & Cart)
- **Variant Rows:** Each of the 4 varieties shows thumbnail, name, `Rp 80.000/kg · kemasan 500 g`, availability status, and a tactile kilogram stepper supporting `-5`, `-1`, direct numeric entry, `+1`, and `+5` (matching web `/pesan` ergonomics, with minimum 44×44 pt touch targets).
- **Floating Summary Bar:** Pinned above the tab bar showing total weight (`3 kg`) and running product subtotal (`Rp 240.000`) with a primary **Lanjut ke Pengiriman** button.
- **Saved Cart / Repeat Order:** One tap to restore saved cart or repeat a past order from `Pesanan`.

### C. Checkout & Pengiriman (Sheet or Pushed Flow)
1. **Contact Section:** Recipient name (`Nama penerima`) and WhatsApp number (`Nomor WhatsApp`, formatted cleanly with `+62` / `08...` helper and inline validation). Pre-filled automatically when signed in.
2. **Delivery Method Picker (Segmented / Cards):**
   - **Kantor Pos (Pos Reguler)** *(default when online payment is enabled, 1–50 kg across 38 provinces)*:
     - **Cari daerah atau kode pos** search field querying `/pesan/kode-pos` (min 3 characters, debounced ~200 ms, showing up to 20 matches with village, district, city/regency, province, postcode).
     - Selecting a match populates province, city/regency, postcode, and fetches the live server shipping quote (`POST /api/v1/checkout/quotes`). Disputed/conflicting entries render visibly disabled with a clear explanation (matching web behavior).
     - Street address (`Alamat jalan`) required field.
   - **Ambil di toko Narita, Moro** *(Gratis ongkir)*:
     - Payment choice: **Bayar saat ambil di toko** or **Bayar online (DOKU)**.
   - **Rute Regional 20 kg** *(Batam, Karimun, Tanjung Batu — shown when cart ≥ 20 kg, mirroring full cart checkout)*.
   - Switching delivery methods preserves separate address drafts in memory so shoppers never lose typed addresses.
3. **Order Review & Submit:**
   - Displays server-calculated item breakdown, shipping fee (or `Gratis`), and final total.
   - **Buat pesanan** (pickup pay-at-store) → reserves stock and transitions straight to the Order Confirmation / Receipt view.
   - **Bayar online (DOKU)** → reserves stock, requests DOKU payment URL, opens `ASWebAuthenticationSession` / `SFSafariViewController`, and returns via Universal Link to the Order Receipt view where status refreshes automatically.

### D. Pesanan (Order Tracking & Receipt)
- Filterable list (`Terbaru`, `Belum dibayar`) with pull-to-refresh.
- Each row shows Order ID, status badge (`Menunggu pembayaran`, `Dibayar`, `Siap diambil`, `Dikirim`, `Selesai`, `Kedaluwarsa`), varieties + kg summary, and total.
- **Order Detail / Receipt:** Complete line items, delivery/pickup instructions, reservation countdown if unpaid, **Bayar sekarang** / **Periksa status pembayaran** button, **Pesan lagi** (repeat cart), and **Bantuan via WhatsApp** shortcut with pre-filled order number.

### E. Akun & Sign-In (`Masuk`)
- **Signed-out state:** Clean centered card with Narita mark, brief value prop (track orders, saved cart, faster checkout), and stacked authentication buttons in Apple-compliant hierarchy:
  1. **Sign in with Apple** (native `SignInWithAppleButton` — black in Light Mode, white in Dark Mode, minimum 44–50 pt height, matching HIG)
  2. **Lanjutkan dengan Google** (via `ASWebAuthenticationSession`)
  3. **Lanjutkan dengan Facebook** (via `ASWebAuthenticationSession`)
  4. Divider (`atau`) → **Masuk / Daftar dengan Email**
  - *Guest checkout remains always available*—never block browsing or ordering behind login.
- **First-time OAuth / Apple Registration Sheet:** If the Go server returns `needs_registration` (missing customer name or WhatsApp number), present a focused one-screen completion sheet (`Nama lengkap` + `Nomor WhatsApp`) before finalizing the account.
- **Signed-in state:** Grouped inset `Form`/`List`:
  - Profile header (name, WhatsApp number, edit button)
  - Connected sign-in methods (Apple, Google, Facebook, Email — link/unlink)
  - **Promo WhatsApp** toggle (`Toggle` calling `PATCH /api/v1/account/whatsapp-consent`; ordering never mutates this preference)
  - Store info (`Hubungi Kami`, `Grosir`, `Kebijakan Pengiriman & Privasi`)
  - **Keluar** (Sign out) and **Hapus Akun** (in-app account deletion flow required by App Store Guideline 5.1.1(v)).

---

## 5. Motion, Haptics & Accessibility

Following `.agents/design-library/apple-design/SKILL.md`:

- **Springs over fixed durations:** Use critically damped SwiftUI springs (`.spring(duration: 0.35, bounce: 0)`) by default for state changes, sheets, and tab transitions. Reserve subtle bounce (`bounce: 0.18`) strictly for momentum-driven interactions (e.g., snapping the hero pack carousel after a flick).
- **Instant press response:** Primary pills and variant cards scale down subtly (`0.97`) on press-down—never wait for release to give visual feedback.
- **Haptic vocabulary (via `.sensoryFeedback`):**
  - `.selection` when stepping kg quantities (`±1` / `±5`) or switching delivery methods.
  - `.impact(flexibility: .soft)` when adding a variant from `Beranda`.
  - `.success` when an order is created or payment is confirmed.
  - `.error` on validation failure or out-of-stock rejection.
- **Accessibility:**
  - Respect `@Environment(\.accessibilityReduceMotion)`—replace parallax/scale springs with crossfades when enabled.
  - All interactive targets ≥ 44×44 pt.
  - VoiceOver labels in Bahasa Indonesia (e.g., `"Tambah 1 kilogram Bulat"`, `"Status stok: Tersedia"`).
  - Full Dynamic Type support without truncating prices or button labels.
