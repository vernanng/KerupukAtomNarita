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

### Xendit order payments

Set `XENDIT_SECRET_KEY`, `XENDIT_WEBHOOK_TOKEN`, `XENDIT_BUSINESS_ID` and the canonical HTTPS origin `NARITA_PUBLIC_URL` in the service environment and restart. Use credentials from the same Xendit environment. Configure the Payment Session webhook URL as `<NARITA_PUBLIC_URL>/webhooks/xendit`. Begin in test mode. Reserve a cart, pay using the hosted simulator, then open the order and verify its total and Lunas status. Resending the same completed event should leave stock and status unchanged. On a temporary callback failure, use Xendit's webhook delivery dashboard to retry.

### Late payment recovery

Configure the Xendit Refund webhook at `<NARITA_PUBLIC_URL>/webhooks/xendit/refund` with the same merchant webhook token. The server uses the V3 Refund API and the original payment ID. Enable refund permissions for the key and verify refund support for the payment channels enabled in checkout. For interrupted requests, open the order as staff and select **Periksa pengembalian dana di Xendit**. This looks up the original payment and verifies the amount and merchant reference. A failed or unsupported refund requires staff follow-up in the Xendit dashboard. Keep the order visible until the refund is confirmed.
