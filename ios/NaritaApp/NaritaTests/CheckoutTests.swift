import Foundation
import Testing
@testable import Narita

@MainActor struct CheckoutTests {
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
        #expect(quote.matches(lines, delivery: .kantorPos))
        #expect(!quote.matches(lines, delivery: .pickup))
        #expect(!quote.matches(CheckoutLine.cart(["bulat": 1]), delivery: .kantorPos))
        for (old, new) in [("267300", "180000"), ("60000", "59000"), ("60000", String(Int.max)),
                           ("500", "1000"), ("unit_price", "missing")] {
            let data = Data(payload.replacingOccurrences(of: old, with: new).utf8)
            let invalid = try JSONDecoder().decode(CheckoutQuote.self, from: data)
            #expect(!invalid.matches(lines, delivery: .kantorPos))
        }
    }
}
