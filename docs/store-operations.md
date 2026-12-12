# Run the Narita store

Open **Masuk** and use the configured owner’s Google account. The verified owner lands in **Admin Console** at `/admin`. In the console, select **Narita** to return to the overview. Buyers manage their orders and Bon through **Akun** on the storefront. [Owner access setup and recovery](../ops/README.md#managed-owner-and-staff-access)

## Prepare and hand over orders

Start in **Needs attention** or choose **Menu → Prepare orders**. Find the customer by registered name or Narita account number, then check the saved items, total, WhatsApp contact, and fulfillment method. **Order history** contains completed orders and canceled pickups. Preserve the saved shipping details on existing Moro delivery orders.

| Order | When packed | When handed over |
| --- | --- | --- |
| Prepaid pickup | **Ready for pickup** | **Record pickup** |
| Pay at pickup | **Ready for pickup** | **Record payment and pickup** after receiving the total and handing over the goods |
| Delivery | Prepare the parcel for its saved destination | **Dispatched** after giving it to the carrier |

For an uncollected, unpaid pickup, use **Cancel order** to release stock. Repeated fulfillment actions preserve the original handover and payment record. With the relevant WhatsApp Business templates configured, Narita queues customer notifications using the order’s saved contact. If a send is unconfirmed, review its status before contacting the buyer again. [Notification configuration](../ops/README.md#order-and-fulfillment-notifications)

## Update online stock

Open **Menu → Online stock**. Enter the unreserved whole kilograms available for new online orders and choose **Save**. Changes you make save together. If a different edit or order reservation has changed one of those stock quantities in the meantime, the page displays the current values so you can review and try again.

## Manage Bon

Use **Menu → Customer Bon** to find an account and open a pickup. Customers see requests, balances, installments, and receipts through **Akun → Bon saya**.

New online and counter requests are closed unless the operator enables `NARITA_BON_REQUESTS_ENABLED=true`. Existing requests, pickups, and balances remain available. For a counter request, find the customer, enter a whole number of kilograms per variant, and choose **Record pickup request**. A signed-in shopper with an allowance can start an online request from the cart when enabled. Every request waits for owner approval and creates neither a stock hold nor a receivable at that stage.

Open the request to choose **Approve this pickup only** or **Change limit and approve**. An online request reserves available stock on approval. If quantities exceed stock, the request stays pending. Record the handover and any amount received. Unpaid amounts become receivables. Approved in-store requests use the store allocation and follow the recorded handover.

Record cash or a verified bank transfer from the pickup. An eligible customer can also use DOKU when the provider is enabled. A verified payment reduces the balance once. For example, a 30 kg pickup at Rp 80.000 per kg costs Rp 2.400.000. A Rp 1.000.000 payment leaves Rp 1.400.000. The full 30 kg counts against the allowance until settlement.

## Resolve a late payment

A paid order that has insufficient stock appears in the owner’s queue. Open the order to offer a date. The buyer uses **Lihat pilihan penyelesaian** to accept waiting or request the full refund, including delivery. After the buyer accepts a date, choose **Allocate replacement stock** when every variant can be filled. An insufficient allocation keeps the customer’s choice and leaves all stock quantities as they were. A refund becomes final after provider verification.

## Manage owner access

**Menu → Owner access** shows the current access configuration. With `NARITA_ADMIN_EMAIL` set, only the verified Google account for that address can use the owner console. Other users retain their customer accounts. The owner can set or change an owner password of at least 15 characters during the ten minutes following Google verification. This ends other owner sessions. Use the [access runbook](../ops/README.md#account-sign-in) for legacy owner grants, staff session revocation, and account recovery.
