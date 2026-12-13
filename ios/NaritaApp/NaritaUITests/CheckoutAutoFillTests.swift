import XCTest

final class CheckoutAutoFillTests: XCTestCase {
    @MainActor func testPostcodeNeedsConfirmedAreaAndKeepsContactEdits() throws {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()
        let add = app.buttons["Tambah pilihan Bulat, 1 kg"]
        XCTAssertTrue(add.waitForExistence(timeout: 12))
        add.tap()
        app.buttons["open-cart"].tap()
        app.buttons["Lanjut ke Pengiriman"].tap()

        let kantorPos = app.buttons.containing(.staticText, identifier: "Kantor Pos (Pos Reguler)").firstMatch
        try XCTSkipUnless(kantorPos.waitForExistence(timeout: 8), "Start the disposable server with sandbox DOKU and a loopback return origin")
        kantorPos.tap()
        let name = app.textFields["Nama penerima"]
        let phone = app.textFields["Nomor WhatsApp"]
        name.tap()
        name.typeText("Uji Narita")
        phone.tap()
        phone.typeText("081234567890")
        app.buttons["Selesai"].tap()

        let search = app.textFields["Cari daerah atau kode pos"]
        search.tap()
        search.typeText("10110")
        app.buttons["Selesai"].tap()
        let result = app.buttons.containing(.staticText, identifier: "Gambir, Gambir, Kota Jakarta Pusat").firstMatch
        XCTAssertTrue(result.waitForExistence(timeout: 5))

        let review = app.buttons["Tinjau Pesanan"]
        review.tap()
        XCTAssertTrue(app.staticTexts["Pilih daerah tujuan dari hasil pencarian kode pos."].waitForExistence(timeout: 4))
        result.tap()
        XCTAssertEqual(name.value as? String, "Uji Narita")
        XCTAssertEqual(phone.value as? String, "081234567890")
        let address = app.descendants(matching: .any)["checkout-delivery-address"]
        XCTAssertTrue(address.waitForExistence(timeout: 5))
        address.tap()
        address.typeText("Jalan Merdeka 5")
        app.buttons["Selesai"].tap()

        review.tap()
        XCTAssertTrue(app.navigationBars["Tinjau Pesanan"].waitForExistence(timeout: 8))
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@ AND label CONTAINS %@", "Jalan Merdeka 5", "10110")).firstMatch.exists)
    }
}
