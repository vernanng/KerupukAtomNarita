package com.narita.kerupukatom

import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class AccountFlowTest {
    @get:Rule val ui = createAndroidComposeRule<MainActivity>()

    @Test
    fun registerRestoreLogoutAndLogin() {
        assumeTrue(BuildConfig.DEBUG && InstrumentationRegistry.getArguments().getString("disposable") == "yes")
        val id = System.currentTimeMillis().toString().takeLast(8)
        val email = "shopper$id@example.test"
        val password = "sample-$id"
        fun see(text: String) = ui.waitUntil(15000) {
            ui.onAllNodes(hasText(text) and isEnabled()).fetchSemanticsNodes().isNotEmpty()
        }
        fun tap(text: String) {
            see(text)
            val node = ui.onNodeWithText(text)
            if (text != "Akun" && text != "Pesanan") node.performScrollTo()
            node.performClick()
        }
        fun fill(label: String, value: String) {
            ui.onNodeWithText(label).performTextReplacement(value)
        }
        tap("Akun")
        tap("Belum punya akun? Daftar")
        ui.onNodeWithText("Nama lengkap").assert(
            SemanticsMatcher.expectValue(SemanticsProperties.ContentType, ContentType.PersonFullName)
        )
        ui.onNodeWithText("Nomor WhatsApp Indonesia").assert(
            SemanticsMatcher.expectValue(SemanticsProperties.ContentType, ContentType.PhoneNumber)
        )
        fill("Nama lengkap", "Rika")
        fill("Nomor WhatsApp Indonesia", "0812$id")
        fill("Email", email)
        fill("Kata sandi", "1234567")
        ui.onNodeWithText("Buat akun").assertIsNotEnabled()
        fill("Kata sandi", password)
        tap("Buat akun")
        see("Keluar")
        ui.activityRule.scenario.recreate()
        tap("Akun")
        see("Rika")
        tap("Pesanan")
        see("Pesanan dari semua perangkat")
        tap("Perbarui pesanan")
        ui.waitForIdle()
        ui.onNodeWithText("Pesanan belum diperbarui. Coba lagi.").assertDoesNotExist()
        tap("Akun")
        tap("Keluar")
        see("Email")
        tap("Pesanan")
        see("Pesanan yang dibuat di perangkat ini")
        tap("Akun")
        fill("Email", email)
        tap("Lupa kata sandi?")
        fill("Kata sandi baru", "terlalu pendek")
        ui.onNodeWithText("Minta pemulihan").assertIsNotEnabled()
        fill("Kata sandi baru", "sandi-baru-$id")
        tap("Minta pemulihan")
        see("Nomor referensi")
        ui.onNodeWithText("Keluar").assertDoesNotExist()
        tap("Kembali ke masuk")
        ui.onNodeWithText("Masuk").assertIsNotEnabled()
        fill("Email", email)
        fill("Kata sandi", "wrongpassword")
        tap("Masuk")
        see("Email atau kata sandi salah.")
        fill("Kata sandi", password)
        tap("Masuk")
        see("Rika")
        tap("Keluar")
        see("Email")
    }
}
