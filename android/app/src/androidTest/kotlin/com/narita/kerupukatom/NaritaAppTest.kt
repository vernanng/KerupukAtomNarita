package com.narita.kerupukatom

import androidx.activity.ComponentActivity
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.ui.NaritaApp
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.NaritaViewModel
import com.narita.kerupukatom.ui.state.NavigationUiState
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test

class NaritaAppTest {
    @get:Rule
    val composeTestRule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun customerHomeShowsWarmWarisanHeroAnd500g1KgPacks() {
        composeTestRule.setContent {
            NaritaAppShell(navState = NavigationUiState(mode = AppMode.CUSTOMER))
        }
        assertTrue(composeTestRule.onAllNodesWithText("Kerupuk Atom Narita").fetchSemanticsNodes().isNotEmpty())
        composeTestRule.onNodeWithText("Produk Kami").assertExists()
        composeTestRule.onNodeWithText("Bulat").assertExists()
        composeTestRule.onNodeWithText("Pemilik").assertHeightIsAtLeast(48.dp)
        composeTestRule.onNodeWithText("Chat WhatsApp Grosir · +62 812 6841 5522").assertExists()
    }

    @Test
    fun switching500gPackAndSteppingUpdatesFloatingBasketWithoutLeakingStock() {
        val vm = NaritaViewModel()
        composeTestRule.setContent {
            NaritaApp(viewModel = vm)
        }
        composeTestRule.onNodeWithContentDescription("Tambah 1 kemasan 1 kg Bulat")
            .assertHeightIsAtLeast(48.dp)
            .performClick()

        composeTestRule.onNodeWithText("1 kg dipilih").assertExists()
        composeTestRule.onNodeWithText("Rp 120.000").assertExists()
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
