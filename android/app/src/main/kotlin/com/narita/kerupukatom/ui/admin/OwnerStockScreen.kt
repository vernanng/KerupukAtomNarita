package com.narita.kerupukatom.ui.admin

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator.formatWeightEn
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.state.OwnerUiState
import com.narita.kerupukatom.ui.theme.LocalNaritaColors
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

@Composable
fun OwnerStockScreen(
    ownerState: OwnerUiState,
    onStepStock: (String, Long) -> Unit,
    onResetDraft: () -> Unit,
    onSaveStock: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val baselineStock = ownerState.adminOverview.stock
    val drafts = ownerState.stockDraft
    val saving = ownerState.stockSaving
    val isDark = LocalNaritaColors.current.isDark

    val draftTotalGrams = remember(baselineStock, drafts) {
        baselineStock.sumOf { line -> drafts[line.key]?.desiredGrams ?: line.grams }
    }
    val changedCount = drafts.size

    Box(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item(key = "stock_header") {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Online Stock",
                            style = MaterialTheme.typography.headlineSmall,
                            color = MaterialTheme.colorScheme.onBackground,
                        )
                        Text(
                            text = "Unreserved stock for online orders. Stepper numbers count 500 g packs.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    StatusPill(
                        text = "${formatWeightEn(draftTotalGrams)} total",
                        tone = PillTone.NEUTRAL,
                    )
                }
            }

            if (ownerState.stockBannerMessage != null) {
                item(key = "stock_banner") {
                    val isErr = ownerState.stockBannerIsError
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(14.dp),
                        color = when {
                            isErr && isDark -> NaritaColors.StatusErrorBgDark
                            isErr -> NaritaColors.StatusErrorBg
                            isDark -> NaritaColors.StatusSuccessBgDark
                            else -> NaritaColors.StatusSuccessBg
                        },
                        contentColor = when {
                            isErr && isDark -> NaritaColors.StatusErrorFgDark
                            isErr -> NaritaColors.StatusErrorFg
                            isDark -> NaritaColors.StatusSuccessFgDark
                            else -> NaritaColors.StatusSuccessFg
                        },
                    ) {
                        Text(
                            text = ownerState.stockBannerMessage,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.padding(14.dp),
                        )
                    }
                }
            }

            if (baselineStock.isEmpty()) {
                item(key = "stock_empty") {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(18.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                    ) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(24.dp),
                            horizontalAlignment = Alignment.CenterHorizontally,
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            Icon(
                                painter = painterResource(id = R.drawable.ic_inventory),
                                contentDescription = null,
                                tint = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.size(32.dp),
                            )
                            Text(
                                text = "Online stock is unavailable.",
                                style = MaterialTheme.typography.titleMedium,
                            )
                            Text(
                                text = "Connect an owner session or refresh the overview to load current quantities.",
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                }
            } else {
                items(baselineStock, key = { it.key }) { line ->
                    val desiredGrams = drafts[line.key]?.desiredGrams ?: line.grams
                    val modified = line.key in drafts
                    val tone = when {
                        desiredGrams <= 0L -> PillTone.ERROR
                        desiredGrams <= 5000L -> PillTone.WARNING
                        else -> PillTone.SUCCESS
                    }
                    val levelLabel = when {
                        desiredGrams <= 0L -> "Sold out · 0 kg"
                        desiredGrams <= 5000L -> "Low · ${formatWeightEn(desiredGrams)}"
                        else -> "In stock · ${formatWeightEn(desiredGrams)}"
                    }

                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(18.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(
                            width = if (modified) 1.5.dp else 1.dp,
                            color = if (modified) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline,
                        ),
                    ) {
                        Column(
                            modifier = Modifier.padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.spacedBy(12.dp),
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Image(
                                    painter = painterResource(id = naritaVariantDrawable(line.key)),
                                    contentDescription = line.name,
                                    contentScale = ContentScale.Crop,
                                    modifier = Modifier
                                        .size(56.dp)
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(MaterialTheme.colorScheme.surfaceVariant),
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = line.name,
                                        style = MaterialTheme.typography.titleMedium,
                                    )
                                    Text(
                                        text = if (modified) "Current saved: ${formatWeightEn(line.grams)} → ${formatWeightEn(desiredGrams)}"
                                        else "Saved stock: ${formatWeightEn(line.grams)}",
                                        style = MaterialTheme.typography.bodySmall.tabular(),
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                StatusPill(text = levelLabel, tone = tone)
                            }

                            NaritaQuantityStepper(
                                count = desiredGrams / 500L,
                                unitLabel = "half-kilogram packs",
                                centerDisplay = formatWeightEn(desiredGrams),
                                variantName = line.name,
                                onDelta = { delta -> onStepStock(line.key, delta) },
                                canIncrement = !saving,
                                canDecrement = !saving,
                            )
                        }
                    }
                }
            }
        }

        Surface(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth(),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
            shadowElevation = 8.dp,
        ) {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(2.dp),
                ) {
                    Text(
                        text = when {
                            changedCount == 0 -> "No unsaved edits"
                            !ownerState.canSaveStockDraft -> "Refresh stock to save these edits"
                            else -> "$changedCount ${if (changedCount == 1) "variety" else "varieties"} changed"
                        },
                        style = MaterialTheme.typography.titleSmall.tabular(),
                    )
                    if (changedCount > 0) {
                        TextButton(
                            onClick = onResetDraft,
                            enabled = !saving,
                            modifier = Modifier.heightIn(min = 48.dp),
                            contentPadding = PaddingValues(horizontal = 0.dp, vertical = 4.dp),
                        ) {
                            Text("Discard changes", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                }
                Spacer(modifier = Modifier.width(8.dp))
                Button(
                    onClick = onSaveStock,
                    enabled = ownerState.canSaveStockDraft && !saving,
                    modifier = Modifier.heightIn(min = 48.dp),
                    shape = RoundedCornerShape(14.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary,
                    ),
                ) {
                    Text(
                        text = if (saving) "Saving..." else "Save stock changes",
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                    )
                }
            }
        }
    }
}
