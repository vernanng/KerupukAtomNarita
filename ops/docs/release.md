# Release and deployment

## Verify a merged release

1. Record the merged revision and the **Go CI** push run for that revision. Confirm that `go-ci` and **Narita verification** passed, including each selected native suite. If a later push cancels the run, confirm the later successful revision contains the merge.
2. Build the merged checkout on the MacBook. Start a loopback preview with synthetic data in an ignored `.preview/<name>` directory. Use the resizable toolbar to exercise the changed path at desktop and phone widths. Check an ordinary link or form submission when the workflow supports it.
3. For checkout, place a mixed order on the disposable database and compare its stored total, quantities and stock movements with an independent calculation. For payment changes, verify the saved receipt and repeat the provider response or form submit to check that it applies once.
4. For a migration, take a consistent copy of the preceding schema with representative records. Start the candidate on the copy and verify earlier orders, quotes, payment references and Bon balances. Run `PRAGMA foreign_key_check` on the copy. Check whether the preceding binary can still start and serve the flows it supports.
5. For mobile API changes, record the [contract tests](../../CONTRIBUTING.md#mobile-response-fixtures) and exercise the changed flow on each affected app against a disposable server. Check failure and retry behavior. Record unavailable platforms as unverified and resolve failures before accepting the release. Obtain separate owner authorization before deployment.

The build uses the Go pin in `go.mod`. The server startup log reports the actual SQLite version. Run the full suite, then the checks relevant to the changed behavior.

```sh
go test ./...
go test ./internal/httpserver -run 'Test(GuestCheckout|ShopperCheckoutAndFulfillment|UnavailableCheckoutPreservesOrdersAndStock|CheckoutRequiresWhatsApp|RegionalCheckoutPersistsShipping|MoroPayAtPickup|BatamCheckout)$'
go test ./internal/httpserver -run '^TestQuickOrder'
go test ./internal/sqlite -run '^TestEmbeddedEngineVersion$' -v
```

A two-kilogram Bulat and one-kilogram Panjang cart should total Rp 360.000 before fees (and 1 × 500 g Bulat costs Rp 60.000). Set disposable stock before exercising reservation. For Batam, verify the 20 kg (including mixed 500 g + 1 kg packs) and 40 kg fees and see that 21 kg or 19.5 kg is ineligible; for Kantor Pos, verify 500 g–50 kg whole-kg ceiling billing (500 g -> 1 kg, 1.5 kg -> 2 kg) and 50.5 kg rejection. Use the synthetic tests for a stock conflict, expired quote, unpaid pickup and repeat submission. Check provider commissioning separately on a host configured for the chosen environment.

## Sync the primary checkouts

In the primary MacBook checkout, inspect the branch and working tree, then fetch the current `main`. On a clean local `main` that is an ancestor of the fetched revision, fast-forward and verify the result. Leave in-progress branches and worktrees available.

```sh
git status --short --branch
git fetch origin main
git merge-base --is-ancestor HEAD origin/main
git merge --ff-only origin/main
git rev-parse HEAD
```

## Pure Go public HTTPS

`cmd/server` can terminate public HTTPS directly using Go `net/http` and `golang.org/x/crypto/acme/autocert` while continuing to serve the `-addr` loopback listener for Tailscale Serve and deploy health checks. Pass all four required flags (`-https-addr`, `-http-addr`, `-acme-hosts`, `-acme-cache`) plus optional `-acme-email`; these flags are mutually exclusive with `-tls-cert`/`-tls-key`.

- `-http-addr` serves ACME HTTP-01 challenges under `/.well-known/acme-challenge/` and issues `308` HTTPS redirects only for whitelisted `-acme-hosts` (`404` for unknown or IP `Host` headers).
- `-https-addr` enforces TLS 1.2+ and caches automatic Let’s Encrypt certificates in `-acme-cache` (`0700`).
- When running an unprivileged systemd service on ports `80`/`443`, grant `AmbientCapabilities=CAP_NET_BIND_SERVICE` and `CapabilityBoundingSet=CAP_NET_BIND_SERVICE`.

```sh
go test -v ./cmd/server
```

## GTA operations archive

GTA deployments were retired on 8 December 2026. The existing storefront uses its pinned release on `127.0.0.1:8080`, with private HTTPS forwarded by Tailscale Serve on ports 443 and 8443. The canonical Google sign-in origin is the portless address. The regular unit uses `/var/lib/go-web-app/notes.db` and `/etc/narita/local.env`. The former deploy timer polled GitHub periodically and used the current, previous and failed release markers under `/opt/go-web-app/releases`. Keep the timer disabled. The former deployment scripts, timer and deployment unit are archived in Git at revision `0aaa610`. Keep the pinned service and its recovery configuration intact.

For authorized read-only diagnosis on that host, check the service, effective environment-file path, pinned SHA and route status. Use the private HTTPS address shown by Tailscale for the page check.

```sh
systemctl is-active go-web-deploy.timer narita-local.service
systemctl show narita-local.service -p EnvironmentFiles
readlink /opt/go-web-app/releases/current
journalctl -u narita-local.service -n 50 --no-pager
curl -fsS -o /dev/null -w '%{http_code}\n' http://127.0.0.1:8080/checkout
tailscale serve status
tailscale funnel status
```

### Activate DOKU Sandbox on GTA

This heading identifies the archived Sandbox configuration. The historical `zz-doku-sandbox.conf` drop-in selected `/etc/narita/doku-sandbox.env` and `/var/lib/narita-doku-sandbox/storefront.db` while protecting the regular state path. It unset callback readiness for private signed inquiry. Verify the effective files read-only and check that both published routes are tailnet-only. The historically registered Google redirect was `https://gta.tail2a29a7.ts.net/masuk/google/callback`. The alternate port uses the link to the canonical sign-in page. Use the MacBook Sandbox preview for new payment tests. [Archived drop-in](../systemd/narita-local-doku-sandbox.conf)

### Retry a rejected release

The former activation wrapper recorded a rejected release under `/opt/go-web-app/releases/failed` after a failed health check and attempted to start the preceding binary when available. Read the marker and app log to diagnose that pinned history. If schema migration 021 ran and the preceding binary predates it, use the schema compatibility guidance for an offline recovery drill. Current release retries fix the feature branch, rerun Go CI and rebuild the MacBook preview.

SQLite upgrades validate all foreign keys once before committing any new migrations. Invalid historical payment holds roll back the upgrade. Correct the source records before retrying.
