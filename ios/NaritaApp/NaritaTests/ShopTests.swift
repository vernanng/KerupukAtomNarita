import Foundation
import Security
import Testing
@testable import Narita

@MainActor struct ShopTests {
    @Test(arguments: [errSecSuccess, errSecInteractionNotAllowed, errSecNotAvailable])
    func protectedSignInNeverReadsRegularSession(_ protectedStatus: OSStatus) {
        func regularSession() -> KeychainStore.Session? {
            Issue.record("Protected sign-in must never read the regular Keychain item.")
            return nil
        }
        let saved = KeychainStore.SavedSignIn(protectedStatus: protectedStatus, regularSession: regularSession())
        guard case .protected = saved else {
            Issue.record("The saved sign-in must stay locked.")
            return
        }
    }

    @Test func missingProtectedSignInRestoresRegularSession() {
        let regular = KeychainStore.Session(token: "regular-session", appleUserID: nil)
        let saved = KeychainStore.SavedSignIn(protectedStatus: errSecItemNotFound, regularSession: regular)
        guard case .regular(let session) = saved else {
            Issue.record("A device without a protected sign-in should restore a regular session.")
            return
        }
        #expect(session?.token == regular.token)
    }

    @Test func reconcileRemoteCartAfterVerification() {
        let local = CheckoutLine.cart(["bulat": 1])
        let remote = CheckoutSavedCart(items: CheckoutLine.cart(["panjang": 2]))
        #expect(remote.reconcile(local: local, edited: false) == .choose)
        #expect(remote.reconcile(local: local, edited: true) == .choose)
        #expect(remote.reconcile(local: [], edited: true) == .choose)
        #expect(remote.reconcile(local: [], edited: false) == .restore)
        #expect(remote.reconcile(local: remote.items, edited: true) == .unchanged)
        #expect(CheckoutSavedCart(items: []).reconcile(local: local, edited: true) == .save)
        #expect(CheckoutSavedCart(items: []).reconcile(local: local, edited: false) == .unchanged)
    }

    @Test func expiredClearDoesNotRestoreOldRemoteCart() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let shop = Shop(defaults: defaults)
        shop.token = "first"
        shop.identifyCheckoutBuyer(41)
        #expect(!shop.pendingCartClear)
        shop.cart = ["bulat": 1]
        let remote = CheckoutSavedCart(items: CheckoutLine.cart(shop.cart))
        shop.cart = [:]
        shop.expireSession("first")
        #expect(!shop.pendingCartClear)
        shop.token = "second"
        shop.identifyCheckoutBuyer(41)
        #expect(remote.reconcile(local: [], edited: shop.pendingCartClear) == .choose)
        shop.acknowledgeCart([])
        #expect(!shop.pendingCartClear)
    }

    @Test func legacyCartStaysWithRestoredSession() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let packs = ["bulat": 2]
        defaults.set(packs, forKey: "cart")
        let shop = Shop(defaults: defaults)
        shop.restoreSavedSession("expired")
        #expect(shop.cart.isEmpty)
        shop.expireSession("expired")
        #expect(shop.cart.isEmpty)
        shop.token = "other"
        shop.identifyCheckoutBuyer(42)
        #expect(shop.cart.isEmpty)
        shop.token = nil

        defaults.set(packs, forKey: "cart")
        shop.restoreSavedSession("valid")
        #expect(shop.cart.isEmpty)
        shop.identifyCheckoutBuyer(41)
        #expect(shop.cart == packs)
        shop.token = nil
        defaults.set(packs, forKey: "cart")
        shop.restoreSavedSession(nil)
        #expect(shop.cart == packs)
    }

    @Test func expiredCartRequiresTheSameVerifiedBuyer() throws {
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let shop = Shop(defaults: defaults)
        let buyer: Int64 = 41
        let packs = ["bulat": 1, "bulat-500g": 2]
        shop.token = "unverified"
        shop.cart = packs
        shop.expireSession("unverified")
        #expect(shop.cart == packs)
        shop.token = "first"
        shop.identifyCheckoutBuyer(buyer)
        shop.cart = packs
        shop.expireSession("stale")
        #expect(shop.cart == packs)
        shop.expireSession("first")
        #expect(shop.sessionExpired)
        #expect(shop.cart.isEmpty)
        #expect(shop.interruptedCart == nil)

        let reopened = Shop(defaults: defaults)
        reopened.token = "other"
        reopened.identifyCheckoutBuyer(buyer + 1)
        #expect(reopened.cart.isEmpty)
        #expect(reopened.interruptedCart == nil)
        reopened.token = "second"
        #expect(reopened.cart.isEmpty)
        reopened.identifyCheckoutBuyer(buyer)
        #expect(reopened.cart == packs)
        #expect(reopened.interruptedCart == nil)
        #expect(reopened.restoredLocalCart)
        reopened.cart = packs
        #expect(!reopened.restoredLocalCart)

        reopened.expireSession("second")
        reopened.cart = ["panjang": 1]
        reopened.token = "third"
        reopened.identifyCheckoutBuyer(buyer)
        #expect(reopened.cart == ["panjang": 1])
        #expect(reopened.interruptedCart == packs)
        reopened.expireSession("third")
        reopened.cart = ["panjang": 2]
        reopened.token = "next"
        reopened.identifyCheckoutBuyer(buyer)
        #expect(reopened.cart == ["panjang": 2])
        #expect(reopened.interruptedCart == ["panjang": 1])
        reopened.resolveInterruptedCart(restore: false)
        #expect(reopened.cart == ["panjang": 2])
        #expect(reopened.interruptedCart == packs)
        reopened.resolveInterruptedCart(restore: true)
        #expect(reopened.cart == packs)
        #expect(reopened.interruptedCart == nil)
        reopened.token = nil
        reopened.token = "fourth"
        reopened.identifyCheckoutBuyer(buyer)
        #expect(reopened.cart.isEmpty)
    }

    @Test func repeatOnlyAddsApprovedVarieties() throws {
        let cart = ["bulat": 1, "panjang": 2]
        let lines = CheckoutLine.cart(["bulat": 1, "bulat-500g": 1, "panjang": 3])
        let partial = try JSONDecoder().decode(RepeatPreview.self, from: Data(#"{"allowed":["bulat"]}"#.utf8))
        let updated = try partial.adding(lines, to: cart)
        #expect(updated == ["bulat": 2, "bulat-500g": 1, "panjang": 2])
        let suite = UUID().uuidString
        let defaults = try #require(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let shop = Shop(defaults: defaults)
        shop.token = "first"
        shop.identifyCheckoutBuyer(41)
        shop.cart = cart
        shop.tab = 2
        let previous = shop.checkoutNavigationID
        shop.applyRepeat(updated, partial: true)
        #expect(shop.cart == updated)
        #expect(shop.tab == 1)
        #expect(shop.checkoutNavigationID != previous)
        #expect(shop.repeatWasPartial)
        let synced = CheckoutSavedCart(items: CheckoutLine.cart(cart))
        let local = CheckoutLine.cart(updated)
        #expect(synced.reconcile(local: local, edited: false, repeatBase: shop.repeatBase) == .save)
        let changed = CheckoutSavedCart(items: [])
        #expect(changed.reconcile(local: local, edited: false, repeatBase: shop.repeatBase) == .choose)
        shop.acknowledgeCart(local)
        #expect(shop.repeatBase == nil)
        shop.cart = [:]
        #expect(!shop.repeatWasPartial)
        let unchanged = try RepeatPreview(allowed: []).adding(lines, to: cart)
        #expect(unchanged == cart)
        let all = try RepeatPreview(allowed: ["bulat", "panjang"]).adding(lines, to: [:])
        #expect(CheckoutLine.cart(all) == lines)
    }

    @Test func sessionChangeDiscardsDeliveryState() {
        let shop = Shop()
        let initialCart = shop.cart
        defer { shop.cart = initialCart }
        shop.token = "test-session"
        shop.protectsSavedSignIn = true
        shop.receiptID = 42
        let checkout = shop.checkoutNavigationID
        shop.token = nil
        #expect(shop.checkoutNavigationID != checkout)
        #expect(shop.receiptID == nil)
        #expect(shop.cart.isEmpty)
        #expect(!shop.protectsSavedSignIn)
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
        shop.token = "restored-session"
        #expect(shop.receiptID == 42)
        #expect(shop.tab == 2)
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

    @Test func varietiesGroupingAndSubtotal() throws {
        let payload = #"""
        [
          {"name":"Bulat","slug":"bulat","image":"/static/varian-bulat.webp","description":"Bulat","color":"Keemasan","shape":"Bulat","price_per_kg":120000,"price_per_pack":60000,"pack_label":"500 g","cart_key":"bulat-500g","pack_grams":500,"in_stock":true},
          {"name":"Bulat","slug":"bulat","image":"/static/varian-bulat.webp","description":"Bulat","color":"Keemasan","shape":"Bulat","price_per_kg":120000,"price_per_pack":120000,"pack_label":"1 kg","cart_key":"bulat","pack_grams":1000,"in_stock":true},
          {"name":"Panjang","slug":"panjang","image":"/static/varian-panjang.webp","description":"Panjang","color":"Putih","shape":"Panjang","price_per_kg":120000,"price_per_pack":120000,"pack_label":"1 kg","cart_key":"panjang","pack_grams":1000,"in_stock":false}
        ]
        """#
        let products = try JSONDecoder().decode([Product].self, from: Data(payload.utf8))
        let shop = Shop()
        shop.products = products
        let varieties = shop.varieties
        #expect(varieties.count == 2)
        #expect(varieties[0].packs.map(\.packGrams) == [1000, 500])
        #expect(varieties[0].inStock)
        #expect(!varieties[1].inStock)

        let saved = shop.cart
        defer { shop.cart = saved }
        shop.cart = ["bulat": 1, "bulat-500g": 2]
        #expect(shop.totalCartPacks == 3)
        #expect(shop.totalCartGrams == 2000)
        #expect(shop.estimatedCartSubtotal == 240000)
        #expect(varieties[1].pack(grams: 500) == nil)
        let limited = payload.replacingOccurrences(of: #""cart_key":"bulat","pack_grams":1000,"in_stock":true"#,
                                                   with: #""cart_key":"bulat","pack_grams":1000,"in_stock":false"#)
        shop.products = try JSONDecoder().decode([Product].self, from: Data(limited.utf8))
        #expect(shop.packLimit("bulat-500g") == 1)
        #expect(shop.packLimit("bulat") == 0)
        #expect(!shop.canAdd(products[0]))
        shop.cart = [:]
        #expect(shop.canAdd(products[0]))
        #expect(!shop.canAdd(products[0], quantity: 2))
        shop.products = [products[2]]
        #expect(shop.varieties.map(\.slug) == ["panjang"])
        #expect(!shop.varieties[0].inStock)
    }

    @Test func bundleImageCacheCachesDecodedAssets() {
        BundleImageCache.clear()
        let first = BundleImageCache.image(named: "varian-bulat")
        let second = BundleImageCache.image(named: "varian-bulat")
        #expect(first != nil)
        #expect(first === second)
        #expect(BundleImageCache.image(named: "varian-does-not-exist") == nil)
    }
}
