import SwiftUI

struct Storefront: View {
    @Environment(Shop.self) private var shop
    @Environment(\.dynamicTypeSize) private var type
    @State private var detail: Product?
    @State private var wholesale = false
    @State private var size = 1000
    private var variants: [Product] { shop.products.filter { $0.packGrams == size } }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 22) {
                if let error = shop.loadError {
                    ContentUnavailableView {
                        Label("Toko belum dapat dimuat", systemImage: "wifi.exclamationmark")
                    } description: { Text(error) } actions: {
                        Button("Coba lagi") { Task { await shop.refresh() } }
                    }
                } else if shop.products.isEmpty {
                    ProgressView("Memuat toko…").frame(maxWidth: .infinity).padding(.top, 160)
                } else {
                    hero
                    Text("Pilih varian").font(.title2.bold())
                    LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 14),
                                            count: type.isAccessibilitySize ? 1 : 2), spacing: 14) {
                        ForEach(variants) { product in card(product) }
                    }
                    NavigationLink { Journal() } label: {
                        Label("Cerita dari Moro", systemImage: "book.pages")
                    }
                    Button { wholesale = true } label: {
                        Label("Pesanan grosir", systemImage: "shippingbox")
                    }
                }
            }
            .foregroundStyle(Brand.ink)
            .padding()
        }
        .background(Brand.cream)
        .refreshable { await shop.refresh() }
        .sensoryFeedback(.increase, trigger: shop.cart.values.reduce(0, +))
        .sheet(item: $detail) { product in
            ScrollView {
                ProductImage(product: product).frame(height: 230)
                Text(product.name).font(.title.bold())
                Text(product.description).padding()
                addButton(product)
            }.padding().presentationDragIndicator(.visible)
        }
        .sheet(isPresented: $wholesale) {
            VStack(spacing: 20) {
                Text("Pesanan grosir").font(.title.bold())
                Text("Sampaikan varian, jumlah, dan kota tujuan ke toko Narita di Moro.")
                if let number = shop.config?.whatsapp, let url = URL(string: "https://wa.me/" + number) {
                    Link("Chat WhatsApp", destination: url).buttonStyle(.borderedProminent).tint(.green)
                }
            }.padding().presentationDetents([.medium, .large]).presentationDragIndicator(.visible)
        }
    }

    private var hero: some View {
        @Bindable var shop = shop
        return VStack(spacing: 6) {
            Text("Narita.").font(.custom("LilitaOne", size: 54, relativeTo: .largeTitle))
                .foregroundStyle(Color(red: 0.62, green: 0.09, blue: 0.05))
            Text("Kerupuk atom ikan tenggiri dari Moro").font(.subheadline.weight(.medium))
            TabView(selection: $shop.featured) {
                ForEach(variants) { product in
                    ProductImage(product: product).padding(.bottom, 30)
                        .shadow(color: .brown.opacity(0.24), radius: 9, y: 7)
                        .accessibilityLabel(product.name)
                        .tag(product.slug)
                }
            }.tabViewStyle(.page).frame(height: 236)
            if let product = variants.first(where: { $0.slug == shop.featured }) ?? variants.first {
                Text(product.name).font(.title2.bold())
                Picker("Kemasan", selection: $size) {
                    ForEach(shop.products.filter { $0.slug == product.slug }) { pack in
                        Text(pack.packLabel).tag(pack.packGrams)
                    }
                }.pickerStyle(.segmented)
                Text("\(rupiah(product.pricePerPack)) per kemasan").monospacedDigit()
                Button {
                    if shop.cart.isEmpty { shop.cart[product.id] = 1 }
                    shop.tab = 1
                } label: {
                    Text(shop.cart.isEmpty ? (product.inStock ? "Pesan " + product.packLabel + " " + product.name : "Stok habis") : "Lanjutkan pesanan")
                        .font(.headline).frame(maxWidth: .infinity).foregroundStyle(.white)
                }
                .disabled(shop.cart.isEmpty && !product.inStock)
                .buttonStyle(.borderedProminent).controlSize(.large).padding(.top, 10)
            }
        }
        .multilineTextAlignment(.center)
        .foregroundStyle(Color(red: 0.25, green: 0.11, blue: 0.07))
        .padding(18)
        .background(RadialGradient(colors: [.white, Color(red: 1, green: 0.81, blue: 0.28),
                                            Color(red: 1, green: 0.71, blue: 0.13)],
                                   center: .center, startRadius: 0, endRadius: 245),
                    in: RoundedRectangle(cornerRadius: 30))
    }

    private func card(_ product: Product) -> some View {
        VStack(spacing: 6) {
            Button { detail = product } label: {
                VStack {
                    ProductImage(product: product).frame(height: 120)
                    Text(product.name).font(.headline).lineLimit(2, reservesSpace: true)
                }
            }
            Text(product.inStock ? "Tersedia" : "Stok habis").font(.subheadline)
            addButton(product)
        }.padding(12).frame(maxWidth: .infinity)
            .background(Brand.surface, in: RoundedRectangle(cornerRadius: 22))
    }

    private func addButton(_ product: Product) -> some View {
        Button {
            shop.cart[product.id, default: 0] += 1
            detail = nil
        } label: {
            Label(product.packLabel, systemImage: "plus").frame(minHeight: 32)
        }
        .buttonStyle(.bordered).disabled(!product.inStock)
        .accessibilityLabel("Tambah " + product.packLabel + " " + product.name)
    }
}

private struct Story: Decodable, Identifiable {
    let slug, title, summary, markdown: String
    var id: String { slug }
}

private struct Journal: View {
    @Environment(Shop.self) private var shop
    @State private var stories = [Story]()
    @State private var errorMessage: String?

    var body: some View {
        List {
            if let errorMessage { Text(errorMessage) }
            ForEach(stories) { story in
                NavigationLink {
                    ScrollView {
                        VStack(alignment: .leading, spacing: 16) {
                            Text(story.title).font(.largeTitle.bold())
                            ForEach(Array(story.markdown.components(separatedBy: "\n\n").enumerated()), id: \.offset) { _, paragraph in
                                if paragraph.hasPrefix("## ") {
                                    Text(paragraph.dropFirst(3)).font(.title2.bold())
                                } else if !paragraph.hasPrefix("<") {
                                    Text((try? AttributedString(markdown: paragraph, baseURL: API.base)) ?? AttributedString(paragraph))
                                }
                            }
                        }.padding()
                    }.background(Brand.cream)
                } label: {
                    VStack(alignment: .leading, spacing: 6) {
                        Text(story.title).font(.headline)
                        Text(story.summary).font(.subheadline)
                    }
                }
            }
        }
        .navigationTitle("Cerita dari Moro")
        .task {
            do { stories = try await shop.request("/api/v1/blog") }
            catch { errorMessage = error.localizedDescription }
        }
    }
}
