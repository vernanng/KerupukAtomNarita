import SwiftUI

struct Storefront: View {
    @Environment(Shop.self) private var shop
    @Environment(\.dynamicTypeSize) private var type
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var detail: Product?
    @State private var wholesale = false
    @State private var size = 1000

    private var stacked: Bool { type >= .xxLarge }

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
            .frame(maxWidth: 820)
            .padding(.horizontal, 20)
            .frame(maxWidth: .infinity)
            .padding(.top, 8)
            .padding(.bottom, 24)
        }
        .background(Brand.cream)
        .safeAreaInset(edge: .bottom) {
            if shop.totalCartPacks > 0 && !shop.products.isEmpty {
                Button { shop.tab = 1 } label: {
                    ViewThatFits(in: .horizontal) {
                        HStack {
                            Label("\(shop.totalCartPacks) kemasan", systemImage: "bag.fill")
                            Spacer()
                            Text(rupiah(shop.estimatedCartSubtotal))
                            Image(systemName: "chevron.right")
                        }
                        VStack {
                            Text("\(shop.totalCartPacks) kemasan")
                            Text(rupiah(shop.estimatedCartSubtotal))
                        }
                    }
                    .font(.headline.monospacedDigit())
                    .contentTransition(reduceMotion ? .identity : .numericText())
                    .padding(.horizontal, 8)
                    .frame(maxWidth: 500, minHeight: 26)
                    .foregroundStyle(.white)
                }
                .accessibilityIdentifier("open-cart")
                .accessibilityHint("Buka keranjang")
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .padding(.horizontal, 20)
                .transition(reduceMotion ? .identity : .move(edge: .bottom).combined(with: .opacity))
            }
        }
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
        VStack(spacing: 14) {
            ViewThatFits(in: .horizontal) {
                HStack {
                    wordmark
                    Spacer()
                    origin
                }
                VStack {
                    wordmark
                    origin
                }
            }

            VStack(spacing: 0) {
                VStack(spacing: 0) {
                    Text("Kerupuk Atom")
                        .font(.custom("LilitaOne", size: 36, relativeTo: .largeTitle))
                        .foregroundStyle(Brand.red)
                    Text("Ikan Tenggiri Asli")
                        .font(.subheadline.bold())
                        .foregroundStyle(Brand.ink)
                    featuredGallery
                }
                .multilineTextAlignment(.center)
                .padding(.top, 14)
                .background { MoroSun() }
                .environment(\.colorScheme, .light)
                if let product = featuredProduct {
                    featuredOrder(product)
                        .padding(16)
                }
            }
            .clipShape(.rect(cornerRadius: 28))
            .naritaCard(cornerRadius: 28)
        }
    }

    private var featuredGallery: some View {
        @Bindable var shop = shop
        return TabView(selection: $shop.featured) {
            ForEach(variants) { product in
                Button { detail = product } label: {
                    ProductImage(product: product, cornerRadius: 0, showBorder: false)
                        .clipShape(Circle())
                        .overlay { Circle().stroke(.white.opacity(0.85), lineWidth: 4) }
                        .shadow(color: .brown.opacity(0.22), radius: 10, y: 8)
                        .padding(10)
                        .background {
                            Ellipse()
                                .stroke(Brand.red.opacity(0.7), style: StrokeStyle(lineWidth: 2, dash: [3, 5]))
                                .rotationEffect(.degrees(-26))
                                .scaleEffect(x: 1.08, y: 0.76)
                        }
                        .scaleEffect(reduceMotion || shop.featured == product.slug ? 1 : 0.9)
                        .animation(reduceMotion ? nil : Brand.Motion.standard, value: shop.featured)
                        .padding(.vertical, 12)
                        .padding(.bottom, 32)
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(NaritaPressStyle())
                .accessibilityLabel("Detail \(product.name)")
                .tag(product.slug)
            }
        }
        .tabViewStyle(.page)
        .indexViewStyle(.page(backgroundDisplayMode: .always))
        .frame(height: 238)
    }

    private func featuredOrder(_ product: Product) -> some View {
        let layout = stacked ? AnyLayout(VStackLayout()) : AnyLayout(HStackLayout())
        return layout {
            VStack(alignment: .leading, spacing: 3) {
                Text(product.name)
                    .font(.custom("LilitaOne", size: 28, relativeTo: .title2))
                    .foregroundStyle(Brand.red)
                    .contentTransition(reduceMotion ? .identity : .opacity)
                    .animation(reduceMotion ? nil : Brand.Motion.standard, value: product.slug)
                PackAvailability(product: product)
                Text("\(rupiah(product.pricePerPack)) · \(product.packLabel)")
                    .font(.subheadline.monospacedDigit())
                    .foregroundStyle(Brand.muted)
                    .contentTransition(reduceMotion ? .identity : .numericText())
                    .animation(reduceMotion ? nil : Brand.Motion.standard, value: size)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            Button {
                withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                    shop.cart[product.id] = min((shop.cart[product.id] ?? 0) + 1, Int(UInt32.max))
                }
            } label: {
                Label(product.inStock ? "Tambah" : "Stok habis", systemImage: "bag.badge.plus")
                    .font(.headline)
            }
            .buttonStyle(.borderedProminent)
            .foregroundStyle(.white)
            .controlSize(.large)
            .disabled(!shop.canAdd(product))
            .accessibilityLabel(product.inStock ? "Tambah pilihan \(product.name), \(product.packLabel)" : "Stok habis")
        }
    }

    private var wordmark: some View {
        Text("Narita.")
            .font(.custom("LilitaOne", size: 38, relativeTo: .largeTitle))
            .foregroundStyle(Brand.red)
    }

    private var origin: some View {
        Label("Moro · Kepulauan Riau", systemImage: "fish.fill")
            .font(.caption.weight(.semibold))
            .foregroundStyle(Brand.muted)
    }

    private var variantsSection: some View {
        VStack(alignment: .leading, spacing: 16) {
            let layout = stacked ? AnyLayout(VStackLayout(alignment: .leading)) : AnyLayout(HStackLayout())
            layout {
                Text("Pilih varian")
                    .font(.title2.bold())
                    .frame(maxWidth: .infinity, alignment: .leading)
                Picker("Kemasan", selection: $size) {
                    Text("1 kg").tag(1000)
                    Text("500 g").tag(500)
                }
                .pickerStyle(.segmented)
                .frame(maxWidth: 158)
            }
            LazyVGrid(columns: [GridItem(stacked ? .flexible() : .adaptive(minimum: 150), spacing: 16)],
                      alignment: .leading, spacing: 22) {
                ForEach(variants, id: \.slug) { product in
                    card(product)
                }
            }
        }
    }

    private func card(_ product: Product) -> some View {
        let count = shop.cart[product.id] ?? 0
        return VStack(alignment: .leading, spacing: 10) {
            Button { detail = product } label: {
                VStack(alignment: .leading, spacing: 8) {
                    ProductImage(product: product, cornerRadius: 22, showBorder: false)
                        .overlay(alignment: .bottomTrailing) {
                            Image(systemName: "arrow.up.right")
                                .font(.caption.bold())
                                .padding(9)
                                .glassEffect()
                                .padding(8)
                        }
                        .accessibilityHidden(true)
                    Text(product.name)
                        .font(.headline)
                        .fixedSize(horizontal: false, vertical: true)
                        .multilineTextAlignment(.leading)
                    Text(rupiah(product.pricePerPack))
                        .font(.subheadline.monospacedDigit())
                        .foregroundStyle(Brand.muted)
                        .contentTransition(reduceMotion ? .identity : .numericText())
                        .animation(reduceMotion ? nil : Brand.Motion.standard, value: size)
                }
                .foregroundStyle(Brand.ink)
            }
            .buttonStyle(NaritaPressStyle())
            PackAvailability(product: product)
            cardQuantityControl(for: product, count: count)
        }
        .padding(10)
        .naritaCard(highlighted: count > 0, cornerRadius: 26)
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
                        .frame(minWidth: 44, minHeight: 44)
                }
                .accessibilityLabel("Kurangi 1 \(product.packLabel) \(product.name)")

                Text("\(count)")
                    .contentTransition(reduceMotion ? .identity : .numericText(value: Double(count)))
                    .font(.subheadline.weight(.bold))
                    .monospacedDigit()
                    .frame(maxWidth: .infinity)
                    .lineLimit(1)
                    .minimumScaleFactor(0.6)
                    .accessibilityLabel("\(count) kemasan di keranjang")

                Button {
                    withAnimation(reduceMotion ? nil : Brand.Motion.snappy) {
                        shop.cart[product.id] = min(count + 1, Int(UInt32.max))
                    }
                } label: {
                    Image(systemName: "plus")
                        .font(.subheadline.weight(.semibold))
                        .frame(minWidth: 44, minHeight: 44)
                }
                .disabled(!shop.canAdd(product))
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
                    .frame(maxWidth: .infinity, minHeight: 44)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .foregroundStyle(Brand.red)
            .background(Brand.red.opacity(0.10), in: Capsule())
            .disabled(!shop.canAdd(product))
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
    @Environment(\.dynamicTypeSize) private var type
    let initialProduct: Product
    @State private var selectedGrams: Int
    @State private var quantity = 1

    init(initialProduct: Product) {
        self.initialProduct = initialProduct
        _selectedGrams = State(initialValue: initialProduct.packGrams)
    }

    private var quantityLimit: Int {
        let remaining = shop.packLimit(activeProduct.id) - (shop.cart[activeProduct.id] ?? 0)
        return max(1, min(50, remaining))
    }

    private var activeProduct: Product {
        shop.varieties.first(where: { $0.slug == initialProduct.slug })?.pack(grams: selectedGrams) ?? initialProduct
    }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 18) {
                    ProductImage(product: activeProduct, cornerRadius: 0, showBorder: false)
                        .clipShape(Circle())
                        .overlay { Circle().stroke(.white, lineWidth: 4) }
                        .shadow(color: .brown.opacity(0.2), radius: 10, y: 6)
                        .padding(18)
                        .frame(maxWidth: .infinity)
                        .frame(height: 268)
                        .background { MoroSun() }
                        .clipShape(.rect(cornerRadius: 28))
                        .accessibilityHidden(true)

                    let row = type >= .xxLarge
                        ? AnyLayout(VStackLayout(alignment: .leading, spacing: 8))
                        : AnyLayout(HStackLayout(spacing: 8))
                    VStack(alignment: .leading, spacing: 8) {
                        row {
                            Text(activeProduct.name)
                                .font(.title.bold())
                            if type < .xxLarge { Spacer() }
                            Text(rupiah(activeProduct.pricePerPack))
                                .font(.title3.bold())
                                .monospacedDigit()
                                .foregroundStyle(Brand.red)
                        }

                        row {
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
                            row {
                                ForEach(variety.packs) { pack in
                                    let selected = selectedGrams == pack.packGrams
                                    Button {
                                        selectedGrams = pack.packGrams
                                    } label: {
                                        VStack(spacing: 4) {
                                            Label(pack.packLabel, systemImage: selected ? "checkmark.circle.fill" : "circle")
                                                .font(.headline)
                                            Text(rupiah(pack.pricePerPack))
                                                .font(.subheadline.monospacedDigit())
                                        }
                                        .foregroundStyle(Brand.ink)
                                        .frame(maxWidth: .infinity, minHeight: 48)
                                        .padding(10)
                                        .naritaCard(highlighted: selected, cornerRadius: 16)
                                        .contentShape(Rectangle())
                                    }
                                    .buttonStyle(NaritaPressStyle())
                                    .accessibilityIdentifier("pack-\(pack.packGrams)")
                                    .accessibilityAddTraits(selected ? .isSelected : [])
                                }
                            }
                        }
                    }

                    Text(activeProduct.description)
                        .font(.body)
                        .lineSpacing(4)
                        .foregroundStyle(Brand.ink)

                    row {
                        Text("Jumlah kemasan")
                            .font(.headline)
                        if type < .xxLarge { Spacer() }
                        Stepper(value: $quantity, in: 1...quantityLimit) {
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
                    if shop.packLimit(activeProduct.id) == 1 {
                        Text((shop.cart[activeProduct.id] ?? 0) > 0
                             ? "Batas 1 kemasan 500 g sudah tercapai."
                             : "Maksimal 1 kemasan 500 g.")
                            .font(.footnote)
                    }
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
                    .buttonStyle(.glassProminent)
                    .controlSize(.large)
                    .disabled(activeProduct.packGrams != selectedGrams || !shop.canAdd(activeProduct, quantity: quantity))
                }
                .padding(.horizontal)
                .padding(.vertical, 12)
                .background(.ultraThinMaterial)
                .overlay(alignment: .top) { Divider() }
            }
            .onChange(of: quantityLimit) { _, limit in quantity = min(quantity, limit) }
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
    @Environment(\.dynamicTypeSize) private var type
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
                            let lead = story.id == stories.first?.id || type.isAccessibilitySize
                            let layout = lead ? AnyLayout(VStackLayout(alignment: .leading, spacing: 14))
                                              : AnyLayout(HStackLayout(alignment: .top, spacing: 14))
                            layout {
                                StoryPhoto(story: story, wide: lead)
                                VStack(alignment: .leading, spacing: 6) {
                                    Text(story.title)
                                        .font(lead ? .title2.bold() : .headline)
                                        .foregroundStyle(Brand.ink)
                                        .multilineTextAlignment(.leading)
                                    Text(story.summary)
                                        .font(.subheadline)
                                        .foregroundStyle(Brand.muted)
                                        .lineLimit(3)
                                        .multilineTextAlignment(.leading)
                                }
                                if !lead {
                                    Spacer(minLength: 0)
                                    Image(systemName: "chevron.right")
                                        .font(.caption.bold())
                                        .foregroundStyle(Brand.muted)
                                }
                            }
                            .padding(14)
                            .naritaCard(cornerRadius: 18)
                        }
                        .buttonStyle(NaritaPressStyle())
                    }
                }
            }
            .frame(maxWidth: 680)
            .padding()
            .frame(maxWidth: .infinity)
        }
        .background(Brand.cream)
        .navigationTitle("Cerita dari Moro")
        .task { await load() }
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

private struct StoryPhoto: View {
    let story: Story
    let wide: Bool

    var body: some View {
        if let path = story.image, !path.isEmpty {
            Color.clear
                .frame(width: wide ? nil : 72, height: wide ? 210 : 72)
                .overlay {
                    if let slug = matchingPackSlug(for: path),
                       let photo = BundleImageCache.image(named: "varian-" + slug) {
                        Image(uiImage: photo).resizable().scaledToFit()
                    } else {
                        AsyncImage(url: URL(string: path, relativeTo: API.base)) { image in
                            image.resizable().scaledToFill()
                        } placeholder: {
                            Image(systemName: "book.pages").foregroundStyle(Brand.red)
                        }
                    }
                }
                .background(Brand.soft)
                .clipShape(.rect(cornerRadius: wide ? 20 : 12))
                .accessibilityHidden(true)
        }
    }
}

private struct JournalArticleView: View {
    let story: Story

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 18) {
                StoryPhoto(story: story, wide: true)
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
            .frame(maxWidth: 640, alignment: .leading)
            .padding()
            .frame(maxWidth: .infinity)
        }
        .background(Brand.cream)
        .navigationTitle("Cerita")
        .navigationBarTitleDisplayMode(.inline)
    }
}
