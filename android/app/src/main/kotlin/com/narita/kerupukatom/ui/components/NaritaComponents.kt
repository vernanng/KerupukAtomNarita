package com.narita.kerupukatom.ui.components

import androidx.annotation.DrawableRes
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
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
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.formatCompactRupiah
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
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(4.dp),
            horizontalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            PackOptionChip(
                pack = PackSize.PACK_500G,
                priceLabel = formatCompactRupiah(pricePer500g),
                selected = selectedPack == PackSize.PACK_500G,
                inStock = inStock500g,
                onClick = {
                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onSelectPack(PackSize.PACK_500G)
                },
                modifier = Modifier.weight(1f),
            )
            PackOptionChip(
                pack = PackSize.PACK_1KG,
                priceLabel = formatCompactRupiah(pricePerKg),
                selected = selectedPack == PackSize.PACK_1KG,
                inStock = inStock1Kg,
                onClick = {
                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                    onSelectPack(PackSize.PACK_1KG)
                },
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun PackOptionChip(
    pack: PackSize,
    priceLabel: String,
    selected: Boolean,
    inStock: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val bgColor by animateColorAsState(
        targetValue = if (selected) MaterialTheme.colorScheme.surface else Color.Transparent,
        animationSpec = naritaStandardSpring(),
        label = "pack_bg",
    )
    Surface(
        modifier = modifier
            .heightIn(min = 48.dp)
            .higPressScale(interactionSource, pressedScale = 0.98f)
            .clip(RoundedCornerShape(10.dp))
            .semantics {
                this.selected = selected
                contentDescription = "Kemasan ${pack.label} $priceLabel" + if (!inStock) " stok habis" else ""
            }
            .clickable(
                interactionSource = interactionSource,
                indication = null,
                role = Role.RadioButton,
                onClick = onClick,
            ),
        shape = RoundedCornerShape(10.dp),
        color = bgColor,
        shadowElevation = if (selected) 2.dp else 0.dp,
        border = if (selected) BorderStroke(1.dp, MaterialTheme.colorScheme.primary.copy(alpha = 0.35f)) else null,
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.Center,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = "${pack.label} · $priceLabel",
                style = MaterialTheme.typography.labelMedium.tabular(),
                fontWeight = if (selected) FontWeight.Bold else FontWeight.Medium,
                color = when {
                    !inStock -> MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.65f)
                    selected -> MaterialTheme.colorScheme.primary
                    else -> MaterialTheme.colorScheme.onSurface
                },
                maxLines = 1,
                softWrap = false,
            )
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
                    contentDescription = "$centerDisplay$itemSuffix"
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
                    maxLines = 1,
                    softWrap = false,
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
        color = basketColor.copy(alpha = 0.96f),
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
                    color = Color(0xFFF4D675),
                    maxLines = 1,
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
                        maxLines = 1,
                    )
                }
            }
            Button(
                onClick = onOpenCart,
                interactionSource = ctaInteraction,
                modifier = Modifier
                    .heightIn(min = 48.dp)
                    .higPressScale(ctaInteraction),
                shape = RoundedCornerShape(24.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = NaritaColors.StoreSunLight,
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
