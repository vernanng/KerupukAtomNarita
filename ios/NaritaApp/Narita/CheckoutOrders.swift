import SafariServices
import SwiftUI

private struct CheckoutOrderFilter: Equatable {
    let owner: String?
    let unpaid: Bool
}

struct OrdersView: View {
    @Environment(Shop.self) private var shop
    @State private var orders: [CheckoutOrder] = []
    @State private var unpaid = false
    @State private var pageScope: CheckoutOrderFilter?
    @State private var nextOffset: Int?
    @State private var selected: CheckoutReceipt?
    @State private var consumedReturn: CheckoutReceipt?
    @State private var error: String?
    @State private var activeLoad: UUID?

    private var scope: CheckoutOrderFilter {
        CheckoutOrderFilter(owner: shop.token, unpaid: unpaid)
    }
    private var returnedReceipt: CheckoutReceipt? {
        shop.receiptID.map { id in
            CheckoutReceipt(id: id, accessToken: shop.receiptToken ?? KeychainStore.read(account: "guest-order-\(id)"))
        }
    }

    var body: some View {
        List {
            if shop.token == nil {
                Section {
                    if let receipt = lastGuestReceipt {
                        NavigationLink("Buka pesanan #\(receipt.id)") {
                            CheckoutReceiptView(receipt: receipt)
                        }
                    }
                    Button("Masuk untuk melihat riwayat pesanan") { shop.tab = 3 }
                }
            } else {
                Picker("Tampilkan", selection: $unpaid) {
                    Text("Semua").tag(false)
                    Text("Belum dibayar").tag(true)
                }
                .pickerStyle(.segmented)
                if pageScope != scope || (activeLoad != nil && orders.isEmpty) {
                    ProgressView("Memuat pesanan …")
                } else if orders.isEmpty, error == nil {
                    Text(unpaid ? "Tidak ada pesanan yang belum dibayar." : "Belum ada pesanan.")
                        .foregroundStyle(.secondary)
                }
                if pageScope == scope {
                    ForEach(orders) { order in
                        NavigationLink {
                            CheckoutReceiptView(receipt: CheckoutReceipt(id: order.id, accessToken: nil), initial: order)
                        } label: {
                            orderRow(order)
                        }
                    }
                    if nextOffset != nil {
                        Button("Muat pesanan lainnya") {
                            guard let nextOffset else { return }
                            Task { await load(offset: nextOffset) }
                        }
                        .disabled(activeLoad != nil)
                    }
                    if let error {
                        Text(error).foregroundStyle(.red)
                        Button("Coba lagi") { Task { await load() } }
                    }
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .navigationTitle("Pesanan")
        .navigationDestination(item: $selected) { receipt in
            CheckoutReceiptView(receipt: receipt, checkOnArrival: true).id(receipt)
        }
        .refreshable { await load() }
        .task(id: scope) { await load() }
        .onChange(of: shop.tab, initial: true) { openReturnedReceiptIfNeeded() }
        .onChange(of: returnedReceipt) { _, receipt in
            if receipt != consumedReturn, selected != nil {
                selected = receipt
            }
            openReturnedReceiptIfNeeded()
        }
        .onChange(of: shop.receiptReturnID) {
            openReturnedReceiptIfNeeded()
        }
        .onChange(of: shop.token) { selected = nil }
    }

    private var lastGuestReceipt: CheckoutReceipt? {
        if let receipt = returnedReceipt, receipt.accessToken != nil { return receipt }
        guard let raw = KeychainStore.read(account: "last-guest-order"), let id = Int(raw),
              let token = KeychainStore.read(account: "guest-order-\(id)") else { return nil }
        return CheckoutReceipt(id: id, accessToken: token)
    }

    private func orderRow(_ order: CheckoutOrder) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text("Pesanan #\(order.id)")
                .font(.headline).monospacedDigit()
            Text(order.fulfillmentLabel ?? order.statusLabel)
            Text(order.items.map { item in
                let name = shop.products.first { $0.id == item.id }?.name ?? item.variant
                return "\(name) \(checkoutWeight(item.weight))"
            }.joined(separator: ", "))
            .foregroundStyle(.secondary)
            Text(rupiah(order.total))
                .monospacedDigit()
        }
        .padding(.vertical, 4)
    }

    private func openReturnedReceiptIfNeeded() {
        guard shop.tab == 2, let receipt = returnedReceipt, receipt != consumedReturn else { return }
        consumedReturn = receipt
        selected = receipt
    }

    private func load(offset: Int = 0) async {
        let filter = scope
        let attempt = UUID()
        if offset == 0 {
            orders = []
            nextOffset = nil
            pageScope = filter
        }
        guard filter.owner != nil else {
            activeLoad = nil
            return
        }
        activeLoad = attempt
        error = nil
        defer { if activeLoad == attempt { activeLoad = nil } }
        let query = "/api/v1/orders?offset=\(offset)&limit=20" + (filter.unpaid ? "&filter=unpaid" : "")
        do {
            let page: CheckoutOrdersPage = try await shop.request(query)
            guard !Task.isCancelled, scope == filter, activeLoad == attempt else { return }
            let ids = Set(orders.map(\.id))
            orders.append(contentsOf: page.orders.filter { !ids.contains($0.id) })
            nextOffset = page.nextOffset
        } catch {
            guard !Task.isCancelled, scope == filter, activeLoad == attempt else { return }
            self.error = error.localizedDescription
        }
    }
}

private struct CheckoutBrowser: UIViewControllerRepresentable {
    let url: URL

    func makeUIViewController(context: Context) -> SFSafariViewController {
        SFSafariViewController(url: url)
    }

    func updateUIViewController(_ controller: SFSafariViewController, context: Context) {}
}

private struct CheckoutPaymentPage: Identifiable {
    let url: URL
    var id: URL { url }
}

struct CheckoutReceiptView: View {
    @Environment(Shop.self) private var shop
    let receipt: CheckoutReceipt
    let initial: CheckoutOrder?
    let autoPay: Bool
    let checkOnArrival: Bool
    let notice: String?
    @State private var details: CheckoutOrder?
    @State private var browser: CheckoutPaymentPage?
    @State private var error: String?
    @State private var busy = false
    @State private var hasAppeared = false
    @State private var owner: String?
    @State private var repeatNotice: String?

    init(
        receipt: CheckoutReceipt, initial: CheckoutOrder? = nil, autoPay: Bool = false,
        checkOnArrival: Bool = false, notice: String? = nil
    ) {
        self.receipt = receipt
        self.initial = initial
        self.autoPay = autoPay
        self.checkOnArrival = checkOnArrival
        self.notice = notice
    }

    var body: some View {
        List {
            if let notice {
                Label(notice, systemImage: "exclamationmark.circle")
                    .foregroundStyle(.secondary)
            }
            if let details, owner == shop.token || receipt.accessToken != nil {
                Section {
                    if let fulfillmentLabel = details.fulfillmentLabel {
                        Text(fulfillmentLabel)
                            .font(.headline)
                        Text(details.statusLabel)
                    } else {
                        Text(details.statusLabel)
                            .font(.headline)
                    }
                    if let deadline = details.deadline, details.status == "pending" {
                        TimelineView(.periodic(from: .now, by: 1)) { context in
                            if deadline > context.date {
                                Text("Batas pembayaran \(deadline, style: .timer)")
                                    .monospacedDigit()
                            } else {
                                Text("Batas pembayaran telah lewat. Periksa status pesanan.")
                            }
                        }
                    }
                }
                Section("Rincian pesanan") {
                    ForEach(details.items) { line in
                        let name = shop.products.first { $0.id == line.id }?.name ?? line.variant
                        LabeledContent {
                            VStack(alignment: .trailing) {
                                Text("\(line.quantity) × \(checkoutWeight(line.packGrams))")
                                if let price = line.unitPrice { Text(rupiah(price * line.quantity)) }
                            }
                            .monospacedDigit()
                        } label: {
                            Text(name)
                        }
                    }
                    CheckoutTotals(subtotal: details.subtotal, shipping: details.shippingFee, total: details.total)
                }
                Section("Pengiriman") {
                    Text(CheckoutDelivery(rawValue: details.deliveryMethod)?.title ?? details.deliveryMethod)
                    if let name = details.recipientName, !name.isEmpty { Text(name) }
                    if let address = details.address, !address.isEmpty { Text(address) }
                }
                if details.canPay || details.canCheckPayment {
                    Section("Pembayaran") {
                        if details.canPay {
                            Button("Bayar sekarang") { Task { await beginPayment() } }
                                .disabled(busy)
                        }
                        if details.canCheckPayment {
                            Button("Periksa status pembayaran") { Task { await refresh(checkPayment: true) } }
                                .disabled(busy)
                        }
                    }
                }
                Section {
                    Button("Pesan lagi") { repeatOrder(details) }
                    if let url = supportLink {
                        Link("Bantuan via WhatsApp", destination: url)
                    }
                }
            }
            if busy { ProgressView("Memuat pesanan …") }
            if let error {
                Section {
                    Text(error).foregroundStyle(.red)
                    Button("Muat ulang pesanan") { Task { await refresh() } }
                        .disabled(busy)
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .navigationTitle("Pesanan #\(receipt.id)")
        .refreshable { await refresh() }
        .task {
            guard !hasAppeared else { return }
            hasAppeared = true
            owner = shop.token
            details = initial
            if initial == nil || !autoPay { await refresh() }
            if autoPay { await beginPayment() }
            if checkOnArrival, details?.canCheckPayment == true { await refresh(checkPayment: true) }
        }
        .onChange(of: shop.token) {
            if receipt.accessToken == nil {
                details = nil
                browser = nil
                error = "Akun berubah. Buka kembali pesanan dari riwayat."
            }
        }
        .onChange(of: shop.tab) { browser = nil }
        .onChange(of: shop.receiptReturnID) {
            guard shop.receiptID == receipt.id else { return }
            if browser != nil {
                browser = nil
            } else {
                Task { await checkReturnedPayment() }
            }
        }
        .sheet(item: $browser, onDismiss: {
            Task { await checkReturnedPayment() }
        }) { CheckoutBrowser(url: $0.url) }
        .alert("Varian tidak tersedia", isPresented: Binding(
            get: { repeatNotice != nil },
            set: { if !$0 { repeatNotice = nil } }
        )) {
            Button("OK", role: .cancel) {}
        } message: {
            Text(repeatNotice ?? "")
        }
        .sensoryFeedback(.success, trigger: details?.status) { _, status in
            status == "paid"
        }
    }

    private var supportLink: URL? {
        guard let phone = shop.config?.whatsapp, !phone.isEmpty,
              phone.utf8.allSatisfy({ (48...57).contains($0) }) else { return nil }
        var url = URLComponents()
        url.scheme = "https"
        url.host = "wa.me"
        url.path = "/\(phone)"
        url.queryItems = [URLQueryItem(name: "text", value: "Halo Narita, saya perlu bantuan untuk pesanan #\(receipt.id).")]
        return url.url
    }

    private func repeatOrder(_ order: CheckoutOrder) {
        var missing = false
        var added = false
        for line in order.items {
            if shop.products.contains(where: { $0.id == line.id && $0.inStock }) {
                shop.cart[line.id] = min((shop.cart[line.id] ?? 0) + line.quantity, Int(UInt32.max))
                added = true
            } else {
                missing = true
            }
        }
        if missing {
            repeatNotice = added
                ? "Varian yang tersedia sudah ditambahkan ke keranjang."
                : "Semua varian pada pesanan ini sedang tidak tersedia."
        }
        if added {
            shop.checkoutNavigationID = UUID()
            if !missing { shop.tab = 1 }
        }
    }

    private func checkReturnedPayment() async {
        await refresh()
        if details?.canCheckPayment == true {
            await refresh(checkPayment: true)
        }
    }

    private func refresh(checkPayment: Bool = false) async {
        guard !busy, owner == shop.token || receipt.accessToken != nil else { return }
        busy = true
        error = nil
        defer { busy = false }
        let path = "/api/v1/orders/\(receipt.id)"
        do {
            if checkPayment, details?.canCheckPayment == true {
                let current: CheckoutOrder = try await shop.request(
                    path + "/check-payment", method: "POST", headers: receipt.headers
                )
                if owner == shop.token || receipt.accessToken != nil { details = current }
            } else {
                let current: CheckoutOrder = try await shop.request(path, headers: receipt.headers)
                if owner == shop.token || receipt.accessToken != nil { details = current }
            }
        } catch {
            guard !Task.isCancelled else { return }
            self.error = error.localizedDescription
        }
    }

    private func beginPayment() async {
        guard !busy, owner == shop.token || receipt.accessToken != nil else { return }
        busy = true
        error = nil
        defer { busy = false }
        do {
            let payment: CheckoutPayment = try await shop.request(
                "/api/v1/orders/\(receipt.id)/pay", method: "POST", headers: receipt.headers
            )
            guard !Task.isCancelled, owner == shop.token || receipt.accessToken != nil else { return }
            guard payment.url.scheme == "https", payment.url.host != nil,
                  payment.url.user == nil, payment.url.password == nil else {
                throw CheckoutError("Tautan pembayaran tidak valid.")
            }
            browser = CheckoutPaymentPage(url: payment.url)
        } catch {
            guard !Task.isCancelled else { return }
            self.error = error.localizedDescription
        }
    }
}
