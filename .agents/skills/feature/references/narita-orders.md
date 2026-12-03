# Kerupuk Atom Narita order flow

Use Shopify's customer journey as the reference for this storefront. Apply the part relevant to the requested feature.

- A shopper chooses variants and quantities, reviews the cart, and can correct it before placing the order.
- Checkout collects the contact and delivery details needed for supported fulfillment methods. Show the items, quantities, delivery charges when applicable, and final amount before the shopper commits.
- Derive prices and totals on the server. Link the resulting order to its own payment attempt. A static test link cannot establish the amount or payment status of an individual order.
- Confirmation identifies the order and displays its actual payment and fulfillment states. A customer returning from a provider may still have a pending payment. A returning shopper should be able to revisit their own order status without exposing another customer's data.

Use the shop's configured payment provider and confirmed delivery rules. Shopify supplies a behavioral reference. The engineer decides any new provider, shipping promise or business policy. Consult the local AGENTS.md for the checks required for money, stock, migrations and browser navigation.
