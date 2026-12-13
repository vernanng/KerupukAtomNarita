package com.narita.kerupukatom

import androidx.activity.ComponentActivity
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
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.ui.NaritaApp
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.NaritaViewModel
import com.narita.kerupukatom.ui.state.NavigationUiState
import com.narita.kerupukatom.ui.state.StorefrontUiState
import org.junit.Rule
import org.junit.Test

class NaritaAppTest {
    @get:Rule
    val composeTestRule = createAndroidComposeRule<ComponentActivity>()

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
        composeTestRule.setContent { NaritaAppShell(darkThemeOverride = true) }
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
        composeTestRule.onNodeWithText("Lihat keranjang").assertExists()
    }

    @Test
    fun ownerModeShowsEnglishAdminConsoleAndStock() {
        composeTestRule.setContent {
            NaritaAppShell(navState = NavigationUiState(mode = AppMode.OWNER))
        }
        composeTestRule.onNodeWithText("Admin Console").assertExists()
        composeTestRule.onNodeWithText("Needs attention").assertExists()
        composeTestRule.onNodeWithText("Storefront").assertHeightIsAtLeast(48.dp)
    }
}
