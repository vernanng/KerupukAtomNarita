# Sign in with Apple

Follow the [account runbook](../../docs/ios-accounts.md) for credentials, capability setup, callbacks and recovery. The server applies [migration 041](../../db/migrations/041_ios_accounts.sql) on startup. Back up SQLite before upgrading and retain the encryption key separately.

1. The app generates a random nonce and sends its SHA-256 digest to Apple. It submits the identity token, authorization code, raw nonce and available name to Go.
2. Go verifies the signed claims and code exchange. It keys the identity by subject and stores the refresh token encrypted. Private relay addresses are supported. Matching email addresses require explicit linking from the existing account.
3. New shoppers finish registration with a short-lived ticket, name and WhatsApp number. Returning shoppers receive an opaque session. Keychain entries stay on the device.
4. The app checks the linked Apple credential at launch. Revoked or missing credentials clear the local session. A failed Apple revocation leaves the account available for a deletion retry.

Run `go test ./internal/httpserver -run 'TestIOSApple|TestIOSAccount'` to exercise signed fixtures and provider failures. Verify entitlement provisioning, private relay and real authorization on a signed device before distribution.
