import XCTest

final class CheckoutTests: XCTestCase {
    @MainActor func testGuestPickupAfterCartChange() {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()
        let add = app.buttons["Tambah 1 kg Bulat"]
        XCTAssertTrue(add.waitForExistence(timeout: 12))
        add.tap()
        app.tabBars.buttons["Pesan"].tap()
        app.buttons["Lanjut ke Pengiriman"].tap()
        app.buttons.matching(NSPredicate(format: "label CONTAINS 'Ambil di toko Narita, Moro'")).firstMatch.tap()
        let name = app.textFields["Nama penerima"]
        name.tap()
        name.typeText("Uji Narita")
        let phone = app.textFields["Nomor WhatsApp"]
        phone.tap()
        phone.typeText("081234567890")
        if app.buttons["Selesai"].exists { app.buttons["Selesai"].tap() }
        let review = app.buttons["Tinjau Pesanan"]
        review.tap()
        let reserve = app.buttons["Buat pesanan • Bayar saat ambil di toko"]
        XCTAssertTrue(reserve.waitForExistence(timeout: 6))
        XCTAssertTrue(reserve.isEnabled)

        app.tabBars.buttons["Beranda"].tap()
        app.buttons["Tambah 1 1 kg Bulat"].tap()
        app.tabBars.buttons["Pesan"].tap()
        XCTAssertTrue(reserve.wait(for: \.isEnabled, toEqual: false, timeout: 4))
        app.navigationBars.buttons["Pengiriman"].tap()
        review.tap()
        XCTAssertTrue(reserve.waitForExistence(timeout: 6))
        let price = NSPredicate(format: "label CONTAINS %@ OR value == %@", "Rp 240.000", "Rp 240.000")
        XCTAssertTrue(app.descendants(matching: .any).matching(price).firstMatch.waitForExistence(timeout: 4))
        reserve.tap()
        let receipt = app.navigationBars.matching(NSPredicate(format: "identifier BEGINSWITH 'Pesanan #'")).firstMatch
        XCTAssertTrue(receipt.waitForExistence(timeout: 8))
        let title = receipt.identifier
        app.terminate()
        app.launchArguments = []
        app.launch()
        app.tabBars.buttons["Pesanan"].tap()
        app.buttons.matching(NSPredicate(format: "label BEGINSWITH 'Buka pesanan #'")).firstMatch.tap()
        XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 6))
        XCTAssertTrue(app.staticTexts["Bayar saat diambil"].waitForExistence(timeout: 6))
    }
}
