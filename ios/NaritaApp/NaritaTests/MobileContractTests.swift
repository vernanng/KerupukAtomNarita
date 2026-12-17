import Foundation
import Testing
@testable import Narita

private final class ContractBundle {}

@MainActor
struct MobileContractTests {
    private func fixture(_ name: String) throws -> Data {
        let bundle = Bundle(for: ContractBundle.self)
        let resource = bundle.url(forResource: name, withExtension: "json", subdirectory: "mobile")
            ?? bundle.url(forResource: name, withExtension: "json")
        let url = try #require(resource, "Missing mobile fixture: \(name).json")
        return try Data(contentsOf: url)
    }

    @Test func loginAndRestoredAccount() throws {
        let session = try JSONDecoder().decode(AccountAuthResponse.self, from: fixture("session"))
        #expect(session.session_token == String(repeating: "a", count: 64))
        let signedIn = try #require(session.account)
        let restored = try JSONDecoder().decode(CustomerProfile.self, from: fixture("account"))
        for profile in [signedIn, restored] {
            #expect(profile.customer_name == "Rika")
            #expect(profile.whatsapp == "+628123456789")
            #expect(!profile.whatsapp_opt_in)
            #expect(profile.providers == ["email"])
        }
    }

    @Test func storefrontAndPickupQuote() throws {
        let config = try JSONDecoder().decode(Bootstrap.self, from: fixture("bootstrap"))
        #expect(config.email && !config.google && !config.facebook)
        #expect(!config.apple && !config.dokuReady)
        let packs = try JSONDecoder().decode([Product].self, from: fixture("products"))
        #expect(packs.map(\.id) == ["bulat", "bulat-500g"])
        #expect(packs.map(\.packGrams) == [1000, 500])
        #expect(packs.map(\.inStock) == [false, true])
        #expect(packs.map(\.pricePerPack) == [120000, 60000])

        let quote = try JSONDecoder().decode(CheckoutQuote.self, from: fixture("quote"))
        #expect(quote.key == String(repeating: "b", count: 32))
        #expect(quote.guestToken == nil)
        #expect(quote.paymentMethods == ["pay_at_store"])
        #expect(quote.subtotal == 180000)
        #expect(quote.shippingFee == 0)
        #expect(quote.total == quote.subtotal)
    }
}
