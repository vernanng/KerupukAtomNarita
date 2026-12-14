import XCTest

final class AppleMockTests: XCTestCase {
    @MainActor func testAppleRegistrationAndReturn() throws {
        try XCTSkipUnless(ProcessInfo.processInfo.environment["NARITA_TEST_APPLE_SIMULATOR"] == "1",
                          "Start a fresh Apple simulator fixture as documented in ios/README.md")
        continueAfterFailure = false
        let app = XCUIApplication()
        let mock = app.buttons["mock-apple"]
        let account = app.tabBars.buttons["Akun"]
        let profile = app.staticTexts["Sari"]
        let logout = app.buttons["Keluar"]

        app.launchArguments = ["--mock-apple"]
        app.launch()
        account.tap()
        XCTAssertTrue(mock.waitForExistence(timeout: 12))
        mock.tap()
        XCTAssertTrue(app.buttons["Batal"].waitForExistence(timeout: 6))
        app.buttons["Batal"].tap()
        XCTAssertTrue(mock.wait(for: \.isHittable, toEqual: true, timeout: 6))
        mock.tap()
        let phone = app.textFields["Nomor WhatsApp"]
        XCTAssertTrue(phone.waitForExistence(timeout: 6))
        phone.tap()
        phone.typeText("08123456789")
        app.buttons["Selesaikan pendaftaran"].tap()
        XCTAssertTrue(profile.waitForExistence(timeout: 8))

        app.launch()
        account.tap()
        XCTAssertTrue(profile.waitForExistence(timeout: 8))
        if !logout.isHittable { app.swipeUp() }
        logout.tap()
        XCTAssertTrue(mock.waitForExistence(timeout: 8))
        mock.tap()
        XCTAssertTrue(profile.waitForExistence(timeout: 8))
        if !logout.isHittable { app.swipeUp() }
        logout.tap()
        XCTAssertTrue(mock.waitForExistence(timeout: 8))

        app.launchArguments = []
        app.launch()
        account.tap()
        XCTAssertTrue(app.textFields["Alamat email"].waitForExistence(timeout: 12))
        XCTAssertFalse(mock.exists)
    }
}
