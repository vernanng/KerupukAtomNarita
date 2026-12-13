# Run the Narita store

Open **Masuk** and use the configured owner’s Google account. The verified owner lands in **Admin Console** at `/admin`. In the console, select **Narita** to return to the overview. Buyers manage their orders through **Akun** on the storefront. [Owner access setup and recovery](../ops/README.md#managed-owner-and-staff-access)

## Prepare and hand over orders

**Admin Console** shows operational summary cards for **Needs attention**, **Store pickup**, **Delivery & ports**, and **Online stock**, along with the five oldest actionable tickets. Use **Store pickup** for pickups at the shop or **Delivery & ports** for other destinations without losing your place on the page. **All** restores the combined queue. Each view shows the five oldest matching tickets with customer label, ready badge when packed, varieties and weights. Select a ticket to open its quick-action popup dialog directly over the console (or use **Open full page** to inspect it in the full queue). **Prepare orders** opens the full queue. The **Online stock** panel shows the stock available per variety (in 0.5 kg steps, shared across 500 g and 1 kg packs) with stock-level indicators (`Sold out` at `0 kg`, `Low` at `0.5–5 kg`). If either list fails to load, use its direct link to retry. Only a successful empty queue shows “You’re all caught up.”

Start in **Needs attention** or choose **Prepare orders** in the top navigation bar (or **Menu** on narrow screens). Find the customer by registered name or Narita account number, then check the saved items, total, WhatsApp contact, and fulfillment method. **Order history** contains completed orders and canceled pickups. Preserve the saved shipping details on existing Moro delivery orders.

| Order | When packed | When handed over |
| --- | --- | --- |
| Prepaid pickup | **Ready for pickup** | **Record pickup** |
| Pay at pickup | **Ready for pickup** | **Record payment and pickup** after receiving the total and handing over the goods |
| Delivery | Prepare the parcel for its saved destination | **Dispatched** after giving it to the carrier |

For an uncollected, unpaid pickup, use **Cancel order** to release stock. Repeated fulfillment actions preserve the original handover and payment record. With the relevant WhatsApp Business templates configured, Narita queues customer notifications using the order’s saved contact. If a send is unconfirmed, review its status before contacting the buyer again. [Notification configuration](../ops/README.md#order-and-fulfillment-notifications)

## Update online stock

Open **Online stock** in the navigation bar or **Edit stock** from the overview. Enter the unreserved kilograms available for new online orders in `0.5 kg` steps (shared by 500 g and 1 kg packs; or use the `+0.5`, `−0.5`, `+1`, `−1`, `+5`, `−5` steppers when JavaScript is active) and choose **Save**. Changes you make save together. If an expired hold returns stock above the normal input limit, you can keep or reduce that balance, but not increase it. If a different edit or order reservation has changed one of those stock quantities in the meantime, the page displays the current values so you can review and try again.

In the Android owner console, stock adjustments count 500 g packs. Update older Android versions or use the web console to save stock. Older apps can still read stock in whole kilograms.

## Settle existing records

Bon is retired. The former environment flag cannot enable new requests, credit limits or approvals. Historical Bon tables and payment holds are retained for settlement. The verified owner can open `/admin/bon` directly for existing records. A customer with records can still use `/bon`. Empty archives return 404. Check identity and the saved pickup number before acting.

Cancel old unapproved requests. For a previously reserved pickup, record an actual handover or cancel it to release its online reservation. Settle an outstanding balance using a verified receipt. DOKU callbacks and reconciliation continue to apply to historical payments. Never record the same receipt twice.

## Resolve a late payment

A paid order that has insufficient stock appears in the owner’s queue. Open the order to offer a date. The buyer uses **Lihat pilihan penyelesaian** to accept waiting or request the full refund, including delivery. After the buyer accepts a date, choose **Allocate replacement stock** when every variant can be filled. An insufficient allocation keeps the customer’s choice and leaves all stock quantities as they were. A refund becomes final after provider verification.

## Meta Conversions API diagnostics

Open **Meta CAPI** (`/admin/meta`) from **Admin Console** to check Pixel, access token, Graph API version, and public-origin readiness, send a test event with a required Meta Test Event Code, and inspect recent Conversions API dispatches (`events_received`, `fbtrace_id`, and any error detail). Paid-only `Purchase` events fire once when DOKU verifies payment or when staff choose **Record payment and pickup** on a pay-at-pickup order, provided Meta measurement was enabled for the order and attribution was not revoked. [Meta measurement setup](../ops/README.md#meta-measurement)

## WhatsApp Inbox and API

Open **WhatsApp Inbox** (`/admin/whatsapp/inbox`) from **Admin Console** (or switch between **Inbox**, **Phonebook**, and **API & Campaigns**) to read customer messages and inline attachments sent to Narita's Cloud API number, filter **Unread** or **Phonebook** contacts, export any contact as `.vcf` to your phone, insert or manage quick-reply snippets, inspect linked Narita orders, send read receipts, upload JPEG/PNG images or PDFs, quote specific messages, and send Narita's Moro pickup location pin while Meta's 24-hour customer service window is open. The inbox refreshes automatically every 5 seconds while open without interrupting your reply draft, file picker, or phonebook/template drawers. When 24 hours have passed since the customer's last inbound message, free-form text, media, and location replies are blocked until the customer replies again; you can send an approved template right from the thread drawer (or from `/admin/whatsapp`) to invite a reply.

## Manage owner access and Google Products

**Google Products** (`/admin/google`) in the navigation bar summarizes configuration readiness across Search Console verification and `/grosir` indexing, Merchant Center feeds (Moro pickup, nationwide Pos Indonesia Pos Reguler, and optional local inventory), GA4 Measurement Protocol funnel events (`add_to_cart`, `view_cart`, `begin_checkout`, `add_payment_info`, and deduplicated `purchase`), Google Ads conversion targets, Google Sign-In OAuth callback URLs, and Business Profile / Maps coordinates. It also provides a `/debug/mp/collect` validation tool for testing GA4 Measurement Protocol payloads.

**Owner access** in the navigation bar shows the current access configuration. With `NARITA_ADMIN_EMAIL` set, only the verified Google account for that address can use the owner console. Other users retain their customer accounts. The owner can set or change an owner password of at least 15 characters during the ten minutes following Google verification. This ends other owner sessions. Use the [access runbook](../ops/README.md#account-sign-in) for legacy owner grants, staff session revocation, and account recovery.
