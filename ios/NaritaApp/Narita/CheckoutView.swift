import SwiftUI

struct CheckoutProgress: View {
    let step: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("Langkah \(step) dari 3")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Brand.muted)
            ProgressView(value: Double(step), total: 3)
                .accessibilityHidden(true)
        }
        .listRowBackground(Color.clear)
        .listRowInsets(EdgeInsets())
    }
}

struct OrderProductLabel: View {
    @Environment(\.dynamicTypeSize) private var type
    let product: Product?
    let fallback: String

    var body: some View {
        HStack {
            if let product, !type.isAccessibilitySize {
                ProductImage(product: product, cornerRadius: 10)
                    .frame(width: 42, height: 42)
                    .accessibilityHidden(true)
            }
            Text(product?.name ?? fallback)
        }
    }
}

struct CheckoutView: View {
    @Environment(Shop.self) private var shop
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @FocusState private var quantityFocused: Bool
    @State private var savedCart: [CheckoutLine] = []
    @State private var savedCartOwner: String?
    @State private var lastSavedCart: [CheckoutLine]?
    @State private var pendingCart: (owner: String, items: [CheckoutLine])?
    @State private var fetchingCart = false
    @State private var saving = false
    @State private var editedWhileLoading = false
    @State private var choosingCart = false
    @State private var cartError: String?
    private enum Recovery {
        case loading, unavailable, damaged(owner: String, key: String), pending(PendingCheckout), empty
    }
    @State private var recovery = Recovery.loading
    @State private var confirmDiscard = false
    @State private var confirmRestore = false
    @State private var confirmClear = false

    private var lines: [CheckoutLine] { CheckoutLine.cart(shop.cart) }
    private var weight: Int { lines.reduce(0) { $0 + $1.weight } }
    private var estimate: Int { shop.estimatedCartSubtotal }
    private var unavailable: [CheckoutLine] {
        lines.filter { shop.packLimit($0.id) == 0 }
    }
    private var exceedsPackLimit: Bool {
        lines.contains { $0.quantity > shop.packLimit($0.id) }
    }

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 14) {
                CheckoutProgress(step: 1)
                if shop.repeatWasPartial {
                    Label("Hanya varian dengan stok cukup yang ditambahkan.", systemImage: "info.circle")
                }
                if shop.sessionExpired {
                    VStack(alignment: .leading, spacing: 8) {
                        Text("Sesi berakhir. Masuk kembali dengan akun yang sama untuk memeriksa keranjang dan pesanan sebelum memesan lagi.")
                        Button("Masuk kembali") { shop.tab = 3 }
                            .buttonStyle(.borderedProminent)
                    }
                }
                if let draft = shop.interruptedCart {
                    Button("Keranjang sebelumnya • \(draft.values.reduce(0, +)) kemasan") { confirmRestore = true }
                        .confirmationDialog("Ganti isi keranjang saat ini dengan keranjang dari sesi sebelumnya?",
                                            isPresented: $confirmRestore, titleVisibility: .visible) {
                            Button("Ganti isi keranjang", role: .destructive) { shop.resolveInterruptedCart(restore: true) }
                            Button("Hapus keranjang sebelumnya", role: .destructive) { shop.resolveInterruptedCart(restore: false) }
                            Button("Batal", role: .cancel) {}
                        }
                }
                if choosingCart, savedCartOwner == shop.token, shop.token != nil {
                    HStack(spacing: 12) {
                        Image(systemName: "arrow.counterclockwise.circle.fill")
                            .font(.title3)
                            .foregroundStyle(Brand.focus)
                        VStack(alignment: .leading, spacing: 2) {
                            Text("Keranjang tersimpan berbeda")
                                .font(.subheadline.weight(.semibold))
                            Button("Simpan keranjang perangkat ini") {
                                choosingCart = false
                                queueCartSave(lines)
                            }
                            Button("Pulihkan keranjang tersimpan") {
                                choosingCart = false
                                withAnimation(reduceMotion ? nil : Brand.Motion.standard) {
                                    shop.cart = savedCart.reduce(into: [:]) { $0[$1.id] = $1.quantity }
                                }
                            }
                            .font(.subheadline.weight(.bold))
                        }
                        Spacer()
                    }
                    .padding(14)
                    .naritaCard(cornerRadius: 16)
                }

                if let cartError, shop.token != nil {
                    HStack(spacing: 12) {
                        Image(systemName: "exclamationmark.triangle.fill")
                            .foregroundStyle(Brand.red)
                        VStack(alignment: .leading, spacing: 4) {
                            Text(cartError)
                                .font(.footnote)
                            Button("Coba lagi") {
                                if savedCartOwner == shop.token { queueCartSave(lines) }
                                else { Task { await loadRecovery() } }
                            }
                                .font(.footnote.weight(.bold))
                        }
                        Spacer()
                    }
                    .padding(14)
                    .naritaCard(cornerRadius: 16)
                }

                if shop.varieties.isEmpty {
                    ContentUnavailableView {
                        Label("Katalog belum tersedia", systemImage: "bag")
                    } description: {
                        Text("Muat ulang untuk mengambil daftar varian terbaru dari toko.")
                    } actions: {
                        Button("Muat ulang") { Task { await shop.refresh() } }
                            .buttonStyle(.borderedProminent)
                    }
                    .padding(.top, 48)
                } else {
                    ForEach(shop.varieties) { variety in
                        varietyCard(variety)
                    }
                }

                ForEach(unavailable) { line in
                    if !shop.products.contains(where: { $0.id == line.id }) {
                        Button("Hapus varian yang tidak tersedia (\(line.id))", role: .destructive) {
                            shop.cart.removeValue(forKey: line.id)
                        }
                        .buttonStyle(.bordered)
                        .frame(maxWidth: .infinity)
                    }
                }
            }
            .frame(maxWidth: 640)
            .padding()
            .frame(maxWidth: .infinity)
        }
        .background(Brand.cream)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            checkoutSummaryBar
        }
        .navigationTitle("Pesan")
        .task(id: shop.token) { await loadRecovery() }
        .toolbar {
            if !lines.isEmpty {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("Kosongkan") { confirmClear = true }
                        .foregroundStyle(Brand.red)
                }
            }
        }
        .naritaKeyboardDone(focused: $quantityFocused)
        .confirmationDialog("Kosongkan keranjang?", isPresented: $confirmClear, titleVisibility: .visible) {
            Button("Kosongkan keranjang", role: .destructive) {
                withAnimation(reduceMotion ? nil : Brand.Motion.standard) {
                    shop.cart = [:]
                }
            }
            Button("Batal", role: .cancel) {}
        }
        .sensoryFeedback(.selection, trigger: lines)
        .refreshable {
            await shop.refresh()
            await fetchSavedCart()
        }
        .onChange(of: lines) { _, newCart in
            // Restoring a local draft is not an edit. Let a different remote
            // cart reach the chooser without overwriting it on sign-in.
            guard shop.token != nil, !shop.restoredLocalCart, shop.repeatBase == nil else { return }
            if savedCartOwner != shop.token { editedWhileLoading = true }
            else if !choosingCart { queueCartSave(newCart) }
        }
    }

    private func varietyCard(_ variety: ProductVariety) -> some View {
        let activeCount = variety.packs.reduce(0) { $0 + (shop.cart[$1.id] ?? 0) }
        return VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 14) {
                ProductImage(slug: variety.slug, imagePath: variety.image, cornerRadius: 14)
                    .frame(width: 64, height: 64)
                    .accessibilityHidden(true)

                VStack(alignment: .leading, spacing: 3) {
                    Text(variety.name)
                        .font(.headline)
                    if let color = variety.color, !color.isEmpty {
                        Text(color)
                            .font(.caption)
                            .foregroundStyle(Brand.muted)
                    }
                }
                Spacer()
                if activeCount > 0 {
                    Text("\(activeCount) pak")
                        .font(.caption.weight(.bold))
                        .monospacedDigit()
                        .foregroundStyle(.white)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 4)
                        .background(Brand.red, in: Capsule())
                }
            }

            Divider()

            ForEach(variety.packs) { product in
                VStack(alignment: .leading, spacing: 6) {
                    ViewThatFits(in: .horizontal) {
                        HStack {
                            packInfo(product)
                            Spacer()
                            price(product)
                        }
                        VStack(alignment: .leading) {
                            packInfo(product)
                            price(product)
                        }
                    }
                    if (shop.cart[product.id] ?? 0) > shop.packLimit(product.id) {
                        Text("Kurangi jumlah \(variety.name) \(product.packLabel) untuk melanjutkan.")
                            .font(.footnote)
                            .foregroundStyle(Brand.red)
                    }
                    quantityControls(for: product)
                }
            }
        }
        .padding(18)
        .naritaCard(highlighted: activeCount > 0, cornerRadius: 24)
    }

    @ViewBuilder private func packInfo(_ product: Product) -> some View {
        Text(product.packLabel).font(.headline)
        PackAvailability(product: product)
    }

    private func price(_ product: Product) -> some View {
        Text(rupiah(product.pricePerPack))
            .font(.subheadline.weight(.semibold).monospacedDigit())
            .foregroundStyle(Brand.muted)
    }

    private func loadRecovery() async {
        recovery = .loading
        let session = shop.token
        do {
            try await shop.verifyCheckoutBuyer()
            guard !Task.isCancelled, shop.token == session else { return }
            guard let owner = shop.checkoutOwner else { throw AccountError.invalidResponse }
            do {
                if let pending = try PendingCheckout.recover(owner: owner, session: session) {
                    recovery = .pending(pending)
                } else {
                    recovery = .empty
                }
            } catch let issue as PendingCheckout.DamagedRecord {
                recovery = .damaged(owner: owner, key: issue.key)
            }
        } catch {
            guard !Task.isCancelled, shop.token == session else { return }
            recovery = .unavailable
        }
        await fetchSavedCart()
    }

    private var checkoutSummaryBar: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Total berat: \(checkoutWeight(weight))")
                        .font(.caption.weight(.medium))
                        .foregroundStyle(Brand.muted)
                        .accessibilityIdentifier("checkout-weight")
                    Text(rupiah(estimate))
                        .font(.title3.bold())
                        .foregroundStyle(Brand.ink)
                        .contentTransition(reduceMotion ? .identity : .numericText())
                        .accessibilityIdentifier("checkout-subtotal")
                }
                Spacer()
                if shop.totalCartPacks > 0 {
                    Text("\(shop.totalCartPacks) kemasan")
                        .font(.caption.weight(.semibold))
                        .foregroundStyle(Brand.ink)
                        .padding(.horizontal, 10)
                        .padding(.vertical, 5)
                        .background(Brand.soft, in: Capsule())
                }
            }
            .monospacedDigit()

            if case .empty = recovery, !unavailable.isEmpty {
                Text("Hapus varian yang tidak tersedia untuk melanjutkan.")
                    .font(.footnote)
                    .foregroundStyle(Brand.red)
            }

            Group {
                switch recovery {
                case .loading:
                    ProgressView("Memeriksa pesanan terakhir")
                case .unavailable:
                    Button("Coba baca ulang pesanan terakhir") { Task { await loadRecovery() } }
                case .damaged(let owner, let key):
                    Button("Data pesanan rusak. Lihat pilihan") { confirmDiscard = true }
                        .confirmationDialog("Hapus data pesanan yang rusak di perangkat ini?",
                                            isPresented: $confirmDiscard, titleVisibility: .visible) {
                            Button("Sudah saya periksa, hapus data", role: .destructive) {
                                guard shop.checkoutOwner == owner else { return }
                                do {
                                    try PendingCheckout.discardDamaged(owner: key)
                                    Task { await loadRecovery() }
                                } catch {
                                    recovery = .unavailable
                                }
                            }
                            Button("Batal", role: .cancel) {}
                        } message: {
                            Text("Periksa Pesanan atau hubungi toko dahulu agar tidak memesan dua kali. Menghapus data tidak membatalkan pesanan.")
                        }
                case .pending(let recovery):
                    NavigationLink {
                        CheckoutReviewView(review: recovery.review, pendingMethod: recovery.method)
                    } label: {
                        Text("Lanjutkan pesanan yang belum dikonfirmasi")
                            .frame(maxWidth: .infinity, minHeight: 30)
                    }
                case .empty:
                    NavigationLink {
                        CheckoutDeliveryView()
                    } label: {
                        Text("Lanjut ke Pengiriman")
                            .frame(maxWidth: .infinity, minHeight: 30)
                    }
                    .disabled(lines.isEmpty || exceedsPackLimit)
                }
            }
            .font(.headline)
            .buttonStyle(.glassProminent)
            .controlSize(.large)
        }
        .frame(maxWidth: 640)
        .padding(.horizontal, 18)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 12)
        .background(.ultraThinMaterial)
        .overlay(alignment: .top) { Divider() }
    }

    private func quantityControls(for product: Product) -> some View {
        let count = shop.cart[product.id] ?? 0
        let limit = max(count, shop.packLimit(product.id))
        let quantity = Binding(
            get: { shop.cart[product.id] ?? 0 },
            set: { amount in
                if amount <= limit {
                    setQuantity(amount, for: product.id)
                }
            }
        )
        return ViewThatFits {
            HStack(spacing: 5) {
                quantityButton(-5, product: product, count: count)
                quantityButton(-1, product: product, count: count)
                TextField("0", value: quantity, format: .number.grouping(.never))
                    .labelsHidden()
                    .accessibilityLabel("Jumlah kemasan \(product.name), \(product.packLabel)")
                    .focused($quantityFocused)
                    .keyboardType(.numberPad)
                    .multilineTextAlignment(.center)
                    .monospacedDigit()
                    .frame(minWidth: 52, minHeight: 44)
                    .fixedSize(horizontal: true, vertical: false)
                    .background(Brand.cream, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
                    .overlay {
                        RoundedRectangle(cornerRadius: 10, style: .continuous)
                            .strokeBorder(Brand.line.opacity(0.6), lineWidth: 1)
                    }
                quantityButton(1, product: product, count: count)
                    .disabled(count >= limit)
                quantityButton(5, product: product, count: count)
                    .disabled(count + 5 > limit)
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
            withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                setQuantity(count + delta, for: product.id)
            }
        } label: {
            Text(delta > 0 ? "+\(delta)" : "\(delta)")
                .font(.subheadline.weight(.semibold))
                .monospacedDigit()
                .frame(minWidth: 44, minHeight: 44)
                .background(
                    (delta > 0 && product.inStock) ? Brand.soft : Brand.soft.opacity(0.45),
                    in: RoundedRectangle(cornerRadius: 10, style: .continuous)
                )
        }
        .accessibilityLabel("\(delta > 0 ? "Tambah" : "Kurangi") \(abs(delta)) kemasan \(product.name), \(product.packLabel)")
        .disabled(delta < 0 ? count == 0 : !shop.canAdd(product, quantity: delta))
    }

    private func setQuantity(_ amount: Int, for key: String) {
        shop.cart[key] = amount > 0 ? min(amount, Int(UInt32.max)) : nil
    }

    private func fetchSavedCart() async {
        // Keep an unresolved choice (including a deliberate clear) through
        // pull-to-refresh. Only one read can establish the next saved cart.
        guard !saving, !fetchingCart, !choosingCart else { return }
        fetchingCart = true
        defer { fetchingCart = false }
        savedCart = []
        lastSavedCart = nil
        savedCartOwner = nil
        cartError = nil
        guard let token = shop.token, shop.checkoutAccountID != nil else { return }
        do {
            let remote: CheckoutSavedCart = try await shop.request("/api/v1/cart")
            guard !Task.isCancelled, shop.token == token, !saving, savedCartOwner == nil else { return }
            cartError = nil
            savedCartOwner = token
            savedCart = remote.items.sorted { $0.id < $1.id }
            lastSavedCart = savedCart
            let decision = remote.reconcile(local: lines, edited: editedWhileLoading || shop.pendingCartClear,
                                            repeatBase: shop.repeatBase)
            editedWhileLoading = false
            switch decision {
            case .restore:
                shop.cart = savedCart.reduce(into: [:]) { $0[$1.id] = $1.quantity }
            case .save: queueCartSave(lines)
            case .choose: choosingCart = true
            case .unchanged:
                shop.acknowledgeCart(savedCart)
            }
        } catch {
            guard !Task.isCancelled, shop.token == token, savedCartOwner == nil else { return }
            cartError = "Keranjang tersimpan belum dapat dimuat. Perubahan tetap tersedia di perangkat ini."
        }
    }

    private func queueCartSave(_ cart: [CheckoutLine]) {
        guard !choosingCart, let owner = shop.token, shop.checkoutAccountID != nil, savedCartOwner == owner else { return }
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
                    shop.acknowledgeCart(next)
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
