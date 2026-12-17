# Order transaction boundaries

Use the same persisted effects to assess web, staff and mobile changes. HTTP handlers establish the buyer and permissions; the client is not the authority for totals or payment. A successful response alone does not prove the following properties.

## Reservation

[Checkout](../internal/httpserver/checkout.go) reconstructs the stored cart, checks prices, weight, shipping and contact details, and supplies validated lines to [ReserveQuote](../internal/sqlite/reservations.go). Keep that validation when adding another caller: the storage method trusts the validator's lines. Reconcile **stored** line prices, not today's catalog:

- Subtotal = sum of quantity × unit price. Total = subtotal + shipping fee.
- Actual grams = sum of quantity × pack grams. Billable kilograms round up once per cart. A 500 g line has legacy `kg=0`; never sum that column for inventory.
- Both sizes draw from the same variety. A shortage anywhere rolls back the whole reservation, including earlier deductions. Retrying the same buyer's request key with the same payment method returns the existing order without deducting again.

## Transitions and stock

| Operation | Required result |
| --- | --- |
| Online reservation | Deduct once, create `pending` with a 15-minute hold. |
| [Expiry](../internal/sqlite/holds.go) | Only due `pending` orders become `expired`. Return each variety's exact grams once. |
| Pay at pickup | Reserve as `pickup_unpaid` without automatic expiry. [Staff](../internal/httpserver/staff_orders.go) records payment without a second deduction, or cancels and returns stock. Collection is separate. |
| [Verified payment](../internal/sqlite/doku_events.go) | A pending order becomes `paid` without another deduction. For expired orders, reacquire **all** lines atomically or record `late_paid` without a partial deduction. |
| Late payment | A wait resolution permits [allocation](../internal/sqlite/paid_stock.go) when stock is sufficient. A confirmed eligible full refund marks the order `refunded`; there is no reserved stock to return. |

A signed notification and a status inquiry may report the same money under different request IDs. Distinguish event evidence from financial activity: retain separate observations, but apply a matching payment once. Keep activity, attempt state, order or Bon receipt and stock effects in the same transaction. A browser return, notification delivery or analytics result is not payment evidence.

## Check a change

Run from the repository root with disposable test data:

```sh
go test -race -count=10 ./internal/sqlite -run '^TestCompeting'
go test -count=1 ./internal/sqlite -run '^Test(ReserveQuote|AllocateLatePaid|DokuLatePaid)'
go test -count=1 ./internal/httpserver -run '^Test(DokuProductionOffline|MoroPayAtPickup|PrepaidPickupCollection|PricingAnd500gVariants)$'
```

[Competing callers](../internal/sqlite/order_concurrency_test.go) share the production [Store](../internal/sqlite/shop.go), which limits its pool to one connection. The tests check final database values regardless of which request wins, not multi-process writers, provider availability or every possible scheduling order. Repeat the same checks on a restored copy before relying on an older release; a binary that reads only kilograms can misinterpret mixed packs.
