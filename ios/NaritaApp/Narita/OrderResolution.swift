import SwiftUI

struct OrderResolution: Decodable {
    let id: Int
    let message: String
    let waitDate: String
    let canRefund: Bool

    enum CodingKeys: String, CodingKey {
        case id, message
        case waitDate = "wait_date"
        case canRefund = "can_refund"
    }

    enum Choice: String, Identifiable {
        case wait, refund
        var id: String { rawValue }
    }

    func body(for choice: Choice) -> [String: String] {
        ["choice": choice.rawValue, "date": choice == .wait ? waitDate : ""]
    }
}

struct OrderResolutionSection: View {
    @Environment(Shop.self) private var shop
    let receipt: CheckoutReceipt
    let owner: String?
    let refreshReceipt: () async -> Void
    @State private var progress: OrderResolution?
    @State private var pending: OrderResolution.Choice?
    @State private var busy = false
    @State private var failed = false

    var body: some View {
        Section("Penyelesaian") {
            if let progress {
                Text(progress.message)
                if !progress.waitDate.isEmpty {
                    Button("Tunggu hingga \(progress.waitDate) (WIB)") { pending = .wait }
                }
                if progress.canRefund {
                    Button("Minta pengembalian dana penuh") { pending = .refund }
                }
            }
            if failed {
                Text("Status belum dapat dipastikan. Periksa kembali sebelum memilih.")
            }
            if busy {
                ProgressView("Memuat…")
            } else {
                Button(progress == nil ? "Pilihan penyelesaian" : "Perbarui penyelesaian") {
                    Task { await update() }
                }
            }
        }
        .alert(item: $pending) { choice in
            let action = choice == .wait
                ? "Tunggu hingga \(progress?.waitDate ?? "") (WIB)"
                : "Minta pengembalian dana penuh"
            return Alert(
                title: Text("\(action) untuk pesanan #\(receipt.id)?"),
                message: Text("Pilihan yang dikirim tidak dapat diubah di aplikasi."),
                primaryButton: .default(Text("Konfirmasi")) {
                    guard let body = progress?.body(for: choice) else { return }
                    Task { await update(body) }
                },
                secondaryButton: .cancel(Text("Batal"))
            )
        }
    }

    private func update(_ body: [String: String]? = nil) async {
        guard !busy, owner == shop.token else { return }
        busy = true
        failed = false
        progress = nil
        defer { busy = false }
        do {
            let result: OrderResolution = try await shop.request(
                "/api/v1/orders/\(receipt.id)/resolution", method: body == nil ? "GET" : "POST",
                body: body, headers: receipt.headers
            )
            guard owner == shop.token, result.id == receipt.id else { throw URLError(.badServerResponse) }
            progress = result
            if !result.canRefund { await refreshReceipt() }
        } catch {
            failed = true
        }
    }
}
