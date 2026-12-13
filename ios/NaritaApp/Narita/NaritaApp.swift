import SwiftUI

@main struct NaritaApp: App {
    @State private var shop = Shop()

    var body: some Scene {
        WindowGroup {
            TabView(selection: $shop.tab) {
                Tab("Beranda", systemImage: "house", value: 0) {
                    NavigationStack { Storefront() }
                }
                Tab("Pesan", systemImage: "bag", value: 1) {
                    NavigationStack { CheckoutView() }.id(shop.checkoutNavigationID)
                }
                .badge(shop.cart.values.reduce(0, +))
                Tab("Pesanan", systemImage: "list.bullet.clipboard", value: 2) {
                    NavigationStack { OrdersView() }.id(shop.token != nil)
                }
                Tab("Akun", systemImage: "person.crop.circle", value: 3) {
                    NavigationStack { AccountView() }
                }
            }
            .environment(shop)
            .environment(\.locale, Locale(identifier: "id_ID"))
            .tint(Brand.red)
            .task { await shop.refresh() }
            .task { await shop.checkAppleSession() }
            .onOpenURL { shop.open($0) }
            .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
                if let url = activity.webpageURL { shop.open(url) }
            }
        }
    }
}

enum Brand {
    static let red = Color("NaritaRed")
    static let cream = Color("NaritaPaper")
    static let ink = Color("NaritaInk")
    static let surface = Color("NaritaSurface")
}

func rupiah(_ amount: Int) -> String {
    "Rp " + amount.formatted(.number.locale(Locale(identifier: "id_ID")))
}

struct ProductImage: View {
    let product: Product
    var body: some View {
        if let path = Bundle.main.path(forResource: "varian-" + product.slug, ofType: "webp"),
           let image = UIImage(contentsOfFile: path) {
            Image(uiImage: image).resizable().scaledToFit()
        } else {
            AsyncImage(url: URL(string: product.image, relativeTo: API.base)) { image in
                image.resizable().scaledToFit()
            } placeholder: { ProgressView() }
        }
    }
}
