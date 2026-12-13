import XCTest

final class StorefrontTests: XCTestCase {
    @MainActor func testShop() {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()

        XCTAssertTrue(app.staticTexts["Pilih varian"].waitForExistence(timeout: 12))
        XCTAssertTrue(app.staticTexts["Narita."].exists)
        attachScreenshot("01-beranda-hero")

        // Add 1 kg Bulat from the variant grid and verify live stepper & tab badge update
        let addBulat = app.buttons["Tambah 1 kg Bulat"]
        XCTAssertTrue(addBulat.waitForExistence(timeout: 4))
        addBulat.tap()
        XCTAssertTrue(app.staticTexts["1 kemasan di keranjang"].waitForExistence(timeout: 4))
        attachScreenshot("02-beranda-grid-added")

        // Open Grosir sheet and dismiss it cleanly
        let grosirButton = app.buttons.matching(NSPredicate(format: "label CONTAINS 'Pesanan grosir'")).firstMatch
        if grosirButton.exists {
            grosirButton.tap()
            XCTAssertTrue(app.navigationBars["Grosir"].waitForExistence(timeout: 4))
            attachScreenshot("03-grosir-sheet")
            app.buttons["Tutup"].tap()
        }

        // Switch to Pesan tab and verify grouped variety card & live subtotal
        app.tabBars.buttons["Pesan"].tap()
        XCTAssertTrue(app.staticTexts["Bulat"].firstMatch.waitForExistence(timeout: 4))
        XCTAssertTrue(app.staticTexts["Rp 120.000"].firstMatch.exists)
        attachScreenshot("04-pesan-cart")

        // Verify Pengiriman flow entry
        let continueButton = app.buttons["Lanjut ke Pengiriman"]
        XCTAssertTrue(continueButton.isEnabled)
        continueButton.tap()
        XCTAssertTrue(app.navigationBars["Pengiriman"].waitForExistence(timeout: 4))
        attachScreenshot("05-pengiriman")

        // Verify Pesanan & Akun tabs
        app.tabBars.buttons["Pesanan"].tap()
        XCTAssertTrue(app.navigationBars["Pesanan"].waitForExistence(timeout: 4))
        attachScreenshot("06-pesanan")

        app.tabBars.buttons["Akun"].tap()
        XCTAssertTrue(app.navigationBars["Masuk"].waitForExistence(timeout: 4))
        attachScreenshot("07-akun")
    }

    @MainActor private func attachScreenshot(_ name: String) {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }

    @MainActor func testLaunchPerformance() {
        measure(metrics: [XCTApplicationLaunchMetric()]) {
            XCUIApplication().launch()
        }
    }
}
