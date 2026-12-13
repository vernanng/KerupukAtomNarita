# Narita for iPhone and iPad

Open [Narita.xcodeproj](NaritaApp/Narita.xcodeproj) in Xcode 27.2 and select the shared **Narita** scheme. The deployment target is iOS 26. Debug simulator builds use http://127.0.0.1:28638. Device and Release builds use https://kerupukatomnarita.com and require the matching Go revision on that host.

## Simulator

Run these commands from the repository root with a disposable SQLite database.

```sh
mkdir -p .preview-ios
go build -o .preview-ios/narita ./cmd/server
.preview-ios/narita -addr 127.0.0.1:28638 -db .preview-ios/preview.db
```

Choose an iPhone simulator, then Run or Test in Xcode. The UI smoke test expects a signed-out simulator and the running server. The Swift Testing suites cover decoding, sign-in challenges, callbacks, mixed packs, postal conflicts and return links. Run `go test ./...` for Go and SQLite cases, including simulated provider failures.

A new store starts with no stock. Use disposable stock data to try checkout. With DOKU disabled, choose pickup in Moro and pay at the store. One 1 kg and one 500 g pack of Bulat total Rp 180.000 and consume 1,500 grams from shared stock. Retrying the same reservation returns the same order. Changing the payment method after reservation fails.

## Shopping

- **Beranda** shows four varieties, pack prices and availability from Go. Swipe between packs, select 500 g or 1 kg, read the Moro journal or contact the shop about wholesale purchases.
- **Pesan** keeps pack counts on the device, supports a signed-in saved cart and obtains final freight and totals from Go. Delivery choices depend on weight and payment configuration.
- **Pesanan** shows order history, receipts and order status. Guests can reopen their latest guest order on the same device. Returning from DOKU prompts a server status check. A return URL alone grants no receipt access.
- **Akun** supports email and configured social providers, contact details, WhatsApp consent, Apple linking and account deletion. Signing out clears the local customer cart and delivery form. Transactions remain available to the store. Active orders and unsettled legacy balances block deletion.

## Provider setup

Use [the account runbook](../docs/ios-accounts.md) for Apple, Google and Facebook. Register `com.kerupuknarita.app` or change it consistently in Xcode and Go. Select your development team, enable Sign in with Apple and Associated Domains, and check the entitlement host against the canonical HTTPS origin. With the team and bundle configured, Go serves `/.well-known/apple-app-site-association`. Keep the private key, encryption key and provider credentials on the server.

[API details](docs/api-contract.md) · [Sign-in notes](docs/sign-in-with-apple.md) · [Original design brief](docs/ui-design.md)

The design brief predates the two pack sizes. Current prices and checkout rules come from Go. The optional owner console and push notifications remain outside the customer app.
