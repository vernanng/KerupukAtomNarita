import SwiftUI

@main struct NaritaApp: App {
    @State private var shop = Shop()
    @State private var restored = false

    var body: some Scene {
        WindowGroup {
            ZStack {
                if restored {
                    tabs
                } else {
                    Brand.cream.ignoresSafeArea()
                    ProgressView("Memuat toko…")
                        .frame(maxHeight: .infinity, alignment: .top)
                        .padding(.top, 168)
                }
            }
            .environment(shop)
            .environment(\.locale, NaritaFormat.idLocale)
            .tint(Brand.red)
            .task {
                let savedSignIn = await KeychainStore.customerSession()
                guard !Task.isCancelled else { return }
                if !restored, shop.token == nil {
                    switch savedSignIn {
                    case .regular(let session): shop.restoreSavedSession(session?.token)
                    case .protected: shop.protectsSavedSignIn = true
                    }
                }
                restored = true
                async let check: Void = checkSavedAppleSession(savedSignIn)
                await shop.refresh()
                await check
            }
            .onOpenURL { shop.open($0) }
            .onContinueUserActivity(NSUserActivityTypeBrowsingWeb) { activity in
                if let url = activity.webpageURL { shop.open(url) }
            }
        }
    }

    private func checkSavedAppleSession(_ signIn: KeychainStore.SavedSignIn) async {
        if case .regular(let session) = signIn {
            await shop.checkAppleSession(session)
        }
    }

    private var tabs: some View {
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
    }
}
