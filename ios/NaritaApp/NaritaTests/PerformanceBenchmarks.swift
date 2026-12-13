import XCTest
@testable import Narita

@MainActor
final class PerformanceBenchmarks: XCTestCase {
    private static let sampleCatalogData = Data(#"""
    [
      {"cart_key":"bulat","color":"Keemasan","description":"Kerupuk Atom Narita varian Bulat dari Pulau Moro.","image":"/static/varian-bulat.webp?v=4","in_stock":true,"name":"Bulat","pack_grams":1000,"pack_label":"1 kg","price_per_kg":120000,"price_per_pack":120000,"shape":"Bulat","slug":"bulat"},
      {"cart_key":"bulat-500g","color":"Keemasan","description":"Kerupuk Atom Narita varian Bulat dari Pulau Moro.","image":"/static/varian-bulat.webp?v=4","in_stock":true,"name":"Bulat","pack_grams":500,"pack_label":"500 g","price_per_kg":120000,"price_per_pack":60000,"shape":"Bulat","slug":"bulat"},
      {"cart_key":"warna-warni-bulat","color":"Krem, merah muda, hijau, kuning","description":"Warna Warni Bulat.","image":"/static/varian-warna-warni-bulat.webp?v=4","in_stock":true,"name":"Warna Warni Bulat","pack_grams":1000,"pack_label":"1 kg","price_per_kg":120000,"price_per_pack":120000,"shape":"Bulat","slug":"warna-warni-bulat"},
      {"cart_key":"warna-warni-bulat-500g","color":"Krem, merah muda, hijau, kuning","description":"Warna Warni Bulat.","image":"/static/varian-warna-warni-bulat.webp?v=4","in_stock":true,"name":"Warna Warni Bulat","pack_grams":500,"pack_label":"500 g","price_per_kg":120000,"price_per_pack":60000,"shape":"Bulat","slug":"warna-warni-bulat"},
      {"cart_key":"panjang","color":"Putih","description":"Panjang.","image":"/static/varian-panjang.webp?v=4","in_stock":true,"name":"Panjang","pack_grams":1000,"pack_label":"1 kg","price_per_kg":120000,"price_per_pack":120000,"shape":"Panjang","slug":"panjang"},
      {"cart_key":"panjang-500g","color":"Putih","description":"Panjang.","image":"/static/varian-panjang.webp?v=4","in_stock":true,"name":"Panjang","pack_grams":500,"pack_label":"500 g","price_per_kg":120000,"price_per_pack":60000,"shape":"Panjang","slug":"panjang"},
      {"cart_key":"warna-warni-panjang","color":"Putih, merah muda, hijau, kuning","description":"Warna Warni Panjang.","image":"/static/varian-warna-warni-panjang.webp?v=4","in_stock":true,"name":"Warna Warni Panjang","pack_grams":1000,"pack_label":"1 kg","price_per_kg":120000,"price_per_pack":120000,"shape":"Panjang","slug":"warna-warni-panjang"},
      {"cart_key":"warna-warni-panjang-500g","color":"Putih, merah muda, hijau, kuning","description":"Warna Warni Panjang.","image":"/static/varian-warna-warni-panjang.webp?v=4","in_stock":true,"name":"Warna Warni Panjang","pack_grams":500,"pack_label":"500 g","price_per_kg":120000,"price_per_pack":60000,"shape":"Panjang","slug":"warna-warni-panjang"}
    ]
    """#.utf8)

    private static let sampleOrdersData: Data = {
        let single = #"""
        {"id":42,"status":"paid","fulfillment_status":"dispatched","payment_method":"doku","delivery_method":"kantor_pos","subtotal":180000,"shipping_fee":32000,"total":212000,"created_at":"2026-12-13T09:15:30Z","expires_at":"2026-12-13T09:45:30Z","items":[{"variant":"bulat","quantity":1,"pack_grams":1000,"unit_price":120000},{"variant":"panjang","quantity":1,"pack_grams":500,"unit_price":60000}],"can_pay":false,"can_check_payment":false}
        """#
        let repeated = Array(repeating: single, count: 50).joined(separator: ",")
        return Data(("{\"orders\":[" + repeated + "],\"next_offset\":50}").utf8)
    }()

    func testProductCatalogDecodingPerformance() throws {
        let decoder = JSONDecoder()
        measure(metrics: [XCTClockMetric(), XCTMemoryMetric(), XCTCPUMetric()]) {
            for _ in 0..<100 {
                let products = try! decoder.decode([Product].self, from: Self.sampleCatalogData)
                let varieties = ProductVariety.grouped(from: products)
                XCTAssertEqual(varieties.count, 4)
            }
        }
    }

    func testOrderHistoryDecodingAndDateParsingPerformance() throws {
        let decoder = JSONDecoder()
        measure(metrics: [XCTClockMetric(), XCTMemoryMetric()]) {
            for _ in 0..<4 {
                let page = try! decoder.decode(CheckoutOrdersPage.self, from: Self.sampleOrdersData)
                for order in page.orders {
                    XCTAssertNotNil(order.deadline)
                    XCTAssertNotNil(order.formattedCreatedAt)
                }
            }
        }
    }

    func testRupiahAndWeightFormattingPerformance() {
        measure(metrics: [XCTClockMetric(), XCTMemoryMetric()]) {
            var totalLength = 0
            for index in 1...2_500 {
                totalLength += NaritaFormat.rupiah(index * 60_000).count
                totalLength += NaritaFormat.weight(index * 500).count
            }
            XCTAssertGreaterThan(totalLength, 0)
        }
    }

    func testBundleImageCachePerformance() {
        let slugs = ["varian-bulat", "varian-warna-warni-bulat", "varian-panjang", "varian-warna-warni-panjang"]
        _ = BundleImageCache.image(named: slugs[0])
        measure(metrics: [XCTClockMetric(), XCTMemoryMetric()]) {
            for _ in 0..<500 {
                for slug in slugs {
                    XCTAssertNotNil(BundleImageCache.image(named: slug))
                }
            }
        }
    }

    func testCartAggregationPerformance() {
        let packs: [String: Int] = [
            "bulat": 3, "bulat-500g": 2,
            "panjang": 1, "panjang-500g": 4,
            "warna-warni-bulat": 2, "warna-warni-panjang-500g": 1
        ]
        measure(metrics: [XCTClockMetric(), XCTMemoryMetric()]) {
            for _ in 0..<1_000 {
                let lines = CheckoutLine.cart(packs)
                let weight = lines.reduce(0) { $0 + $1.weight }
                XCTAssertEqual(weight, 9_500)
            }
        }
    }
}
