# Run the Narita store

Open **Masuk** and use the configured owner’s Google account. The verified owner lands in **Admin Console** at `/admin`. In the console, select **Narita** to return to the overview. Buyers manage their orders through **Akun** on the storefront. [Owner access setup and recovery](../ops/README.md#managed-owner-and-staff-access)

## Prepare and hand over orders

**Needs attention** shows up to five tickets, oldest first. Use **Store pickup** for pickups at the shop or **Delivery & ports** for other destinations. **All** restores the combined queue. Each view shows the five oldest matching tickets with varieties and weights. Select a ticket to open that order directly. **Prepare orders** opens the full queue. The **Online stock** list shows the kilograms available per variety. If either list fails to load, use its direct link to retry. Only a successful empty queue shows “You’re all caught up.”

Start in **Needs attention** or choose **Menu → Prepare orders**. Find the customer by registered name or Narita account number, then check the saved items, total, WhatsApp contact, and fulfillment method. **Order history** contains completed orders and canceled pickups. Preserve the saved shipping details on existing Moro delivery orders.

| Order | When packed | When handed over |
| --- | --- | --- |
| Prepaid pickup | **Ready for pickup** | **Record pickup** |
| Pay at pickup | **Ready for pickup** | **Record payment and pickup** after receiving the total and handing over the goods |
| Delivery | Prepare the parcel for its saved destination | **Dispatched** after giving it to the carrier |

For an uncollected, unpaid pickup, use **Cancel order** to release stock. Repeated fulfillment actions preserve the original handover and payment record. With the relevant WhatsApp Business templates configured, Narita queues customer notifications using the order’s saved contact. If a send is unconfirmed, review its status before contacting the buyer again. [Notification configuration](../ops/README.md#order-and-fulfillment-notifications)

## Update online stock

Open **Menu → Online stock**. Enter the unreserved whole kilograms available for new online orders and choose **Save**. Changes you make save together. If a different edit or order reservation has changed one of those stock quantities in the meantime, the page displays the current values so you can review and try again.

## Settle existing records

Bon is retired. The former environment flag cannot enable new requests, credit limits or approvals. The verified owner can open `/admin/bon` directly for existing records. A customer with records can still use `/bon`. Empty archives return 404. Check identity and the saved pickup number before acting.

Cancel old unapproved requests. For a previously reserved pickup, record an actual handover or cancel it to release its online reservation. Settle an outstanding balance using a verified receipt. DOKU callbacks and reconciliation continue to apply to historical payments. Never record the same receipt twice.

## Resolve a late payment

A paid order that has insufficient stock appears in the owner’s queue. Open the order to offer a date. The buyer uses **Lihat pilihan penyelesaian** to accept waiting or request the full refund, including delivery. After the buyer accepts a date, choose **Allocate replacement stock** when every variant can be filled. An insufficient allocation keeps the customer’s choice and leaves all stock quantities as they were. A refund becomes final after provider verification.

## Manage owner access

**Menu → Owner access** shows the current access configuration. With `NARITA_ADMIN_EMAIL` set, only the verified Google account for that address can use the owner console. Other users retain their customer accounts. The owner can set or change an owner password of at least 15 characters during the ten minutes following Google verification. This ends other owner sessions. Use the [access runbook](../ops/README.md#account-sign-in) for legacy owner grants, staff session revocation, and account recovery.
