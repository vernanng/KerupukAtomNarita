# Deployment on gta

Run the commands below in an SSH session on `gta`. The deployed app listens on `127.0.0.1:8080`. Tailscale Serve forwards private HTTPS on port 8443 to that app.

## Submit a detached feature request

From your laptop, send the complete request on standard input and wait for the launcher to print the GTA run directory:

```sh
ssh gta '~/.local/bin/narita-feature' <<'REQUEST'
Implement issue #42. Verify the acceptance criteria and the GTA release.
REQUEST
```

Replace the example with your feature description or issue number. On GTA itself, use the same heredoc with `~/.local/bin/narita-feature` directly. Blank input exits with an error. The launcher fetches main, creates a private run directory and a dedicated Git worktree and branch, and starts Codex in detached tmux. Once the path appears you can close SSH. Keep that path to inspect the same run after reconnecting:

```sh
cd ~/.local/state/narita-features/run-XXXXXXXX  # substitute the printed path
tail -n 40 log
cat exit-code result                           # after the worker exits
```

The directory also holds the original `request` and the `checkout`. The exit code describes the worker process. Read `result` for the issue, PR, release evidence or access blocker.

Use an interactive project chat for [comparing UI previews and giving feedback](../README.md#request-a-ui-design-or-preview). Once the direction is chosen, you can submit its explicit delivery request to the detached launcher.

## Verify a merged release

Record the PR merge SHA and verify the **Go CI** push run for that SHA on main. The active `go-web-deploy.timer` polls every two minutes and the installed deploy script builds the current main revision after push CI passes. GTA’s installed activation wrapper probes the candidate’s `/checkout` in a private network with a temporary database. It activates a passing candidate through `narita-local.service` and checks the live checkout. That unit runs the current release against the persistent `/var/lib/go-web-app/notes.db`.

Run these read-only checks on GTA after the timer has polled:

```sh
systemctl is-active go-web-deploy.timer narita-local.service
readlink /opt/go-web-app/releases/current
journalctl -u go-web-deploy.service -n 50 --no-pager
curl -sS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/checkout
tailscale serve status
```

Match the active SHA to the merge SHA and confirm checkout returns 200. If a later main commit deployed first, verify that it contains the merge and record both SHAs. Use the private HTTPS URL shown for the port 8080 backend to check the affected read-only behavior. For a workflow change, inspect the merged instructions at the active revision and the live checkout health. Exercise writes, payments and messages only in a disposable environment. Record any failed push CI, held revision, access failure or rollback alongside the merge result.

For a homepage cart release, open `/?bulat=2&lonjong=1` on the private HTTPS URL. The sticky cart should show 3 kg. Open it and check that Bulat and Panjang subtotal Rp 240.000. Follow **Lanjut Pembayaran** to confirm the same quantities at `/checkout`. These pages use read-only GET requests. Stop before signing in, submitting a checkout form, or starting payment.

For a homepage hero release, check 465 px and 699 px for the picker directly below the hero and the full Moro Timur address in the footer. At 700 px, confirm the address is also visible in the hero.

For a shared branding or navigation release, select **Blog** with the same 3 kg cart and check that it shows the article list, then select **Order** to see the same cart. Open **Login** to confirm the account sign-in page loads with the cart still available via **Order**. Check signed-in layouts against a disposable preview database.

For a Blog release, start at `/?bulat=2&lonjong=1` on the private HTTPS URL. Select **Blog** and check the storefront’s gold heading, the soft-gold cards and the normal spacing after the sixth card at mobile and desktop widths. Use Tab to check visible focus on a card link. Follow all six article links, check the gold title panel and cream reading area, and use the red **Kembali ke Blog Narita** link each time. Confirm that the index and articles have only local links and asset URLs, each article loads its captioned image with descriptive alt text, and **Order** still shows the 3 kg cart. An unknown article should return 404. These checks use read-only navigation.

For an image release, check the homepage, Order and all six Blog articles on the private HTTPS URL. Confirm that the images load at their original dimensions and that the five old photo URLs still return the same bytes as their `.webp` counterparts with `Content-Type: image/webp`. For example, request `/static/pesan-pack.jpg` and `/static/pesan-pack.webp`. A missing image such as `/static/missing.webp` should return 404. Verify the 3 kg cart at checkout using the read-only homepage cart steps above.

## Retry a rejected release

If the health check fails, activation restores the previous release when available and records the rejected SHA in `/opt/go-web-app/releases/failed`. Read the deployment logs above and the app logs before retrying:

```sh
journalctl -u narita-local.service -n 50 --no-pager
cat /opt/go-web-app/releases/failed
```

A new `main` SHA is considered automatically. The following manual recovery is for an operator explicitly retrying a rejected release. To retry the same SHA after fixing the cause, clear its marker and trigger deployment:

```sh
sudo rm /opt/go-web-app/releases/failed
sudo systemctl start go-web-deploy.service
```

Check the deployment log and reload the bookmarked page on your phone.

## Xendit order payments

Set `XENDIT_SECRET_KEY`, `XENDIT_WEBHOOK_TOKEN`, `XENDIT_BUSINESS_ID` and the canonical HTTPS origin `NARITA_PUBLIC_URL` in the service environment and restart. Use credentials from the same Xendit environment. Configure the Payment Session webhook URL as `<NARITA_PUBLIC_URL>/webhooks/xendit`. Xendit must be able to reach that callback over public HTTPS. The private Tailscale Serve address in this guide is reachable only from the tailnet. Configure a publicly reachable callback ingress before enabling production payments. Begin in test mode. Reserve a cart, pay using the hosted simulator, then open the order and verify its total and Lunas status. Resending the same completed event should leave stock and status unchanged. On a temporary callback failure, use Xendit's webhook delivery dashboard to retry.

### Late payment recovery

Configure the Xendit Refund webhook at `<NARITA_PUBLIC_URL>/webhooks/xendit/refund` with the same merchant webhook token. The server uses the V3 Refund API and the original payment ID. Enable refund permissions for the key and verify refund support for the payment channels enabled in checkout. For interrupted requests, open the order as staff and select **Periksa pengembalian dana di Xendit**. This looks up the original payment and verifies the amount and merchant reference. A failed or unsupported refund requires staff follow-up in the Xendit dashboard. Keep the order visible until the refund is confirmed.

## Account sign-in

Email/password is available without a provider. Email sign-up creates a customer account and treats the normalized address as a local login identifier. There is no mailbox verification, automatic email-based identity linking or email reset endpoint. Passwords use salted Argon2id and request limits by email and network peer. Run the account and checkout smoke tests in a disposable database with `go test ./internal/httpserver -run 'Test(Email|Google|Login)'`. They use locally signed mock Google responses.

The Mac coordinator owns the Google web client and its configuration. Google is disabled by default. When the coordinator has verified callback readiness and the account transition, use the protected service environment to configure `NARITA_GOOGLE_LOGIN_ENABLED=true`, `NARITA_GOOGLE_CLIENT_ID` and `NARITA_GOOGLE_CLIENT_SECRET`. Use the canonical origin in `NARITA_PUBLIC_URL`, with no trailing slash. The callback is that origin plus `/masuk/google/callback`. The known local entries are `http://127.0.0.1:19481/masuk/google/callback` and `http://127.0.0.1:19482/masuk/google/callback`. The GTA callback is `https://gta.tail2a29a7.ts.net/masuk/google/callback`. The app uses the verified Google subject as the identity and discards the email claim. Preserve the original Host through the proxy and keep callback query strings out of access logs. Validate the exact production callback in a coordinator-controlled test before merging. A `redirect_uri_mismatch` leaves the release on hold.

### Legacy account recovery

Ask anyone who still has a session to link a method from **Akun**. For a signed-out account, have the claimant open **Pulihkan akun lama**, choose email/password or Google, then show you the reference in their browser. Confirm ownership independently against the established legacy contact and your customer records, or in person using established records. Verify staff and owners through an established administrator channel. Treat the reference as a lookup only. A claimed phone number, email address, order number, or a forwarded screenshot alone is insufficient. The claimant creates and enters their own password or signs in to Google in their browser.

After verifying the original account ID and the exact request from the claimant's browser, use the account-recovery executable with a restricted operator account and the intended existing SQLite file. The tool prints only the reference and target account ID. For example, on a disposable copy containing an unexpired request 12 for account 34:

```sh
go build -o /tmp/narita-account-recovery ./cmd/account-recovery
/tmp/narita-account-recovery -db /tmp/narita-preview.db -request 12 -account 34
```

The same reference cannot be approved twice. Expired requests, occupied login identities, and changes to an already linked method are rejected. After approval, ask the claimant to return to **Login** and sign in. For a role change, a trusted database administrator verifies the account ID, sets its role to `customer`, `staff` or `owner`, and checks the affected row. Role changes apply to existing sessions.

### Authentication cutover and rollback

Before merging, confirm the exact Google callback works, inventory privileged accounts and agree how they retain access. Rehearse linking and recovery on a disposable database and take a consistent SQLite backup before activation. The migration copies the original account IDs, numbers, roles and references. Existing sessions and the old challenge table stay in the database for the pre-cutover binary. The current server does not create or redeem WhatsApp authentication challenges.

The previous binary can restart against the upgraded legacy database before new accounts are created. After sign-up creates accounts without a legacy number, the previous binary cannot sign those users in, and its staff/WhatsApp readers do not support missing legacy phone values or order-specific contacts. Use a data-preserving forward fix after sign-ups. If Google alone is failing, set `NARITA_GOOGLE_LOGIN_ENABLED=false` on the new binary to retain email sign-in, linked accounts, active sessions and order handling while the coordinator corrects the callback. Never restore an earlier database over post-cutover orders.

### Bon installment reconciliation

Use the same Xendit merchant, credentials, public origin and verified payment-session callback as prepaid checkout. On a customer's bon, **Periksa pembayaran Xendit** queries the saved session directly. An expired or canceled session releases its claim on the outstanding amount. When a callback is delayed, a completed matching session can post the receipt through this check. If the provider is unreachable, leave the link active and retry the check before collecting the same amount through another channel.

For paid-order alerts, configure the WhatsApp Business sender using `WHATSAPP_PHONE_NUMBER_ID` and `WHATSAPP_ACCESS_TOKEN` in the protected environment. `WHATSAPP_GRAPH_VERSION` is optional. Configure the staff recipient in international format in `NARITA_STAFF_WHATSAPP`, an approved utility template name in `WHATSAPP_PAID_TEMPLATE`, and its locale in `WHATSAPP_ORDER_LANGUAGE` (defaults to `id`). The template takes one body parameter, the order number. Staff can always open **Akun → Siapkan pesanan** and reconcile an uncertain delivery against WhatsApp Business.

Customer fulfillment messages use the same sender and locale. Configure approved utility templates in `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE`, each accepting the order number as its single body parameter. A missing template leaves its alerts pending while configured templates continue sending. Orders without a WhatsApp contact remain visible in the account and staff order lists. They do not block the notification queue.
