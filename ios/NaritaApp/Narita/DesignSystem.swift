import SwiftUI

enum Brand {
    static let red = Color("NaritaRed")
    static let cream = Color("NaritaPaper")
    static let ink = Color("NaritaInk")
    static let surface = Color("NaritaSurface")
    static let soft = Color("NaritaSoft")
    static let line = Color("NaritaLine")
    static let muted = Color("NaritaMuted")
    static let sun = Color("NaritaSun")
    static let goldSoft = Color("NaritaGoldSoft")
    static let whatsapp = Color("NaritaWhatsApp")
    static let focus = Color("NaritaFocus")
    static let amber = Color("NaritaAmber")

    enum Motion {
        static let standard: Animation = .spring(duration: 0.35, bounce: 0)
        static let snappy: Animation = .spring(duration: 0.28, bounce: 0.14)
    }
}

enum NaritaFormat {
    static let idLocale = Locale(identifier: "id_ID")

    private static let isoFractional: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter
    }()

    private static let isoStandard: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        return formatter
    }()

    private static let shortDateTime: DateFormatter = {
        let formatter = DateFormatter()
        formatter.locale = idLocale
        formatter.dateStyle = .medium
        formatter.timeStyle = .short
        return formatter
    }()

    static func rupiah(_ amount: Int) -> String {
        "Rp " + amount.formatted(.number.locale(idLocale))
    }

    static func weight(_ grams: Int) -> String {
        let kilograms = Double(grams) / 1000
        return kilograms.formatted(.number.locale(idLocale)) + " kg"
    }

    static func parseISO8601(_ value: String?) -> Date? {
        guard let value, !value.isEmpty else { return nil }
        return isoFractional.date(from: value) ?? isoStandard.date(from: value)
    }

    static func orderDate(_ date: Date) -> String {
        shortDateTime.string(from: date)
    }
}

func rupiah(_ amount: Int) -> String {
    NaritaFormat.rupiah(amount)
}

func checkoutWeight(_ grams: Int) -> String {
    NaritaFormat.weight(grams)
}

enum BundleImageCache {
    private static let cache: NSCache<NSString, UIImage> = {
        let cache = NSCache<NSString, UIImage>()
        cache.countLimit = 32
        return cache
    }()

    static func image(named resourceName: String) -> UIImage? {
        let key = resourceName as NSString
        if let cached = cache.object(forKey: key) {
            return cached
        }
        guard let path = Bundle.main.path(forResource: resourceName, ofType: "webp"),
              let decoded = UIImage(contentsOfFile: path) else {
            return nil
        }
        cache.setObject(decoded, forKey: key)
        return decoded
    }

    static func clear() {
        cache.removeAllObjects()
    }
}

struct ProductImage: View {
    let slug: String
    let imagePath: String
    var cornerRadius: CGFloat = 14
    var showBorder: Bool = true

    init(slug: String, imagePath: String, cornerRadius: CGFloat = 14, showBorder: Bool = true) {
        self.slug = slug
        self.imagePath = imagePath
        self.cornerRadius = cornerRadius
        self.showBorder = showBorder
    }

    init(product: Product, cornerRadius: CGFloat = 14, showBorder: Bool = true) {
        self.init(slug: product.slug, imagePath: product.image, cornerRadius: cornerRadius, showBorder: showBorder)
    }

    var body: some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        Group {
            if let image = BundleImageCache.image(named: "varian-" + slug) {
                Image(uiImage: image)
                    .resizable()
                    .scaledToFit()
            } else {
                AsyncImage(url: URL(string: imagePath, relativeTo: API.base)) { image in
                    image.resizable().scaledToFit()
                } placeholder: {
                    ProgressView()
                }
            }
        }
        .background(Color(red: 0.98, green: 0.96, blue: 0.92))
        .clipShape(shape)
        .overlay {
            if showBorder {
                shape.strokeBorder(Brand.line.opacity(0.55), lineWidth: 1)
            }
        }
    }
}

// The tilted orbit follows the storefront's packet illustration.
struct MoroSun: View {
    var body: some View {
        Canvas { context, size in
            context.translateBy(x: size.width * 0.69, y: size.height * 0.48)
            let radius = hypot(size.width, size.height)
            var ray = Path()
            ray.move(to: .zero)
            ray.addLine(to: CGPoint(x: radius, y: -radius * 0.08))
            ray.addLine(to: CGPoint(x: radius, y: radius * 0.08))
            ray.closeSubpath()
            for _ in 0..<20 {
                context.fill(ray, with: .color(.white.opacity(0.13)))
                context.rotate(by: .degrees(18))
            }
        }
        .background(LinearGradient(colors: [Brand.sun, Color(red: 1, green: 0.9, blue: 0.55)],
                                   startPoint: .bottomLeading, endPoint: .topTrailing))
        .environment(\.colorScheme, .light)
        .accessibilityHidden(true)
    }
}

struct MoroSeal: View {
    let symbol: String

    var body: some View {
        Image(systemName: symbol)
            .font(.system(size: 34, weight: .semibold))
            .foregroundStyle(Brand.red)
            .frame(width: 84, height: 84)
            .background { MoroSun().clipShape(Circle()) }
            .overlay {
                Ellipse()
                    .stroke(Brand.red.opacity(0.65), style: StrokeStyle(lineWidth: 1.5, dash: [3, 4]))
                    .frame(width: 116, height: 54)
                    .rotationEffect(.degrees(-26))
                    .mask(Circle().stroke(lineWidth: 36).frame(width: 122, height: 122))
            }
            .environment(\.colorScheme, .light)
            .padding(.horizontal, 18)
            .accessibilityHidden(true)
    }
}

struct NaritaMarkBadge: View {
    var size: CGFloat = 44

    var body: some View {
        Canvas { context, canvasSize in
            let scale = min(canvasSize.width, canvasSize.height) / 32.0
            let bg = RoundedRectangle(cornerRadius: 7 * scale, style: .continuous)
                .path(in: CGRect(origin: .zero, size: canvasSize))
            context.fill(bg, with: .color(Color(red: 0.671, green: 0.161, blue: 0.122)))

            var nPath = Path()
            nPath.move(to: CGPoint(x: 5 * scale, y: 7 * scale))
            nPath.addLine(to: CGPoint(x: 12 * scale, y: 7 * scale))
            nPath.addLine(to: CGPoint(x: 21 * scale, y: 19 * scale))
            nPath.addLine(to: CGPoint(x: 21 * scale, y: 9 * scale))
            nPath.addLine(to: CGPoint(x: 19 * scale, y: 8 * scale))
            nPath.addLine(to: CGPoint(x: 19 * scale, y: 7 * scale))
            nPath.addLine(to: CGPoint(x: 26 * scale, y: 7 * scale))
            nPath.addLine(to: CGPoint(x: 26 * scale, y: 8 * scale))
            nPath.addLine(to: CGPoint(x: 24 * scale, y: 9 * scale))
            nPath.addLine(to: CGPoint(x: 24 * scale, y: 25 * scale))
            nPath.addLine(to: CGPoint(x: 20 * scale, y: 25 * scale))
            nPath.addLine(to: CGPoint(x: 10 * scale, y: 12 * scale))
            nPath.addLine(to: CGPoint(x: 10 * scale, y: 23 * scale))
            nPath.addLine(to: CGPoint(x: 12 * scale, y: 24 * scale))
            nPath.addLine(to: CGPoint(x: 12 * scale, y: 25 * scale))
            nPath.addLine(to: CGPoint(x: 5 * scale, y: 25 * scale))
            nPath.addLine(to: CGPoint(x: 5 * scale, y: 24 * scale))
            nPath.addLine(to: CGPoint(x: 7 * scale, y: 23 * scale))
            nPath.addLine(to: CGPoint(x: 7 * scale, y: 9 * scale))
            nPath.addLine(to: CGPoint(x: 5 * scale, y: 8 * scale))
            nPath.closeSubpath()
            context.fill(nPath, with: .color(Color(red: 1.0, green: 0.98, blue: 0.929)))

            let dot = Path(ellipseIn: CGRect(
                x: (27 - 2.2) * scale, y: (24 - 2.2) * scale,
                width: 4.4 * scale, height: 4.4 * scale
            ))
            context.fill(dot, with: .color(Color(red: 0.957, green: 0.839, blue: 0.459)))
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

struct NaritaPressStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        PressBody(configuration: configuration)
    }

    private struct PressBody: View {
        @Environment(\.accessibilityReduceMotion) private var reduceMotion
        let configuration: Configuration

        var body: some View {
            configuration.label
                .scaleEffect(configuration.isPressed && !reduceMotion ? 0.97 : 1.0)
                .opacity(configuration.isPressed ? 0.9 : 1.0)
                .animation(reduceMotion ? nil : .spring(duration: 0.22, bounce: 0), value: configuration.isPressed)
        }
    }
}

struct NaritaCardModifier: ViewModifier {
    @Environment(\.colorScheme) private var colorScheme
    var highlighted: Bool = false
    var cornerRadius: CGFloat = 20

    func body(content: Content) -> some View {
        let shape = RoundedRectangle(cornerRadius: cornerRadius, style: .continuous)
        content
            .background(Brand.surface, in: shape)
            .overlay {
                shape.strokeBorder(
                    highlighted ? Brand.red : Brand.line.opacity(0.35),
                    lineWidth: highlighted ? 1.5 : 0.5
                )
            }
            .shadow(
                color: Color.black.opacity(colorScheme == .dark ? 0 : 0.035),
                radius: 12,
                y: 5
            )
    }
}

extension View {
    func naritaCard(highlighted: Bool = false, cornerRadius: CGFloat = 20) -> some View {
        modifier(NaritaCardModifier(highlighted: highlighted, cornerRadius: cornerRadius))
    }

    func naritaKeyboardDone(focused: FocusState<Bool>.Binding) -> some View {
        toolbar {
            ToolbarItemGroup(placement: .keyboard) {
                Spacer()
                Button("Selesai") { focused.wrappedValue = false }
                    .fontWeight(.semibold)
            }
        }
    }
}

struct PackAvailability: View {
    @Environment(Shop.self) private var shop
    let product: Product

    var body: some View {
        let available = shop.packLimit(product.id) == 1 ? "Maksimal 1 kemasan" : "Tersedia"
        Label(product.inStock ? available : "Stok habis",
              systemImage: product.inStock ? "checkmark.circle.fill" : "xmark.circle.fill")
            .font(.caption.weight(.medium))
            .foregroundStyle(product.inStock ? Brand.muted : Brand.red)
    }
}

struct NaritaStatusBadge: View {
    let statusCode: String
    let label: String

    private var style: (color: Color, icon: String) {
        switch statusCode {
        case "paid", "collected", "fulfilled":
            (Brand.whatsapp, "checkmark.seal.fill")
        case "pickup_ready", "dispatched", "shipped":
            (Brand.focus, "shippingbox.fill")
        case "pending", "pickup_unpaid", "late_paid":
            (Brand.amber, "clock.fill")
        case "expired", "cancelled":
            (Brand.muted, "xmark.circle.fill")
        case "refunded":
            (Brand.focus, "arrow.uturn.left.circle.fill")
        default:
            (Brand.muted, "info.circle.fill")
        }
    }

    var body: some View {
        Label(label, systemImage: style.icon)
            .font(.caption.weight(.semibold))
            .foregroundStyle(style.color)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(style.color.opacity(0.14), in: Capsule())
    }
}

struct GrosirSheet: View {
    @Environment(\.dismiss) private var dismiss
    let whatsappNumber: String?

    private var whatsappURL: URL? {
        guard let phone = whatsappNumber, !phone.isEmpty,
              phone.utf8.allSatisfy({ (48...57).contains($0) }) else { return nil }
        var components = URLComponents()
        components.scheme = "https"
        components.host = "wa.me"
        components.path = "/\(phone)"
        components.queryItems = [
            URLQueryItem(name: "text", value: "Halo Narita, saya ingin bertanya tentang pesanan grosir.")
        ]
        return components.url
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 20) {
                    VStack(alignment: .leading, spacing: 14) {
                        MoroSeal(symbol: "shippingbox.fill")
                        VStack(alignment: .leading, spacing: 4) {
                            Text("Pesanan Grosir")
                                .font(.title2.bold())
                            Text("Langsung dari toko Narita di Pulau Moro")
                                .font(.subheadline)
                                .foregroundStyle(Brand.muted)
                        }
                    }

                    VStack(alignment: .leading, spacing: 12) {
                        Text("Hubungi tim Narita via WhatsApp untuk cek ketersediaan stok besar, harga grosir, dan jadwal pengiriman ke Batam, Karimun, Tanjung Batu, atau daerah lainnya.")
                            .font(.body)
                        Divider()
                        tipRow(icon: "bag.fill", text: "Sebutkan varian (Bulat, Warna Warni Bulat, Panjang, atau Warna Warni Panjang) dan jumlah kilogram.")
                        tipRow(icon: "map.fill", text: "Sertakan pelabuhan atau kota tujuan pengiriman.")
                        tipRow(icon: "clock.fill", text: "Tim kami merespons langsung dari Moro setiap hari kerja.")
                    }
                    .padding(18)
                    .naritaCard()

                    if let url = whatsappURL {
                        Link(destination: url) {
                            Label("Chat WhatsApp Grosir", systemImage: "message.fill")
                                .font(.headline)
                                .frame(maxWidth: .infinity, minHeight: 50)
                        }
                        .buttonStyle(.borderedProminent)
                        .tint(Brand.whatsapp)
                    } else {
                        Text("Nomor WhatsApp toko belum tersedia saat ini.")
                            .font(.subheadline)
                            .foregroundStyle(Brand.muted)
                    }
                }
                .foregroundStyle(Brand.ink)
                .padding()
            }
            .background(Brand.cream)
            .navigationTitle("Grosir")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Tutup") { dismiss() }
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
    }

    private func tipRow(icon: String, text: String) -> some View {
        HStack(alignment: .top, spacing: 12) {
            Image(systemName: icon)
                .foregroundStyle(Brand.red)
                .frame(width: 22)
            Text(text)
                .font(.subheadline)
                .foregroundStyle(Brand.ink)
        }
    }
}
