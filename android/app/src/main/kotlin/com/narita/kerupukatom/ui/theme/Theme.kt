package com.narita.kerupukatom.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

private val StorefrontLightColorScheme = lightColorScheme(
    primary = NaritaColors.StoreRed,
    onPrimary = Color.White,
    primaryContainer = NaritaColors.StoreBlush,
    onPrimaryContainer = NaritaColors.StoreRedDark,
    secondary = NaritaColors.StoreInkLight,
    onSecondary = Color.White,
    secondaryContainer = NaritaColors.StoreSoftLight,
    onSecondaryContainer = NaritaColors.StoreInkLight,
    background = NaritaColors.StorePaperLight,
    onBackground = NaritaColors.StoreInkLight,
    surface = NaritaColors.StorePaperLight,
    onSurface = NaritaColors.StoreInkLight,
    surfaceVariant = NaritaColors.StoreSoftLight,
    onSurfaceVariant = NaritaColors.StoreMutedLight,
    outline = NaritaColors.StoreLineLight,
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
    secondaryContainer = NaritaColors.StoreSoftDark,
    onSecondaryContainer = NaritaColors.StoreInkDark,
    background = NaritaColors.StorePaperDark,
    onBackground = NaritaColors.StoreInkDark,
    surface = NaritaColors.StoreSurfaceDark,
    onSurface = NaritaColors.StoreInkDark,
    surfaceVariant = NaritaColors.StoreSoftDark,
    onSurfaceVariant = NaritaColors.StoreMutedDark,
    outline = NaritaColors.StoreLineDark,
    outlineVariant = NaritaColors.StoreLineDark,
    error = NaritaColors.StoreRedLight,
    onError = Color(0xFF280306),
    errorContainer = NaritaColors.StoreBlushDark,
    onErrorContainer = Color(0xFFFFDAD9),
)

private val AdminLightColorScheme = lightColorScheme(
    primary = NaritaColors.AdminAccent,
    onPrimary = Color.White,
    primaryContainer = Color(0xFFE7EDFF),
    onPrimaryContainer = NaritaColors.AdminInk,
    secondary = NaritaColors.AdminInk,
    onSecondary = Color.White,
    secondaryContainer = NaritaColors.AdminSoft,
    onSecondaryContainer = NaritaColors.AdminInk,
    background = NaritaColors.AdminBackground,
    onBackground = NaritaColors.AdminInk,
    surface = NaritaColors.AdminSurface,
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
    onPrimary = Color(0xFF0A1B4D),
    primaryContainer = Color(0xFF233566),
    onPrimaryContainer = NaritaColors.AdminInkDark,
    secondary = NaritaColors.AdminInkDark,
    onSecondary = NaritaColors.AdminBackgroundDark,
    secondaryContainer = NaritaColors.AdminSoftDark,
    onSecondaryContainer = NaritaColors.AdminInkDark,
    background = NaritaColors.AdminBackgroundDark,
    onBackground = NaritaColors.AdminInkDark,
    surface = NaritaColors.AdminSurfaceDark,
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
    MaterialTheme(
        colorScheme = if (darkTheme) StorefrontDarkColorScheme else StorefrontLightColorScheme,
        typography = NaritaTypography,
        content = content,
    )
}

@Composable
fun NaritaAdminTheme(
    darkTheme: Boolean = isSystemInDarkTheme(),
    content: @Composable () -> Unit,
) {
    MaterialTheme(
        colorScheme = if (darkTheme) AdminDarkColorScheme else AdminLightColorScheme,
        typography = NaritaTypography,
        content = content,
    )
}
