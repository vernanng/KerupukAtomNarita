import SwiftUI

struct CheckoutView: View {
    @Environment(Shop.self) private var shop
    @State private var savedCart: [CheckoutLine] = []
    @State private var savedCartOwner: String?
    @State private var lastSavedCart: [CheckoutLine]?
    @State private var pendingCart: (owner: String, items: [CheckoutLine])?
    @State private var saving = false
    @State private var cartError: String?

    private var lines: [CheckoutLine] { CheckoutLine.cart(shop.cart) }
    private var weight: Int { lines.reduce(0) { $0 + $1.kg } }
    private var estimate: Int {
        shop.products.reduce(0) { $0 + (shop.cart[$1.slug] ?? 0) * $1.pricePerKg }
    }
    private var unavailable: [CheckoutLine] {
        lines.filter { line in
            !shop.products.contains { $0.slug == line.variant && $0.inStock }
        }
    }

    var body: some View {
        Form {
            Section("Pilih varian") {
                ForEach(shop.products) { product in
                    VStack(alignment: .leading, spacing: 8) {
                        HStack(spacing: 16) {
                            ProductImage(product: product)
                                .frame(width: 58, height: 66)
                                .accessibilityHidden(true)
                            VStack(alignment: .leading) {
                                Text(product.name)
                                    .font(.headline)
                                Text("\(rupiah(product.pricePerKg))/kg")
                                    .monospacedDigit()
                                Text(product.inStock ? "Tersedia" : "Stok habis")
                                    .foregroundStyle(.secondary)
                            }
                        }
                        quantityControls(for: product)
                    }
                    .padding(.vertical, 4)
                }
                if shop.products.isEmpty {
                    Text("Katalog belum tersedia. Muat ulang dari Beranda.")
                        .foregroundStyle(.secondary)
                }
                ForEach(unavailable) { line in
                    if !shop.products.contains(where: { $0.slug == line.variant }) {
                        Button("Hapus varian yang tidak tersedia", role: .destructive) {
                            shop.cart.removeValue(forKey: line.variant)
                        }
                    }
                }
            }

            Section {
                LabeledContent("Total berat", value: "\(weight) kg")
                    .monospacedDigit()
                LabeledContent("Perkiraan subtotal", value: rupiah(estimate))
                    .monospacedDigit()
                NavigationLink("Lanjut ke Pengiriman") {
                    CheckoutDeliveryView()
                }
                .disabled(lines.isEmpty || !unavailable.isEmpty)
            } footer: {
                if !unavailable.isEmpty {
                    Text("Hapus varian yang tidak tersedia untuk melanjutkan.")
                }
            }
            if savedCartOwner == shop.token, !savedCart.isEmpty, savedCart != lines {
                Button("Pulihkan keranjang tersimpan") {
                    shop.cart = savedCart.reduce(into: [:]) { $0[$1.variant] = $1.kg }
                }
            }
            if let cartError, shop.token != nil {
                Section {
                    Text(cartError)
                    Button("Coba simpan lagi") { queueCartSave(lines) }
                }
            }
        }
        .navigationTitle("Pesan")
        .sensoryFeedback(.selection, trigger: lines)
        .task(id: shop.token) { await fetchSavedCart() }
        .onChange(of: lines) { _, newCart in queueCartSave(newCart) }
    }

    private func quantityControls(for product: Product) -> some View {
        let kg = shop.cart[product.slug] ?? 0
        let limit = Int(UInt32.max)
        let quantity = Binding(
            get: { shop.cart[product.slug] ?? 0 },
            set: { amount in
                if product.inStock || amount <= (shop.cart[product.slug] ?? 0) {
                    setQuantity(amount, for: product.slug)
                }
            }
        )
        return ViewThatFits {
            HStack(spacing: 4) {
                quantityButton(-5, product: product, kg: kg)
                quantityButton(-1, product: product, kg: kg)
                TextField("Berat \(product.name) dalam kilogram", value: quantity, format: .number.grouping(.never))
                    .labelsHidden()
                    .accessibilityLabel("Berat \(product.name) dalam kilogram")
                    .keyboardType(.numberPad)
                    .multilineTextAlignment(.center)
                    .monospacedDigit()
                    .frame(minWidth: 44, minHeight: 44)
                quantityButton(1, product: product, kg: kg)
                    .disabled(kg >= limit)
                quantityButton(5, product: product, kg: kg)
                    .disabled(kg >= limit)
            }
            Stepper(value: quantity, in: 0...limit) {
                Text("\(kg) kg").monospacedDigit()
            }
            .accessibilityLabel("Berat \(product.name) dalam kilogram")
        }
        .buttonStyle(.borderless)
    }

    private func quantityButton(_ delta: Int, product: Product, kg: Int) -> some View {
        Button {
            setQuantity(kg + delta, for: product.slug)
        } label: {
            Text(delta > 0 ? "+\(delta)" : "\(delta)")
                .frame(minWidth: 44, minHeight: 44)
        }
        .accessibilityLabel("\(delta > 0 ? "Tambah" : "Kurangi") \(abs(delta)) kilogram \(product.name)")
        .disabled(delta < 0 ? kg == 0 : !product.inStock)
    }

    private func setQuantity(_ amount: Int, for slug: String) {
        shop.cart[slug] = amount > 0 ? min(amount, Int(UInt32.max)) : nil
    }

    private func fetchSavedCart() async {
        savedCart = []
        lastSavedCart = nil
        savedCartOwner = nil
        cartError = nil
        guard let token = shop.token else { return }
        do {
            let remote: CheckoutSavedCart = try await shop.request("/api/v1/cart")
            guard !Task.isCancelled, shop.token == token, !saving, savedCartOwner == nil else { return }
            savedCartOwner = token
            savedCart = remote.items.sorted { $0.variant < $1.variant }
            lastSavedCart = savedCart
            if lines.isEmpty, !savedCart.isEmpty {
                shop.cart = savedCart.reduce(into: [:]) { $0[$1.variant] = $1.kg }
            }
        } catch {
            // Local checkout can still use the current draft when the saved cart is unavailable.
        }
    }

    private func queueCartSave(_ cart: [CheckoutLine]) {
        guard let owner = shop.token else { return }
        pendingCart = (owner, cart)
        guard !saving else { return }
        saving = true
        Task {
            defer { saving = false }
            while let pending = pendingCart {
                pendingCart = nil
                let (owner, next) = pending
                guard shop.token == owner else { continue }
                if savedCartOwner == owner, next == lastSavedCart { continue }
                do {
                    let _: CheckoutSavedCart = try await shop.request(
                        "/api/v1/cart", method: "PUT", body: ["items": next.map(\.requestBody)]
                    )
                    guard shop.token == owner else { continue }
                    lastSavedCart = next
                    savedCart = next
                    savedCartOwner = owner
                    cartError = nil
                } catch {
                    guard shop.token == owner else { continue }
                    cartError = "Keranjang tersimpan gagal diperbarui. Keranjang di perangkat ini tetap tersedia."
                }
            }
        }
    }
}
