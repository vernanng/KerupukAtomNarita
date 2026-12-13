package com.narita.kerupukatom.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.selection.selectableGroup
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
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.theme.LocalNaritaColors
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

enum class PillTone {
    SUCCESS,
    WARNING,
    ERROR,
    NEUTRAL,
    INFO,
}

@DrawableRes
fun naritaVariantDrawable(variantKey: String): Int =
    when (CartCalculator.canonicalSlug(variantKey)) {
        "bulat" -> R.drawable.varian_bulat
        "warna-warni-bulat" -> R.drawable.varian_warna_warni_bulat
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
    val isDark = LocalNaritaColors.current.isDark
    val (bg, fg) = when (tone) {
        PillTone.SUCCESS -> if (isDark) NaritaColors.StatusSuccessBgDark to NaritaColors.StatusSuccessFgDark else NaritaColors.StatusSuccessBg to NaritaColors.StatusSuccessFg
        PillTone.WARNING -> if (isDark) NaritaColors.StatusWarningBgDark to NaritaColors.StatusWarningFgDark else NaritaColors.StatusWarningBg to NaritaColors.StatusWarningFg
        PillTone.ERROR -> if (isDark) NaritaColors.StatusErrorBgDark to NaritaColors.StatusErrorFgDark else NaritaColors.StatusErrorBg to NaritaColors.StatusErrorFg
        PillTone.NEUTRAL -> if (isDark) NaritaColors.StatusNeutralBgDark to NaritaColors.StatusNeutralFgDark else NaritaColors.StatusNeutralBg to NaritaColors.StatusNeutralFg
        PillTone.INFO -> if (isDark) NaritaColors.StatusInfoBgDark to NaritaColors.StatusInfoFgDark else NaritaColors.StatusInfoBg to NaritaColors.StatusInfoFg
    }
    Surface(
        modifier = modifier,
        color = bg,
        contentColor = fg,
        shape = RoundedCornerShape(999.dp),
    ) {
        Text(
            text = text,
            style = MaterialTheme.typography.labelMedium,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp),
        )
    }
}

@Composable
fun PackSizeSegmentedControl(
    selectedPack: PackSize,
    pricePer500g: Long,
    pricePerKg: Long,
    inStock500g: Boolean,
    inStock1Kg: Boolean,
    onSelectPack: (PackSize) -> Unit,
    modifier: Modifier = Modifier,
) {
    val haptics = LocalHapticFeedback.current
    Row(
        modifier = modifier.fillMaxWidth().selectableGroup(),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        PackSize.entries.forEach { pack ->
            val small = pack == PackSize.PACK_500G
            val available = if (small) inStock500g else inStock1Kg
            val price = formatRupiah(if (small) pricePer500g else pricePerKg)
            val active = selectedPack == pack
            Surface(
                selected = active,
                onClick = {
                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onSelectPack(pack)
                },
                modifier = Modifier.weight(1f).heightIn(min = 56.dp).semantics {
                    role = Role.RadioButton
                    contentDescription = "Kemasan ${pack.label} " + if (available) price else "stok habis"
                },
                shape = when {
                    active -> RoundedCornerShape(28.dp)
                    small -> RoundedCornerShape(24.dp, 8.dp, 8.dp, 24.dp)
                    else -> RoundedCornerShape(8.dp, 24.dp, 24.dp, 8.dp)
                },
                color = if (active) MaterialTheme.colorScheme.primaryContainer else MaterialTheme.colorScheme.surfaceVariant,
                contentColor = if (active) MaterialTheme.colorScheme.onPrimaryContainer else MaterialTheme.colorScheme.onSurfaceVariant,
                border = if (active) BorderStroke(1.5.dp, MaterialTheme.colorScheme.primary) else null,
            ) {
                Column(
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 6.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.Center,
                ) {
                    Text(pack.label, style = MaterialTheme.typography.titleSmall)
                    Text(if (available) price else "Stok habis", style = MaterialTheme.typography.labelMedium.tabular())
                }
            }
        }
    }
}

@Composable
fun NaritaQuantityStepper(
    count: Long,
    unitLabel: String,
    onDelta: (Long) -> Unit,
    modifier: Modifier = Modifier,
    variantName: String = "",
    centerDisplay: String = "$count $unitLabel",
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
            description = "Kurangi 5 $unitLabel$itemSuffix",
            enabled = canDecrement && count > 0L,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(-5L)
            },
            modifier = Modifier.weight(1f),
        )
        StepperDeltaButton(
            label = "−1",
            description = "Kurangi 1 $unitLabel$itemSuffix",
            enabled = canDecrement && count > 0L,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(-1L)
            },
            modifier = Modifier.weight(1f),
        )
        Surface(
            modifier = Modifier
                .weight(1.45f)
                .heightIn(min = 48.dp)
                .semantics {
                    contentDescription = if (centerDisplay == count.toString()) "$count $unitLabel$itemSuffix" else "$centerDisplay$itemSuffix"
                },
            shape = RoundedCornerShape(12.dp),
            color = MaterialTheme.colorScheme.surfaceVariant,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
        ) {
            Box(contentAlignment = Alignment.Center) {
                Text(
                    text = centerDisplay,
                    style = MaterialTheme.typography.labelLarge.tabular(),
                    fontWeight = FontWeight.Bold,
                    color = MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.padding(horizontal = 6.dp),
                )
            }
        }
        StepperDeltaButton(
            label = "+1",
            description = "Tambah 1 $unitLabel$itemSuffix",
            enabled = canIncrement,
            onClick = {
                haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                onDelta(1L)
            },
            modifier = Modifier.weight(1f),
        )
        StepperDeltaButton(
            label = "+5",
            description = "Tambah 5 $unitLabel$itemSuffix",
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
    val interactionSource = remember { MutableInteractionSource() }
    OutlinedButton(
        onClick = onClick,
        enabled = enabled,
        interactionSource = interactionSource,
        modifier = modifier
            .heightIn(min = 48.dp)
            .higPressScale(interactionSource, enabled = enabled, pressedScale = 0.95f)
            .semantics { contentDescription = description },
        shape = RoundedCornerShape(12.dp),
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
    totalWeightGrams: Long,
    subtotalAmount: Long,
    onOpenCart: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val ctaInteraction = remember { MutableInteractionSource() }
    val basketColor = LocalNaritaColors.current.basketPill
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(22.dp),
        color = basketColor,
        contentColor = Color.White,
        border = BorderStroke(1.dp, Color(0xFFFFF9EC).copy(alpha = 0.16f)),
        shadowElevation = 10.dp,
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = "${CartCalculator.formatWeightId(totalWeightGrams)} dipilih",
                    style = MaterialTheme.typography.labelMedium.tabular(),
                    color = NaritaColors.StoreBlush,
                )
                AnimatedContent(
                    targetState = subtotalAmount,
                    transitionSpec = { fadeIn() togetherWith fadeOut() },
                    label = "basket_subtotal",
                ) { amount ->
                    Text(
                        text = formatRupiah(amount),
                        style = MaterialTheme.typography.titleMedium.tabular(),
                        fontWeight = FontWeight.Bold,
                        color = Color.White,
                    )
                }
            }
            Button(
                onClick = onOpenCart,
                interactionSource = ctaInteraction,
                modifier = Modifier
                    .weight(1f, fill = false)
                    .heightIn(min = 48.dp)
                    .higPressScale(ctaInteraction),
                shape = RoundedCornerShape(24.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = Color.White,
                    contentColor = NaritaColors.StoreInkLight,
                ),
                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
            ) {
                Text(
                    text = "Lihat keranjang",
                    textAlign = TextAlign.Center,
                    style = MaterialTheme.typography.labelLarge,
                    fontWeight = FontWeight.Bold,
                )
            }
        }
    }
}
