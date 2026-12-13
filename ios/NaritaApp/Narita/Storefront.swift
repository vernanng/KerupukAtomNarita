import SwiftUI

struct Storefront: View {
    @Environment(Shop.self) private var shop
    @Environment(\.dynamicTypeSize) private var type
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var detail: Product?
    @State private var wholesale = false
    @State private var size = 1000

    private var variants: [Product] {
        shop.varieties.compactMap { $0.pack(grams: size) }
    }

    private var featuredProduct: Product? {
        variants.first(where: { $0.slug == shop.featured }) ?? variants.first
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if let error = shop.loadError, shop.products.isEmpty {
                    ContentUnavailableView {
                        Label("Toko belum dapat dimuat", systemImage: "wifi.exclamationmark")
                    } description: {
                        Text(error)
                    } actions: {
                        Button("Coba lagi") { Task { await shop.refresh() } }
                            .buttonStyle(.borderedProminent)
                    }
                    .padding(.top, 80)
                } else if shop.products.isEmpty {
                    ProgressView("Memuat toko…")
                        .frame(maxWidth: .infinity)
                        .padding(.top, 160)
                } else {
                    if let error = shop.loadError {
                        HStack(spacing: 12) {
                            Image(systemName: "wifi.exclamationmark")
                                .foregroundStyle(Brand.red)
                            VStack(alignment: .leading, spacing: 2) {
                                Text("Katalog gagal diperbarui")
                                    .font(.subheadline.weight(.semibold))
                                Text(error)
                                    .font(.caption)
                                    .foregroundStyle(Brand.muted)
                            }
                            Spacer()
                            Button("Coba lagi") { Task { await shop.refresh() } }
                                .font(.subheadline.weight(.semibold))
                                .buttonStyle(.bordered)
                                .tint(Brand.red)
                        }
                        .padding(12)
                        .naritaCard(cornerRadius: 16)
                    }
                    hero
                    variantsSection
                    editorialSection
                }
            }
            .foregroundStyle(Brand.ink)
            .padding(.horizontal)
            .padding(.top, 8)
            .padding(.bottom, 24)
        }
        .background(Brand.cream)
        .toolbar(.hidden, for: .navigationBar)
        .refreshable { await shop.refresh() }
        .sensoryFeedback(.impact(flexibility: .soft), trigger: shop.totalCartPacks)
        .sheet(item: $detail) { product in
            ProductDetailSheet(initialProduct: product)
        }
        .sheet(isPresented: $wholesale) {
            GrosirSheet(whatsappNumber: shop.config?.whatsapp)
        }
    }

    private var hero: some View {
        @Bindable var shop = shop
        return VStack(spacing: 10) {
            Text("MORO · KEPULAUAN RIAU")
                .font(.caption.weight(.bold))
                .tracking(1.4)
                .foregroundStyle(Color(red: 0.48, green: 0.13, blue: 0.06))
                .padding(.horizontal, 12)
                .padding(.vertical, 5)
                .background(Color.white.opacity(0.48), in: Capsule())

            Text("Narita.")
                .font(.custom("LilitaOne", size: 48, relativeTo: .largeTitle))
                .foregroundStyle(Color(red: 0.62, green: 0.09, blue: 0.05))

            Text("Kerupuk atom ikan tenggiri asli")
                .font(.subheadline.weight(.semibold))
                .foregroundStyle(Color(red: 0.30, green: 0.14, blue: 0.08))

            TabView(selection: $shop.featured) {
                ForEach(variants) { product in
                    ProductImage(product: product, cornerRadius: 20, showBorder: true)
                        .frame(width: 192, height: 192)
                        .shadow(color: Color.brown.opacity(0.24), radius: 12, y: 7)
                        .padding(.bottom, 26)
                        .accessibilityLabel(product.name)
                        .tag(product.slug)
                }
            }
            .tabViewStyle(.page)
            .frame(height: 230)

            if let product = featuredProduct {
                VStack(spacing: 4) {
                    Text(product.name)
                        .font(.title2.bold())
                        .foregroundStyle(Color(red: 0.25, green: 0.11, blue: 0.07))
                    if let color = product.color, !color.isEmpty {
                        Text(color)
                            .font(.caption)
                            .foregroundStyle(Color(red: 0.42, green: 0.21, blue: 0.12))
                    }
                }

                Picker("Kemasan", selection: $size) {
                    ForEach(shop.varieties.first(where: { $0.slug == product.slug })?.packs ?? [product]) { pack in
                        Text(pack.packLabel).tag(pack.packGrams)
                    }
                }
                .pickerStyle(.segmented)
                .padding(.horizontal, 12)
                .padding(.top, 4)

                Text("\(rupiah(product.pricePerPack)) / \(product.packLabel)")
                    .font(.headline)
                    .monospacedDigit()
                    .foregroundStyle(Color(red: 0.25, green: 0.11, blue: 0.07))
                    .padding(.top, 2)

                VStack(spacing: 8) {
                    Button {
                        withAnimation(reduceMotion ? nil : Brand.Motion.standard) {
                            shop.cart[product.id, default: 0] += 1
                            if shop.totalCartPacks == 1 {
                                shop.tab = 1
                            }
                        }
                    } label: {
                        Text(heroActionTitle(for: product))
                            .font(.headline)
                            .frame(maxWidth: .infinity, minHeight: 26)
                            .foregroundStyle(.white)
                    }
                    .disabled(!product.inStock)
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)

                    if !shop.cart.isEmpty {
                        Button {
                            shop.tab = 1
                        } label: {
                            HStack(spacing: 6) {
                                Image(systemName: "bag.fill")
                                Text("Lanjutkan pesanan (\(shop.totalCartPacks) kemasan · \(rupiah(shop.estimatedCartSubtotal)))")
                                    .monospacedDigit()
                            }
                            .font(.subheadline.weight(.semibold))
                            .multilineTextAlignment(.center)
                            .padding(.horizontal, 14)
                            .padding(.vertical, 8)
                            .frame(maxWidth: .infinity, minHeight: 40)
                            .foregroundStyle(Color(red: 0.48, green: 0.10, blue: 0.05))
                            .background(Color.white.opacity(0.62), in: Capsule())
                        }
                        .buttonStyle(NaritaPressStyle())
                    }
                }
                .padding(.top, 4)
            }
        }
        .multilineTextAlignment(.center)
        .padding(18)
        .background(
            RadialGradient(
                colors: [
                    Color(red: 1, green: 0.94, blue: 0.72),
                    Color(red: 1, green: 0.81, blue: 0.28),
                    Color(red: 0.96, green: 0.69, blue: 0.11)
                ],
                center: .center,
                startRadius: 10,
                endRadius: 270
            ),
            in: RoundedRectangle(cornerRadius: 28, style: .continuous)
        )
        .overlay {
            RoundedRectangle(cornerRadius: 28, style: .continuous)
                .strokeBorder(Color.white.opacity(0.45), lineWidth: 1)
        }
        .environment(\.colorScheme, .light)
    }

    private func heroActionTitle(for product: Product) -> String {
        guard product.inStock else { return "Stok habis" }
        if shop.cart.isEmpty {
            return "Pesan \(product.packLabel) \(product.name)"
        }
        return "Tambah \(product.packLabel) \(product.name)"
    }

    private var variantsSection: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .center, spacing: 12) {
                VStack(alignment: .leading, spacing: 2) {
                    Text("Pilih varian")
                        .font(.title2.bold())
                    Text("Kemasan \(size == 500 ? "500 g" : "1 kg")")
                        .font(.caption)
                        .foregroundStyle(Brand.muted)
                }
                Spacer()
                Picker("Ukuran", selection: $size) {
                    Text("1 kg").tag(1000)
                    Text("500 g").tag(500)
                }
                .pickerStyle(.segmented)
                .fixedSize()
            }

            LazyVGrid(
                columns: Array(
                    repeating: GridItem(.flexible(), spacing: 14),
                    count: type.isAccessibilitySize ? 1 : 2
                ),
                spacing: 14
            ) {
                ForEach(variants) { product in
                    card(product)
                }
            }
        }
    }

    private func card(_ product: Product) -> some View {
        let count = shop.cart[product.id] ?? 0
        return VStack(spacing: 8) {
            Button { detail = product } label: {
                VStack(spacing: 8) {
                    ProductImage(product: product, cornerRadius: 14)
                        .frame(height: 118)
                    Text(product.name)
                        .font(.headline)
                        .foregroundStyle(Brand.ink)
                        .lineLimit(2, reservesSpace: true)
                        .multilineTextAlignment(.center)
                }
            }
            .buttonStyle(NaritaPressStyle())

            Text(rupiah(product.pricePerPack))
                .font(.subheadline.weight(.bold))
                .monospacedDigit()
                .foregroundStyle(Brand.red)

            HStack(spacing: 5) {
                Circle()
                    .fill(product.inStock ? Brand.whatsapp : Brand.muted)
                    .frame(width: 7, height: 7)
                Text(product.inStock ? "Tersedia" : "Stok habis")
                    .font(.caption.weight(.medium))
                    .foregroundStyle(product.inStock ? Brand.ink : Brand.muted)
            }

            cardQuantityControl(for: product, count: count)
        }
        .padding(12)
        .frame(maxWidth: .infinity)
        .naritaCard(highlighted: count > 0, cornerRadius: 20)
    }

    @ViewBuilder
    private func cardQuantityControl(for product: Product, count: Int) -> some View {
        if count > 0 {
            HStack(spacing: 0) {
                Button {
                    withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                        let next = count - 1
                        shop.cart[product.id] = next > 0 ? next : nil
                    }
                } label: {
                    Image(systemName: count == 1 ? "trash" : "minus")
                        .font(.subheadline.weight(.semibold))
                        .frame(minWidth: 44, minHeight: 40)
                }
                .accessibilityLabel("Kurangi 1 \(product.packLabel) \(product.name)")

                Text("\(count)")
                    .font(.subheadline.weight(.bold))
                    .monospacedDigit()
                    .frame(maxWidth: .infinity)
                    .accessibilityLabel("\(count) kemasan di keranjang")

                Button {
                    withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                        shop.cart[product.id] = min(count + 1, Int(UInt32.max))
                    }
                } label: {
                    Image(systemName: "plus")
                        .font(.subheadline.weight(.semibold))
                        .frame(minWidth: 44, minHeight: 40)
                }
                .disabled(!product.inStock)
                .accessibilityLabel("Tambah 1 \(product.packLabel) \(product.name)")
            }
            .foregroundStyle(.white)
            .background(Brand.red, in: Capsule())
        } else {
            Button {
                withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                    shop.cart[product.id, default: 0] += 1
                }
            } label: {
                Label(product.packLabel, systemImage: "plus")
                    .font(.subheadline.weight(.semibold))
                    .frame(maxWidth: .infinity, minHeight: 40)
            }
            .buttonStyle(.bordered)
            .tint(Brand.red)
            .disabled(!product.inStock)
            .accessibilityLabel("Tambah \(product.packLabel) \(product.name)")
        }
    }

    private var editorialSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            Text("Tentang Narita")
                .font(.title3.bold())

            NavigationLink { Journal() } label: {
                editorialRow(
                    icon: "book.pages.fill",
                    iconColor: Brand.red,
                    title: "Cerita dari Moro",
                    subtitle: "Resep keluarga, bahan ikan tenggiri, dan catatan toko"
                )
            }
            .buttonStyle(NaritaPressStyle())

            Button { wholesale = true } label: {
                editorialRow(
                    icon: "shippingbox.fill",
                    iconColor: Brand.whatsapp,
                    title: "Pesanan grosir",
                    subtitle: "Tanya stok besar & pengiriman via WhatsApp"
                )
            }
            .buttonStyle(NaritaPressStyle())
        }
    }

    private func editorialRow(icon: String, iconColor: Color, title: String, subtitle: String) -> some View {
        HStack(spacing: 14) {
            Image(systemName: icon)
                .font(.title3)
                .foregroundStyle(iconColor)
                .frame(width: 42, height: 42)
                .background(iconColor.opacity(0.12), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
            VStack(alignment: .leading, spacing: 2) {
                Text(title)
                    .font(.headline)
                    .foregroundStyle(Brand.ink)
                Text(subtitle)
                    .font(.caption)
                    .foregroundStyle(Brand.muted)
                    .multilineTextAlignment(.leading)
            }
            Spacer()
            Image(systemName: "chevron.right")
                .font(.caption.weight(.bold))
                .foregroundStyle(Brand.muted)
        }
        .padding(14)
        .naritaCard(cornerRadius: 18)
    }
}

private struct ProductDetailSheet: View {
    @Environment(Shop.self) private var shop
    @Environment(\.dismiss) private var dismiss
    let initialProduct: Product
    @State private var selectedGrams: Int
    @State private var quantity = 1

    init(initialProduct: Product) {
        self.initialProduct = initialProduct
        _selectedGrams = State(initialValue: initialProduct.packGrams)
    }

    private var activeProduct: Product {
        shop.varieties.first(where: { $0.slug == initialProduct.slug })?.pack(grams: selectedGrams) ?? initialProduct
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    ProductImage(product: activeProduct, cornerRadius: 22)
                        .frame(maxWidth: .infinity)
                        .frame(height: 240)

                    VStack(alignment: .leading, spacing: 8) {
                        HStack(alignment: .firstTextBaseline) {
                            Text(activeProduct.name)
                                .font(.title.bold())
                            Spacer()
                            Text(rupiah(activeProduct.pricePerPack))
                                .font(.title3.bold())
                                .monospacedDigit()
                                .foregroundStyle(Brand.red)
                        }

                        HStack(spacing: 8) {
                            if let shape = activeProduct.shape, !shape.isEmpty {
                                chip(label: shape, icon: "circle.grid.2x2")
                            }
                            if let color = activeProduct.color, !color.isEmpty {
                                chip(label: color, icon: "paintpalette")
                            }
                            chip(
                                label: activeProduct.inStock ? "Tersedia" : "Stok habis",
                                icon: activeProduct.inStock ? "checkmark.circle.fill" : "xmark.circle.fill"
                            )
                        }
                    }

                    if let variety = shop.varieties.first(where: { $0.slug == initialProduct.slug }),
                       variety.packs.count > 1 {
                        VStack(alignment: .leading, spacing: 6) {
                            Text("Pilih kemasan")
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(Brand.muted)
                            Picker("Kemasan", selection: $selectedGrams) {
                                ForEach(variety.packs) { pack in
                                    Text("\(pack.packLabel) · \(rupiah(pack.pricePerPack))").tag(pack.packGrams)
                                }
                            }
                            .pickerStyle(.segmented)
                        }
                    }

                    Text(activeProduct.description)
                        .font(.body)
                        .lineSpacing(4)
                        .foregroundStyle(Brand.ink)

                    HStack {
                        Text("Jumlah kemasan")
                            .font(.headline)
                        Spacer()
                        Stepper(value: $quantity, in: 1...50) {
                            Text("\(quantity)")
                                .font(.headline)
                                .monospacedDigit()
                                .frame(minWidth: 28, alignment: .trailing)
                        }
                        .fixedSize()
                    }
                    .padding(14)
                    .naritaCard(cornerRadius: 16)
                }
                .foregroundStyle(Brand.ink)
                .padding()
            }
            .background(Brand.cream)
            .safeAreaInset(edge: .bottom, spacing: 0) {
                VStack(spacing: 8) {
                    Button {
                        shop.cart[activeProduct.id] = min((shop.cart[activeProduct.id] ?? 0) + quantity, Int(UInt32.max))
                        dismiss()
                    } label: {
                        Text(activeProduct.inStock
                             ? "Tambah \(quantity) × \(activeProduct.packLabel) · \(rupiah(activeProduct.pricePerPack * quantity))"
                             : "Stok habis")
                            .font(.headline)
                            .monospacedDigit()
                            .frame(maxWidth: .infinity, minHeight: 30)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .disabled(!activeProduct.inStock)
                }
                .padding(.horizontal)
                .padding(.vertical, 12)
                .background(.ultraThinMaterial)
                .overlay(alignment: .top) { Divider() }
            }
            .navigationTitle(activeProduct.name)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Tutup") { dismiss() }
                }
            }
        }
        .presentationDragIndicator(.visible)
    }

    private func chip(label: String, icon: String) -> some View {
        Label(label, systemImage: icon)
            .font(.caption.weight(.medium))
            .foregroundStyle(Brand.ink)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Brand.soft, in: Capsule())
    }
}

private struct Story: Decodable, Identifiable {
    let slug, title, summary, markdown: String
    let image: String?
    var id: String { slug }
}

private struct Journal: View {
    @Environment(Shop.self) private var shop
    @State private var stories = [Story]()
    @State private var errorMessage: String?
    @State private var loading = true

    var body: some View {
        ScrollView {
            LazyVStack(spacing: 14) {
                if let errorMessage {
                    ContentUnavailableView {
                        Label("Cerita belum tersedia", systemImage: "book.closed")
                    } description: {
                        Text(errorMessage)
                    } actions: {
                        Button("Coba lagi") { Task { await load() } }
                            .buttonStyle(.borderedProminent)
                    }
                    .padding(.top, 60)
                } else if loading && stories.isEmpty {
                    ProgressView("Memuat cerita…")
                        .padding(.top, 80)
                } else {
                    ForEach(stories) { story in
                        NavigationLink {
                            JournalArticleView(story: story)
                        } label: {
                            HStack(alignment: .top, spacing: 14) {
                                storyThumbnail(story)
                                VStack(alignment: .leading, spacing: 6) {
                                    Text(story.title)
                                        .font(.headline)
                                        .foregroundStyle(Brand.ink)
                                        .multilineTextAlignment(.leading)
                                    Text(story.summary)
                                        .font(.subheadline)
                                        .foregroundStyle(Brand.muted)
                                        .lineLimit(3)
                                        .multilineTextAlignment(.leading)
                                }
                                Spacer(minLength: 0)
                                Image(systemName: "chevron.right")
                                    .font(.caption.weight(.bold))
                                    .foregroundStyle(Brand.muted)
                                    .padding(.top, 4)
                            }
                            .padding(14)
                            .naritaCard(cornerRadius: 18)
                        }
                        .buttonStyle(NaritaPressStyle())
                    }
                }
            }
            .padding()
        }
        .background(Brand.cream)
        .navigationTitle("Cerita dari Moro")
        .task { await load() }
    }

    @ViewBuilder
    private func storyThumbnail(_ story: Story) -> some View {
        if let slug = matchingPackSlug(for: story.image),
           let uiImage = BundleImageCache.image(named: "varian-" + slug) {
            Image(uiImage: uiImage)
                .resizable()
                .scaledToFill()
                .frame(width: 72, height: 72)
                .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        } else if let path = story.image, let url = URL(string: path, relativeTo: API.base) {
            AsyncImage(url: url) { image in
                image.resizable().scaledToFill()
            } placeholder: {
                Brand.soft
            }
            .frame(width: 72, height: 72)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        }
    }

    private func load() async {
        loading = true
        errorMessage = nil
        defer { loading = false }
        do {
            stories = try await shop.request("/api/v1/blog")
        } catch {
            if !Task.isCancelled { errorMessage = error.localizedDescription }
        }
    }
}

private func matchingPackSlug(for path: String?) -> String? {
    guard let path else { return nil }
    for slug in ["warna-warni-panjang", "warna-warni-bulat", "panjang", "bulat"] {
        if path.contains("varian-\(slug)") { return slug }
    }
    return nil
}

private struct JournalArticleView: View {
    let story: Story

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                if let slug = matchingPackSlug(for: story.image),
                   let uiImage = BundleImageCache.image(named: "varian-" + slug) {
                    Image(uiImage: uiImage)
                        .resizable()
                        .scaledToFit()
                        .frame(maxWidth: .infinity)
                        .frame(height: 220)
                        .background(Color(red: 0.98, green: 0.96, blue: 0.92))
                        .clipShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                }

                Text(story.title)
                    .font(.largeTitle.bold())
                    .foregroundStyle(Brand.ink)

                ForEach(Array(story.markdown.components(separatedBy: "\n\n").enumerated()), id: \.offset) { _, paragraph in
                    let trimmed = paragraph.trimmingCharacters(in: .whitespacesAndNewlines)
                    if trimmed.hasPrefix("## ") {
                        Text(trimmed.dropFirst(3))
                            .font(.title2.bold())
                            .foregroundStyle(Brand.red)
                            .padding(.top, 6)
                    } else if !trimmed.hasPrefix("<") && !trimmed.isEmpty {
                        Text((try? AttributedString(markdown: trimmed, baseURL: API.base)) ?? AttributedString(trimmed))
                            .font(.body)
                            .lineSpacing(5)
                            .foregroundStyle(Brand.ink)
                    }
                }
            }
            .padding()
        }
        .background(Brand.cream)
        .navigationTitle("Cerita")
        .navigationBarTitleDisplayMode(.inline)
    }
}
