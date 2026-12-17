import Foundation
import Testing
@testable import Narita

@MainActor struct CheckoutTests {
    private final class ReceiptBundle {}

    private func receipt(_ name: String) throws -> CheckoutOrder {
        let bundle = Bundle(for: ReceiptBundle.self)
        let resource = bundle.url(forResource: name, withExtension: "json", subdirectory: "mobile")
            ?? bundle.url(forResource: name, withExtension: "json")
        let url = try #require(resource)
        return try JSONDecoder().decode(CheckoutOrder.self, from: Data(contentsOf: url))
    }

    @Test func paymentRecovery() throws {
        let late = try receipt("late_paid-order")
        let refunded = try receipt("refunded-order")
        for order in [late, refunded] {
            #expect(!order.canPay)
            #expect(!order.canCheckPayment)
        }
        #expect(late.statusLabel == "Pembayaran diterima")
        #expect(!late.canRepeatOrder)
        #expect(late.paymentNotice?.contains("Jangan bayar lagi") == true)
        #expect(refunded.statusLabel == "Dana dikembalikan")
        #expect(refunded.canRepeatOrder)
        #expect(refunded.paymentNotice?.contains("riwayat transaksi") == true)
    }

    @Test func paidMixedPackReceipt() throws {
        let order = try receipt("paid-order")
        #expect(order.canRepeatOrder)
        #expect(order.paymentNotice == nil)
        #expect(order.status == "paid")
        #expect(order.deliveryMethod == "batam")
        #expect(order.items.map(\.id) == ["bulat-500g", "bulat"])
        #expect(order.items.map(\.quantity) == [2, 19])
        #expect(order.items.compactMap(\.unitPrice) == [60000, 120000])
        #expect(order.items.reduce(0) { $0 + $1.weight } == 20000)
        #expect(order.subtotal == 2400000)
        #expect(order.shippingFee == 40000)
        #expect(order.total == 2440000)
        #expect(!order.canPay)
        #expect(!order.canCheckPayment)
    }

    @Test func mixedPacksRoundTrip() throws {
        let payload = #"""
        {"items":[{"variant":"bulat","quantity":2,"pack_grams":1000},{"variant":"bulat","quantity":3,"pack_grams":500}]}
        """#
        let saved = try JSONDecoder().decode(CheckoutSavedCart.self, from: Data(payload.utf8))
        let quantities = Dictionary(uniqueKeysWithValues: saved.items.map { ($0.id, $0.quantity) })
        let packs = CheckoutLine.cart(quantities)
        #expect(packs == saved.items)
        #expect(packs.map(\.id) == ["bulat", "bulat-500g"])
        #expect(packs.reduce(0) { $0 + $1.weight } == 3500)
        #expect(checkoutWeight(3500) == "3,5 kg")
        let halfPack = try #require(packs.last)
        #expect(halfPack.requestBody["variant"] as? String == "bulat")
        #expect(halfPack.requestBody["pack_grams"] as? Int == 500)
    }

    @Test func guestReceiptUsesOrderAccessToken() throws {
        let payload = #"""
        {
          "id":12,"status":"pickup_unpaid","fulfillment_status":"pickup_ready","payment_method":"pay_at_store","delivery_method":"moro_pickup",
          "subtotal":60000,"shipping_fee":0,"total":60000,
          "items":[{"variant":"bulat","quantity":1,"pack_grams":500,"unit_price":60000}],
          "order_access_token":"guest-token","can_pay":false,"can_check_payment":false
        }
        """#
        let order = try JSONDecoder().decode(CheckoutOrder.self, from: Data(payload.utf8))
        let pack = try #require(order.items.first)
        #expect(pack.id == "bulat-500g")
        #expect(pack.unitPrice == 60000)
        #expect(order.statusLabel == "Bayar saat diambil")
        #expect(order.fulfillmentLabel == "Siap diambil")
        #expect(!order.canPay)
        let guestReceipt = CheckoutReceipt(id: order.id, accessToken: order.accessToken)
        #expect(guestReceipt.headers == ["X-Order-Token": "guest-token"])
        #expect(CheckoutReceipt(id: order.id, accessToken: nil).headers.isEmpty)
    }

    @Test func conflictingPostalCodeRemainsUnselectable() throws {
        let payload = #"""
        [{"Province":"Papua","ProvinceCode":"","City":"Jayapura","District":"Distrik","Village":"Kelurahan","PostalCode":"98051"}]
        """#
        let results = try JSONDecoder().decode([CheckoutDestination].self, from: Data(payload.utf8))
        let conflict = try #require(results.first)
        #expect(conflict.postalCode == "98051")
        #expect(conflict.provinceCode.isEmpty)
    }

    @Test func createdAndExpiresTimestampsFormatConsistently() throws {
        let payload = #"""
        {
          "id":99,"status":"pending","fulfillment_status":"","payment_method":"doku","delivery_method":"kantor_pos",
          "subtotal":180000,"shipping_fee":32000,"total":212000,
          "created_at":"2026-12-13T10:00:00Z","expires_at":"2026-12-13T10:30:00Z",
          "items":[{"variant":"bulat","quantity":1,"pack_grams":1000,"unit_price":120000}],
          "can_pay":true,"can_check_payment":true
        }
        """#
        let order = try JSONDecoder().decode(CheckoutOrder.self, from: Data(payload.utf8))
        #expect(order.createdDate != nil)
        #expect(order.deadline != nil)
        #expect(order.formattedCreatedAt?.isEmpty == false)
        #expect(order.effectiveStatusCode == "pending")
    }

    @Test func interruptedCheckoutKeepsOriginalRequestAndRequiresMatchingReceipt() throws {
        let key = String(repeating: "a", count: 32)
        let guest = String(repeating: "b", count: 64)
        let quote = CheckoutQuote(key: key, subtotal: 180000, shippingFee: 0, total: 180000,
                                  paymentMethods: ["pay_at_store", "doku"], guestToken: guest)
        let review = CheckoutReview(quote: quote, lines: CheckoutLine.cart(["bulat": 1, "bulat-500g": 1]),
                                    delivery: .pickup, recipient: "Test", address: "", owner: CheckoutReview.scope(nil))
        let original = PendingCheckout(review: review, method: .atStore)
        let stored = try JSONEncoder().encode(original)
        let retry = try JSONDecoder().decode(PendingCheckout.self, from: stored)
        #expect(CheckoutReview.validKey(key, length: 32))
        #expect(!CheckoutReview.validKey(String(repeating: "/", count: 32), length: 32))
        #expect(retry == original)
        #expect(retry.headers == ["Idempotency-Key": key, "X-Guest-Token": guest])
        #expect(retry.method.rawValue == "pay_at_store")
        #expect(retry.review.owner != CheckoutReview.scope("customer"))
        #expect(CheckoutReview.scope("customer") != CheckoutReview.scope("other"))

        let payload = """
        {"id":73,"status":"pickup_unpaid","payment_method":"pay_at_store","delivery_method":"moro_pickup",
         "subtotal":180000,"shipping_fee":0,"total":180000,"order_access_token":"\(guest)",
         "can_pay":false,"can_check_payment":false,
         "items":[{"variant":"bulat","quantity":1,"pack_grams":500,"unit_price":60000},
                  {"variant":"bulat","quantity":1,"pack_grams":1000,"unit_price":120000}]}
        """
        func matches(_ raw: String) throws -> Bool {
            let receipt = try JSONDecoder().decode(CheckoutOrder.self, from: Data(raw.utf8))
            return retry.matches(receipt)
        }
        #expect(try matches(payload))
        for (value, replacement) in [("1000", "500"), ("pay_at_store", "doku"), ("180000", "190000"),
                                     ("moro_pickup", "batam"), (guest, ""), (guest, String(repeating: "z", count: 64))] {
            let mismatch = payload.replacingOccurrences(of: value, with: replacement)
            #expect(try !matches(mismatch))
        }
    }

    @Test func delayedResponseCannotReplaceAnotherCheckout() throws {
        let session = UUID().uuidString
        let owner = CheckoutReview.scope(session)
        // The unsigned simulator has no Keychain entitlement. Exercise the same
        // serialization and replacement guards against isolated storage.
        var values: [String: String] = [:]
        let storage = PendingCheckout.Storage(read: { values[$0] }, write: { values[$0] = $1 })
        func attempt(_ key: String) -> PendingCheckout {
            let quote = CheckoutQuote(key: key, subtotal: 120000, shippingFee: 0, total: 120000,
                                      paymentMethods: ["pay_at_store"], guestToken: nil)
            let review = CheckoutReview(quote: quote, lines: CheckoutLine.cart(["bulat": 1]),
                                        delivery: .pickup, recipient: "Test", address: "", owner: owner)
            return PendingCheckout(review: review, method: .atStore)
        }
        let first = attempt(String(repeating: "a", count: 32))
        let next = attempt(String(repeating: "b", count: 32))
        let unavailable = PendingCheckout.Storage(read: { _ in nil }, write: { _, _ in throw AccountError.keychain })
        #expect(throws: AccountError.self) { try first.save(storage: unavailable) }
        try first.save(storage: storage)
        try first.save(storage: storage)
        #expect(try first.isCurrent(for: session, storage: storage))
        #expect(try !first.isCurrent(for: nil, storage: storage))
        #expect(try !first.isCurrent(for: "different-session", storage: storage))
        #expect(throws: AccountError.self) { try next.save(storage: storage) }
        values.removeValue(forKey: owner)
        try next.save(storage: storage)
        #expect(try !first.isCurrent(for: session, storage: storage))
        #expect(try PendingCheckout.load(owner: owner, storage: storage) == next)
    }
}

extension CheckoutTests {
    @Test func validateMixedPackQuote() throws {
        let payload = #"""
        {"quote_key":"key","payment_methods":["doku"],"subtotal":180000,"shipping_fee":87300,"total":267300,
         "items":[{"variant":"bulat","quantity":1,"pack_grams":500,"unit_price":60000},
                  {"variant":"bulat","quantity":1,"pack_grams":1000,"unit_price":120000}]}
        """#
        let lines = CheckoutLine.cart(["bulat": 1, "bulat-500g": 1])
        let quote = try JSONDecoder().decode(CheckoutQuote.self, from: Data(payload.utf8))
        #expect(quote.hasValidAmounts)
        #expect(quote.matchesPacks(lines, delivery: .kantorPos))
        #expect(!quote.matchesPacks(lines, delivery: .pickup))
        #expect(!quote.matchesPacks(CheckoutLine.cart(["bulat": 1]), delivery: .kantorPos))
        for (old, new) in [("267300", "180000"), ("60000", "59000"), ("60000", String(Int.max)),
                           ("500", "1000"), ("unit_price", "missing")] {
            let data = Data(payload.replacingOccurrences(of: old, with: new).utf8)
            let invalid = try JSONDecoder().decode(CheckoutQuote.self, from: data)
            #expect(!(invalid.hasValidAmounts && invalid.matchesPacks(lines, delivery: .kantorPos)))
        }
    }
}
