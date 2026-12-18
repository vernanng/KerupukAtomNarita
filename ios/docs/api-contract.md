# Kerupuk Atom Narita — Go JSON API Contract (`/api/v1`)

The iOS app talks to a thin JSON API layer added to the existing Go HTTP server (`internal/httpserver/`). Every endpoint calls the same `internal/sqlite`, `internal/catalog`, `internal/posdir`, and `internal/doku` logic used by the web app.

---

## 1. Conventions

- **Base URL:**
  - Local development: `http://127.0.0.1:<preview-port>` (or loopback HTTPS preview origin)
  - Production: `https://<canonical-public-domain>` (`NARITA_PUBLIC_URL`)
- **Content-Type:** `application/json; charset=utf-8`
- **Timestamps:** RFC 3339 UTC strings (`"2026-12-13T08:30:00Z"`) or Unix seconds where explicitly noted.
- **Money:** Integer Rupiah (`int64`, e.g., `80000` for `Rp 80.000`). The server is always authoritative for totals and shipping fees.
- **Variant Keys:** Always use canonical slugs from `internal/catalog/variant.go`: `bulat`, `warna-warni-bulat`, `panjang`, `warna-warni-panjang` (the server maps `warna-warni-bulat` ↔ `warna-warna-bulat` internally for SQLite).

### Standard Error Envelope

```json
{
  "error": {
    "code": "out_of_stock",
    "message": "Stok untuk varian Bulat tidak mencukupi.",
    "field_errors": {
      "whatsapp": "Masukkan nomor WhatsApp yang valid, misalnya 081234567890."
    }
  }
}
```

Common HTTP status codes: `400` (validation), `401` (missing/expired session), `403` (owner role required), `404` (not found), `409` (stock conflict / duplicate identity / state transition conflict), `422` (incomplete registration), `429` (rate limit), `503` (provider unavailable).

---

## 2. Authentication & Sessions

### Reusing the Existing `sessions` Table

Native account routes require a Bearer session. They ignore browser cookies and use the existing session hash and expiry. Browser requests continue using their HttpOnly cookie. Invalid explicit credentials never fall back to guest checkout.

### Security Notes
- iOS stores the raw 64-hex session token exclusively in the **iOS Keychain** (`kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`)—never in `UserDefaults`.
- `protectBrowserWrites` (`internal/httpserver/auth.go`) continues protecting browser cookie writes (`Origin` / `Sec-Fetch-Site`). Native `URLSession` calls omit browser `Origin`/`Sec-Fetch-Site` headers and authenticate via Bearer token.
- Include `X-Client-Platform: ios` and `X-App-Version: <semver>` headers for diagnostics.

---

## 3. Endpoint Inventory

### Public Storefront & Catalog

| Method | Path | Notes |
| :--- | :--- | :--- |
| `GET` | `/api/v1/bootstrap` | Returns app config: online payment availability (`doku_ready`), enabled sign-in providers (`apple`, `google`, `facebook`, `email`), WhatsApp support number, delivery policy summary, and minimum supported iOS version. |
| `GET` | `/api/v1/products` | Returns the 4 Narita variants with slug, display name, color, shape, `price_per_kg`, `pack_grams` (500 or 1000), image URLs, description, and customer-safe availability (`in_stock: bool` — omits exact kg counts). |
| `GET` | `/pesan/kode-pos?q=<query>` | **Already exists** (`internal/httpserver/kantor_pos.go`). Returns up to 20 postal directory matches from `internal/posdir` (83,712 villages/kelurahan) plus conflict flags. |
| `GET` | `/api/v1/blog` | Returns Moro journal stories (from `web/posts/` + `internal/httpserver/blog.go`) for native reading. |

### Authentication & Account

| Method | Path | Notes |
| :--- | :--- | :--- |
| `POST` | `/api/v1/auth/apple` | Verifies Apple OIDC `identity_token` + `nonce` (see [Sign in with Apple Specification](sign-in-with-apple.md)). Returns session token or `needs_registration` ticket. |
| `POST` | `/api/v1/auth/apple/complete` | Completes first-time Apple sign-up with `registration_ticket`, `customer_name`, and `whatsapp`. |
| `POST` | `/api/v1/auth/email/login` | Email + password sign-in → returns `session_token` + `account`. |
| `POST` | `/api/v1/auth/email/recover` | Send `email` and a new `password` (15+ characters, up to 1024 bytes). Returns 202 with an opaque `reference` even for unknown or ineligible addresses. No session. Staff approval within 24 hours replaces the password and revokes sessions. |
| `POST` | `/api/v1/auth/email/register` | Email + password + `customer_name` + `whatsapp` → creates account + session. |
| `GET` | `/api/v1/auth/oauth/{provider}/start` | Starts Google or Facebook OAuth via `ASWebAuthenticationSession` with custom callback URI (`narita://auth/callback`) or Universal Link. |
| `POST` | `/api/v1/auth/oauth/exchange` | Exchanges short-lived one-time code from OAuth callback for a Bearer `session_token` (or `needs_registration` ticket). |
| `POST` | `/api/v1/auth/logout` | Deletes current `sessions` row by token hash. |
| `GET` | `/api/v1/account` | Returns signed-in profile: `id`, `role`, `customer_name`, `whatsapp`, `whatsapp_opt_in`, linked providers (`apple`, `google`, `facebook`, `email`). |
| `PATCH` | `/api/v1/account` | Updates `customer_name` and/or `whatsapp` contact. |
| `PATCH` | `/api/v1/account/whatsapp-consent` | Toggles `whatsapp_opt_in` (`Promo WhatsApp`). |
| `POST` | `/api/v1/account/identities/apple` | Links Sign in with Apple to an already signed-in account. |
| `DELETE` | `/api/v1/account` | In-app account deletion (App Store Guideline 5.1.1(v)); revokes Apple token when linked and handles open-order guards safely. |

### Cart, Quotes, Checkout & Orders

The products array contains one entry per pack. Each entry has a canonical variety slug, cart_key, pack_grams, pack_label, price_per_pack, price_per_kg and in_stock. Cart and quote items use variant, quantity and pack_grams. Guest quotes return guest_token for X-Guest-Token on reserve. Reservation returns order_access_token for X-Order-Token on guest receipt, pay and inquiry requests. Keep guest tokens separate from account Bearer sessions. DOKU return tokens route the app and never authorize receipt access.


| Method | Path | Notes |
| :--- | :--- | :--- |
| `GET` | `/api/v1/cart` | Fetches saved cart for signed-in customer (guest carts can also be held locally on device until quote/checkout). |
| `PUT` | `/api/v1/cart` | Replaces saved cart line items `{ "items": [{ "variant": "bulat", "quantity": 2, "pack_grams": 1000 }] }`. |
| `POST` | `/api/v1/cart/repeat` | Send `current` and `add` arrays of cart lines. The response lists `allowed` variety slugs whose entire addition fits alongside existing packs of both sizes. This check never saves the cart or reserves stock. Clients keep the cart unchanged on failure or a stale response. |
| `POST` | `/api/v1/checkout/quotes` | Accepts items, delivery method (`moro_pickup`, `kantor_pos`, regional 20 kg routes), recipient name, WhatsApp, and destination details. Validates postal prefix/Papua rules & stock, persists quote, and returns `quote_key`, `subtotal`, `shipping_fee`, `total`, and available payment methods. Add `?include=items` for server-priced lines with `variant`, `quantity`, `pack_grams` and `unit_price` per pack. |
| `POST` | `/api/v1/checkout/quotes/{key}/reserve` | Atomically reserves online stock and creates the order (`pay_at_store` or `doku`). The quote key makes retries idempotent. A different method on replay returns HTTP 409 with `error.code=payment_method_conflict`, the original `error.quote_key` and the buyer’s `error.order` receipt. Verify the key, buyer scope, method, packs, delivery and totals before clearing the pending reservation. Keep the key if the receipt is missing or inconsistent. Never auto-pay a recovered conflict. |
| `POST` | `/api/v1/orders/{id}/pay` | Initiates DOKU payment for an unpaid order (reusing `internal/httpserver/doku.go`) and returns `{ "payment_url": "https://...", "return_url": "https://.../orders/{id}/terima-kasih/{token}", "expires_at": "..." }`. |
| `GET` | `/api/v1/orders/{id}/resolution` | Read buyer progress and available choices using the same bearer or order token as the receipt. |
| `POST` | `/api/v1/orders/{id}/resolution` | Record a confirmed buyer choice and return updated progress. |
| `POST` | `/api/v1/orders/{id}/check-payment` | Triggers server-side DOKU inquiry check and returns refreshed order status. |
| `GET` | `/api/v1/orders` | Signed-in customer's orders, supporting `?filter=unpaid` and offset and limit pagination. |
| `GET` | `/api/v1/orders/{id}` | Order receipt & live status. Accessible to the owning account or via guest order access token returned at order creation. |

### Proposed owner endpoints (outside this release)

All `/api/v1/admin/*` routes enforce the same `verifiedOwner` check as `/admin/*`:

| Method | Path | Notes |
| :--- | :--- | :--- |
| `GET` | `/api/v1/admin/orders` | Fulfillment queue with filter (`pickup`, `delivery`, `all`), counts, and exact stock summary. |
| `POST` | `/api/v1/admin/orders/{id}/fulfill` | Marks an order fulfilled / collected. |
| `GET` | `/api/v1/admin/stock` | Returns exact online stock kg counts per variant. |
| `PATCH` | `/api/v1/admin/stock` | Updates online stock counts. |
| `POST` | `/api/v1/admin/devices` | Registers an iOS APNs device token for `internal/orderalerts/` push notifications. |

---

### Payment follow-up on receipts

For a `late_paid` receipt, resolution returns `id`, Indonesian `message`, `wait_date` (empty or YYYY-MM-DD in WIB) and `can_refund`. Offer waiting only for a nonempty date and submit `{"choice":"wait","date":"2099-01-02"}` with that exact date. Offer `{"choice":"refund"}` only when permitted. This records a full refund request for staff follow-up. It never transfers money or reserves stock. After a 409 or uncertain response, read progress again before offering any action. Never send a guest credential in a URL.

Order detail and history may include `payment_follow_up`. Use it only with the matching order status. Missing or unknown values retain the existing status guidance.

| Status | Follow-up | Customer guidance |
| --- | --- | --- |
| pending or expired | `contact_store` | Contact the store about the prior payment. Disable payment and repeat actions. |
| late_paid | `awaiting_stock` | The buyer agreed to wait for replacement stock. |
| late_paid | `refund_pending` | A refund was requested and awaits confirmation. |
| late_paid | `refund_failed` | Contact the store to follow up on the failed refund. |

Keep payment and repeat actions disabled for all `late_paid` orders. Only `refunded` confirms a refund. A status refresh can replace the follow-up with a final receipt.

## 4. DOKU Payment Flow & Universal Links

1. User taps **Bayar online (DOKU)** on checkout review.
2. App calls `POST /api/v1/checkout/quotes/{key}/reserve` (`payment_method: "doku"`) followed by `POST /api/v1/orders/{id}/pay`.
3. Go returns `payment_url` and `expires_at`. Only request payment for a pending receipt with `can_pay` and a future deadline. Recheck both deadlines before opening the browser. If either deadline is unavailable or elapsed, refresh the receipt. An expired hold can still have a payment to reconcile.
4. iOS opens `payment_url` in `SFSafariViewController` (or `ASWebAuthenticationSession`).
5. When DOKU redirects to `https://<domain>/orders/{id}/terima-kasih/{token}`, iOS intercepts the URL via **Universal Links** (or detects the redirect URL) and dismisses the browser sheet back into the native `OrderDetailView`.
6. `OrderDetailView` calls `POST /api/v1/orders/{id}/check-payment` (and refreshes `GET /api/v1/orders/{id}`) so the buyer sees confirmed payment immediately—even if DOKU's webhook arrives slightly before or after the redirect.

### Apple App Site Association (AASA)

Serve `GET /.well-known/apple-app-site-association` from Go with `Content-Type: application/json` (no redirects):

```json
{
  "applinks": {
    "details": [
      {
        "appIDs": ["<APPLE_TEAM_ID>.<IOS_BUNDLE_ID>"],
        "components": [
          { "/": "/orders/*/terima-kasih/*" },
          { "/": "/produk/*" },
          { "/": "/orders/*" }
        ]
      }
    ]
  }
}
```
