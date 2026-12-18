import XCTest

final class CheckoutAutoFillTests: XCTestCase {
    @MainActor func testPostcodeNeedsConfirmedAreaAndKeepsContactEdits() throws {
        continueAfterFailure = false
        try XCTSkipUnless(ProcessInfo.processInfo.environment["NARITA_TEST_POSTAL_CHECKOUT"] == "1",
                          "Use the sandbox DOKU fixture documented in ios/README.md")
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()
        let add = app.buttons["Tambah pilihan Bulat, 1 kg"]
        XCTAssertTrue(add.waitForExistence(timeout: 12))
        add.tap()
        app.buttons["open-cart"].tap()
        let halfPack = app.buttons["Tambah 1 kemasan Bulat, 500 g"]
        XCTAssertTrue(halfPack.waitForExistence(timeout: 5))
        halfPack.tap()
        app.buttons["Lanjut ke Pengiriman"].tap()

        let kantorPos = app.buttons.containing(.staticText, identifier: "Kantor Pos (Pos Reguler)").firstMatch
        XCTAssertTrue(kantorPos.waitForExistence(timeout: 8), "Start the disposable server with sandbox DOKU and a loopback return origin")
        kantorPos.tap()
        let name = app.textFields["Nama penerima"]
        let phone = app.textFields["Nomor WhatsApp"]
        name.tap()
        name.typeText("Uji Narita")
        phone.tap()
        let formattedPhone = "+62 812-3456-7890"
        phone.typeText(formattedPhone)
        app.buttons["Selesai"].tap()

        app.collectionViews.firstMatch.swipeUp()
        let address = app.textFields["checkout-delivery-address"]
        XCTAssertTrue(address.waitForExistence(timeout: 5))
        address.tap()
        address.typeText("Jalan Merdeka 5")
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
        XCTAssertEqual(phone.value as? String, formattedPhone)
        XCTAssertEqual(address.value as? String, "Jalan Merdeka 5")
        review.tap()
        XCTAssertTrue(app.navigationBars["Tinjau Pesanan"].waitForExistence(timeout: 8))
        for (id, value) in [("postal-billable-weight", "2 kg"), ("checkout-review-total", "Rp 267.300")] {
            let row = app.descendants(matching: .any)[id]
            if !row.exists { app.collectionViews.firstMatch.swipeUp() }
            XCTAssertTrue(row.waitForExistence(timeout: 4))
            XCTAssertTrue(row.label.contains(value) || (row.value as? String) == value)
        }
        XCTAssertTrue(app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@ AND label CONTAINS %@", "Jalan Merdeka 5", "10110")).firstMatch.exists)
    }
}
