# Accounts, messaging and payments

## Account sign-in

Email/password works with Google and Facebook disabled. The sign-up form creates a customer account under a local email login, with a name, WhatsApp contact and a minimum eight-character password. Narita hashes passwords with Argon2id and limits login attempts. Claimant recovery uses the operator flow below. For a known email collision during Google or Facebook sign-in, sign in to the existing account and use the explicit link under **Akun**.

```sh
go test ./internal/httpserver -run 'Test(Email|Google|Facebook|Login|ExclusiveAdmin|FirstAdmin|Preview(Google|Facebook))'
```

### Google sign-in activation

Use credentials from one Google OAuth **Web application** client and set `NARITA_GOOGLE_LOGIN_ENABLED=true`, `NARITA_GOOGLE_CLIENT_ID`, `NARITA_GOOGLE_CLIENT_SECRET` and the canonical `NARITA_PUBLIC_URL`. Keep the client secret in the protected server environment. The normal redirect URI is the canonical origin plus `/masuk/google/callback`. Authorize that exact URI and give the intended accounts access through the client's consent screen. Preserve the original Host through the proxy and keep OAuth callback query strings out of access logs. [Google web server OAuth setup](https://developers.google.com/identity/protocols/oauth2/web-server)

After changing settings, restart the intended preview and verify **Lanjutkan dengan Google** on the canonical address. A valid first Google customer sign-in asks the shopper for a name and Indonesian WhatsApp number (stored in `registration_contacts`, while leaving `accounts.phone` empty), and returning incomplete customer accounts are directed to `/masuk/profil`. A returning complete sign-in should reopen the intended cart or page. If Google reports a redirect mismatch, compare the request URI with the client configuration. When investigating provider trouble, email sign-in remains available.

### Google in the disposable preview

Keep the private test web-client values in the primary checkout's Git-ignored `.env` with permissions `0600`. The launcher builds the checkout and starts it with a disposable database. HTTPS loopback previews share the test callback URL `https://127.0.0.1:3000//masuk/google/callback` and complete the session against their own database. Register that string exactly, including the double slash. [MacBook preview setup](../../CONTRIBUTING.md#run-a-macbook-preview)

### Facebook sign-in activation

Use credentials from a Meta app configured with the consumer **Authenticate and request data from users with Facebook Login** use case (with `public_profile` and `email` permissions, not **Facebook Login for Business**). Set `NARITA_FACEBOOK_LOGIN_ENABLED=true`, `NARITA_FACEBOOK_APP_ID`, `NARITA_FACEBOOK_APP_SECRET`, and the canonical `NARITA_PUBLIC_URL`. Keep the app secret in the protected server environment. The normal redirect URI is the canonical origin plus `/masuk/facebook/callback`. First-time Facebook sign-in requires the shopper's name and Indonesian WhatsApp number (`registration_contacts`), and returning incomplete customer accounts are directed to `/masuk/profil`. Facebook sign-in is customer-only; owner and staff access remains pinned to Google (`NARITA_ADMIN_EMAIL`). [Facebook Login manual flow](https://developers.facebook.com/docs/facebook-login/guides/advanced/manual-flow/)

### Facebook in the disposable preview

Store `NARITA_FACEBOOK_APP_ID` and `NARITA_FACEBOOK_APP_SECRET` in the primary checkout's `.env` (`0600`). When both are set (and `NARITA_FACEBOOK_LOGIN_ENABLED` is not `false`), `ops/local-preview` enables Facebook sign-in and `cmd/server` shares `https://127.0.0.1:3000/masuk/facebook/callback` across loopback HTTPS previews. Register `https://127.0.0.1:3000/masuk/facebook/callback` under **Valid OAuth Redirect URIs** in the Meta app's Facebook Login settings.

To roll back Facebook sign-in without affecting orders, email login, or Google sign-in, set `NARITA_FACEBOOK_LOGIN_ENABLED=false` and restart the server.

### Customer names and historical credit

New Bon credit is retired. Remove the obsolete `NARITA_BON_REQUESTS_ENABLED` setting from deployment configuration. Existing records and payment reconciliation remain intact. Verify identity before settling a historical pickup.

### Managed owner and staff access

Set `NARITA_ADMIN_EMAIL` to the sole administrator's Google-hosted mailbox. A valid setting takes precedence over the legacy `NARITA_OWNER_EMAIL`. A malformed value stops startup. The first verified sign-in pins the Google subject to the Narita account and ends earlier sessions on a promoted account. A matching mailbox on another Google subject cannot claim that binding. The owner can enroll a password of at least 15 characters from **Owner access** shortly after fresh Google sign-in. Enrolling or replacing it ends the other owner sessions.

An unauthenticated `GET /admin/akses` redirects to sign-in. An ordinary signed-in customer receives HTTP 403. Verify the exact mailbox, pinned subject and existing bindings on a protected copy before changing a privileged login.

- If a password credential on another account already owns the mailbox, verify its holder and an unused replacement address independently. Rehearse changing only the conflicting login and expiring that account's sessions and pending requests while retaining its account ID and business records.
- If a Google subject already links to the wrong account, establish a working alternate login for that account and confirm both identities. On a backed-up maintenance copy, test detaching only that Google subject and expiring that account's sessions. Verify both resulting sign-ins and the retained data before any service change.
- For a lost owner password, sign in through the pinned Google identity and enroll a replacement. For a permanently lost Google identity, use the established owner channel to verify the replacement administrator, take a consistent backup, and retire the old managed binding, password and sessions through an authorized maintenance procedure.

### iOS password recovery

Use **Akun → Lupa kata sandi?** for an existing customer email login. The customer enters a new password privately and saves the reference before leaving the screen. A reference alone proves nothing. Verify identity in person or through an independently established channel and match the customer to the account ID in shop records. Have them show the exact reference generated by their own request. Reject forwarded references. Never ask for a password.

After verification, use the existing account-recovery tool with the verified customer ID and the 24-character reference. Use the migrated database and matching binary.

```sh
go build -o .preview/recovery/narita-account-recovery ./cmd/account-recovery
.preview/recovery/narita-account-recovery -db "$DB" -account "$VERIFIED_ID" -reset "$REFERENCE"
```

Approval replaces the password, signs out all sessions and voids other pending password resets for this account. Ask the customer to sign in again. Unknown, privileged, mismatched, used or expired references cannot be approved. If the reference is lost or older than 24 hours, have the customer start again. Use `-request` only for legacy linking below.

Migration 045 adds a reset table and credential cleanup triggers. The previous binary can use the upgraded database but cannot accept or approve password resets. Rolling back the app does not reverse approvals.

### Legacy account recovery

A customer with an active session can link another method from **Akun**. A signed-out legacy claimant can request recovery from **Pulihkan akun lama**, choosing email/password, Google, or Facebook. Ask the claimant to enter their own credentials and show the reference. Use the reference to locate the request. Verify the original account ID independently against established shop records or in person. Verify privileged identities through an established owner channel.

Run the recovery tool on the intended existing database only after matching the specific request to the verified legacy account. This example uses synthetic IDs.

```sh
go build -o .preview/recovery/narita-account-recovery ./cmd/account-recovery
.preview/recovery/narita-account-recovery -db .preview/recovery/source.db -request 12 -account 34
```

The tool rejects expired or previously approved requests, occupied credentials and attempts to change an already linked method. After approval, the claimant signs in from **Masuk**.

### Authentication cutover and rollback

Before a sign-in change, verify the callback on a disposable copy and record how privileged operators retain access. Keep the account IDs, linked login methods, session history and business records together. Earlier WhatsApp-authentication builds expect a legacy phone number and can fail for customers created after the newer signup flow. Recover forward once those accounts exist. For a failure limited to Google, disabling `NARITA_GOOGLE_LOGIN_ENABLED` on the current build preserves email sign-in and order handling.

### WhatsApp Cloud API and Marketing Messages API

Inbox messages and STOP requests must match the configured receiving phone number ID. A failed consent write returns HTTP 500 so the signed delivery can be retried.

Narita routes approved WhatsApp templates by Meta category to remain ready for Meta's October 13, 2027 Cloud API marketing sunset:

- **Utility, authentication, and service templates** route to Cloud API `POST /{version}/{phone_number_id}/messages`.
- **Marketing templates** — including utility templates reclassified to `marketing` by Meta — route to the Marketing Messages API `POST /{version}/{phone_number_id}/marketing_messages`.

Set `WHATSAPP_PHONE_NUMBER_ID` and a permanent System User `WHATSAPP_ACCESS_TOKEN` for the approved Business sender, and optionally set `WHATSAPP_WABA_ID` (or `WHATSAPP_MESSAGING_ID`) so `/admin/whatsapp` can inspect live Meta template approval statuses. Set `NARITA_STAFF_WHATSAPP` to the staff recipient in international or Indonesian mobile format and `WHATSAPP_PAID_TEMPLATE` to the approved paid-order utility template. Configure `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE` for the respective customer messages. Each order template takes the order number as its single body parameter. The locale uses `WHATSAPP_ORDER_LANGUAGE` and defaults to `id`. The Graph version override (`WHATSAPP_GRAPH_VERSION`) is optional and defaults to `v27.0`.

For marketing campaigns on `/marketing_messages`, accept Meta's Marketing Messages API terms in Business Manager and optionally set `WHATSAPP_MARKETING_TEMPLATE`, `WHATSAPP_MARKETING_API_ENABLED` (`true` by default), `WHATSAPP_MARKETING_PRODUCT_POLICY` (`CLOUD_API_FALLBACK` by default, or `STRICT` once MM API onboarding is active), and `WHATSAPP_MESSAGE_ACTIVITY_SHARING` (`true`/`false`). Campaign sends also support a per-message TTL between `43200` and `2592000` seconds.

Configure `WHATSAPP_MARKETING_TEST_RECIPIENTS` as a comma-separated list of authorized international or Indonesian mobile numbers before running single-recipient campaign tests. An empty list disables this audience. The test list can include numbers with no consent history, and the sender blocks numbers with an explicit opt-out or an unreadable consent record. Opted-in campaigns save all eligible recipients with the campaign in one SQLite transaction, and check the latest consent immediately before dispatch. The worker continues queued delivery after browser disconnects or server restarts. Queued delivery pauses when marketing is disabled, credentials are missing, the configured sender differs from the campaign sender, or the server is running a DOKU Sandbox preview.

Open **Unconfirmed campaign deliveries** to find uncertain messages, including older ones outside the recent delivery log. Check the provider's delivery history before sending again. A provider timeout or a failed outcome save can leave delivery unconfirmed. The worker never sends that row twice. If the outcome update fails after Meta returned an ID, the worker records that ID in the message's reconciliation note when SQLite is available. If the note could not be saved, search the server log for the local message ID. Older campaign records remain visible with the counts saved by the previous server. Old queued rows do not become eligible for automatic dispatch.

To receive inbound customer messages, delivery receipts (`sent`, `delivered`, `read`, `failed`), automatic `template_category_update` reclassifications, and inbound `STOP` / `BERHENTI` opt-outs, configure `WHATSAPP_WEBHOOK_VERIFY_TOKEN` and `WHATSAPP_APP_SECRET`, point Meta's webhook callback URL to `https://<public-origin>/webhooks/whatsapp`, and subscribe to the `messages`, `template_category_update`, and `message_template_status_update` fields. Narita verifies `GET` subscription challenges with constant-time token comparison and `POST` payloads using `X-Hub-Signature-256` HMAC-SHA256.

Use **Admin Console → WhatsApp Inbox** (`/admin/whatsapp/inbox`) to read inbound customer messages received on the API sender (`+62 898-3703-325`), view or download inbound and outbound attachments via `/admin/whatsapp/inbox/media/{mediaID}`, inspect linked Narita orders, send read receipts (`POST /admin/whatsapp/inbox/read`), reply with free-form text or uploaded JPEG/PNG images (max 5 MB) / PDF documents (max 10 MB) (`POST /admin/whatsapp/inbox/reply`), quote-reply specific thread messages, send Narita's verified Moro store location pin (`POST /admin/whatsapp/inbox/location`) inside Meta's 24-hour customer service window, insert or manage SQLite quick-reply snippets (`POST /admin/whatsapp/inbox/quick-replies`), manage the SQLite customer phonebook (`POST /admin/whatsapp/inbox/contact`) with RFC `.vcf` contact export (`GET /admin/whatsapp/inbox/contact/vcard`), and send approved utility or opted-in marketing templates directly from any thread (`POST /admin/whatsapp/inbox/template`, including when the 24-hour window is closed). While the inbox tab is visible, it polls the local Narita server every 5 seconds for new webhook updates without calling Meta. Use **Admin Console → WhatsApp API** (`/admin/whatsapp`) to run **Test Meta connection** (`POST /admin/whatsapp/check`), review configuration readiness and live template approval statuses, adjust template category routing, manage opted-in shoppers, send marketing campaigns, and inspect delivery and webhook logs. Use **Admin Console → Prepare orders** to reconcile uncertain order notifications. A missing order template leaves eligible messages pending while configured templates continue. The WhatsApp link used for storefront inquiries is configured independently through `NARITA_PREORDER_WHATSAPP`, using the shop's confirmed Indonesian mobile number in international format.

## DOKU Sandbox preview

Use a private loopback preview with a disposable database and synthetic identities and stock. The launcher reads the matched Sandbox client ID and secret from the protected primary `.env`, uses a local HTTPS shopper return, and enables private signed inquiry. It starts a separate database by default and accepts an existing disposable file as a second positional argument after the port.

```sh
sh ops/local-preview --doku-sandbox 19982
go test ./internal/httpserver -run '^TestDoku' -v
```

With private inquiry, the application disables inbound DOKU notifications and checks the saved attempt when the owner selects **Recheck with DOKU** or when the shopper selects **Periksa status pembayaran** on the order or thank-you return page (15-second shopper cooldown). Order Checkout requests (`POST /checkout/v1/payment`) include per-transaction `customer` contact details (when at least one of email or phone is valid, without enabling DOKU's `collect_customer` form) and `order.line_items` (product variants plus shipping when `shipping_fee > 0`, or a single installment item for Bon payments) for hosted checkout display and DOKU Dashboard reconciliation; if DOKU rejects optional metadata with HTTP 400, the client logs a redacted notice and retries once with the minimal order payload under the same `Request-Id`. Order returns from DOKU land on a signed per-attempt `/orders/<id>/terima-kasih/<token>` URL so browsers returning without session/guest cookies still see a redacted Bahasa Indonesia thank-you confirmation instead of `/masuk?next=%2Forders%2F<id>`, while owning sessions redirect to `/orders/<id>?terima_kasih=1`. In hosted Checkout, choose **DOKU Virtual Account**, enter the issued number in DOKU's simulator, wait at least 60 seconds after payment, then recheck (or use **Periksa status pembayaran** after 15 seconds). Verify that the saved invoice, original request reference and IDR amount match. Repeat the check and compare the receipt and stock or remaining Bon balance. A browser return can show pending before the signed status is recorded. [Sandbox simulator](https://sandbox.doku.com/gtw-config-v2/simulator) · [Non-SNAP status inquiry](https://developers.doku.com/get-started-with-doku-api/check-status-api/non-snap)

For a direct sandbox launch, `NARITA_DOKU_MODE=sandbox` requires a loopback listener and explicit database file. Use only matched `DOKU_SANDBOX_CLIENT_ID` and `DOKU_SANDBOX_SECRET_KEY`. Set `DOKU_SANDBOX_RETURN_ORIGIN` to the shopper's private origin and `DOKU_SANDBOX_PRIVATE_INQUIRY=true` for HTTPS private inquiry. Use a reachable HTTPS ingress that forwards only `POST /webhooks/doku` if commissioning notifications separately, and set `DOKU_SANDBOX_CALLBACK_READY=true` once that path is configured. The optional `DOKU_API_BASE_URL` must match `https://api-sandbox.doku.com`. With no configured Sandbox credentials, online payment remains unavailable and store pickup can use payment at collection. [DOKU notification configuration](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url)

If a payment method fails, use the hosted page's retry or alternative method when available. If its state is unclear, recheck the existing attempt and confirm expiration before creating a replacement. For an eligible late sandbox payment, test the wait or full-refund flow and keep the refund activity reference. A successful Virtual Account inquiry without currency may use the saved IDR evidence when the service, channel and original transaction match exactly. An explicit mismatch and ambiguous refund evidence require review. [DOKU refund workflow](https://docs.doku.com/get-started/manage-business/manage-finances/refund)

## DOKU production configuration

If logs show `DOKU reported invalid_signature`, compare the production Client ID and Secret Key with the same business under **Integrations → API Keys** in DOKU. Check the signed request target, timestamp and body digest. Keep secrets and raw responses out of logs. After correcting configuration, restart the service and retry from the same unexpired order at least 60 seconds after the previous attempt. For an expired order, check payment status before placing a replacement. Verify the hosted amount and separately confirm settlement through signed evidence.

Commission production only on the intended public HTTPS storefront with its own SQLite database and protected server environment. Set `NARITA_DOKU_MODE=production`, the matched `DOKU_PRODUCTION_CLIENT_ID` and `DOKU_PRODUCTION_SECRET_KEY`, and the canonical `NARITA_PUBLIC_URL` without a path or port. Register the exact `/webhooks/doku` URL for the enabled merchant channels. Forward the original request body, path and signature headers. Set `DOKU_PRODUCTION_CALLBACK_READY=true` after the route and merchant settings are in place. The optional API override must match `https://api.doku.com`. Verify the actual hosted redirect and notification delivery before releasing online payment. [DOKU backend integration](https://developers.doku.com/accept-payments/doku-checkout/integration-guide/backend-integration) · [DOKU notification configuration](https://developers.doku.com/get-started-with-doku-api/notification/setup-notification-url)

Narita verifies provider signatures and correlates evidence to the saved merchant, request, invoice, currency and amount. The hosted Checkout redirect is limited to the selected environment. A payment-enabled database is bound to its DOKU environment. Preserve the original environment when reconciling pending attempts, and use separate databases and backups for Sandbox and production. The Mac preview launcher supports the disabled-payment and Sandbox modes. Production supports signed status inquiries.
