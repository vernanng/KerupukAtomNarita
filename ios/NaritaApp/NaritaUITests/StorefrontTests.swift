import XCTest

final class StorefrontTests: XCTestCase {
    @MainActor func testShop() {
        let app = XCUIApplication()
        app.launch()
        XCTAssertTrue(app.staticTexts["Pilih varian"].waitForExistence(timeout: 12))
        app.tabBars.buttons["Pesan"].tap()
        XCTAssertTrue(app.staticTexts["Bulat"].waitForExistence(timeout: 4))
        app.tabBars.buttons["Akun"].tap()
        XCTAssertTrue(app.navigationBars["Masuk"].waitForExistence(timeout: 4))
    }
}
