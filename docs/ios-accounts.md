# iOS accounts and sign-in

Native requests use `Authorization: Bearer <session_token>`. The Go server
uses the same 30-day session table and account records as the storefront. The
iOS client saves the raw token in the Keychain. Keep API traffic over HTTPS
except when developing against a disposable local preview.

Email registration and login share the web password checks and rate limits.
Profile edits support a display name and Indonesian WhatsApp contact. Promo
consent applies to the saved number and switching numbers requires opting in
again.

Account deletion signs out all sessions and clears sign-in credentials,
contact settings, saved carts and marketing consent. Active orders must be
completed or canceled first. Historical transaction records and any contact
details kept with them remain available for order and accounting operations.
An Apple-linked account is only cleared after Apple accepts token revocation.
If revocation is temporarily unavailable, the shopper can retry deletion.

## Password AutoFill

Akun uses the email address as the username. With Password AutoFill enabled on
the device, iOS can suggest existing credentials during sign-in and offer a
strong new password during registration or recovery. Recovery still requires
staff approval. Customers can type credentials directly, and configured
social sign-in options remain available.

Enable Associated Domains for the signed app and include
`webcredentials:kerupukatomnarita.com` in its entitlements. Set
`NARITA_APPLE_TEAM_ID` and `NARITA_APPLE_BUNDLE_ID` for the website. Its
`/.well-known/apple-app-site-association` response must list the app identifier
in `webcredentials.apps` and retain its existing universal links. The
configuration also works when Sign in with Apple is disabled.

On a signed iPhone or iPad, confirm Password AutoFill is enabled and save a
disposable credential for the canonical HTTPS site in Apple Passwords. Open
Akun, focus the email or password field, select the saved suggestion, and
check that sign-in succeeds. Then check registration and recovery for the
strong password offer and confirm manual entry still works. The simulator
uses loopback and cannot verify the signed app's website association.

## Unlock a saved sign-in with Face ID

Sign in on an iPhone or iPad with Face ID enrolled and a device passcode.
Under **Akun**, tap **Aktifkan Face ID** and confirm. On the next cold launch,
open **Akun** and tap **Buka dengan Face ID** to restore the saved sign-in.
iOS can offer the device passcode. If you cancel, retry or use a regular
sign-in method. A regular sign-in replaces the previous saved session.
Use **Nonaktifkan Face ID** after unlocking to resume automatic sign-in.
Signing out clears the saved session. Removing the device passcode makes
the protected session unavailable and requires signing in again.

Verify the system prompts on a signed development build with a disposable
customer account. Cancel the first unlock and confirm that **Pesanan** and
**Akun** still require sign-in. Retry with Face ID, then cold-launch and
try the device passcode offered by iOS. Disable the setting and check that
the next cold launch restores the account without prompting. Re-enable it,
sign out, and verify that the unlock button disappears.

## Sign in with Apple

Enable the Xcode target's Sign in with Apple capability for the app identifier
in the Apple Developer account. Set the following server configuration.

| Setting | Value |
| --- | --- |
| `NARITA_APPLE_LOGIN_ENABLED` | `true` to advertise and accept Apple sign-in |
| `NARITA_APPLE_BUNDLE_ID` | The signed iOS app's exact bundle identifier |
| `NARITA_APPLE_TEAM_ID` | The Apple developer team identifier |
| `NARITA_APPLE_KEY_ID` | The Sign in with Apple key identifier |
| `NARITA_APPLE_PRIVATE_KEY_PATH` | The absolute path of the Apple `.p8` signing key, readable only by the server user |
| `NARITA_APPLE_TOKEN_KEY` | A securely generated 32-byte key in standard base64 |

Keep the token encryption key in server secret storage, back it up separately
from SQLite, and preserve it when replacing the `.p8` key. Keep the Apple
credentials available for existing account deletion even when disabling new
Apple sign-ins.

Apple returns an ID token and a one-time authorization code. The API verifies
the signature, issuer, audience, and nonce, then exchanges the code and encrypts
the refresh token for later revocation. Verified Apple email does not
automatically link a password account. A shopper can sign in to the existing
account and choose to link Apple from `Akun`.

## Google and Facebook on iOS

Set `NARITA_IOS_OAUTH_ENABLED=true` after configuring Apple sign-in and the
existing canonical HTTPS Google or Facebook sign-in settings. Register the
app-specific callback for each enabled provider under the canonical origin.

- Google uses `/api/v1/auth/oauth/google/callback`.
- Facebook uses `/api/v1/auth/oauth/facebook/callback`.

The app uses `ASWebAuthenticationSession` and captures `narita://auth/callback`.
The callback carries a one-time code and the app state. The app checks state
and sends its PKCE verifier to exchange the code. The OAuth provider
credentials stay on the server.

Verify provider setup with a signed development build. Exercise registration,
returning sign-in, Apple linking, and Apple-linked account deletion using
disposable customer accounts.
