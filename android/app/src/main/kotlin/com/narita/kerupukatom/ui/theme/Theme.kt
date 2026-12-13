package com.narita.kerupukatom.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import com.narita.kerupukatom.ui.components.ProvideHigMotionPreferences
import kotlinx.collections.immutable.ImmutableList

private val NaritaShapes = Shapes(
    extraSmall = RoundedCornerShape(14.dp),
    small = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(24.dp),
    extraLarge = RoundedCornerShape(32.dp),
)

@Immutable
data class NaritaExtendedColors(
    val isDark: Boolean,
    val softSurface: Color,
    val goldSoft: Color,
    val sun: Color,
    val whatsApp: Color,
    val focus: Color,
    val heroGradient: ImmutableList<Color>,
    val basketPill: Color,
)

val LocalNaritaColors = staticCompositionLocalOf {
    NaritaExtendedColors(
        isDark = false,
        softSurface = NaritaColors.StoreSoftLight,
        goldSoft = NaritaColors.StoreGoldSoftLight,
        sun = NaritaColors.StoreSunLight,
        whatsApp = NaritaColors.StoreWhatsAppLight,
        focus = NaritaColors.StoreFocusLight,
        heroGradient = NaritaColors.StoreHeroGradientLight,
        basketPill = NaritaColors.StoreBasketDark,
    )
}

private val StorefrontLightColorScheme = lightColorScheme(
    primary = NaritaColors.StoreRed,
    onPrimary = Color.White,
    primaryContainer = NaritaColors.StoreBlush,
    onPrimaryContainer = NaritaColors.StoreRedPressed,
    secondary = NaritaColors.StoreInkLight,
    onSecondary = Color.White,
    surfaceContainer = NaritaColors.StoreSurfaceLight,
    secondaryContainer = NaritaColors.StoreBlush,
    onSecondaryContainer = NaritaColors.StoreRedPressed,
    background = NaritaColors.StorePaperLight,
    onBackground = NaritaColors.StoreInkLight,
    surface = NaritaColors.StoreSurfaceLight,
    onSurface = NaritaColors.StoreInkLight,
    surfaceVariant = NaritaColors.StoreSoftLight,
    onSurfaceVariant = NaritaColors.StoreMutedLight,
    outline = Color(0xFF85858B),
    outlineVariant = NaritaColors.StoreLineLight,
    error = NaritaColors.StoreRed,
    onError = Color.White,
    errorContainer = NaritaColors.StatusErrorBg,
    onErrorContainer = NaritaColors.StatusErrorFg,
)

private val StorefrontDarkColorScheme = darkColorScheme(
    primary = NaritaColors.StoreRedLight,
    onPrimary = Color(0xFF280306),
    primaryContainer = NaritaColors.StoreBlushDark,
    onPrimaryContainer = Color(0xFFFFDAD9),
    secondary = NaritaColors.StoreInkDark,
    onSecondary = NaritaColors.StorePaperDark,
    surfaceContainer = NaritaColors.StoreSurfaceDark,
    secondaryContainer = NaritaColors.StoreBlushDark,
    onSecondaryContainer = NaritaColors.StoreInkDark,
    background = NaritaColors.StorePaperDark,
    onBackground = NaritaColors.StoreInkDark,
    surface = NaritaColors.StoreSurfaceDark,
    onSurface = NaritaColors.StoreInkDark,
    surfaceVariant = NaritaColors.StoreSoftDark,
    onSurfaceVariant = NaritaColors.StoreMutedDark,
    outline = Color(0xFFA18F87),
    outlineVariant = NaritaColors.StoreLineDark,
    error = NaritaColors.StoreRedLight,
    onError = Color(0xFF280306),
    errorContainer = NaritaColors.StoreBlushDark,
    onErrorContainer = Color(0xFFFFDAD9),
)

private val AdminLightColorScheme = lightColorScheme(
    primary = NaritaColors.AdminAccent,
    onPrimary = Color.White,
    primaryContainer = NaritaColors.StoreBlush,
    onPrimaryContainer = NaritaColors.AdminInk,
    secondary = NaritaColors.AdminInk,
    onSecondary = Color.White,
    secondaryContainer = NaritaColors.AdminSoft,
    onSecondaryContainer = NaritaColors.AdminInk,
    background = NaritaColors.AdminBackground,
    onBackground = NaritaColors.AdminInk,
    surface = NaritaColors.AdminSurface,
    surfaceContainer = NaritaColors.AdminSurface,
    onSurface = NaritaColors.AdminInk,
    surfaceVariant = NaritaColors.AdminSoft,
    onSurfaceVariant = NaritaColors.AdminMuted,
    outline = NaritaColors.AdminBorder,
    outlineVariant = NaritaColors.AdminBorder,
    error = NaritaColors.StatusErrorFg,
    onError = Color.White,
    errorContainer = NaritaColors.StatusErrorBg,
    onErrorContainer = NaritaColors.StatusErrorFg,
)

private val AdminDarkColorScheme = darkColorScheme(
    primary = NaritaColors.AdminAccentLight,
    onPrimary = Color(0xFF280306),
    primaryContainer = NaritaColors.StoreBlushDark,
    onPrimaryContainer = NaritaColors.AdminInkDark,
    secondary = NaritaColors.AdminInkDark,
    onSecondary = NaritaColors.AdminBackgroundDark,
    secondaryContainer = NaritaColors.AdminSoftDark,
    onSecondaryContainer = NaritaColors.AdminInkDark,
    background = NaritaColors.AdminBackgroundDark,
    onBackground = NaritaColors.AdminInkDark,
    surface = NaritaColors.AdminSurfaceDark,
    surfaceContainer = NaritaColors.AdminSurfaceDark,
    onSurface = NaritaColors.AdminInkDark,
    surfaceVariant = NaritaColors.AdminSoftDark,
    onSurfaceVariant = NaritaColors.AdminMutedDark,
    outline = NaritaColors.AdminBorderDark,
    outlineVariant = NaritaColors.AdminBorderDark,
    error = Color(0xFFFCA5A5),
    onError = Color(0xFF450A0A),
    errorContainer = Color(0xFF5C1717),
    onErrorContainer = Color(0xFFFEE2E2),
)

@Composable
fun NaritaStorefrontTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    val extended = if (darkTheme) {
        NaritaExtendedColors(
            isDark = true,
            softSurface = NaritaColors.StoreSoftDark,
            goldSoft = NaritaColors.StoreGoldSoftDark,
            sun = NaritaColors.StoreSunDark,
            whatsApp = NaritaColors.StoreWhatsAppDark,
            focus = NaritaColors.StoreFocusDark,
            heroGradient = NaritaColors.StoreHeroGradientDark,
            basketPill = NaritaColors.StoreBasketDark,
        )
    } else {
        NaritaExtendedColors(
            isDark = false,
            softSurface = NaritaColors.StoreSoftLight,
            goldSoft = NaritaColors.StoreGoldSoftLight,
            sun = NaritaColors.StoreSunLight,
            whatsApp = NaritaColors.StoreWhatsAppLight,
            focus = NaritaColors.StoreFocusLight,
            heroGradient = NaritaColors.StoreHeroGradientLight,
            basketPill = NaritaColors.StoreBasketDark,
        )
    }

    ProvideHigMotionPreferences {
        CompositionLocalProvider(LocalNaritaColors provides extended) {
            MaterialTheme(
                shapes = NaritaShapes,
                colorScheme = if (darkTheme) StorefrontDarkColorScheme else StorefrontLightColorScheme,
                typography = NaritaTypography.copy(displaySmall = NaritaTypography.displaySmall.copy(
                    fontFamily = FontFamily.SansSerif,
                    fontWeight = FontWeight.ExtraBold,
                )),
                content = content,
            )
        }
    }
}

@Composable
fun NaritaAdminTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    val extended = NaritaExtendedColors(
        isDark = darkTheme,
        softSurface = if (darkTheme) NaritaColors.AdminSoftDark else NaritaColors.AdminSoft,
        goldSoft = NaritaColors.StoreGoldSoftLight,
        sun = NaritaColors.StoreSunLight,
        whatsApp = if (darkTheme) NaritaColors.StoreWhatsAppDark else NaritaColors.StoreWhatsAppLight,
        focus = if (darkTheme) NaritaColors.AdminAccentLight else NaritaColors.AdminAccent,
        heroGradient = NaritaColors.AdminHeaderGradient,
        basketPill = NaritaColors.AdminInk,
    )

    ProvideHigMotionPreferences {
        CompositionLocalProvider(LocalNaritaColors provides extended) {
            MaterialTheme(
                shapes = NaritaShapes,
                colorScheme = if (darkTheme) AdminDarkColorScheme else AdminLightColorScheme,
                typography = NaritaTypography,
                content = content,
            )
        }
    }
}
