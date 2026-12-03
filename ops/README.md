# Deployment on gta

Run the commands below in an SSH session on `gta`. The deployed app listens on `127.0.0.1:8080`. Tailscale Serve forwards private HTTPS on port 8443 to that app.

## Find the phone URL and inspect deployment

```sh
tailscale serve status
systemctl status go-web-deploy.timer go-web-app.service
journalctl -u go-web-deploy.service -n 50 --no-pager
```

Use the HTTPS URL shown for the port 8080 backend on a phone connected to the tailnet.

The timer polls every two minutes. The [deployment script](deploy) checks CI for the current `main` commit and builds it before [activation](activate). The `/opt/go-web-app/releases/current` symlink identifies the active release. The service uses `/var/lib/go-web-app/notes.db` across releases, so schema changes must support the previous binary during rollback.

## Retry a rejected release

If the health check fails, activation restores the previous release when available and records the rejected SHA in `/opt/go-web-app/releases/failed`. Read the deployment logs above and the app logs before retrying:

```sh
journalctl -u go-web-app.service -n 50 --no-pager
cat /opt/go-web-app/releases/failed
```

A new `main` SHA is considered automatically. To retry the same SHA after fixing the cause, clear its marker and trigger deployment:

```sh
sudo rm /opt/go-web-app/releases/failed
sudo systemctl start go-web-deploy.service
```

Check the deployment log and reload the bookmarked page on your phone.

## Xendit order payments

Set `XENDIT_SECRET_KEY`, `XENDIT_WEBHOOK_TOKEN`, `XENDIT_BUSINESS_ID` and the canonical HTTPS origin `NARITA_PUBLIC_URL` in the service environment and restart. Use credentials from the same Xendit environment. Configure the Payment Session webhook URL as `<NARITA_PUBLIC_URL>/webhooks/xendit`. Xendit must be able to reach that callback over public HTTPS. The private Tailscale Serve address in this guide is reachable only from the tailnet. Configure a publicly reachable callback ingress before enabling production payments. Begin in test mode. Reserve a cart, pay using the hosted simulator, then open the order and verify its total and Lunas status. Resending the same completed event should leave stock and status unchanged. On a temporary callback failure, use Xendit's webhook delivery dashboard to retry.

### Late payment recovery

Configure the Xendit Refund webhook at `<NARITA_PUBLIC_URL>/webhooks/xendit/refund` with the same merchant webhook token. The server uses the V3 Refund API and the original payment ID. Enable refund permissions for the key and verify refund support for the payment channels enabled in checkout. For interrupted requests, open the order as staff and select **Periksa pengembalian dana di Xendit**. This looks up the original payment and verifies the amount and merchant reference. A failed or unsupported refund requires staff follow-up in the Xendit dashboard. Keep the order visible until the refund is confirmed.

## WhatsApp authentication

Provision an approved WhatsApp Business **authentication** template with a copy-code button. Configure the web service with its sender and template using a systemd drop-in with an `EnvironmentFile=` pointing to a protected file outside the checkout. Set these names there:

- `WHATSAPP_PHONE_NUMBER_ID` — the Meta sender phone number ID.
- `WHATSAPP_ACCESS_TOKEN` — a system user token authorized to send messages for the sender.
- `WHATSAPP_AUTH_TEMPLATE` — your approved authentication template name.
- `WHATSAPP_AUTH_LANGUAGE` — the approved template language (defaults to `id`).
- `WHATSAPP_GRAPH_VERSION` — optional Graph API version (defaults to `v27.0`).

Use HTTPS for sign-in outside loopback and preserve the browser's Host when reverse-proxying. Restart the service after changing its environment. If delivery is unavailable, the form reports the failure without starting a session. With your own authorized test recipient, open **Masuk**, request a code and verify it in the same browser.

A verified account starts as a customer. A trusted database administrator can grant an existing account a role using its international number without the plus sign (for example, `UPDATE accounts SET role='staff' WHERE phone='6281234567890';`). Valid roles are `customer`, `staff`, and `owner`. Check the target phone and the affected row count. Role changes apply to that account's existing sessions.

### Bon installment reconciliation

Use the same Xendit merchant, credentials, public origin and verified payment-session callback as prepaid checkout. On a customer's bon, **Periksa pembayaran Xendit** queries the saved session directly. An expired or canceled session releases its claim on the outstanding amount. When a callback is delayed, a completed matching session can post the receipt through this check. If the provider is unreachable, leave the link active and retry the check before collecting the same amount through another channel.

For paid-order alerts, configure the staff recipient in international format in `NARITA_STAFF_WHATSAPP`, an approved utility template name in `WHATSAPP_PAID_TEMPLATE`, and its locale in `WHATSAPP_ORDER_LANGUAGE` (defaults to `id`). The template takes one body parameter, the order number. Staff can always open **Akun → Siapkan pesanan** and reconcile an uncertain delivery against WhatsApp Business.

Customer fulfillment messages use the same sender and locale. Configure approved utility templates in `WHATSAPP_PICKUP_TEMPLATE` and `WHATSAPP_DISPATCH_TEMPLATE`, each accepting the order number as its single body parameter. A missing template leaves its alerts pending while configured templates continue sending.
