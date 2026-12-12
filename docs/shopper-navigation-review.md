# Shopper navigation proposal for #371

Keep the Go routes and HTMX. A shopper should be able to check another variety mid-order and pick up where they left off. This proposal is pending review.

| Shopper action | Expected result |
| --- | --- |
| Select 2 kg Bulat at Rp 80.000/kg, enter a recipient, open Detail and return via Semua varian | Show 2 kg, Rp 160.000 and the same recipient. Repeat with Back and Forward. |
| Visit Blog or Pesan and return | Keep the header mounted, update active links and title, and restore focus and scroll appropriately. Record one page view per navigation. |
| Open Buka di keranjang | Show the same quantities without a document load. Distinguish reviewing a selection from saving it. |
| Return after stock drops to 1 kg | Explain the shortage and offer correction. Keep the requested quantity visible. Never reserve on navigation. |
| Lose connectivity during a submission | Keep recoverable input and prevent duplicate orders on retry. |
| Finish, start over, sign out or switch accounts | Discard the previous private draft, including on history navigation. |

Keep contact details out of URLs, analytics and persistent browser storage. Revalidate prices and stock on the server. Test at phone and desktop widths. Preserve native links and forms without JavaScript and allow external authentication and payment redirects.

## Decisions for Antigravity

1. Can the storefront keep a stable header while updating account links and menu state across the redesign in #356?
2. If a guest opens 2 kg while a different saved cart exists, should we offer the existing merge or replace choice? Avoid overwriting it silently.
3. Which draft fields can stay in tab memory across internal navigation, and when must history force a fresh response? Check the shipping fields in #359 and account transitions.
