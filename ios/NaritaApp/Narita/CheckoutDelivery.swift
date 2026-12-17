import SwiftUI

private struct CheckoutReview: Hashable {
    let quote: CheckoutQuote
    let lines: [CheckoutLine]
    let delivery: CheckoutDelivery
    let recipient: String
    let address: String
    let owner: String?
    let guestToken: String?
}

struct CheckoutDeliveryView: View {
    @Environment(Shop.self) private var shop
    @FocusState private var fieldFocused: Bool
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
            CheckoutProgress(step: 2)
            Section("Kontak penerima") {
                TextField("Nama penerima", text: $name)
                    .textContentType(.name)
                    .focused($fieldFocused)
                TextField("Nomor WhatsApp", text: $whatsapp)
                    .textContentType(.telephoneNumber)
                    .keyboardType(.phonePad)
                    .focused($fieldFocused)
            }

            Section("Cara pengiriman") {
                ForEach(options) { option in
                    Button {
                        delivery = option
                        selectedDelivery = true
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: option.systemImage)
                                .font(.title3)
                                .foregroundStyle(delivery == option ? Brand.red : Brand.muted)
                                .frame(width: 28)
                            VStack(alignment: .leading, spacing: 2) {
                                Text(option.title)
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundStyle(Brand.ink)
                                Text(option.subtitle)
                                    .font(.caption)
                                    .foregroundStyle(Brand.muted)
                            }
                            Spacer()
                            Image(systemName: delivery == option ? "checkmark.circle.fill" : "circle")
                                .font(.title3)
                                .foregroundStyle(delivery == option ? Brand.red : Brand.line)
                        }
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityAddTraits(delivery == option ? [.isSelected] : [])
                }

                if delivery == .kantorPos {
                    postalSearch
                    if !weight.isMultiple(of: 1000) {
                        Text("Kantor Pos membulatkan berat ke kilogram berikutnya untuk menghitung ongkir.")
                            .font(.footnote)
                            .foregroundStyle(Brand.muted)
                    }
                }
                if let label = delivery.addressLabel {
                    TextField(label, text: Binding(
                        get: { addresses[delivery, default: ""] },
                        set: { addresses[delivery] = $0 }
                    ), axis: .vertical)
                    .textContentType(delivery == .karimun ? nil : .fullStreetAddress)
                    .accessibilityIdentifier("checkout-delivery-address")
                    .focused($fieldFocused)
                }
            }

            if let error {
                Section {
                    Label(error, systemImage: "exclamationmark.circle")
                        .foregroundStyle(Brand.red)
                }
            }
        }
        .disabled(loading)
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .safeAreaInset(edge: .bottom, spacing: 0) {
            VStack(spacing: 8) {
                LabeledContent("Berat pesanan", value: checkoutWeight(weight))
                    .font(.subheadline.weight(.semibold))
                    .monospacedDigit()
                Button {
                    fieldFocused = false
                    Task { await loadQuote() }
                } label: {
                    if loading {
                        ProgressView("Menghitung total…")
                            .frame(maxWidth: .infinity, minHeight: 30)
                    } else {
                        Text("Tinjau Pesanan")
                            .font(.headline)
                            .frame(maxWidth: .infinity, minHeight: 30)
                    }
                }
                .buttonStyle(.glassProminent)
                .controlSize(.large)
                .disabled(lines.isEmpty || loading)
            }
            .padding(.horizontal, 18)
            .padding(.vertical, 12)
            .background(.ultraThinMaterial)
            .overlay(alignment: .top) { Divider() }
        }
        .navigationTitle("Pengiriman")
        .naritaKeyboardDone(focused: $fieldFocused)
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
            VStack(alignment: .leading, spacing: 6) {
                Text(destination.label)
                    .font(.headline)
                Text("\(destination.province) • \(destination.postalCode)")
                    .font(.subheadline)
                    .foregroundStyle(Brand.muted)
                Button("Ganti daerah") {
                    self.destination = nil
                    search = ""
                }
                .font(.subheadline.weight(.semibold))
                .frame(minHeight: 44)
            }
        } else {
            HStack {
                Image(systemName: "magnifyingglass")
                    .foregroundStyle(Brand.muted)
                TextField("Cari daerah atau kode pos", text: $search)
                    .textContentType(.postalCode)
                    .autocorrectionDisabled()
                    .focused($fieldFocused)
                if !search.isEmpty {
                    Button {
                        search = ""
                    } label: {
                        Image(systemName: "xmark.circle.fill")
                            .foregroundStyle(Brand.muted)
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel("Bersihkan pencarian kode pos")
                }
            }
            if searching {
                ProgressView("Mencari daerah…")
            } else if let searchError {
                Text(searchError)
                    .foregroundStyle(Brand.muted)
            } else {
                ForEach(destinations) { result in
                    Button {
                        destination = result
                        fieldFocused = false
                    } label: {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(result.label)
                                .foregroundStyle(result.provinceCode.isEmpty ? Brand.muted : Brand.ink)
                            Text("\(result.province) • \(result.postalCode)")
                                .font(.caption)
                                .foregroundStyle(Brand.muted)
                            if result.provinceCode.isEmpty {
                                Text("Kode pos ini belum dapat digunakan.")
                                    .font(.caption)
                                    .foregroundStyle(Brand.red)
                            }
                        }
                        .frame(maxWidth: .infinity, minHeight: 44, alignment: .leading)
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
                "/api/v1/checkout/quotes?include=items", method: "POST", body: request, headers: headers
            )
            guard shop.token == owner else { return }
            guard quote.matches(items, delivery: method) else {
                error = "Rincian harga tidak sesuai. Periksa keranjang dan coba lagi."
                return
            }
            if let token = quote.guestToken { guestToken = token }
            let description = [address, chosenDestination?.label ?? "", chosenDestination?.postalCode ?? ""]
                .filter { !$0.isEmpty }.joined(separator: ", ")
            review = CheckoutReview(
                quote: quote, lines: items, delivery: method, recipient: currentName,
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

    // An uncertain reservation must still be retried with its original key.
    private var cartChanged: Bool {
        pendingMethod == nil && CheckoutLine.cart(shop.cart) != review.lines
    }

    var body: some View {
        if let order {
            CheckoutReceiptView(
                receipt: CheckoutReceipt(id: order.id, accessToken: order.accessToken),
                initial: order, autoPay: autoPay, notice: receiptNotice
            )
        } else {
            Form {
                CheckoutProgress(step: 3)
                Section("Penerima & pengiriman") {
                    LabeledContent("Penerima", value: review.recipient)
                    LabeledContent("Pengiriman", value: review.delivery.title)
                    if !review.address.isEmpty {
                        Text(review.address)
                            .foregroundStyle(Brand.muted)
                    }
                }
                Section("Rincian pesanan") {
                    ForEach(review.quote.items ?? review.lines) { item in
                        LabeledContent {
                            VStack(alignment: .trailing) {
                                Text("\(item.quantity) × \(checkoutWeight(item.packGrams))")
                                if let price = item.unitPrice {
                                    Text(rupiah(price * item.quantity))
                                }
                            }
                            .monospacedDigit()
                        } label: {
                            OrderProductLabel(product: shop.products.first { $0.id == item.id }, fallback: item.variant)
                        }
                    }
                    let grams = review.lines.reduce(0) { $0 + $1.weight }
                    LabeledContent("Berat pesanan", value: checkoutWeight(grams))
                    if review.delivery == .kantorPos && !grams.isMultiple(of: 1000) {
                        LabeledContent("Berat tagih Kantor Pos", value: "\((grams + 999) / 1000) kg")
                            .accessibilityIdentifier("postal-billable-weight")
                    }
                    CheckoutTotals(subtotal: review.quote.subtotal, shipping: review.quote.shippingFee, total: review.quote.total)
                }
                Section("Pembayaran") {
                    if cartChanged {
                        Label("Keranjang berubah. Kembali ke Pengiriman untuk menghitung ulang total.", systemImage: "exclamationmark.circle")
                            .foregroundStyle(Brand.red)
                    }
                    ForEach(review.quote.paymentMethods.compactMap(CheckoutPaymentMethod.init(rawValue:))) { method in
                        Button {
                            Task { await reserve(method) }
                        } label: {
                            Text(method == .atStore ? "Buat pesanan • \(method.label)" : method.label)
                                .font(.headline)
                                .frame(maxWidth: .infinity, minHeight: 30)
                        }
                        .buttonStyle(.glassProminent)
                        .controlSize(.large)
                        .disabled(cartChanged || saving || (pendingMethod != nil && pendingMethod != method))
                    }
                    if saving { ProgressView("Membuat pesanan…") }
                    if let error {
                        Label(error, systemImage: "exclamationmark.circle")
                            .foregroundStyle(Brand.red)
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
        guard !cartChanged, !saving, pendingMethod == nil || pendingMethod == method else { return }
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
                .accessibilityIdentifier("checkout-review-total")
                .font(.headline)
                .foregroundStyle(Brand.ink)
        }
        .monospacedDigit()
    }
}
