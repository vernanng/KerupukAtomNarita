# Verifying a Narita order

Follow a shopper from the variant selector through cart correction, fulfillment selection, final review and confirmation. Inspect the saved order and stock movement in disposable SQLite data.

Derive quantities, item prices, freight and the payable total on the server. Show the final charge before submission. Capture the contact and fulfillment details required for the chosen method. A payment attempt must belong to its order. Confirm settlement using the configured provider’s authenticated status flow. A browser return can arrive while payment is pending.

Check that the confirmation identifies the order and its real payment and fulfillment states. Test a returning shopper and access from a different account. Use the owner’s confirmed shipping and payment rules for new promises or charges. Shopify’s checkout and order-status documentation in the [research register](sources.md) describes the reference journey.
