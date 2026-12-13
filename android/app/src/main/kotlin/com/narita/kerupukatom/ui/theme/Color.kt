package com.narita.kerupukatom.ui.theme

import androidx.compose.runtime.Immutable
import androidx.compose.ui.graphics.Color
import kotlinx.collections.immutable.persistentListOf

// Warm Moro Warisan palette (mapped from web/static/brand.css & ios/docs/ui-design.md)
// paired with crisp English Admin Console tokens (web/static/dashboard.css).
@Immutable
object NaritaColors {
    // Storefront Light — Warm Cream Paper & Espresso Ink
    val StorePaperLight = Color(0xFFFFF9EC)
    val StoreSurfaceLight = Color(0xFFFFFDF9)
    val StoreSoftLight = Color(0xFFEFE4CC)
    val StoreLineLight = Color(0xFFDACDB4)
    val StoreInkLight = Color(0xFF411C13)
    val StoreMutedLight = Color(0xFF735D4E)
    val StoreRed = Color(0xFFAC2015)
    val StoreRedPressed = Color(0xFF90271E)
    val StoreBlush = Color(0xFFFADAD5)
    val StoreSunLight = Color(0xFFFFBE27)
    val StoreGoldSoftLight = Color(0xFFF4D675)
    val StoreHeroGradientLight = persistentListOf(Color(0xFFFFCF47), Color(0xFFFFBE27), Color(0xFFFFB522))
    val StoreBasketDark = Color(0xFF2D1810)
    val StoreWhatsAppLight = Color(0xFF087548)
    val StoreFocusLight = Color(0xFF225A91)

    // Storefront Dark — Warm Espresso Adaptation (never cold #000000)
    val StorePaperDark = Color(0xFF1C1512)
    val StoreSurfaceDark = Color(0xFF271E1A)
    val StoreSoftDark = Color(0xFF332721)
    val StoreLineDark = Color(0xFF4A3A31)
    val StoreInkDark = Color(0xFFF8EFE2)
    val StoreMutedDark = Color(0xFFB8A596)
    val StoreRedLight = Color(0xFFD93B2B)
    val StoreBlushDark = Color(0xFF4A1B16)
    val StoreSunDark = Color(0xFFE0A31A)
    val StoreGoldSoftDark = Color(0xFF5C4716)
    val StoreHeroGradientDark = persistentListOf(Color(0xFF6B4308), Color(0xFF533307), Color(0xFF3C2305))
    val StoreWhatsAppDark = Color(0xFF129A61)
    val StoreFocusDark = Color(0xFF5FA0DC)

    // Owner Console — English Operational Clarity
    val AdminBackground = Color(0xFFF5F6FA)
    val AdminSurface = Color(0xFFFFFFFF)
    val AdminSoft = Color(0xFFF0F2F8)
    val AdminBorder = Color(0xFFE0E4EE)
    val AdminInk = Color(0xFF172442)
    val AdminAccent = Color(0xFF304FAF)
    val AdminMuted = Color(0xFF5C6478)
    val AdminHeaderGradient = persistentListOf(Color(0xFF162658), Color(0xFF3854A8), Color(0xFF203575))

    val AdminBackgroundDark = Color(0xFF0F1420)
    val AdminSurfaceDark = Color(0xFF171E2E)
    val AdminSoftDark = Color(0xFF212B42)
    val AdminBorderDark = Color(0xFF2B3752)
    val AdminInkDark = Color(0xFFEEF2FF)
    val AdminAccentLight = Color(0xFF7FA0FF)
    val AdminMutedDark = Color(0xFFA3B0CC)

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

    val StatusSuccessBgDark = Color(0xFF123626)
    val StatusSuccessFgDark = Color(0xFF7CE2B2)
    val StatusWarningBgDark = Color(0xFF42300E)
    val StatusWarningFgDark = Color(0xFFFAD075)
    val StatusErrorBgDark = Color(0xFF471818)
    val StatusErrorFgDark = Color(0xFFFCA5A5)
    val StatusNeutralBgDark = Color(0xFF332721)
    val StatusNeutralFgDark = Color(0xFFD6C5B5)
    val StatusInfoBgDark = Color(0xFF1A314C)
    val StatusInfoFgDark = Color(0xFF93C5FD)
}
