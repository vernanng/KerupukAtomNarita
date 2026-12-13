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

func checkoutWeight(_ grams: Int) -> String {
    let kilograms = Double(grams) / 1000
    return kilograms.formatted(.number.locale(Locale(identifier: "id_ID"))) + " kg"
}

struct CheckoutSavedCart: Decodable {
    let items: [CheckoutLine]
}

struct CheckoutContact: Decodable {
    let customerName: String
    let whatsapp: String

    enum CodingKeys: String, CodingKey {
        case customerName = "customer_name"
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

enum CheckoutDelivery: String, CaseIterable, Identifiable {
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
}

struct CheckoutQuote: Decodable, Hashable {
    let key: String
    let subtotal, shippingFee, total: Int
    let paymentMethods: [String]
    let guestToken: String?

    enum CodingKeys: String, CodingKey {
        case key = "quote_key"
        case subtotal, shippingFee = "shipping_fee", total
        case paymentMethods = "payment_methods", guestToken = "guest_token"
    }
}

enum CheckoutPaymentMethod: String, Identifiable {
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
    let expiresAt, accessToken: String?
    let canPay, canCheckPayment: Bool

    var deadline: Date? {
        guard let expiresAt else { return nil }
        return ISO8601DateFormatter().date(from: expiresAt)
    }

    var statusLabel: String {
        switch status {
        case "pending": "Menunggu pembayaran"
        case "pickup_unpaid": "Bayar saat diambil"
        case "paid": "Dibayar"
        case "pickup_ready": "Siap diambil"
        case "shipped": "Dikirim"
        case "collected", "fulfilled": "Selesai"
        case "expired": "Kedaluwarsa"
        case "late_paid": "Pembayaran terlambat, sedang ditinjau"
        case "refunded": "Dana dikembalikan"
        case "cancelled": "Dibatalkan"
        default: "Status belum tersedia"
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
        case shippingFee = "shipping_fee", expiresAt = "expires_at"
        case accessToken = "order_access_token", canPay = "can_pay"
        case canCheckPayment = "can_check_payment"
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

    enum CodingKeys: String, CodingKey {
        case url = "payment_url"
    }
}

struct CheckoutReceipt: Hashable {
    let id: Int
    let accessToken: String?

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
