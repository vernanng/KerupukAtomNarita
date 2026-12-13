package com.narita.kerupukatom.ui.customer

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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.AdminPanelSettings
import androidx.compose.material.icons.outlined.LocationOn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.StorefrontResponse
import com.narita.kerupukatom.model.VariantItem
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.FloatingBasketBar
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

@Composable
fun CustomerHomeScreen(
    storefront: StorefrontResponse,
    cartQuantities: Map<String, Long>,
    isUsingLiveApi: Boolean,
    onStepVariant: (String, Long) -> Unit,
    onQuickOrderBulat: () -> Unit,
    onOpenCart: () -> Unit,
    onSwitchToOwner: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val totalWeightKg = CartCalculator.totalWeightKg(cartQuantities)
    val subtotal = CartCalculator.productSubtotal(cartQuantities, storefront.pricePerKg)
    val bulatInStock = storefront.variants.firstOrNull { it.key == "bulat" }?.inStock == true

    Box(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = 12.dp,
                bottom = if (totalWeightKg > 0L) 104.dp else 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            item {
                StorefrontHeaderBar(
                    isUsingLiveApi = isUsingLiveApi,
                    onSwitchToOwner = onSwitchToOwner,
                )
            }

            item {
                NaritaHeroCard(
                    pricePerKg = storefront.pricePerKg,
                    kantorPosMinRate = storefront.kantorPosMinRatePerKg,
                    hasCartItems = totalWeightKg > 0L,
                    bulatInStock = bulatInStock,
                    onQuickOrder = onQuickOrderBulat,
                    onOpenCart = onOpenCart,
                )
            }

            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.Bottom,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            text = "Produk Kami",
                            style = MaterialTheme.typography.headlineSmall,
                            color = MaterialTheme.colorScheme.onBackground,
                        )
                        Text(
                            text = "Kemasan 500 g · Harga per kilogram",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Spacer(modifier = Modifier.width(8.dp))
                    Text(
                        text = "${formatRupiah(storefront.pricePerKg)}/kg",
                        style = MaterialTheme.typography.titleSmall.tabular(),
                        color = MaterialTheme.colorScheme.primary,
                    )
                }
            }

            items(storefront.variants, key = { it.key }) { variant ->
                VariantProductCard(
                    variant = variant,
                    pricePerKg = storefront.pricePerKg,
                    quantityKg = cartQuantities[variant.key] ?: 0L,
                    onDelta = { delta -> onStepVariant(variant.key, delta) },
                )
            }

            item {
                StoreFooterSummaryCard(storefront = storefront)
            }
        }

        if (totalWeightKg > 0L) {
            FloatingBasketBar(
                totalWeightKg = totalWeightKg,
                subtotalAmount = subtotal,
                onOpenCart = onOpenCart,
                modifier = Modifier
                    .align(Alignment.BottomCenter)
                    .padding(horizontal = 16.dp, vertical = 12.dp),
            )
        }
    }
}

@Composable
private fun StorefrontHeaderBar(
    isUsingLiveApi: Boolean,
    onSwitchToOwner: () -> Unit,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Row(
            modifier = Modifier.weight(1f),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Image(
                painter = painterResource(id = R.drawable.ic_narita_mark),
                contentDescription = "Logo Narita",
                modifier = Modifier
                    .size(34.dp)
                    .clip(RoundedCornerShape(8.dp)),
            )
            Column {
                Text(
                    text = "Narita",
                    style = MaterialTheme.typography.titleLarge,
                    color = MaterialTheme.colorScheme.onBackground,
                )
                Text(
                    text = if (isUsingLiveApi) "Moro · Tersambung" else "Moro · Kep. Riau",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        Surface(
            onClick = onSwitchToOwner,
            shape = RoundedCornerShape(24.dp),
            color = MaterialTheme.colorScheme.surfaceVariant,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
            modifier = Modifier.heightIn(min = 48.dp),
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(
                    imageVector = Icons.Outlined.AdminPanelSettings,
                    contentDescription = null,
                    modifier = Modifier.size(16.dp),
                    tint = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = "Pemilik",
                    style = MaterialTheme.typography.labelMedium,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                )
            }
        }
    }
}

@Composable
private fun NaritaHeroCard(
    pricePerKg: Long,
    kantorPosMinRate: Long,
    hasCartItems: Boolean,
    bulatInStock: Boolean,
    onQuickOrder: () -> Unit,
    onOpenCart: () -> Unit,
) {
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(24.dp))
            .background(Brush.linearGradient(NaritaColors.StoreHeroGradient))
            .padding(20.dp),
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Text(
                    text = "MORO · KEPULAUAN RIAU",
                    style = MaterialTheme.typography.labelSmall,
                    color = Color.White.copy(alpha = 0.92f),
                    modifier = Modifier.weight(1f),
                )
                Surface(
                    shape = RoundedCornerShape(999.dp),
                    color = Color.White.copy(alpha = 0.95f),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 8.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(4.dp),
                    ) {
                        Image(
                            painter = painterResource(id = R.drawable.halal_mark),
                            contentDescription = "Halal",
                            modifier = Modifier.size(16.dp),
                        )
                        Text(
                            text = "Ikan Tenggiri Asli",
                            style = MaterialTheme.typography.labelSmall,
                            color = NaritaColors.StoreInkLight,
                        )
                    }
                }
            }

            Text(
                text = "Kerupuk Atom Narita",
                style = MaterialTheme.typography.displaySmall,
                color = Color.White,
            )

            Text(
                text = "Gurih renyah khas Pulau Moro. Ambil gratis di toko atau kirim via Kantor Pos ke 38 provinsi mulai ${formatRupiah(kantorPosMinRate)}/kg.",
                style = MaterialTheme.typography.bodyMedium,
                color = Color(0xFFFFF5F5),
            )

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                val ctaEnabled = hasCartItems || bulatInStock
                Button(
                    onClick = if (hasCartItems) onOpenCart else onQuickOrder,
                    enabled = ctaEnabled,
                    modifier = Modifier.heightIn(min = 48.dp),
                    shape = RoundedCornerShape(24.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = Color.White,
                        contentColor = NaritaColors.StoreInkLight,
                        disabledContainerColor = Color.White.copy(alpha = 0.5f),
                        disabledContentColor = NaritaColors.StoreInkLight.copy(alpha = 0.65f),
                    ),
                    contentPadding = PaddingValues(horizontal = 20.dp, vertical = 12.dp),
                ) {
                    Text(
                        text = when {
                            hasCartItems -> "Lanjutkan pesanan"
                            bulatInStock -> "Pesan 1 kg Bulat"
                            else -> "Bulat stok habis"
                        },
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                    )
                }

                Column(horizontalAlignment = Alignment.End) {
                    Text(
                        text = formatRupiah(pricePerKg),
                        style = MaterialTheme.typography.titleMedium.tabular(),
                        fontWeight = FontWeight.Bold,
                        color = Color.White,
                    )
                    Text(
                        text = "per kilogram",
                        style = MaterialTheme.typography.bodySmall,
                        color = Color.White.copy(alpha = 0.85f),
                    )
                }
            }
        }
    }
}

@Composable
private fun VariantProductCard(
    variant: VariantItem,
    pricePerKg: Long,
    quantityKg: Long,
    onDelta: (Long) -> Unit,
) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(
            width = if (quantityKg > 0L) 1.5.dp else 1.dp,
            color = if (quantityKg > 0L) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline,
        ),
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Image(
                    painter = painterResource(id = naritaVariantDrawable(variant.key)),
                    contentDescription = variant.name,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .size(84.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(MaterialTheme.colorScheme.surfaceVariant),
                )

                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Text(
                            text = variant.name,
                            style = MaterialTheme.typography.titleMedium,
                            color = MaterialTheme.colorScheme.onSurface,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis,
                            modifier = Modifier.weight(1f),
                        )
                        Spacer(modifier = Modifier.width(8.dp))
                        // Customer storefront never exposes exact online stock kg counts.
                        StatusPill(
                            text = if (variant.inStock) "Tersedia" else "Stok habis",
                            tone = if (variant.inStock) PillTone.SUCCESS else PillTone.ERROR,
                        )
                    }

                    Text(
                        text = variant.color,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        maxLines = 2,
                        overflow = TextOverflow.Ellipsis,
                    )

                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = "${formatRupiah(pricePerKg)}/kg",
                            style = MaterialTheme.typography.titleSmall.tabular(),
                            color = MaterialTheme.colorScheme.primary,
                        )
                        if (quantityKg > 0L) {
                            Text(
                                text = "· ${formatRupiah(quantityKg * pricePerKg)}",
                                style = MaterialTheme.typography.labelMedium.tabular(),
                                color = MaterialTheme.colorScheme.onSurface,
                            )
                        }
                    }
                }
            }

            NaritaQuantityStepper(
                kg = quantityKg,
                variantName = variant.name,
                onDelta = onDelta,
                canIncrement = variant.inStock,
                canDecrement = true,
            )
        }
    }
}

@Composable
private fun StoreFooterSummaryCard(storefront: StorefrontResponse) {
    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(16.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Row(
            modifier = Modifier.padding(14.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.Top,
        ) {
            Icon(
                imageVector = Icons.Outlined.LocationOn,
                contentDescription = null,
                tint = MaterialTheme.colorScheme.primary,
                modifier = Modifier.size(20.dp),
            )
            Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(
                    text = storefront.shop.name,
                    style = MaterialTheme.typography.titleSmall,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = "${storefront.shop.street} · ${storefront.shop.area}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = "Ambil gratis di toko Moro · Kantor Pos (Pos Reguler) 1–50 kg",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}
