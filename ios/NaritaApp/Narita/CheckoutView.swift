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
    private var weight: Int { lines.reduce(0) { $0 + $1.weight } }
    private var estimate: Int {
        shop.products.reduce(0) { $0 + (shop.cart[$1.id] ?? 0) * $1.pricePerPack }
    }
    private var unavailable: [CheckoutLine] {
        lines.filter { line in
            !shop.products.contains { $0.id == line.id && $0.inStock }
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
                                Text("\(rupiah(product.pricePerPack)) / \(product.packLabel)")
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
                    if !shop.products.contains(where: { $0.id == line.id }) {
                        Button("Hapus varian yang tidak tersedia", role: .destructive) {
                            shop.cart.removeValue(forKey: line.id)
                        }
                    }
                }
            }

            if savedCartOwner == shop.token, !savedCart.isEmpty, savedCart != lines {
                Button("Pulihkan keranjang tersimpan") {
                    shop.cart = savedCart.reduce(into: [:]) { $0[$1.id] = $1.quantity }
                }
            }
            if let cartError, shop.token != nil {
                Section {
                    Text(cartError)
                    Button("Coba simpan lagi") { queueCartSave(lines) }
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            VStack(alignment: .leading, spacing: 6) {
                LabeledContent("Total berat", value: checkoutWeight(weight))
                LabeledContent("Perkiraan subtotal", value: rupiah(estimate))
                    .font(.headline)
                if !unavailable.isEmpty {
                    Text("Hapus varian yang tidak tersedia untuk melanjutkan.")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                }
                NavigationLink {
                    CheckoutDeliveryView()
                } label: {
                    Text("Lanjut ke Pengiriman")
                        .frame(maxWidth: .infinity, minHeight: 36)
                }
                .buttonStyle(.borderedProminent)
                .disabled(lines.isEmpty || !unavailable.isEmpty)
            }
            .monospacedDigit()
            .padding(.horizontal, 20)
            .padding(.vertical, 10)
            .background(.bar)
        }
        .navigationTitle("Pesan")
        .sensoryFeedback(.selection, trigger: lines)
        .task(id: shop.token) { await fetchSavedCart() }
        .refreshable { await fetchSavedCart() }
        .onChange(of: lines) { _, newCart in queueCartSave(newCart) }
    }

    private func quantityControls(for product: Product) -> some View {
        let count = shop.cart[product.id] ?? 0
        let limit = Int(UInt32.max)
        let quantity = Binding(
            get: { shop.cart[product.id] ?? 0 },
            set: { amount in
                if product.inStock || amount <= (shop.cart[product.id] ?? 0) {
                    setQuantity(amount, for: product.id)
                }
            }
        )
        return ViewThatFits {
            HStack(spacing: 4) {
                quantityButton(-5, product: product, count: count)
                quantityButton(-1, product: product, count: count)
                TextField("Jumlah kemasan \(product.name), \(product.packLabel)", value: quantity, format: .number.grouping(.never))
                    .labelsHidden()
                    .accessibilityLabel("Jumlah kemasan \(product.name), \(product.packLabel)")
                    .keyboardType(.numberPad)
                    .multilineTextAlignment(.center)
                    .monospacedDigit()
                    .frame(minWidth: 44, minHeight: 44)
                quantityButton(1, product: product, count: count)
                    .disabled(count >= limit)
                quantityButton(5, product: product, count: count)
                    .disabled(count >= limit)
            }
            Stepper(value: quantity, in: 0...limit) {
                Text("\(count) kemasan").monospacedDigit()
            }
            .accessibilityLabel("Jumlah kemasan \(product.name), \(product.packLabel)")
        }
        .buttonStyle(.borderless)
    }

    private func quantityButton(_ delta: Int, product: Product, count: Int) -> some View {
        Button {
            setQuantity(count + delta, for: product.id)
        } label: {
            Text(delta > 0 ? "+\(delta)" : "\(delta)")
                .frame(minWidth: 44, minHeight: 44)
        }
        .accessibilityLabel("\(delta > 0 ? "Tambah" : "Kurangi") \(abs(delta)) kemasan \(product.name), \(product.packLabel)")
        .disabled(delta < 0 ? count == 0 : !product.inStock)
    }

    private func setQuantity(_ amount: Int, for key: String) {
        shop.cart[key] = amount > 0 ? min(amount, Int(UInt32.max)) : nil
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
            savedCart = remote.items.sorted { $0.id < $1.id }
            lastSavedCart = savedCart
            if lines.isEmpty, !savedCart.isEmpty {
                shop.cart = savedCart.reduce(into: [:]) { $0[$1.id] = $1.quantity }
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
                if savedCartOwner == owner, next == lastSavedCart {
                    cartError = nil
                    continue
                }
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
