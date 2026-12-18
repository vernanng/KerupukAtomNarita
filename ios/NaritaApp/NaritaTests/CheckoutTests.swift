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

    @Test func paymentFollowUpNeverOverridesSettlement() throws {
        func order(_ status: String, _ followUp: String) throws -> CheckoutOrder {
            let json = #"""
            {"id":1,"status":"\#(status)","delivery_method":"moro_pickup","payment_method":"doku",
             "payment_follow_up":"\#(followUp)","subtotal":80000,"shipping_fee":0,"total":80000,"items":[],
             "can_pay":true,"can_check_payment":false,"expires_at":"2030-01-01T00:00:00Z"}
            """#
            return try JSONDecoder().decode(CheckoutOrder.self, from: Data(json.utf8))
        }
        let initial = try receipt("late_paid-order")
        let selected = CheckoutReceipt(id: initial.id, accessToken: nil)
        let key = try #require(initial.resolutionKey(for: selected))
        #expect(initial.paymentNotice?.contains("Pilihan penyelesaian") == true)
        #expect(initial.paymentNotice?.contains("Hubungi Narita") == false)
        let waiting = try order("late_paid", "awaiting_stock")
        let refund = try order("late_paid", "refund_pending")
        let failed = try order("late_paid", "refund_failed")
        #expect(waiting.resolutionKey(for: selected) != key)
        #expect(refund.resolutionKey(for: selected) != key)
        #expect(refund.resolutionKey(for: selected) != failed.resolutionKey(for: selected))
        for (code, message) in [("refund_pending", "Tunggu konfirmasi"), ("refund_failed", "Pengembalian dana gagal"),
                                ("awaiting_stock", "menunggu stok pengganti"), ("unknown", "stok belum cukup")] {
            let late = try order("late_paid", code)
            #expect(late.paymentNotice?.contains(message) == true)
            #expect(!late.canRepeatOrder)
            #expect(!late.canPay(at: .distantPast))
        }
        let held = try order("pending", "contact_store")
        #expect(!held.canPay(at: .distantPast))
        #expect(!held.canRepeatOrder)
        #expect(held.paymentNotice?.contains("Hubungi Narita") == true)
        let paid = try order("paid", "refund_failed")
        #expect(paid.paymentNotice == nil)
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
        let receipt = CheckoutReceipt(id: order.id, accessToken: nil)
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        defaults.set(true, forKey: receipt.paymentCheckKey)
        let reopened = CheckoutReceipt(id: order.id, accessToken: nil)
        #expect(defaults.bool(forKey: reopened.paymentCheckKey))
        let other = CheckoutReceipt(id: order.id + 1, accessToken: nil)
        #expect(!defaults.bool(forKey: other.paymentCheckKey))
        #expect(other.shouldKeepPaymentCheck(order, inquirySucceeded: true))
        #expect(reopened.shouldKeepPaymentCheck(order, inquirySucceeded: false))
        #expect(!reopened.shouldKeepPaymentCheck(order, inquirySucceeded: true))
        let end = try #require(order.deadline)
        #expect(order.canPay(at: end.addingTimeInterval(-1)))
        #expect(!order.canPay(at: end))
        #expect(!order.canPay(at: end.addingTimeInterval(1)))
        let malformed = payload.replacingOccurrences(of: "2026-12-13T10:30:00Z", with: "invalid")
        let invalid = try JSONDecoder().decode(CheckoutOrder.self, from: Data(malformed.utf8))
        #expect(!invalid.canPay(at: end.addingTimeInterval(-1)))
        let link = #"{"payment_url":"https://sandbox.doku.com/checkout-link-v2/example","expires_at":"2026-12-13T10:30:00Z"}"#
        let payment = try JSONDecoder().decode(CheckoutPayment.self, from: Data(link.utf8))
        #expect(payment.valid(at: end.addingTimeInterval(-1)))
        #expect(!payment.valid(at: end))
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
        #expect(retry.review.owner != CheckoutReview.scope(41))
        #expect(retry.review.matchesCart(["bulat-500g": 1, "bulat": 1]))
        #expect(!retry.review.matchesCart(["bulat-500g": 3]))
        #expect(retry.review.cartNotice([:]) == nil)
        #expect(retry.review.cartNotice(["bulat": 1, "bulat-500g": 1]) == nil)
        #expect(retry.review.cartNotice(["bulat-500g": 3]) != nil)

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
        let online = PendingCheckout(review: review, method: .doku)
        func conflict(_ quoteKey: String, _ body: String) -> APIError {
            let raw = """
            {"error":{"code":"payment_method_conflict","quote_key":"\(quoteKey)","order":\(body)}}
            """
            return APIError(status: 409, message: "conflict", code: "payment_method_conflict", conflictBody: Data(raw.utf8))
        }
        let issue = conflict(key, payload)
        #expect(!issue.clearsReservation)
        #expect(online.recoveredReceipt(issue)?.id == 73)
        #expect(online.recoveredReceipt(issue)?.accessToken == guest)
        #expect(retry.recoveredReceipt(issue) == nil)
        #expect(online.recoveredReceipt(conflict("wrong", payload)) == nil)
        #expect(online.recoveredReceipt(conflict(key, payload.replacingOccurrences(of: "180000", with: "123456"))) == nil)
        #expect(APIError(status: 409, message: "", code: "out_of_stock").clearsReservation)
        #expect(APIError(status: 409, message: "", code: "stale_quote").clearsReservation)
        #expect(!APIError(status: 409, message: "").clearsReservation)
        let priced = try JSONDecoder().decode(CheckoutOrder.self, from: Data(payload.utf8))
        let reordered = CheckoutReview(quote: quote, lines: priced.items, delivery: .pickup,
                                       recipient: "Test", address: "", owner: review.owner)
        #expect(reordered.matchesCart(["bulat": 1, "bulat-500g": 1]))
        #expect(PendingCheckout(review: reordered, method: .atStore).matches(priced))
        for (value, replacement) in [("1000", "500"), ("pay_at_store", "doku"), ("180000", "190000"),
                                     ("moro_pickup", "batam"), (guest, ""), (guest, String(repeating: "z", count: 64))] {
            let mismatch = payload.replacingOccurrences(of: value, with: replacement)
            #expect(try !matches(mismatch))
        }
    }

    @Test func reauthenticationRestoresOnlyTheSameBuyersPendingCheckout() throws {
        let shop = Shop()
        shop.token = UUID().uuidString
        #expect(shop.checkoutOwner == nil)
        shop.checkoutAccountID = 41
        let owner = try #require(shop.checkoutOwner)
        // The unsigned simulator has no Keychain entitlement. Exercise the same
        // serialization and replacement guards against isolated storage.
        var values: [String: String] = [:]
        let storage = PendingCheckout.Storage(read: { values[$0] }, write: { values[$0] = $1 }, remove: { values[$0] = nil })
        func attempt(_ key: String) -> PendingCheckout {
            let quote = CheckoutQuote(key: key, subtotal: 120000, shippingFee: 0, total: 120000,
                                      paymentMethods: ["pay_at_store"], guestToken: nil)
            let review = CheckoutReview(quote: quote, lines: CheckoutLine.cart(["bulat": 1]),
                                        delivery: .pickup, recipient: "Test", address: "", owner: owner)
            return PendingCheckout(review: review, method: .atStore)
        }
        let first = attempt(String(repeating: "a", count: 32))
        let next = attempt(String(repeating: "b", count: 32))
        let unavailable = PendingCheckout.Storage(read: { _ in nil }, write: { _, _ in throw AccountError.keychain },
                                                  remove: { _ in Issue.record("Unexpected removal") })
        #expect(throws: AccountError.self) { try first.save(storage: unavailable) }
        try first.save(storage: storage)
        try first.save(storage: storage)
        shop.token = nil
        #expect(try !first.isCurrent(for: shop.checkoutOwner, storage: storage))
        shop.token = UUID().uuidString
        shop.checkoutAccountID = 42
        #expect(try !first.isCurrent(for: shop.checkoutOwner, storage: storage))
        shop.token = UUID().uuidString
        #expect(shop.checkoutOwner == nil)
        shop.checkoutAccountID = 41
        #expect(try first.isCurrent(for: shop.checkoutOwner, storage: storage))
        try PendingCheckout.discardDamaged(owner: owner, storage: storage)
        #expect(try PendingCheckout.load(owner: owner, storage: storage)?.headers == first.headers)
        #expect(throws: AccountError.self) { try next.save(storage: storage) }
        values.removeValue(forKey: owner)
        try next.save(storage: storage)
        #expect(try !first.isCurrent(for: shop.checkoutOwner, storage: storage))
        #expect(try PendingCheckout.load(owner: owner, storage: storage) == next)
        let other = CheckoutReview.scope(42)
        values[other] = values[owner]
        #expect(throws: PendingCheckout.DamagedRecord.self) { try PendingCheckout.load(owner: other, storage: storage) }
    }

    @Test func upgradingSessionCheckoutKeepsOriginalUntilAccountCopyIsReadable() throws {
        let session = UUID().uuidString
        let legacy = CheckoutReview.legacyScope(session)
        let owner = CheckoutReview.scope(41)
        let quote = CheckoutQuote(key: String(repeating: "a", count: 32), subtotal: 120000, shippingFee: 0,
                                  total: 120000, paymentMethods: ["pay_at_store"], guestToken: nil)
        let review = CheckoutReview(quote: quote, lines: CheckoutLine.cart(["bulat": 1]),
                                    delivery: .pickup, recipient: "Test", address: "", owner: legacy)
        let original = PendingCheckout(review: review, method: .atStore)
        var values: [String: String] = [:]
        var writable = false
        let storage = PendingCheckout.Storage(read: { values[$0] }, write: { key, value in
            if key == legacy || writable { values[key] = value }
        }, remove: { values[$0] = nil })
        try original.save(storage: storage)
        // Even the same buyer's new token cannot identify a pre-upgrade
        // record. Leave it untouched rather than guessing who owned it.
        let replacement = UUID().uuidString
        let before = values
        #expect(try PendingCheckout.recover(owner: owner, session: replacement, storage: storage) == nil)
        #expect(values == before)
        #expect(try PendingCheckout.recover(owner: CheckoutReview.scope(42), session: UUID().uuidString, storage: storage) == nil)
        #expect(throws: AccountError.self) { try PendingCheckout.recover(owner: owner, session: session, storage: storage) }
        #expect(try PendingCheckout.load(owner: legacy, storage: storage) == original)
        writable = true
        let moved = try #require(try PendingCheckout.recover(owner: owner, session: session, storage: storage))
        #expect(moved.headers == original.headers)
        #expect(moved.method == original.method)
        #expect(moved.review.owner == owner)
        #expect(values[legacy] == nil)
        #expect(try PendingCheckout.recover(owner: owner, session: UUID().uuidString, storage: storage) == moved)
        values[legacy] = "{"
        #expect(try PendingCheckout.recover(owner: owner, session: session, storage: storage) == moved)
        #expect(values[legacy] == "{")
        #expect(try PendingCheckout.load(owner: owner, storage: storage) == moved)
    }

    @Test func decodedButInconsistentCheckoutCannotBeRetried() throws {
        let owner = CheckoutReview.scope(41)
        let pack = CheckoutLine(variant: "bulat", quantity: 1, packGrams: 500)
        var value: String?
        let storage = PendingCheckout.Storage(read: { _ in value }, write: { _, _ in Issue.record("Unexpected write") },
                                              remove: { _ in Issue.record("Unexpected removal") })
        for (lines, total) in [([pack], 1), ([pack, pack], 120000), ([], 60000),
                               ([CheckoutLine(variant: "bulat", quantity: 0, packGrams: 500)], 60000)] {
            let quote = CheckoutQuote(key: String(repeating: "a", count: 32), subtotal: 60000, shippingFee: 0,
                                      total: total, paymentMethods: ["pay_at_store"], guestToken: nil)
            let review = CheckoutReview(quote: quote, lines: lines, delivery: .pickup,
                                        recipient: "Test", address: "", owner: owner)
            let pending = PendingCheckout(review: review, method: .atStore)
            value = String(decoding: try JSONEncoder().encode(pending), as: UTF8.self)
            #expect(throws: PendingCheckout.DamagedRecord.self) {
                try PendingCheckout.load(owner: owner, storage: storage)
            }
        }
    }

    @Test func damagedCheckoutRequiresExplicitDiscardAndLockedStorageCannotBeCleared() throws {
        let owner = CheckoutReview.scope(nil)
        var value: String? = "{"
        var locked = true
        let storage = PendingCheckout.Storage(read: { _ in
            guard !locked else { throw AccountError.keychain }
            return value
        }, write: { _, _ in Issue.record("Unexpected write") }, remove: { _ in value = nil })
        #expect(throws: AccountError.self) { try PendingCheckout.discardDamaged(owner: owner, storage: storage) }
        locked = false
        #expect(throws: PendingCheckout.DamagedRecord.self) { try PendingCheckout.load(owner: owner, storage: storage) }
        #expect(value == "{")
        try PendingCheckout.discardDamaged(owner: owner, storage: storage)
        #expect(value == nil)
    }
}

extension CheckoutTests {
    @Test func restoredQuoteValidatesPackPricesBeforeDisplay() throws {
        let owner = CheckoutReview.scope(41)
        var saved: String?
        let storage = PendingCheckout.Storage(read: { _ in saved },
            write: { _, _ in Issue.record("Unexpected write") }, remove: { _ in Issue.record("Unexpected removal") })
        func restore(price: Int?, grams: Int = 500) throws -> PendingCheckout? {
            var payload: [String: Any] = ["quote_key": String(repeating: "a", count: 32),
                "payment_methods": ["pay_at_store"], "subtotal": 120000, "shipping_fee": 0, "total": 120000]
            if let price {
                let item: [String: Any] = ["variant": "bulat", "quantity": 2, "pack_grams": grams, "unit_price": price]
                payload["items"] = [item]
            }
            let quote = try JSONDecoder().decode(CheckoutQuote.self, from: JSONSerialization.data(withJSONObject: payload))
            let review = CheckoutReview(quote: quote, lines: CheckoutLine.cart(["bulat-500g": 2]),
                                        delivery: .pickup, recipient: "Test", address: "", owner: owner)
            let pending = PendingCheckout(review: review, method: .atStore)
            saved = String(decoding: try JSONEncoder().encode(pending), as: UTF8.self)
            return try PendingCheckout.load(owner: owner, storage: storage)
        }
        #expect(try restore(price: nil) != nil)
        #expect(try restore(price: 60000)?.review.quote.items?.first?.unitPrice == 60000)
        #expect(throws: PendingCheckout.DamagedRecord.self) { try restore(price: Int.max) }
        #expect(throws: PendingCheckout.DamagedRecord.self) { try restore(price: 59000) }
        #expect(throws: PendingCheckout.DamagedRecord.self) { try restore(price: 60000, grams: 1000) }
    }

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

extension CheckoutTests {
    @Test func savedGuestHistoryAndResolution() throws {
        let ids = KeychainStore.guestIDs(in: [
            "customer-session-protected", "guest-order-2", "guest-order-100", "guest-order-2",
            "guest-order--1", "guest-order-01", "last-guest-order", "guest-order-0"
        ])
        #expect(ids == [100, 2])
        let data = Data(#"{"id":2,"message":"Pilih","wait_date":"2099-01-02","can_refund":true}"#.utf8)
        let result = try JSONDecoder().decode(OrderResolution.self, from: data)
        #expect(result.canRefund)
        #expect(result.body(for: .wait) == ["choice": "wait", "date": "2099-01-02"])
        #expect(result.body(for: .refund) == ["choice": "refund", "date": ""])
    }
}
