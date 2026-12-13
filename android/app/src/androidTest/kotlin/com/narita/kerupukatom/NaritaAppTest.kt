package com.narita.kerupukatom

import androidx.activity.ComponentActivity
import androidx.compose.ui.test.junit4.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.NaritaUiState
import org.junit.Rule
import org.junit.Test

class NaritaAppTest {
    @get:Rule
    val composeTestRule = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun customerHomeShowsStorefrontHeroAndVariants() {
        composeTestRule.setContent {
            NaritaAppShell(state = NaritaUiState(mode = AppMode.CUSTOMER))
        }
        composeTestRule.onNodeWithText("Kerupuk Atom Narita").assertExists()
        composeTestRule.onNodeWithText("Bulat").assertExists()
    }
}
