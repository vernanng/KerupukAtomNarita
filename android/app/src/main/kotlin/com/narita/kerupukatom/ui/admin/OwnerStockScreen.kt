package com.narita.kerupukatom.ui.admin

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.model.AdminStockLine
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

@Composable
fun OwnerStockScreen(
    baselineStock: List<AdminStockLine>,
    draftQuantities: Map<String, Long>,
    saving: Boolean,
    bannerMessage: String?,
    bannerIsError: Boolean,
    onStepStock: (String, Long) -> Unit,
    onResetDraft: () -> Unit,
    onSaveStock: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val draftTotalKg = baselineStock.sumOf { line -> draftQuantities[line.key] ?: line.kg }
    val changedCount = baselineStock.count { line -> (draftQuantities[line.key] ?: line.kg) != line.kg }

    Box(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column {
                        Text(
                            text = "Online Stock",
                            style = MaterialTheme.typography.headlineSmall,
                            color = MaterialTheme.colorScheme.onBackground,
                        )
                        Text(
                            text = "Unreserved whole kilograms available for online orders",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    StatusPill(
                        text = "$draftTotalKg kg total",
                        tone = PillTone.NEUTRAL,
                    )
                }
            }

            if (bannerMessage != null) {
                item {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(14.dp),
                        color = if (bannerIsError) NaritaColors.StatusErrorBg else NaritaColors.StatusSuccessBg,
                        contentColor = if (bannerIsError) NaritaColors.StatusErrorFg else NaritaColors.StatusSuccessFg,
                    ) {
                        Text(
                            text = bannerMessage,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                            modifier = Modifier.padding(14.dp),
                        )
                    }
                }
            }

            items(baselineStock, key = { it.key }) { line ->
                val desiredKg = draftQuantities[line.key] ?: line.kg
                val modified = desiredKg != line.kg
                val tone = when {
                    desiredKg <= 0L -> PillTone.ERROR
                    desiredKg <= 5L -> PillTone.WARNING
                    else -> PillTone.SUCCESS
                }
                val levelLabel = when {
                    desiredKg <= 0L -> "Sold out · 0 kg"
                    desiredKg <= 5L -> "Low · $desiredKg kg"
                    else -> "In stock · $desiredKg kg"
                }

                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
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
                                    text = if (modified) "Current saved: ${line.kg} kg → $desiredKg kg"
                                    else "Saved stock: ${line.kg} kg",
                                    style = MaterialTheme.typography.bodySmall.tabular(),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            StatusPill(text = levelLabel, tone = tone)
                        }

                        NaritaQuantityStepper(
                            kg = desiredKg,
                            onDelta = { delta -> onStepStock(line.key, delta) },
                            enabled = !saving,
                        )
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
                Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        text = if (changedCount == 0) "No unsaved edits"
                        else "$changedCount ${if (changedCount == 1) "variety" else "varieties"} changed",
                        style = MaterialTheme.typography.titleSmall.tabular(),
                    )
                    if (changedCount > 0) {
                        TextButton(
                            onClick = onResetDraft,
                            modifier = Modifier.heightIn(min = 32.dp),
                            contentPadding = PaddingValues(horizontal = 0.dp, vertical = 2.dp),
                        ) {
                            Text("Discard changes", style = MaterialTheme.typography.labelMedium)
                        }
                    }
                }
                Button(
                    onClick = onSaveStock,
                    enabled = changedCount > 0 && !saving,
                    modifier = Modifier.heightIn(min = 48.dp),
                    shape = RoundedCornerShape(12.dp),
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
