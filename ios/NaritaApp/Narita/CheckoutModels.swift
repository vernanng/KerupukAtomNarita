import Foundation

struct CheckoutLine: Codable, Hashable, Identifiable {
    let variant: String
    let quantity, packGrams: Int
    let unitPrice: Int?

    init(variant: String, quantity: Int, packGrams: Int, unitPrice: Int? = nil) {
        self.variant = variant
        self.quantity = quantity
        self.packGrams = packGrams
        self.unitPrice = unitPrice
    }

    var id: String { packGrams == 500 ? variant + "-500g" : variant }
    var requestBody: [String: Any] {
        ["variant": variant, "quantity": quantity, "pack_grams": packGrams]
    }
    var weight: Int { quantity * packGrams }

    enum CodingKeys: String, CodingKey {
        case variant, quantity
        case packGrams = "pack_grams", unitPrice = "unit_price"
    }

    static func cart(_ packs: [String: Int]) -> [Self] {
        packs.keys.sorted().compactMap { id in
            guard let quantity = packs[id], quantity > 0 else { return nil }
            let isHalfKilo = id.hasSuffix("-500g")
            let slug = isHalfKilo ? String(id.dropLast("-500g".count)) : id
            return Self(variant: slug, quantity: quantity, packGrams: isHalfKilo ? 500 : 1000)
        }
    }
}

struct RepeatPreview: Decodable {
    let allowed: Set<String>

    func adding(_ lines: [CheckoutLine], to cart: [String: Int]) throws -> [String: Int] {
        var result = cart
        for line in lines where allowed.contains(line.variant) {
            let existing = result[line.id] ?? 0
            guard line.quantity > 0, line.quantity <= Int(UInt32.max) - existing else {
                throw URLError(.badServerResponse)
            }
            result[line.id] = existing + line.quantity
        }
        return result
    }
}

struct CheckoutSavedCart: Decodable {
    let items: [CheckoutLine]

    enum Action { case restore, save, choose, unchanged }

    func reconcile(local: [CheckoutLine], edited: Bool, repeatBase: [CheckoutLine]? = nil) -> Action {
        let remote = items.sorted { $0.id < $1.id }
        if local == remote { return .unchanged }
        if let repeatBase { return repeatBase == remote ? .save : .choose }
        if items.isEmpty { return edited ? .save : .unchanged }
        if local.isEmpty && !edited { return .restore }
        return .choose
    }
}

struct CheckoutContact: Decodable {
    let id: Int64
    let customerName: String
    let whatsapp: String

    enum CodingKeys: String, CodingKey {
        case id, customerName = "customer_name"
        case whatsapp
    }
}

struct CheckoutDestination: Decodable, Hashable, Identifiable {
    let province, provinceCode, city, district, village, postalCode: String

    var id: Self { self }
    var label: String { "\(village), \(district), \(city)" }

    enum CodingKeys: String, CodingKey {
        case province = "Province", provinceCode = "ProvinceCode", city = "City"
        case district = "District", village = "Village", postalCode = "PostalCode"
    }
}

enum CheckoutDelivery: String, Codable, CaseIterable, Identifiable {
    case kantorPos = "kantor_pos"
    case pickup = "moro_pickup"
    case batam, karimun
    case tanjungBatu = "tanjung_batu"

    var id: String { rawValue }

    var title: String {
        switch self {
        case .kantorPos: "Kantor Pos (Pos Reguler)"
        case .pickup: "Ambil di toko Narita, Moro"
        case .batam: "Batam"
        case .karimun: "Karimun"
        case .tanjungBatu: "Tanjung Batu"
        }
    }

    var addressLabel: String? {
        switch self {
        case .kantorPos, .batam: "Alamat jalan"
        case .karimun: "Nama pelabuhan tujuan"
        case .pickup, .tanjungBatu: nil
        }
    }

    var subtitle: String {
        switch self {
        case .kantorPos: "38 provinsi · 0,5–50 kg"
        case .pickup: "Gratis ongkir · Toko Moro"
        case .batam: "Pengiriman regional · kelipatan 20 kg"
        case .karimun: "Kirim ke pelabuhan · kelipatan 20 kg"
        case .tanjungBatu: "Kirim regional · kelipatan 20 kg"
        }
    }

    var systemImage: String {
        switch self {
        case .kantorPos: "shippingbox.fill"
        case .pickup: "storefront.fill"
        case .batam, .karimun, .tanjungBatu: "ferry.fill"
        }
    }
}

struct CheckoutQuote: Codable, Hashable {
    private(set) var items: [CheckoutLine]? = nil
    let key: String
    let subtotal, shippingFee, total: Int
    let paymentMethods: [String]
    let guestToken: String?

    var hasValidAmounts: Bool {
        subtotal > 0 && shippingFee >= 0 && total >= subtotal && total - subtotal == shippingFee
    }

    enum CodingKeys: String, CodingKey {
        case items
        case key = "quote_key"
        case subtotal, shippingFee = "shipping_fee", total
        case paymentMethods = "payment_methods", guestToken = "guest_token"
    }

    func matchesPacks(_ lines: [CheckoutLine], delivery: CheckoutDelivery) -> Bool {
        guard delivery != .pickup || shippingFee == 0 else { return false }
        // Older servers only return totals. Never substitute cached product prices.
        guard let items else { return true }
        var expected = lines
        var remaining = subtotal
        for item in items {
            guard let index = expected.firstIndex(where: {
                $0.variant == item.variant && $0.packGrams == item.packGrams && $0.quantity == item.quantity
            }), item.quantity > 0, let price = item.unitPrice, price > 0,
               price <= remaining / item.quantity else { return false }
            expected.remove(at: index)
            remaining -= price * item.quantity
        }
        return expected.isEmpty && remaining == 0
    }
}

enum CheckoutPaymentMethod: String, Codable, Identifiable {
    case atStore = "pay_at_store"
    case doku

    var id: String { rawValue }
    var label: String {
        switch self {
        case .atStore: "Bayar saat ambil di toko"
        case .doku: "Bayar online (DOKU)"
        }
    }
}

struct CheckoutOrder: Decodable, Identifiable {
    let id: Int
    let status, paymentMethod, deliveryMethod: String
    let fulfillmentStatus: String?
    let address: String?
    let recipientName: String?
    let subtotal, shippingFee, total: Int
    let items: [CheckoutLine]
    let expiresAt, createdAt, accessToken: String?
    let canPay, canCheckPayment: Bool
    private(set) var paymentFollowUp: String? = nil

    var deadline: Date? {
        NaritaFormat.parseISO8601(expiresAt)
    }

    func canPay(at now: Date) -> Bool {
        guard !paymentHeld, canPay, status == "pending", let deadline else { return false }
        return deadline > now
    }

    var createdDate: Date? {
        NaritaFormat.parseISO8601(createdAt)
    }

    var formattedCreatedAt: String? {
        createdDate.map(NaritaFormat.orderDate)
    }

    var effectiveStatusCode: String {
        fulfillmentStatus.flatMap { $0.isEmpty ? nil : $0 } ?? status
    }

    var statusLabel: String {
        switch status {
        case "pending": paymentHeld ? "Perlu pemeriksaan toko" : "Menunggu pembayaran"
        case "pickup_unpaid": "Bayar saat diambil"
        case "paid": "Dibayar"
        case "pickup_ready": "Siap diambil"
        case "shipped": "Dikirim"
        case "collected", "fulfilled": "Selesai"
        case "expired": "Kedaluwarsa"
        case "late_paid": "Pembayaran diterima"
        case "refunded": "Dana dikembalikan"
        case "cancelled": "Dibatalkan"
        default: "Status belum tersedia"
        }
    }

    struct ResolutionKey: Hashable {
        let receipt: CheckoutReceipt
        let followUp: String?
    }

    func resolutionKey(for receipt: CheckoutReceipt) -> ResolutionKey? {
        guard status == "late_paid", id == receipt.id else { return nil }
        return ResolutionKey(receipt: receipt, followUp: paymentFollowUp)
    }

    var paymentHeld: Bool { paymentFollowUp == "contact_store" && (status == "pending" || status == "expired") }
    var canRepeatOrder: Bool { status != "late_paid" && !paymentHeld }

    var paymentNotice: String? {
        switch status {
        case "pending", "expired": paymentHeld ? "Jangan bayar lagi. Hubungi Narita dengan nomor pesanan ini untuk memeriksa pembayaran sebelumnya." : nil
        case "late_paid":
            switch paymentFollowUp {
            case "awaiting_stock": "Anda memilih menunggu stok pengganti. Jangan bayar lagi."
            case "refund_pending": "Permintaan pengembalian dana sudah diterima. Tunggu konfirmasi dari Narita. Jangan bayar lagi."
            case "refund_failed": "Pengembalian dana gagal. Hubungi Narita dengan nomor pesanan ini. Jangan bayar lagi."
            default: "Pembayaran Anda sudah kami terima setelah batas waktu, tetapi stok belum cukup. Jangan bayar lagi. Buka Pilihan penyelesaian pada rincian pesanan ini."
            }
        case "refunded": "Pengembalian dana sudah dikonfirmasi. Periksa riwayat transaksi pada metode pembayaran yang Anda gunakan."
        default: nil
        }
    }

    var fulfillmentLabel: String? {
        switch fulfillmentStatus {
        case "pickup_ready": "Siap diambil"
        case "dispatched": "Dikirim"
        case "collected": "Selesai"
        default: nil
        }
    }

    enum CodingKeys: String, CodingKey {
        case id, status, subtotal, total, items, address
        case fulfillmentStatus = "fulfillment_status"
        case paymentMethod = "payment_method", deliveryMethod = "delivery_method"
        case recipientName = "recipient_name"
        case shippingFee = "shipping_fee", expiresAt = "expires_at", createdAt = "created_at"
        case accessToken = "order_access_token", canPay = "can_pay"
        case canCheckPayment = "can_check_payment"
        case paymentFollowUp = "payment_follow_up"
    }
}

struct CheckoutOrdersPage: Decodable {
    let orders: [CheckoutOrder]
    let nextOffset: Int?

    enum CodingKeys: String, CodingKey {
        case orders
        case nextOffset = "next_offset"
    }
}

struct CheckoutPayment: Decodable {
    let url: URL
    let expiresAt: String

    func valid(at now: Date) -> Bool {
        guard let expiry = NaritaFormat.parseISO8601(expiresAt) else { return false }
        return expiry > now && url.scheme == "https" && url.host != nil && url.user == nil && url.password == nil
    }

    enum CodingKeys: String, CodingKey {
        case url = "payment_url", expiresAt = "expires_at"
    }
}

struct CheckoutReceipt: Hashable {
    let id: Int
    let accessToken: String?

    // Order IDs are unique within one server. Store no credentials here.
    var paymentCheckKey: String { "payment-check-\(API.base.absoluteString)-\(id)" }

    func shouldKeepPaymentCheck(_ order: CheckoutOrder, inquirySucceeded: Bool) -> Bool {
        order.id != id || (order.status == "pending" && !inquirySucceeded)
    }

    var headers: [String: String] {
        guard let accessToken else { return [:] }
        return ["X-Order-Token": accessToken]
    }
}

struct CheckoutError: LocalizedError {
    let errorDescription: String?

    init(_ message: String) {
        errorDescription = message
    }
}
