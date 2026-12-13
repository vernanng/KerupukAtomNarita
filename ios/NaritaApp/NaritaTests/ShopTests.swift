import Foundation
import Testing
@testable import Narita

@MainActor struct ShopTests {
    @Test func sessionChangeDiscardsDeliveryState() {
        let shop = Shop()
        let initialCart = shop.cart
        defer { shop.cart = initialCart }
        shop.token = "test-session"
        shop.receiptID = 42
        let checkout = shop.checkoutNavigationID
        shop.token = nil
        #expect(shop.checkoutNavigationID != checkout)
        #expect(shop.receiptID == nil)
        #expect(shop.cart.isEmpty)
    }

    @Test func returnLinks() {
        let shop = Shop()
        let token = String(repeating: "a", count: 32)
        shop.open(URL(string: "https://example.org/orders/1/terima-kasih/" + token)!)
        shop.open(API.publicSite.appending(path: "orders/3/terima-kasih/invalid"))
        #expect(shop.receiptID == nil)
        shop.open(API.publicSite.appending(path: "orders/17/terima-kasih/" + token))
        #expect(shop.receiptToken == nil)
        #expect(shop.receiptID == 17)
        #expect(shop.tab == 2)
        shop.open(API.publicSite.appending(path: "orders/42"))
        #expect(shop.receiptToken == nil)
        shop.open(API.publicSite.appending(path: "produk/panjang"))
        #expect(shop.featured == "panjang")
        #expect(shop.tab == 0)
    }

    @Test func product() throws {
        let payload = #"{"name":"Bulat","slug":"bulat","image":"a","description":"b","price_per_kg":120000,"price_per_pack":60000,"pack_label":"500 g","cart_key":"bulat-500g","pack_grams":500,"in_stock":false}"#
        let product = try JSONDecoder().decode(Product.self, from: Data(payload.utf8))
        #expect(!product.inStock)
        #expect(rupiah(product.pricePerPack) == "Rp 60.000")
    }
}
