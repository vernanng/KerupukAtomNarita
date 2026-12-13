package com.narita.kerupukatom.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

enum class PillTone {
    SUCCESS,
    WARNING,
    ERROR,
    NEUTRAL,
}

@DrawableRes
fun naritaVariantDrawable(variantKey: String): Int =
    when (variantKey) {
        "bulat" -> R.drawable.varian_bulat
        "warna-warni-bulat", "warna-warna-bulat" -> R.drawable.varian_warna_warni_bulat
        "panjang" -> R.drawable.varian_panjang
        "warna-warni-panjang" -> R.drawable.varian_warna_warni_panjang
        else -> R.drawable.varian_bulat
    }

@Composable
fun StatusPill(
    text: String,
    tone: PillTone,
    modifier: Modifier = Modifier,
) {
    val (bg, fg) = when (tone) {
        PillTone.SUCCESS -> NaritaColors.StatusSuccessBg to NaritaColors.StatusSuccessFg
        PillTone.WARNING -> NaritaColors.StatusWarningBg to NaritaColors.StatusWarningFg
        PillTone.ERROR -> NaritaColors.StatusErrorBg to NaritaColors.StatusErrorFg
        PillTone.NEUTRAL -> NaritaColors.StatusNeutralBg to NaritaColors.StatusNeutralFg
    }
    Surface(
        modifier = modifier,
        color = bg,
        contentColor = fg,
        shape = RoundedCornerShape(8.dp),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
        )
    }
}

@Composable
fun NaritaQuantityStepper(
    kg: Long,
    onDelta: (Long) -> Unit,
    modifier: Modifier = Modifier,
    variantName: String = "",
    canIncrement: Boolean = true,
    canDecrement: Boolean = true,
) {
    val haptics = LocalHapticFeedback.current
    val itemSuffix = if (variantName.isNotBlank()) " $variantName" else ""
    Row(
        modifier = modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        StepperDeltaButton(
            label = "−5",
            description = "Kurangi 5 kg$itemSuffix",
            enabled = canDecrement && kg > 0L,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(-5L)
            },
            modifier = Modifier.weight(1f),
        )
        StepperDeltaButton(
            label = "−1",
            description = "Kurangi 1 kg$itemSuffix",
            enabled = canDecrement && kg > 0L,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(-1L)
            },
            modifier = Modifier.weight(1f),
        )
        Surface(
            modifier = Modifier
                .weight(1.35f)
                .heightIn(min = 48.dp)
                .semantics {
                    contentDescription = "$kg kg$itemSuffix"
                },
            shape = RoundedCornerShape(10.dp),
            color = MaterialTheme.colorScheme.surfaceVariant,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Text(
                    text = "$kg kg",
                    style = MaterialTheme.typography.labelLarge.tabular(),
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    softWrap = false,
                    modifier = Modifier.padding(horizontal = 6.dp),
                )
            }
        }
        StepperDeltaButton(
            label = "+1",
            description = "Tambah 1 kg$itemSuffix",
            enabled = canIncrement,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(1L)
            },
            modifier = Modifier.weight(1f),
        )
        StepperDeltaButton(
            label = "+5",
            description = "Tambah 5 kg$itemSuffix",
            enabled = canIncrement,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(5L)
            },
            modifier = Modifier.weight(1f),
        )
    }
}

@Composable
private fun StepperDeltaButton(
    label: String,
    description: String,
    enabled: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        modifier = modifier
            .heightIn(min = 48.dp)
            .semantics { contentDescription = description },
        shape = RoundedCornerShape(10.dp),
        border = BorderStroke(
            1.dp,
            if (enabled) MaterialTheme.colorScheme.outline else MaterialTheme.colorScheme.outline.copy(alpha = 0.45f),
        ),
        contentPadding = PaddingValues(horizontal = 4.dp, vertical = 8.dp),
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = MaterialTheme.colorScheme.surface,
            contentColor = MaterialTheme.colorScheme.onSurface,
            disabledContentColor = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.45f),
        ),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.labelLarge.tabular(),
            maxLines = 1,
            softWrap = false,
        )
    }
}

@Composable
fun FloatingBasketBar(
    totalWeightKg: Long,
    subtotalAmount: Long,
    onOpenCart: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = NaritaColors.StoreBasketDark,
        contentColor = Color.White,
        shadowElevation = 8.dp,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "$totalWeightKg kg dipilih",
                    style = MaterialTheme.typography.labelMedium.tabular(),
                    color = Color.White.copy(alpha = 0.78f),
                    maxLines = 1,
                )
                Text(
                    text = formatRupiah(subtotalAmount),
                    style = MaterialTheme.typography.titleMedium.tabular(),
                    fontWeight = FontWeight.Bold,
                    color = Color.White,
                    maxLines = 1,
                )
            }
            Button(
                onClick = onOpenCart,
                modifier = Modifier.heightIn(min = 48.dp),
                shape = RoundedCornerShape(24.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = Color.White,
                    contentColor = NaritaColors.StoreInkLight,
                ),
                contentPadding = PaddingValues(horizontal = 18.dp, vertical = 10.dp),
            ) {
                Text(
                    text = "Lihat keranjang",
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.Bold,
                    maxLines = 1,
                    softWrap = false,
                )
            }
        }
    }
}
