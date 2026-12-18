import SwiftUI

struct Bootstrap: Decodable {
    let apple, google, facebook, email, dokuReady: Bool
    let whatsapp: String
    let delivery: String?
    enum CodingKeys: String, CodingKey {
        case apple, google, facebook, email, whatsapp, delivery
        case dokuReady = "doku_ready"
    }
}

struct Product: Identifiable, Decodable {
    let slug, name, image, description: String
    let pricePerKg, pricePerPack, packGrams: Int
    let id, packLabel: String
    let inStock: Bool
    let color, shape: String?
    enum CodingKeys: String, CodingKey {
        case slug, name, image, description, color, shape
        case pricePerKg = "price_per_kg"
        case id = "cart_key"
        case packGrams = "pack_grams"
        case packLabel = "pack_label"
        case pricePerPack = "price_per_pack"
        case inStock = "in_stock"
    }
}

struct ProductVariety: Identifiable {
    let slug, name, image, description: String
    let color, shape: String?
    let packs: [Product]

    var id: String { slug }
    var inStock: Bool { packs.contains(where: \.inStock) }

    func pack(grams: Int) -> Product? {
        packs.first { $0.packGrams == grams }
    }

    static func grouped(from products: [Product]) -> [ProductVariety] {
        var order: [String] = []
        var grouped: [String: [Product]] = [:]
        for product in products {
            if grouped[product.slug] == nil {
                order.append(product.slug)
            }
            grouped[product.slug, default: []].append(product)
        }
        return order.compactMap { slug in
            guard let items = grouped[slug], let first = items.first else { return nil }
            let sorted = items.sorted { $0.packGrams > $1.packGrams }
            return ProductVariety(
                slug: slug,
                name: first.name,
                image: first.image,
                description: first.description,
                color: first.color,
                shape: first.shape,
                packs: sorted
            )
        }
    }
}

struct EmptyResponse: Decodable {}
struct APIError: LocalizedError {
    let status: Int
    let message: String
    var code: String? = nil
    var conflictBody: Data? = nil
    var errorDescription: String? { message }

    var clearsReservation: Bool {
        status == 400 || status == 404 || (status == 409 && (code == "out_of_stock" || code == "stale_quote"))
    }
}

enum API {
    nonisolated static let publicSite = URL(string: "https://kerupukatomnarita.com")!
    #if DEBUG && targetEnvironment(simulator)
    nonisolated static let base = URL(string: "http://127.0.0.1:28638")!
    #else
    nonisolated static let base = publicSite
    #endif

    // Even custom guest and order headers must stay on the API origin.
    private final class NoRedirect: NSObject, URLSessionTaskDelegate {
        nonisolated func urlSession(_ session: URLSession, task: URLSessionTask,
                                    willPerformHTTPRedirection response: HTTPURLResponse,
                                    newRequest request: URLRequest,
                                    completionHandler: @escaping @Sendable (URLRequest?) -> Void) {
            completionHandler(nil)
        }
    }
    static let session: URLSession = {
        let config = URLSessionConfiguration.ephemeral
        config.httpCookieStorage = nil
        config.timeoutIntervalForRequest = 25
        return URLSession(configuration: config, delegate: NoRedirect(), delegateQueue: nil)
    }()
}

@Observable final class Shop {
    var config: Bootstrap?
    var protectsSavedSignIn = false
    private(set) var sessionExpired = false
    private var interruptedCarts: [[String: Int]] = []
    var interruptedCart: [String: Int]? { interruptedCarts.first }
    var token: String? {
        didSet {
            guard oldValue != token else { return }
            let keepGuestDraft = sessionExpired && checkoutAccountID == nil
            if let id = checkoutAccountID, !sessionExpired {
                defaults.removeObject(forKey: "account-cart-\(id)")
                defaults.removeObject(forKey: "interrupted-cart-\(id)")
            }
            repeatBase = nil
            interruptedCarts = []
            if token != nil {
                sessionExpired = false
                defaults.removeObject(forKey: "cart")
            }
            checkoutAccountID = nil
            checkoutNavigationID = UUID()
            if oldValue != nil {
                if token == nil { protectsSavedSignIn = false }
                if !keepGuestDraft { cart = [:] }
                receiptID = nil
                receiptToken = nil
            }
        }
    }
    var products = [Product]() {
        didSet { varieties = ProductVariety.grouped(from: products) }
    }
    private(set) var varieties = [ProductVariety]()
    var tab = 0
    var featured = ""
    var checkoutNavigationID = UUID()
    var checkoutAccountID: Int64?
    // Keep only pack counts, separate from the guest draft. Logout never
    // calls this path. A new bearer must resolve /account before recovery.
    func expireSession(_ sent: String) {
        guard token == sent else { return }
        sessionExpired = true
        token = nil
    }

    // Older builds shared one key. Only the original restored session may
    // claim its draft, and only after /account verifies the bearer.
    func restoreSavedSession(_ saved: String?) {
        if let legacy = defaults.dictionary(forKey: "cart") as? [String: Int] {
            if let saved {
                defaults.set(legacy, forKey: "cart-" + CheckoutReview.legacyScope(saved))
            } else if cart.isEmpty {
                cart = legacy
            }
            defaults.removeObject(forKey: "cart")
        }
        token = saved
    }

    func verifyCheckoutBuyer() async throws {
        guard let session = token, checkoutAccountID == nil else { return }
        let contact: CheckoutContact = try await request("/api/v1/account")
        try Task.checkCancellation()
        guard token == session, contact.id > 0 else { throw AccountError.invalidResponse }
        if checkoutAccountID == nil { identifyCheckoutBuyer(contact.id) }
    }

    func identifyCheckoutBuyer(_ id: Int64) {
        guard let token, id > 0 else { return }
        checkoutAccountID = id
        let legacyKey = "cart-" + CheckoutReview.legacyScope(token)
        let active = (defaults.dictionary(forKey: "account-cart-\(id)") ?? defaults.dictionary(forKey: legacyKey)) as? [String: Int]
        interruptedCarts = defaults.array(forKey: "interrupted-cart-\(id)") as? [[String: Int]] ?? []
        if let active, !active.isEmpty {
            if cart.isEmpty {
                cart = active
                restoredLocalCart = true
            } else if cart != active && !interruptedCarts.contains(active) {
                interruptedCarts.insert(active, at: 0)
            }
        }
        interruptedCarts.removeAll { $0 == cart }
        defaults.set(interruptedCarts, forKey: "interrupted-cart-\(id)")
        if !cart.isEmpty { defaults.set(cart, forKey: "account-cart-\(id)") }
        defaults.removeObject(forKey: legacyKey)
        defaults.removeObject(forKey: "guest-cart")
    }

    func resolveInterruptedCart(restore: Bool) {
        guard let id = checkoutAccountID, let interruptedCart else { return }
        if restore { cart = interruptedCart }
        interruptedCarts.removeFirst()
        defaults.set(interruptedCarts, forKey: "interrupted-cart-\(id)")
    }

    var checkoutOwner: String? {
        // A restored session must identify itself before reading any pending order.
        guard token == nil || checkoutAccountID != nil else { return nil }
        return CheckoutReview.scope(checkoutAccountID)
    }
    var receiptReturnID = UUID()
    var receiptID: Int?
    var receiptToken: String?
    private let defaults: UserDefaults
    private(set) var repeatBase: [CheckoutLine]?
    private(set) var repeatWasPartial = false

    func applyRepeat(_ updated: [String: Int], partial: Bool) {
        let base = repeatBase ?? CheckoutLine.cart(cart)
        cart = updated
        if checkoutAccountID != nil { repeatBase = base }
        repeatWasPartial = partial
        checkoutNavigationID = UUID()
        tab = 1
    }

    // An empty stored dictionary is an explicit clear awaiting acknowledgement.
    // No key means this device has no local opinion on a remote cart.
    var pendingCartClear: Bool {
        guard let id = checkoutAccountID, cart.isEmpty else { return false }
        return defaults.dictionary(forKey: "account-cart-\(id)")?.isEmpty == true
    }

    func acknowledgeCart(_ saved: [CheckoutLine]) {
        guard saved == CheckoutLine.cart(cart) else { return }
        repeatBase = nil
        if let id = checkoutAccountID, cart.isEmpty {
            defaults.removeObject(forKey: "account-cart-\(id)")
        }
    }

    private(set) var restoredLocalCart = false
    var cart: [String: Int] {
        didSet {
            repeatBase = nil
            repeatWasPartial = false
            restoredLocalCart = false
            defaults.set(cart, forKey: checkoutAccountID.map { "account-cart-\($0)" } ?? "guest-cart")
        }
    }
    var loadError: String?
    private var refreshing = false
    #if DEBUG
    private var failNextRefresh = CommandLine.arguments.contains("--uitest-fail-first-refresh")
    #endif

    init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
        #if DEBUG
        if CommandLine.arguments.contains("--uitest-reset-cart") {
            defaults.removeObject(forKey: "cart")
            defaults.removeObject(forKey: "guest-cart")
        }
        #endif
        self.cart = defaults.dictionary(forKey: "guest-cart") as? [String: Int] ?? [:]
    }

    private static let decoder = JSONDecoder()

    func packLimit(_ id: String) -> Int {
        guard let product = products.first(where: { $0.id == id }), product.inStock else { return 0 }
        // With less than one kilogram available, only a single 500 g pack fits.
        // The server checks the combined quantity for all other stock levels.
        if product.packGrams == 500,
           products.contains(where: { $0.slug == product.slug && $0.packGrams == 1000 && !$0.inStock }) {
            return 1
        }
        return Int(UInt32.max)
    }

    func canAdd(_ product: Product, quantity: Int = 1) -> Bool {
        quantity > 0 && (cart[product.id] ?? 0) <= packLimit(product.id) - quantity
    }

    var totalCartPacks: Int {
        cart.values.reduce(0, +)
    }

    var totalCartGrams: Int {
        CheckoutLine.cart(cart).reduce(0) { $0 + $1.weight }
    }

    var estimatedCartSubtotal: Int {
        products.reduce(0) { $0 + (cart[$1.id] ?? 0) * $1.pricePerPack }
    }

    func request<T: Decodable>(_ path: String, method: String = "GET",
                               body: [String: Any]? = nil, headers: [String: String] = [:]) async throws -> T {
        guard path.hasPrefix("/"), !path.hasPrefix("//"),
              let url = URL(string: path, relativeTo: API.base)?.absoluteURL,
              url.host == API.base.host, url.port == API.base.port, url.scheme == API.base.scheme else {
            throw URLError(.badURL)
        }
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.allHTTPHeaderFields = headers
        req.setValue("ios", forHTTPHeaderField: "X-Client-Platform")
        req.setValue(Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String, forHTTPHeaderField: "X-App-Version")
        let sent = headers["X-Order-Token"] == nil && headers["X-Guest-Token"] == nil ? token : nil
        if let sent { req.setValue("Bearer \(sent)", forHTTPHeaderField: "Authorization") }
        if let body {
            req.httpBody = try JSONSerialization.data(withJSONObject: body)
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        let data: Data
        let response: URLResponse
        do { (data, response) = try await API.session.data(for: req) }
        catch {
            try Task.checkCancellation()
            throw APIError(status: 0, message: "Tidak dapat terhubung. Periksa koneksi lalu coba lagi.")
        }
        let status = (response as? HTTPURLResponse)?.statusCode ?? 0
        guard (200...299).contains(status) else {
            if status == 401, let sent, token == sent, !path.hasPrefix("/api/v1/auth/") {
                expireSession(sent)
                try KeychainStore.clearCustomerSession()
            }
            let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any]
            let detail = object?["error"] as? [String: Any]
            let code = detail?["code"] as? String
            throw APIError(status: status, message: detail?["message"] as? String ?? "Permintaan gagal. Coba lagi.",
                           code: code, conflictBody: code == "payment_method_conflict" ? data : nil)
        }
        do {
            return try Self.decoder.decode(T.self, from: data.isEmpty ? Data("{}".utf8) : data)
        } catch {
            throw APIError(status: status, message: "Jawaban toko tidak dapat dibaca. Coba lagi.")
        }
    }

    func refresh() async {
        guard !refreshing else { return }
        refreshing = true
        defer { refreshing = false }
        #if DEBUG
        if failNextRefresh {
            failNextRefresh = false
            loadError = "Tidak dapat terhubung. Periksa koneksi lalu coba lagi."
            return
        }
        #endif
        do {
            async let catalog: [Product] = request("/api/v1/products")
            config = try await request("/api/v1/bootstrap")
            products = try await catalog
            if !products.contains(where: { $0.slug == featured }) { featured = products.first?.slug ?? "" }
            loadError = nil
        } catch {
            if !Task.isCancelled { loadError = error.localizedDescription }
        }
    }

    func open(_ url: URL) {
        guard url.scheme == "https", url.host == API.publicSite.host, url.port == nil else { return }
        let parts = url.pathComponents
        guard parts.count >= 3 else { return }
        if parts[1] == "produk", parts.count == 3 {
            featured = parts[2]
            tab = 0
        } else if parts[1] == "orders", let id = Int(parts[2]), id > 0 {
            guard parts.count == 3 || (parts.count == 5 && parts[3] == "terima-kasih" &&
                parts[4].count == 32 && parts[4].allSatisfy(\.isHexDigit)) else { return }
            receiptToken = nil
            receiptID = id
            receiptReturnID = UUID()
            tab = 2
        }
    }
}
