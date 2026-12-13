package com.narita.kerupukatom

import android.content.res.Configuration
import androidx.activity.ComponentActivity
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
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
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CustomerTab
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
    fun paymentFollowsTotalAndDisappearsAfterRefresh() {
        val receipt = Receipt(11, "pending", 838800, "kantor_pos",
            listOf(OrderLine("panjang", 6, 1000)), "", "2026-12-13", can_pay = true)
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
            NaritaAppShell(navState = NavigationUiState(mode = AppMode.CUSTOMER))
        }
        composeTestRule.onNodeWithText("Kerupuk Atom").assertIsDisplayed()
        composeTestRule.onNodeWithText("Pesan 1 kg Bulat").assertExists()
        composeTestRule.onNodeWithText("Pemilik").assertHeightIsAtLeast(48.dp)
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

    @Test
    fun ownerModeShowsEnglishAdminConsoleAndStock() {
        composeTestRule.setContent {
            NaritaApp(viewModel = androidx.compose.runtime.remember { NaritaViewModel().apply { setMode(AppMode.OWNER) } })
        }
        composeTestRule.onNodeWithText("Admin Console").assertExists()
        composeTestRule.onNodeWithText("Needs attention").assertExists()
        composeTestRule.onNodeWithText("Storefront").assertHeightIsAtLeast(48.dp)
        composeTestRule.onNodeWithText("Stock").performClick()
        composeTestRule.onNodeWithText("Online Stock").assertIsDisplayed()
    }
}
