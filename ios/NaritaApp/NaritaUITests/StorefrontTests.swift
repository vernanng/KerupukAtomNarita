import XCTest

final class StorefrontTests: XCTestCase {
    @MainActor func testPasswordRecovery() {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launch()
        let account = app.descendants(matching: .any)["Akun"].firstMatch
        XCTAssertTrue(account.waitForExistence(timeout: 12))
        account.tap()
        let forgot = app.buttons["Lupa kata sandi?"]
        XCTAssertTrue(forgot.waitForExistence(timeout: 12))
        forgot.tap()
        let submit = app.buttons["Ajukan pemulihan"]
        XCTAssertFalse(submit.isEnabled)
        let email = app.textFields["Alamat email"]
        email.tap()
        email.typeText("recovery@example.test")
        XCTAssertEqual(email.value as? String, "recovery@example.test")
        let password = app.secureTextFields["Kata sandi baru"]
        password.tap()
        let suggestion = app.buttons["GenerateStrongPasswordButton"]
        if suggestion.waitForExistence(timeout: 4) {
            app.buttons["xmark"].tap()
            XCTAssertTrue(suggestion.waitForNonExistence(timeout: 4))
            password.tap()
        }
        // After first-use Password AutoFill, bulk typeText can deliver just one character.
        for character in "short" { password.typeText(String(character)) }
        XCTAssertEqual((password.value as? String)?.count, 5)
        XCTAssertFalse(submit.isEnabled)
        for character in "password12" { password.typeText(String(character)) }
        XCTAssertTrue(submit.wait(for: \.isEnabled, toEqual: true, timeout: 4))
        if app.buttons["Selesai"].exists { app.buttons["Selesai"].tap() }
        submit.tap()
        XCTAssertTrue(app.staticTexts["Nomor referensi"].waitForExistence(timeout: 8))
        app.buttons["Kembali ke Masuk"].tap()
        XCTAssertTrue(forgot.waitForExistence(timeout: 4))
    }

    @MainActor func testFeaturedPackAndCartShortcut() {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()
        let half = app.segmentedControls.buttons["500 g"]
        XCTAssertTrue(half.waitForExistence(timeout: 12))
        half.tap()
        app.buttons["Tambah pilihan Bulat, 500 g"].tap()
        XCTAssertTrue(app.staticTexts["1 kemasan di keranjang"].waitForExistence(timeout: 4))
        app.segmentedControls.buttons["1 kg"].tap()
        XCTAssertTrue(app.buttons["Tambah pilihan Bulat, 1 kg"].waitForExistence(timeout: 4))
        half.tap()
        XCTAssertTrue(app.buttons["Tambah pilihan Bulat, 500 g"].waitForExistence(timeout: 4))
        XCTAssertTrue(app.staticTexts["1 kemasan di keranjang"].waitForExistence(timeout: 4))
        XCTAssertTrue(app.staticTexts["Pilih varian"].exists)
        app.buttons["open-cart"].tap()
        let subtotal = app.staticTexts["checkout-subtotal"]
        XCTAssertTrue(subtotal.waitForExistence(timeout: 4))
        XCTAssertEqual(subtotal.label, "Rp 60.000")
        XCTAssertEqual(app.staticTexts["checkout-weight"].label, "Total berat: 0,5 kg")
    }

    @MainActor func testDetailPack() {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart"]
        app.launch()
        let detail = app.buttons["Detail Bulat"]
        XCTAssertTrue(detail.waitForExistence(timeout: 12))
        detail.tap()
        XCTAssertTrue(app.staticTexts["Pilih kemasan"].waitForExistence(timeout: 4))
        app.buttons["pack-500"].tap()
        attachScreenshot("detail-half")
        app.buttons["Tambah 1 × 500 g · Rp 60.000"].tap()
        app.buttons["open-cart"].tap()
        XCTAssertTrue(app.staticTexts["Langkah 1 dari 3"].waitForExistence(timeout: 4))
        XCTAssertEqual(app.staticTexts["checkout-subtotal"].label, "Rp 60.000")
    }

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
        XCTAssertTrue(addBulat.isEnabled, "Seed disposable stock (e.g. UPDATE online_stock SET kg=25) before running UI shopping tests")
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

        // Switch to Pesan tab, add a 500 g Bulat pack, and assert mixed cart subtotal (Rp 180.000) & weight (1,5 kg)
        app.tabBars.buttons["Pesan"].tap()
        XCTAssertTrue(app.staticTexts["Bulat"].firstMatch.waitForExistence(timeout: 4))
        let addHalfKgBulat = app.buttons["Tambah 1 kemasan Bulat, 500 g"]
        XCTAssertTrue(addHalfKgBulat.waitForExistence(timeout: 4))
        addHalfKgBulat.tap()

        let subtotal = app.staticTexts["checkout-subtotal"]
        XCTAssertTrue(subtotal.waitForExistence(timeout: 4))
        XCTAssertEqual(subtotal.label, "Rp 180.000")
        XCTAssertEqual(app.staticTexts["checkout-weight"].label, "Total berat: 1,5 kg")
        attachScreenshot("04-pesan-cart")

        // Verify Pengiriman flow entry
        let continueButton = app.buttons["Lanjut ke Pengiriman"]
        XCTAssertTrue(continueButton.isEnabled)
        continueButton.tap()
        XCTAssertTrue(app.navigationBars["Pengiriman"].waitForExistence(timeout: 4))
        XCTAssertTrue(app.staticTexts["Langkah 2 dari 3"].exists)
        attachScreenshot("05-pengiriman")

        // Verify Pesanan & Akun tabs
        app.tabBars.buttons["Pesanan"].tap()
        XCTAssertTrue(app.navigationBars["Pesanan"].waitForExistence(timeout: 4))
        attachScreenshot("06-pesanan")

        app.tabBars.buttons["Akun"].tap()
        XCTAssertTrue(app.navigationBars["Masuk"].waitForExistence(timeout: 4))
        attachScreenshot("07-akun")
    }

    @MainActor func testOfflineFailureAndRecovery() {
        let app = XCUIApplication()
        app.launchArguments = ["--uitest-reset-cart", "--uitest-fail-first-refresh"]
        app.launch()

        XCTAssertTrue(app.staticTexts["Toko belum dapat dimuat"].waitForExistence(timeout: 8))
        let retryButton = app.buttons["Coba lagi"]
        XCTAssertTrue(retryButton.exists)
        retryButton.tap()

        XCTAssertTrue(app.staticTexts["Pilih varian"].waitForExistence(timeout: 12))
    }

    @MainActor func testLaunchPerformance() {
        measure(metrics: [XCTApplicationLaunchMetric()]) {
            XCUIApplication().launch()
        }
    }

    @MainActor private func attachScreenshot(_ name: String) {
        let attachment = XCTAttachment(screenshot: XCUIScreen.main.screenshot())
        attachment.name = name
        attachment.lifetime = .keepAlways
        add(attachment)
    }
}
