import SwiftUI

private struct CheckoutReview: Hashable {
    let quote: CheckoutQuote
    let lines: [CheckoutLine]
    let delivery: String
    let recipient: String
    let address: String
    let owner: String?
    let guestToken: String?
}

struct CheckoutDeliveryView: View {
    @Environment(Shop.self) private var shop
    @State private var name = ""
    @State private var whatsapp = ""
    @State private var delivery = CheckoutDelivery.pickup
    @State private var selectedDelivery = false
    @State private var addresses: [CheckoutDelivery: String] = [:]
    @State private var search = ""
    @State private var destination: CheckoutDestination?
    @State private var destinations: [CheckoutDestination] = []
    @State private var searchError: String?
    @State private var searching = false
    @State private var guestToken: String?
    @State private var review: CheckoutReview?
    @State private var error: String?
    @State private var loading = false

    private var lines: [CheckoutLine] { CheckoutLine.cart(shop.cart) }
    private var weight: Int { lines.reduce(0) { $0 + $1.weight } }
    private var options: [CheckoutDelivery] {
        guard shop.config?.dokuReady == true else { return [.pickup] }
        var methods: [CheckoutDelivery] = [.pickup]
        if (500...50_000).contains(weight) { methods.append(.kantorPos) }
        if weight > 0, weight.isMultiple(of: 20_000) {
            methods.append(contentsOf: [.batam, .karimun, .tanjungBatu])
        }
        return methods
    }

    var body: some View {
        Form {
            Section("Kontak") {
                TextField("Nama penerima", text: $name)
                    .textContentType(.name)
                TextField("Nomor WhatsApp", text: $whatsapp)
                    .textContentType(.telephoneNumber)
                    .keyboardType(.phonePad)
            }
            Section("Cara pengiriman") {
                Picker("Pengiriman", selection: Binding(
                    get: { delivery },
                    set: {
                        delivery = $0
                        selectedDelivery = true
                    }
                )) {
                    ForEach(options) { Text($0.title).tag($0) }
                }
                if delivery == .pickup {
                    Text("Gratis ongkir")
                        .foregroundStyle(.secondary)
                }
                if delivery == .kantorPos {
                    postalSearch
                    if !weight.isMultiple(of: 1000) {
                        Text("Kantor Pos membulatkan berat ke kilogram berikutnya untuk menghitung ongkir.")
                            .font(.footnote)
                            .foregroundStyle(.secondary)
                    }
                }
                if let label = delivery.addressLabel {
                    TextField(label, text: Binding(
                        get: { addresses[delivery, default: ""] },
                        set: { addresses[delivery] = $0 }
                    ), axis: .vertical)
                    .textContentType(.streetAddressLine1)
                }
            }
            Section {
                LabeledContent("Berat pesanan", value: checkoutWeight(weight))
                    .monospacedDigit()
                Button("Tinjau Pesanan") { Task { await loadQuote() } }
                    .disabled(lines.isEmpty || loading)
                if loading { ProgressView("Menghitung total …") }
                if let error {
                    Label(error, systemImage: "exclamationmark.circle")
                        .foregroundStyle(.red)
                }
            }
        }
        .disabled(loading)
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .navigationTitle("Pengiriman")
        .navigationDestination(item: $review) { CheckoutReviewView(review: $0) }
        .task(id: search) { await loadPostalDestinations() }
        .task(id: shop.token) { await prefillContact() }
        .onChange(of: options, initial: true) {
            if !options.contains(delivery) {
                delivery = .pickup
            } else if options.contains(.kantorPos), !selectedDelivery {
                delivery = .kantorPos
            }
        }
        .sensoryFeedback(.selection, trigger: delivery)
        .sensoryFeedback(.error, trigger: error) { _, value in value != nil }
    }

    @ViewBuilder private var postalSearch: some View {
        if let destination {
            VStack(alignment: .leading, spacing: 4) {
                Text(destination.label)
                    .font(.headline)
                Text("\(destination.province) • \(destination.postalCode)")
                    .foregroundStyle(.secondary)
                Button("Ganti daerah") {
                    self.destination = nil
                    search = ""
                }
                .frame(minHeight: 44)
            }
        } else {
            TextField("Cari daerah atau kode pos", text: $search)
                .autocorrectionDisabled()
            if searching {
                ProgressView("Mencari daerah …")
            } else if let searchError {
                Text(searchError)
                    .foregroundStyle(.secondary)
            } else {
                ForEach(destinations) { result in
                    Button {
                        destination = result
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(result.label)
                            Text("\(result.province) • \(result.postalCode)")
                                .foregroundStyle(.secondary)
                            if result.provinceCode.isEmpty {
                                Text("Kode pos ini belum dapat digunakan.")
                                    .foregroundStyle(.secondary)
                            }
                        }
                        .frame(minHeight: 44, alignment: .leading)
                    }
                    .disabled(result.provinceCode.isEmpty)
                }
            }
        }
    }

    private func prefillContact() async {
        guard let token = shop.token else { return }
        guard let contact: CheckoutContact = try? await shop.request("/api/v1/account"),
              !Task.isCancelled, shop.token == token else { return }
        if name.isEmpty { name = contact.customerName }
        if whatsapp.isEmpty { whatsapp = contact.whatsapp }
    }

    private func loadPostalDestinations() async {
        let query = search.trimmingCharacters(in: .whitespacesAndNewlines)
        searchError = nil
        destinations = []
        guard query.count >= 3, destination == nil else {
            searching = false
            return
        }
        searching = true
        do {
            try await Task.sleep(for: .milliseconds(200))
            var path = URLComponents()
            path.path = "/pesan/kode-pos"
            path.queryItems = [URLQueryItem(name: "q", value: query)]
            guard let url = path.string else { return }
            let results: [CheckoutDestination] = try await shop.request(url)
            guard !Task.isCancelled, query == search.trimmingCharacters(in: .whitespacesAndNewlines) else { return }
            destinations = results
            if results.isEmpty { searchError = "Daerah tidak ditemukan. Coba nama atau kode pos lainnya." }
        } catch is CancellationError {
            return
        } catch {
            guard !Task.isCancelled else { return }
            searchError = "Pencarian belum berhasil. Coba lagi."
        }
        searching = false
    }

    private func loadQuote() async {
        guard !loading else { return }
        let currentName = name.trimmingCharacters(in: .whitespacesAndNewlines)
        let currentPhone = whatsapp.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !currentName.isEmpty, !currentPhone.isEmpty else {
            error = "Isi nama penerima dan nomor WhatsApp."
            return
        }
        if delivery == .kantorPos, destination == nil {
            error = "Pilih daerah tujuan dari hasil pencarian kode pos."
            return
        }
        let address = addresses[delivery, default: ""].trimmingCharacters(in: .whitespacesAndNewlines)
        if let label = delivery.addressLabel, address.isEmpty {
            error = "Isi \(label.lowercased())."
            return
        }
        let owner = shop.token
        let items = lines
        let method = delivery
        let chosenDestination = method == .kantorPos ? destination : nil
        let request: [String: Any] = [
            "items": items.map(\.requestBody),
            "delivery_method": method.rawValue,
            "recipient_name": currentName,
            "whatsapp": currentPhone,
            "province": chosenDestination?.provinceCode ?? "",
            "city": chosenDestination?.city ?? "",
            "postal_code": chosenDestination?.postalCode ?? "",
            "address": address
        ]
        loading = true
        error = nil
        defer { loading = false }
        do {
            let headers = owner == nil ? guestToken.map { ["X-Guest-Token": $0] } ?? [:] : [:]
            let quote: CheckoutQuote = try await shop.request(
                "/api/v1/checkout/quotes", method: "POST", body: request, headers: headers
            )
            guard shop.token == owner else { return }
            if let token = quote.guestToken { guestToken = token }
            let description = [address, chosenDestination?.label ?? "", chosenDestination?.postalCode ?? ""]
                .filter { !$0.isEmpty }.joined(separator: ", ")
            review = CheckoutReview(
                quote: quote, lines: items, delivery: method.title, recipient: currentName,
                address: description, owner: owner, guestToken: owner == nil ? guestToken : nil
            )
        } catch {
            self.error = error.localizedDescription
        }
    }
}

private struct CheckoutReviewView: View {
    @Environment(Shop.self) private var shop
    let review: CheckoutReview
    @State private var order: CheckoutOrder?
    @State private var pendingMethod: CheckoutPaymentMethod?
    @State private var error: String?
    @State private var saving = false
    @State private var autoPay = false
    @State private var receiptNotice: String?

    var body: some View {
        if let order {
            CheckoutReceiptView(
                receipt: CheckoutReceipt(id: order.id, accessToken: order.accessToken),
                initial: order, autoPay: autoPay, notice: receiptNotice
            )
        } else {
            Form {
                Section("Penerima & pengiriman") {
                    Text(review.recipient)
                    Text(review.delivery)
                    if !review.address.isEmpty { Text(review.address) }
                }
                Section("Rincian pesanan") {
                    ForEach(review.lines) { item in
                        LabeledContent(
                            shop.products.first { $0.id == item.id }?.name ?? item.variant,
                            value: "\(item.quantity) × \(checkoutWeight(item.packGrams))"
                        )
                    }
                    CheckoutTotals(subtotal: review.quote.subtotal, shipping: review.quote.shippingFee, total: review.quote.total)
                }
                Section("Pembayaran") {
                    ForEach(review.quote.paymentMethods.compactMap(CheckoutPaymentMethod.init(rawValue:))) { method in
                        Button(method == .atStore ? "Buat pesanan • \(method.label)" : method.label) {
                            Task { await reserve(method) }
                        }
                        .disabled(saving || (pendingMethod != nil && pendingMethod != method))
                    }
                    if saving { ProgressView("Membuat pesanan …") }
                    if let error {
                        Label(error, systemImage: "exclamationmark.circle")
                            .foregroundStyle(.red)
                    }
                }
            }
            .scrollContentBackground(.hidden)
            .background(Brand.cream)
            .navigationTitle("Tinjau Pesanan")
            .navigationBarBackButtonHidden(saving)
            .sensoryFeedback(.error, trigger: error) { _, value in value != nil }
        }
    }

    private func reserve(_ method: CheckoutPaymentMethod) async {
        guard !saving, pendingMethod == nil || pendingMethod == method else { return }
        guard review.owner == shop.token else {
            error = "Akun berubah. Kembali dan tinjau ulang pesanan."
            return
        }
        saving = true
        error = nil
        pendingMethod = method
        defer { saving = false }
        var headers = ["Idempotency-Key": review.quote.key]
        if let token = review.guestToken { headers["X-Guest-Token"] = token }
        do {
            let newOrder: CheckoutOrder = try await shop.request(
                "/api/v1/checkout/quotes/\(review.quote.key)/reserve",
                method: "POST", body: ["payment_method": method.rawValue], headers: headers
            )
            guard review.owner == shop.token else { return }
            for item in review.lines {
                let remaining = (shop.cart[item.id] ?? 0) - item.quantity
                shop.cart[item.id] = remaining > 0 ? remaining : nil
            }
            if let token = newOrder.accessToken {
                do {
                    try KeychainStore.save(token, account: "guest-order-\(newOrder.id)")
                    try KeychainStore.save(String(newOrder.id), account: "last-guest-order")
                } catch {
                    receiptNotice = "Simpan nomor pesanan ini. Struk tidak dapat disimpan di perangkat."
                }
            }
            shop.receiptToken = newOrder.accessToken
            shop.receiptID = newOrder.id
            autoPay = method == .doku && newOrder.paymentMethod == CheckoutPaymentMethod.doku.rawValue && newOrder.canPay
            order = newOrder
        } catch let issue as APIError {
            if (400..<500).contains(issue.status), issue.status != 408, issue.status != 429 {
                pendingMethod = nil
            }
            error = issue.localizedDescription
        } catch {
            self.error = "Pesanan belum dapat dikonfirmasi. Coba lagi dengan cara pembayaran yang sama."
        }
    }
}

struct CheckoutTotals: View {
    let subtotal, shipping, total: Int

    var body: some View {
        Group {
            LabeledContent("Subtotal", value: rupiah(subtotal))
            LabeledContent("Ongkir", value: shipping == 0 ? "Gratis" : rupiah(shipping))
            LabeledContent("Total", value: rupiah(total))
                .font(.headline)
        }
        .monospacedDigit()
    }
}
