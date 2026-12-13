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
                .badge(shop.totalCartPacks)
                Tab("Pesanan", systemImage: "list.bullet.clipboard", value: 2) {
                    NavigationStack { OrdersView() }.id(shop.token != nil)
                }
                Tab("Akun", systemImage: "person.crop.circle", value: 3) {
                    NavigationStack { AccountView() }
                }
            }
            .environment(shop)
            .environment(\.locale, NaritaFormat.idLocale)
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
