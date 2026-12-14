# Narita for iPhone and iPad

Use the **MobileBuildMCP CLI** on the MacBook. For help in Codex, start your prompt with [`$apple`](../DEVELOPMENT.md#mobile-skills-in-codex).

| Setting | Value |
| --- | --- |
| Shared scheme | `Narita` |
| Toolchain | Xcode 27.2 |
| Deployment target | iOS 26 |
| Debug simulator | <http://127.0.0.1:28638> |
| Device and Release | <https://kerupukatomnarita.com> with the matching Go revision |

Check the installed CLI for available simulator commands and flags.

```sh
mobilebuildmcp --help
mobilebuildmcp simulator --help
```

## Storefront controls

Swipe the featured photo to browse varieties or tap it for details. The size picker updates both the featured offer and the grid. A red outline and quantity controls identify packs in the cart. Reduce Motion disables the custom photo, label, number and cart transitions.

## Simulator

Run from the repository root outside a manual [mobile slot](../DEVELOPMENT.md#mobile-test-slot) hold.

- `python3 ops/mobile-slot --ios-unit` runs only NaritaTests. This is also the iOS step in `sh ops/check`.
- `python3 ops/mobile-slot --ios-ui` uses port 28638 for a disposable storefront with seeded stock and dummy DOKU sandbox credentials. It runs shopping, recovery, launch and postal UI tests, including a pickup reservation. Apple sign-in has a separate fixture below.

Both use the MobileBuildMCP CLI with this worktree’s project, Narita Debug, a fresh iPhone Air and parallel testing off. They default to full Xcode under /Applications for this process. Only creation and deletion use simctl because the CLI lacks those operations. Hosted CI uses its own Xcode toolchain.

### Interactive preview

Hold the [mobile slot](../DEVELOPMENT.md#mobile-test-slot) with `python3 ops/mobile-slot --hold`. Start a disposable server from the repository root.

```sh
mkdir -p .preview/ios
go build -o .preview/ios/narita ./cmd/server
.preview/ios/narita -addr 127.0.0.1:28638 -db .preview/ios/preview.db
```

Leave the server running. In a second terminal at the repository root, seed only the disposable database.

```sh
sqlite3 .preview/ios/preview.db "UPDATE online_stock SET kg=25;"
```

In a separate terminal, check any defaults in `.mobilebuildmcp/config.yaml`. Select a disposable signed-out simulator and set `UDID` to its identifier.

```sh
export DEVELOPER_DIR="${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}"
mobilebuildmcp simulator list
mobilebuildmcp simulator build-and-run --project-path "$PWD/ios/NaritaApp/Narita.xcodeproj" --scheme Narita --configuration Debug --simulator-id "${UDID:?Select a disposable simulator}"
mobilebuildmcp simulator snapshot-ui --simulator-id "$UDID"
```

Save screenshots under `.preview/ios/`. Stop the server and shut down the simulator you started before releasing the slot.

### Simulate Apple sign-in

Use a signed-out Debug simulator and a free port 28638. Instead of the standard preview server, start this disposable test server from the repository root.

```sh
mkdir -p .preview/apple/tmp
TMPDIR="$PWD/.preview/apple/tmp" NARITA_TEST_APPLE_SIMULATOR=1 go test ./internal/httpserver -run '^TestIOSAppleSimulator$' -count=1 -timeout=45m -v
```

Launch Narita with the argument `--mock-apple`. In **Akun**, tap **Simulasi masuk dengan Apple**. Choose **Batal** to cancel, or complete Sari’s registration with a fictional WhatsApp number such as `08123456789`. Relaunch to check the saved session. Choose **Keluar** and repeat sign-in to return to the same account. Sign out before stopping the server with Control-C. Restarting the server creates a fresh database.

For automation, keep the manual slot and use the project, scheme, configuration and simulator flags above with `mobilebuildmcp simulator test`. Pass `--json '{"extraArgs":["-parallel-testing-enabled","NO","-only-testing:NaritaUITests/AppleMockTests"],"testRunnerEnv":{"NARITA_TEST_APPLE_SIMULATOR":"1"}}'`. The test supplies the launch argument.

The loopback test server signs synthetic credentials and simulates Apple’s token exchange. Narita verifies them and uses its normal registration, SQLite and Keychain session flows. This skips Apple’s authorization sheet and device credential checks. The button is excluded from devices and Release builds. The regular Go server has no mock endpoint.

### Test coverage

At launch, Narita reads the saved session off the main thread before enabling the tabs. It requests store settings and the live catalog in parallel, then groups packs once per catalog update. Prices and availability still come from the server. A failed first load offers **Coba lagi**.

For a launch comparison, use `--json '{"extraArgs":["-parallel-testing-enabled","NO","-only-testing:NaritaUITests/StorefrontTests/testLaunchPerformance"]}'` with the preview target flags and run `mobilebuildmcp simulator test` on the same simulator before and after a change. Compare the XCTest AppLaunch samples separately from build time and time to load the catalog.

The UI smoke test expects a signed-out simulator and the running server with seeded stock, and passes `--uitest-reset-cart` for deterministic cart runs plus `--uitest-fail-first-refresh` to test offline error recovery. The Swift Testing suites cover decoding, sign-in challenges, callbacks, mixed packs, postal conflicts, return links, variety grouping, and bundle image caching. `PerformanceBenchmarks` measures catalog/order decoding, formatter throughput, cart aggregation, and cache hits with `XCTClockMetric`, `XCTMemoryMetric`, and `XCTCPUMetric`; `StorefrontTests.testLaunchPerformance` measures cold launch with `XCTApplicationLaunchMetric`. Run `go test ./...` for Go and SQLite cases, including simulated provider failures.

A new store starts with no stock. Use disposable stock data to try checkout. With DOKU disabled, choose pickup in Moro and pay at the store. One 1 kg and one 500 g pack of Bulat total Rp 180.000 and consume 1,500 grams from shared stock. Retrying the same reservation returns the same order. Changing the payment method after reservation fails.

## Design System & HIG

- **Brand Assets & Semantic Colors:** Narita always uses the light palette on iPhone and iPad, even when the system uses Dark Mode. `Info.plist` sets `UIUserInterfaceStyle` to `Light` for the whole app. `Assets.xcassets` provides the crimson-and-gold Narita `AppIcon` and color tokens (`NaritaPaper`, `NaritaSurface`, `NaritaSoft`, `NaritaLine`, `NaritaInk`, `NaritaMuted`, `NaritaRed`, `NaritaSun`, `NaritaGoldSoft`, `NaritaWhatsApp`, `NaritaFocus`, `NaritaAmber`).
- **Shared Components (`DesignSystem.swift`):** `NaritaFormat` (cached `id_ID` locale and ISO8601/Indonesian date formatters), `BundleImageCache` (`NSCache`-backed WebP asset cache), `ProductImage` (matted rounded studio framing), `NaritaMarkBadge`, `NaritaPressStyle` (reduce-motion-aware tactile press feedback), `NaritaStatusBadge`, `GrosirSheet`, and keyboard `"Selesai"` toolbars on numeric/contact inputs.
- **Accessibility & Dynamic Type:** Variant grids collapse from 2 columns to 1 column under Accessibility text sizes, quantity controls fall back to native `Stepper` via `ViewThatFits`, and all interactive targets preserve `>= 44 pt` hit areas.

## Shopping

The iOS 27 Figma kit informs the native controls and layout. The app still targets iOS 26. The gold sunburst and orbit echo the web storefront, using the same Narita pack photos. The journal highlights the first story and limits reading width on iPad. The cart, delivery form and review show checkout progress. Review and receipt rows use catalog photos when available and keep the variant name when the product is missing. Progress describes the screen, never payment status.

- **Beranda** pairs the storefront’s gold poster and Lilita One lettering with native paging. Swipe the photo to change varieties or tap it for details. The 500 g / 1 kg picker changes both the featured pack and the grid. Adding a pack keeps you on Beranda. Tap the floating bag with its count and estimated subtotal to open Pesan. Larger text stacks the controls and uses one column. The Moro journal and wholesale contact follow the catalog.
- **Pesan** keeps pack counts on the device, supports a signed-in saved cart and obtains final freight and totals from Go. Delivery choices depend on weight and payment configuration. If you edit packs on Beranda during review, return to Pengiriman and tap Tinjau Pesanan for updated totals. If confirmation was interrupted, retry the original payment method to check the same reservation.
- **Pesanan** shows order history, receipts and order status. Guests can reopen their latest guest order on the same device. Returning from DOKU prompts a server status check. A return URL alone grants no receipt access.
- **Akun** supports email and configured social providers, contact details, WhatsApp consent, Apple linking and account deletion. Signing out clears the local customer cart and delivery form. Transactions remain available to the store. Active orders and unsettled legacy balances block deletion. On a compatible device, **Aktifkan Face ID** protects your saved sign-in after a restart. **Buka dengan Face ID** offers device passcode fallback when iOS allows it. Regular sign-in remains available. See [the account guide](../docs/ios-accounts.md#unlock-a-saved-sign-in-with-face-id).

In **Pengiriman**, iOS can suggest the recipient name, phone number, street address and postcode when those details are available on the device. Signed-in shoppers can edit the name and WhatsApp number loaded from their Narita account. For Kantor Pos, choose the correct area from the search results before reviewing the order. Enter a port name manually for Karimun.

`CheckoutAutoFillTests` exercises the postal lookup and review with a disposable server. Use seeded stock and sandbox DOKU settings with dummy credentials and a loopback return origin. The `--ios-ui` command supplies this fixture and enables `NARITA_TEST_POSTAL_CHECKOUT=1`. To run it alone under the manual hold, use a disposable sandbox server. Use `mobilebuildmcp simulator test` with the preview target flags and `--json '{"extraArgs":["-parallel-testing-enabled","NO","-only-testing:NaritaUITests/CheckoutAutoFillTests"],"testRunnerEnv":{"NARITA_TEST_POSTAL_CHECKOUT":"1"}}'`. The test stops at review. To check actual iOS suggestions, use a device with a synthetic My Card in Contacts and focus each field in Pengiriman.

## Provider setup

Use [the account runbook](../docs/ios-accounts.md) for Apple, Google and Facebook. Register `com.kerupuknarita.app` or change it consistently in Xcode and Go. Select your development team, enable Sign in with Apple and Associated Domains, and check the entitlement host against the canonical HTTPS origin. With the team and bundle configured, Go serves `/.well-known/apple-app-site-association`. Keep the private key, encryption key and provider credentials on the server.

[API details](docs/api-contract.md) · [Sign-in notes](docs/sign-in-with-apple.md) · [Original design brief](docs/ui-design.md)

The design brief predates the two pack sizes. Current prices and checkout rules come from Go. The optional owner console and push notifications remain outside the customer app.
