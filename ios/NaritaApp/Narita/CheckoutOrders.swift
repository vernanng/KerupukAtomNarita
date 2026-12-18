import SafariServices
import SwiftUI
import UIKit

private struct CheckoutOrderFilter: Equatable {
    let owner: String?
    let unpaid: Bool
}

struct OrdersView: View {
    @Environment(\.dismiss) private var dismiss
    @Environment(\.dynamicTypeSize) private var type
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
                if let receipt = lastGuestReceipt {
                    Section("Pesanan tamu terakhir") {
                        NavigationLink {
                            CheckoutReceiptView(receipt: receipt)
                        } label: {
                            HStack(spacing: 12) {
                                Image(systemName: "receipt")
                                    .font(.title3)
                                    .foregroundStyle(Brand.red)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text("Buka pesanan #\(receipt.id)")
                                        .font(.headline)
                                        .monospacedDigit()
                                    Text("Disimpan di perangkat ini")
                                        .font(.caption)
                                        .foregroundStyle(Brand.muted)
                                }
                            }
                            .padding(.vertical, 4)
                        }
                    }
                }
                Section {
                    ContentUnavailableView {
                        Label {
                            Text("Riwayat pesanan")
                        } icon: {
                            MoroSeal(symbol: "receipt.fill")
                        }
                    } description: {
                        Text("Masuk ke akun Anda untuk melihat semua pesanan dan status pembayaran.")
                    } actions: {
                        Button("Masuk") { shop.tab = 3 }
                            .buttonStyle(.glassProminent)
                            .controlSize(.large)
                    }
                    .listRowBackground(Color.clear)
                }
            } else {
                Picker("Tampilkan", selection: $unpaid) {
                    Text("Semua").tag(false)
                    Text("Belum dibayar").tag(true)
                }
                .pickerStyle(.segmented)
                .listRowBackground(Color.clear)
                .listRowInsets(EdgeInsets(top: 4, leading: 0, bottom: 4, trailing: 0))

                if pageScope != scope || (activeLoad != nil && orders.isEmpty) {
                    ProgressView("Memuat pesanan…")
                        .frame(maxWidth: .infinity, alignment: .center)
                } else if orders.isEmpty, error == nil {
                    ContentUnavailableView {
                        Label(
                            unpaid ? "Tidak ada tagihan menunggu" : "Belum ada pesanan",
                            systemImage: "bag"
                        )
                    } description: {
                        Text(unpaid
                             ? "Semua pesanan Anda telah dibayar atau selesai."
                             : "Pesanan yang Anda buat akan tampil di sini.")
                    } actions: {
                        if !unpaid {
                            Button(shop.tab == 1 ? "Kembali ke pesanan" : "Mulai Pesan") {
                                if shop.tab == 1 { dismiss() } else { shop.tab = 1 }
                            }
                                .buttonStyle(.borderedProminent)
                        }
                    }
                    .listRowBackground(Color.clear)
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
                        .frame(maxWidth: .infinity)
                        .disabled(activeLoad != nil)
                    }
                    if let error {
                        Section {
                            Label(error, systemImage: "exclamationmark.circle")
                                .foregroundStyle(Brand.red)
                            Button("Coba lagi") { Task { await load() } }
                        }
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
        VStack(alignment: .leading, spacing: 8) {
            let layout = type.isAccessibilitySize
                ? AnyLayout(VStackLayout(alignment: .leading))
                : AnyLayout(HStackLayout())
            layout {
                Text("Pesanan #\(order.id)")
                    .font(.headline.monospacedDigit())
                if !type.isAccessibilitySize { Spacer() }
                NaritaStatusBadge(
                    statusCode: order.effectiveStatusCode,
                    label: order.fulfillmentLabel ?? order.statusLabel
                )
            }
            if !order.canRepeatOrder {
                Text("Stok belum cukup. Buka pesanan untuk melihat langkah berikutnya.")
                    .font(.subheadline)
            }
            if let created = order.formattedCreatedAt {
                Text(created)
                    .font(.caption)
                    .foregroundStyle(Brand.muted)
            }
            Text(order.items.map { item in
                let name = shop.products.first { $0.id == item.id }?.name ?? item.variant
                return "\(name) \(checkoutWeight(item.weight))"
            }.joined(separator: ", "))
            .font(.subheadline)
            .foregroundStyle(Brand.muted)
            .lineLimit(2)

            Text(rupiah(order.total))
                .font(.subheadline.weight(.bold))
                .monospacedDigit()
                .foregroundStyle(Brand.ink)
        }
        .padding(.vertical, 6)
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
    @AppStorage private var paymentNeedsCheck: Bool
    @State private var error: String?
    @State private var busy = false
    @State private var hasAppeared = false
    @State private var owner: String?
    @State private var repeatTask: Task<Void, Never>?
    @State private var repeatNotice: String?
    @State private var copiedOrderID = false

    init(
        receipt: CheckoutReceipt, initial: CheckoutOrder? = nil, autoPay: Bool = false,
        checkOnArrival: Bool = false, notice: String? = nil
    ) {
        self.receipt = receipt
        _paymentNeedsCheck = AppStorage(wrappedValue: false, receipt.paymentCheckKey)
        self.initial = initial
        self.autoPay = autoPay
        self.checkOnArrival = checkOnArrival
        self.notice = notice
    }

    var body: some View {
        List {
            if let notice {
                Label(notice, systemImage: "exclamationmark.circle")
                    .foregroundStyle(Brand.muted)
            }
            if let details, owner == shop.token || receipt.accessToken != nil {
                Section {
                    HStack(alignment: .center) {
                        NaritaStatusBadge(
                            statusCode: details.effectiveStatusCode,
                            label: details.fulfillmentLabel ?? details.statusLabel
                        )
                        Spacer()
                        Button {
                            UIPasteboard.general.string = "#\(receipt.id)"
                            copiedOrderID = true
                        } label: {
                            Label(copiedOrderID ? "Disalin" : "#\(receipt.id)", systemImage: copiedOrderID ? "checkmark" : "doc.on.doc")
                                .font(.caption.weight(.semibold))
                                .monospacedDigit()
                        }
                        .buttonStyle(.bordered)
                    }
                    if details.fulfillmentLabel != nil {
                        Text(details.statusLabel)
                            .font(.subheadline)
                            .foregroundStyle(Brand.muted)
                    }
                    if let message = details.paymentNotice {
                        Text(message)
                            .font(.body)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    if let created = details.formattedCreatedAt {
                        LabeledContent("Dibuat", value: created)
                            .font(.subheadline)
                    }
                    if let deadline = details.deadline, details.status == "pending" {
                        TimelineView(.periodic(from: .now, by: 1)) { context in
                            if deadline > context.date {
                                Label {
                                    Text("Batas pembayaran \(deadline, style: .timer)")
                                        .monospacedDigit()
                                } icon: {
                                    Image(systemName: "timer")
                                }
                                .font(.subheadline.weight(.semibold))
                                .foregroundStyle(Brand.amber)
                            } else {
                                Text("Batas pembayaran telah lewat. Periksa status pesanan.")
                                    .font(.subheadline)
                                    .foregroundStyle(Brand.red)
                            }
                        }
                    }
                }
                .listRowBackground(Brand.goldSoft)
                Section("Rincian pesanan") {
                    ForEach(details.items) { line in
                        let product = shop.products.first { $0.id == line.id }
                        LabeledContent {
                            VStack(alignment: .trailing, spacing: 2) {
                                Text("\(line.quantity) × \(checkoutWeight(line.packGrams))")
                                if let price = line.unitPrice {
                                    Text(rupiah(price * line.quantity))
                                        .font(.caption)
                                        .foregroundStyle(Brand.muted)
                                }
                            }
                            .monospacedDigit()
                        } label: {
                            OrderProductLabel(product: product, fallback: line.variant)
                        }
                    }
                    CheckoutTotals(subtotal: details.subtotal, shipping: details.shippingFee, total: details.total)
                }
                Section("Pengiriman") {
                    LabeledContent(
                        "Metode",
                        value: CheckoutDelivery(rawValue: details.deliveryMethod)?.title ?? details.deliveryMethod
                    )
                    if let name = details.recipientName, !name.isEmpty {
                        LabeledContent("Penerima", value: name)
                    }
                    if let address = details.address, !address.isEmpty {
                        Text(address)
                            .foregroundStyle(Brand.muted)
                    }
                }
                if details.status == "pending" || details.canCheckPayment {
                    Section("Pembayaran") {
                        if details.canPay && !paymentNeedsCheck {
                            TimelineView(.periodic(from: .now, by: 1)) { context in
                                if details.canPay(at: context.date) {
                                    Button {
                                        Task { await beginPayment() }
                                    } label: {
                                        Text("Bayar sekarang")
                                            .font(.headline)
                                            .frame(maxWidth: .infinity, minHeight: 30)
                                    }
                                    .buttonStyle(.borderedProminent)
                                    .controlSize(.large)
                                    .disabled(busy)
                                } else if details.deadline == nil {
                                    Text("Batas pembayaran belum tersedia. Periksa status pesanan.")
                                }
                            }
                        }
                        Button("Periksa status pembayaran") { Task { await checkReturnedPayment() } }
                            .disabled(busy)
                    }
                }
                Section {
                    if details.canRepeatOrder {
                        Button {
                            repeatTask?.cancel()
                            repeatTask = Task { await repeatOrder(details) }
                        } label: {
                            Label("Pesan lagi", systemImage: "arrow.clockwise")
                        }
                        .disabled(busy)
                    } else {
                        Button("Periksa status") { Task { await refresh() } }
                            .disabled(busy)
                    }
                    if let url = supportLink {
                        Link(destination: url) {
                            Label("Bantuan via WhatsApp", systemImage: "message.fill")
                                .foregroundStyle(Brand.whatsapp)
                        }
                    }
                }
            }
            if busy { ProgressView("Memuat pesanan…") }
            if let error {
                Section {
                    Label(error, systemImage: "exclamationmark.circle")
                        .foregroundStyle(Brand.red)
                    Button("Muat ulang pesanan") { Task { await refresh(checkPayment: paymentNeedsCheck) } }
                        .disabled(busy)
                }
            }
        }
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .navigationTitle("Pesanan #\(receipt.id)")
        .refreshable { await refresh(checkPayment: paymentNeedsCheck) }
        .task {
            guard !hasAppeared else { return }
            hasAppeared = true
            owner = shop.token
            details = initial
            if paymentNeedsCheck {
                await checkReturnedPayment()
                return
            }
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
        .onDisappear { repeatTask?.cancel() }
        .onChange(of: shop.tab) {
            repeatTask?.cancel()
            browser = nil
        }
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
        .alert("Pesan lagi", isPresented: Binding(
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
        .sensoryFeedback(.selection, trigger: copiedOrderID)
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

    private func repeatOrder(_ order: CheckoutOrder) async {
        guard !Task.isCancelled, !busy, order.canRepeatOrder, owner == shop.token || receipt.accessToken != nil else { return }
        busy = true
        defer { busy = false }
        let session = shop.token
        let tab = shop.tab
        do {
            try await shop.verifyCheckoutBuyer()
            guard !Task.isCancelled, session == shop.token, shop.tab == tab else { return }
            let current = shop.cart
            let preview: RepeatPreview = try await shop.request(
                "/api/v1/cart/repeat", method: "POST",
                body: ["current": CheckoutLine.cart(current).map(\.requestBody), "add": order.items.map(\.requestBody)]
            )
            guard !Task.isCancelled, session == shop.token, shop.tab == tab else { return }
            guard shop.cart == current else {
                repeatNotice = "Keranjang berubah. Coba lagi untuk menambahkan pesanan."
                return
            }
            let updated = try preview.adding(order.items, to: current)
            guard updated != current else {
                repeatNotice = "Stok tidak cukup. Keranjang tidak diubah."
                return
            }
            let partial = order.items.contains { !preview.allowed.contains($0.variant) }
            shop.applyRepeat(updated, partial: partial)
        } catch {
            guard !Task.isCancelled else { return }
            repeatNotice = "Stok belum dapat diperiksa. Coba lagi."
        }
    }

    private func checkReturnedPayment() async {
        if paymentNeedsCheck {
            await refresh(checkPayment: true)
        } else {
            await refresh()
            if details?.canCheckPayment == true { await refresh(checkPayment: true) }
        }
    }

    private func refresh(checkPayment: Bool = false) async {
        guard !busy, owner == shop.token || receipt.accessToken != nil else { return }
        busy = true
        error = nil
        defer { busy = false }
        let path = "/api/v1/orders/\(receipt.id)"
        do {
            let current: CheckoutOrder
            var checked = false
            if checkPayment {
                do {
                    current = try await shop.request(path + "/check-payment", method: "POST", headers: receipt.headers)
                    checked = true
                } catch let issue as APIError where issue.status == 503 {
                    guard !Task.isCancelled, owner == shop.token || receipt.accessToken != nil else { return }
                    current = try await shop.request(path, headers: receipt.headers)
                }
            } else {
                current = try await shop.request(path, headers: receipt.headers)
            }
            guard !Task.isCancelled, owner == shop.token || receipt.accessToken != nil else { return }
            guard current.id == receipt.id else { throw URLError(.badServerResponse) }
            details = current
            if paymentNeedsCheck {
                paymentNeedsCheck = receipt.shouldKeepPaymentCheck(current, inquirySucceeded: checked)
                if paymentNeedsCheck {
                    error = "Pembayaran belum dapat diperiksa. Coba periksa status lagi nanti."
                }
            }
        } catch {
            guard !Task.isCancelled else { return }
            self.error = error.localizedDescription
        }
    }

    private func beginPayment() async {
        guard !busy, owner == shop.token || receipt.accessToken != nil else { return }
        guard !paymentNeedsCheck, details?.canPay(at: .now) == true else {
            await checkReturnedPayment()
            return
        }
        busy = true
        error = nil
        defer { busy = false }
        do {
            paymentNeedsCheck = true
            let payment: CheckoutPayment = try await shop.request(
                "/api/v1/orders/\(receipt.id)/pay", method: "POST", headers: receipt.headers
            )
            guard !Task.isCancelled, owner == shop.token || receipt.accessToken != nil else { return }
            let now = Date.now
            guard details?.canPay(at: now) == true, payment.valid(at: now) else {
                throw CheckoutError("Tautan pembayaran tidak valid atau sudah kedaluwarsa.")
            }
            browser = CheckoutPaymentPage(url: payment.url)
        } catch {
            guard !Task.isCancelled, owner == shop.token || receipt.accessToken != nil else { return }
            // The server may already have an attempt. Never retry /pay automatically.
            busy = false
            await checkReturnedPayment()
            if self.error == nil, details?.status == "pending" {
                self.error = "Halaman pembayaran tidak dibuka. Periksa status pesanan sebelum mencoba lagi."
            }
        }
    }
}
