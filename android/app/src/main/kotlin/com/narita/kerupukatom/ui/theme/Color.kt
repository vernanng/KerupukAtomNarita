package com.narita.kerupukatom.ui.theme

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import kotlinx.collections.immutable.persistentListOf

// Customer palette from web/static/narita.css
// paired with crisp English Admin Console tokens (web/static/dashboard.css).
@Immutable
object NaritaColors {
    // Storefront Light — Narita web storefront
    val StorePaperLight = Color(0xFFFFFFFF)
    val StoreSurfaceLight = Color(0xFFFFFFFF)
    val StoreSoftLight = Color(0xFFF6F6F7)
    val StoreLineLight = Color(0xFFDEDEE1)
    val StoreInkLight = Color(0xFF202124)
    val StoreMutedLight = Color(0xFF53555B)
    val StoreRed = Color(0xFFC21520)
    val StoreRedPressed = Color(0xFF980E18)
    val StoreBlush = Color(0xFFF6E4E5)
    val StoreHeroGradientLight = persistentListOf(Color(0xFFB10B17), Color(0xFFC21520), Color(0xFF9C0811))
    val StoreWhatsAppLight = Color(0xFF087548)

    // Owner Console — English Operational Clarity
    val AdminBackground = StoreSoftLight
    val AdminSurface = Color(0xFFFFFFFF)
    val AdminSoft = StoreSoftLight
    val AdminBorder = StoreLineLight
    val AdminInk = StoreInkLight
    val AdminAccent = StoreRed
    val AdminMuted = StoreMutedLight
    val AdminHeaderGradient = StoreHeroGradientLight

    // Semantic Status Pills
    val StatusSuccessBg = Color(0xFFE7F6EE)
    val StatusSuccessFg = Color(0xFF08633F)
    val StatusWarningBg = Color(0xFFFFF4D6)
    val StatusWarningFg = Color(0xFF8C4600)
    val StatusErrorBg = Color(0xFFFDE8E8)
    val StatusErrorFg = Color(0xFF9B1C1C)
    val StatusNeutralBg = Color(0xFFEFE4CC)
    val StatusNeutralFg = Color(0xFF5C4738)
    val StatusInfoBg = Color(0xFFE6EFF8)
    val StatusInfoFg = Color(0xFF1E4E7E)
}
