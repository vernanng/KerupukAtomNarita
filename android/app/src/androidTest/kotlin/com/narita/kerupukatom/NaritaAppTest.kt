package com.narita.kerupukatom

import android.content.res.Configuration
import androidx.activity.ComponentActivity
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.unit.dp
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import com.narita.kerupukatom.data.OrderLine
import com.narita.kerupukatom.data.Receipt
import com.narita.kerupukatom.ui.state.OrdersUiState
import kotlinx.collections.immutable.persistentListOf
import org.junit.Assert.assertTrue
import com.narita.kerupukatom.data.AccountState
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.ui.customer.CustomerAccountScreen
import com.narita.kerupukatom.ui.NaritaApp
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.NaritaViewModel
import com.narita.kerupukatom.ui.state.NavigationUiState
import com.narita.kerupukatom.ui.state.StorefrontUiState
import com.narita.kerupukatom.ui.theme.NaritaAdminTheme
import com.narita.kerupukatom.ui.theme.NaritaStorefrontTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class NaritaAppTest {
    @get:Rule
    val composeTestRule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun stockRefreshUnlocksRestockedPackWithoutClearingTheCart() {
        val initial = StorefrontUiState()
        val state = androidx.compose.runtime.mutableStateOf(initial)
        val cart = com.narita.kerupukatom.ui.state.CartUiState(
            packQuantities = kotlinx.collections.immutable.persistentMapOf("warna-warni-bulat-500g" to 2L),
            recipientName = "Dian", whatsappPhone = "081234567890",
        )
        composeTestRule.setContent {
            NaritaAppShell(
                navState = NavigationUiState(customerTab = CustomerTab.CART),
                cartState = cart, storefrontState = state.value,
                onRefreshStock = {
                    state.value = initial.copy(storefront = initial.storefront.copy(
                        variants = initial.storefront.variants.map { it.copy(inStock1Kg = true) }
                    ))
                },
            )
        }
        val list = composeTestRule.onNode(hasScrollToIndexAction())
        val review = composeTestRule.onNodeWithText("Tinjau pesanan")
        list.performScrollToNode(hasText("Tinjau pesanan"))
        review.assertIsNotEnabled()
        list.performScrollToNode(hasText("Perbarui stok"))
        composeTestRule.onNodeWithText("Perbarui stok").performClick()
        list.performScrollToNode(hasText("Tinjau pesanan"))
        review.assertIsEnabled()
    }

    @Test
    fun paymentFollowsTotalAndDisappearsAfterRefresh() {
        val receipt = Receipt(11, "pending", 838800, "kantor_pos",
            listOf(OrderLine("panjang", 6, 1000)), "", "2026-12-13", can_pay = true, expires_at = "2099-01-01T00:00:00Z")
        val order = androidx.compose.runtime.mutableStateOf(receipt.card())
        var paidId = 0L
        var repeatId = 0L
        composeTestRule.setContent {
            NaritaAppShell(
                navState = NavigationUiState(customerTab = CustomerTab.ORDERS),
                ordersState = OrdersUiState(orders = persistentListOf(order.value)),
                onPay = { paidId = it },
                onRecheckOrder = {
                    assertEquals(receipt.id, it)
                    order.value = receipt.copy(status = "paid", can_pay = false).card()
                },
                onRepeatOrder = { repeatId = it.id },
            )
        }
        val pay = composeTestRule.onNodeWithText("Bayar via DOKU")
        pay.performScrollTo().assertIsDisplayed().assertHeightIsAtLeast(48.dp)
        val total = composeTestRule.onNodeWithText("Rp 838.800")
        assertTrue(total.getUnclippedBoundsInRoot().bottom <= pay.getUnclippedBoundsInRoot().top)
        pay.performClick()
        assertEquals(11L, paidId)
        composeTestRule.onNodeWithText("Menunggu pembayaran").assertExists()
        composeTestRule.onNodeWithText("Batas pembayaran:", substring = true).assertExists()
        for ((code, message) in listOf(
            "contact_store" to "memeriksa pembayaran sebelumnya",
            "refund_pending" to "Tunggu konfirmasi",
            "refund_failed" to "Pengembalian dana gagal",
            "awaiting_stock" to "menunggu stok pengganti",
        )) {
            composeTestRule.runOnIdle {
                order.value = receipt.copy(
                    status = if (code == "contact_store") "pending" else "late_paid",
                    payment_follow_up = code,
                ).card()
            }
            composeTestRule.onNodeWithText(message, substring = true).performScrollTo().assertIsDisplayed()
            pay.assertDoesNotExist()
            composeTestRule.onNodeWithText("Pesan lagi").assertDoesNotExist()
            composeTestRule.onNodeWithText("Periksa status").assertIsEnabled()
        }
        composeTestRule.runOnIdle { order.value = receipt.copy(expires_at = "2000-01-01T00:00:00Z").card() }
        pay.assertDoesNotExist()
        composeTestRule.onNodeWithText("Batas pembayaran telah lewat.", substring = true).assertExists()
        composeTestRule.onNodeWithText("Periksa status").performScrollTo().performClick()
        pay.assertDoesNotExist()
        composeTestRule.onNodeWithText("Lunas").assertExists()
        composeTestRule.onNodeWithText("Pesan lagi").performScrollTo().performClick()
        assertEquals(11L, repeatId)
        composeTestRule.onNodeWithText("Belum dibayar").performScrollTo().performClick()
        composeTestRule.onNodeWithText("Tidak ada tagihan aktif").assertExists()
    }

    @Test
    fun systemNightModeKeepsBothRolesLight() {
        composeTestRule.setContent {
            val night = Configuration(LocalConfiguration.current).apply {
                uiMode = (uiMode and Configuration.UI_MODE_NIGHT_MASK.inv()) or Configuration.UI_MODE_NIGHT_YES
            }
            CompositionLocalProvider(LocalConfiguration provides night) {
                NaritaStorefrontTheme {
                    assertEquals(Color.White, MaterialTheme.colorScheme.background)
                }
                NaritaAdminTheme {
                    assertEquals(Color.White, MaterialTheme.colorScheme.surface)
                }
            }
        }
    }

    @Test
    fun customerHomeShowsBrandAndCatalog() {
        composeTestRule.setContent {
            NaritaAppShell()
        }
        composeTestRule.onNodeWithText("Kerupuk Atom").assertIsDisplayed()
        composeTestRule.onNodeWithText("Pesan 1 kg Bulat").assertExists()
        composeTestRule.onNodeWithText("Pemilik").assertDoesNotExist()
        composeTestRule.onNodeWithText("Admin Console").assertDoesNotExist()
        val list = composeTestRule.onNodeWithTag("storefront")
        list.performScrollToNode(hasText("Produk Kami"))
        list.performScrollToNode(hasText("Chat WhatsApp Grosir · +62 812 6841 5522"))
    }

    @Test
    fun nextVariantOpensItsPackOptionsAndSoldOutPackCannotBeAdded() {
        composeTestRule.setContent { NaritaAppShell() }
        composeTestRule.onNodeWithContentDescription("Varian berikutnya").performClick()
        composeTestRule.onNodeWithText("Lihat pilihan kemasan").performClick()
        composeTestRule.onNode(hasContentDescription("Kemasan 1 kg stok habis") and hasAnyAncestor(hasTestTag("packs-warna-warni-bulat"))).performClick()
        composeTestRule.onNodeWithContentDescription("Tambah 1 kemasan 1 kg Warna Warni Bulat")
            .assertIsNotEnabled()
    }

    @Test
    fun emptyCatalogDisablesQuickOrder() {
        val empty = StorefrontUiState().storefront.copy(variants = emptyList())
        composeTestRule.setContent { NaritaAppShell(storefrontState = StorefrontUiState(storefront = empty)) }
        composeTestRule.onNodeWithText("Produk belum tersedia").assertIsNotEnabled()
    }

    @Test
    fun switching500gPackAndSteppingUpdatesFloatingBasketWithoutLeakingStock() {
        val vm = NaritaViewModel()
        composeTestRule.setContent {
            NaritaApp(viewModel = vm)
        }
        val list = composeTestRule.onNodeWithTag("storefront")
        val pack = hasContentDescription("Kemasan 500 g Rp 60.000") and hasAnyAncestor(hasTestTag("packs-bulat"))
        list.performScrollToNode(pack)
        composeTestRule.onNode(pack).performScrollTo().assertIsDisplayed().performClick()
        composeTestRule.onNodeWithContentDescription("Tambah 1 kemasan 500 g Bulat")
            .performScrollTo()
            .assertIsDisplayed()
            .assertHeightIsAtLeast(48.dp)
            .performClick()
        composeTestRule.waitUntil(5000) { vm.cartState.value.packQuantities["bulat-500g"] == 1L }
        composeTestRule.onNodeWithText("500 g dipilih").assertExists()
        composeTestRule.onNode(hasText("Rp 60.000") and hasAnyAncestor(hasTestTag("basket"))).assertExists()
        composeTestRule.onNodeWithText("Lihat keranjang").assertIsDisplayed()
        list.performScrollToNode(hasText("Lihat pilihan kemasan"))
        composeTestRule.onNodeWithText("Lihat pilihan kemasan").performClick()
        composeTestRule.onNodeWithText("Lihat keranjang").performClick()
        composeTestRule.onNodeWithText("Metode Pengiriman").assertExists()
    }

    @Test
    fun checkoutHintsMatchTheSelectedDeliveryMethod() {
        val vm = NaritaViewModel()
        vm.stepPackVariant("bulat", PackSize.PACK_1KG, 20L)
        vm.selectDeliveryMethod(DeliveryOption.KANTOR_POS)
        composeTestRule.setContent { NaritaApp(viewModel = vm) }
        composeTestRule.onNodeWithText("Keranjang").performClick()
        fun checkHint(label: String, type: ContentType) {
            composeTestRule.onNode(hasScrollToIndexAction()).performScrollToNode(hasText(label))
            composeTestRule.onNodeWithText(label).assert(SemanticsMatcher.expectValue(SemanticsProperties.ContentType, type))
        }
        checkHint("Alamat jalan & nomor rumah", ContentType.AddressStreet)
        checkHint("Nama penerima", ContentType.PersonFullName)
        checkHint("Nomor WhatsApp", ContentType.PhoneNumber)
        vm.selectDeliveryMethod(DeliveryOption.BATAM)
        checkHint("Alamat lengkap di Batam", ContentType.PostalAddress)
        vm.selectDeliveryMethod(DeliveryOption.KARIMUN)
        composeTestRule.onNode(hasScrollToIndexAction()).performScrollToNode(hasText("Nama pelabuhan tujuan"))
        composeTestRule.onNodeWithText("Nama pelabuhan tujuan").assert(SemanticsMatcher.keyNotDefined(SemanticsProperties.ContentType))
    }

    @Test
    fun shopperCanNavigateEmptyCartAndOrdersAndReturnToProducts() {
        val vm = NaritaViewModel()
        composeTestRule.setContent { NaritaApp(viewModel = vm) }
        composeTestRule.onNodeWithText("Keranjang").performClick()
        composeTestRule.onNodeWithText("Keranjang masih kosong").assertIsDisplayed()
        composeTestRule.onNodeWithText("Pilih Produk").performClick()
        composeTestRule.onNodeWithText("Kerupuk Atom").assertIsDisplayed()
        composeTestRule.onNodeWithText("Pesanan").performClick()
        composeTestRule.onNodeWithText("Pesanan Saya").assertIsDisplayed()
        composeTestRule.onNodeWithText("Belum dibayar").performClick()
    }

    @Test
    fun accountRestoreFailureKeepsRetryVisible() {
        composeTestRule.setContent {
            NaritaAppShell(
                navState = NavigationUiState(customerTab = CustomerTab.ACCOUNT),
                accountScreen = {
                    CustomerAccountScreen(AccountState(retryRestore = true, error = "Koneksi gagal"), { _, _, _, _ -> }, {}, {})
                },
            )
        }
        composeTestRule.onNodeWithText("Koneksi gagal").assertIsDisplayed()
        composeTestRule.onNodeWithText("Coba lagi").assertHeightIsAtLeast(48.dp)
    }
}
