package com.narita.kerupukatom.ui.theme

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Shapes
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color
import com.narita.kerupukatom.ui.components.ProvideHigMotionPreferences

private val NaritaShapes = Shapes(
    extraSmall = RoundedCornerShape(14.dp),
    small = RoundedCornerShape(16.dp),
    large = RoundedCornerShape(24.dp),
    extraLarge = RoundedCornerShape(32.dp),
)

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

@Composable
fun NaritaStorefrontTheme(content: @Composable () -> Unit) {
    ProvideHigMotionPreferences {
        MaterialTheme(
            shapes = NaritaShapes,
            colorScheme = StorefrontLightColorScheme,
            typography = NaritaTypography.copy(
                displaySmall = NaritaTypography.displaySmall.copy(
                    fontFamily = FontFamily.SansSerif,
                    fontWeight = FontWeight.ExtraBold,
                ),
            ),
            content = content,
        )
    }
}

@Composable
fun NaritaAdminTheme(content: @Composable () -> Unit) {
    ProvideHigMotionPreferences {
        MaterialTheme(
            shapes = NaritaShapes,
            colorScheme = AdminLightColorScheme,
            typography = NaritaTypography,
            content = content,
        )
    }
}
