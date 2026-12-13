package com.narita.kerupukatom.ui.customer

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.PagerDefaults
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.StorefrontResponse
import com.narita.kerupukatom.model.VariantItem
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.FloatingBasketBar
import com.narita.kerupukatom.ui.components.LocalReducedMotion
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PackSizeSegmentedControl
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.higPressScale
import com.narita.kerupukatom.ui.components.naritaMomentumSpring
import com.narita.kerupukatom.ui.components.naritaStandardSpring
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.state.StorefrontUiState
import com.narita.kerupukatom.ui.theme.LocalNaritaColors
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.NaritaDisplayFontFamily
import com.narita.kerupukatom.ui.theme.tabular
import kotlinx.collections.immutable.ImmutableMap
import kotlin.math.absoluteValue

@Composable
fun CustomerHomeScreen(
    storefrontState: StorefrontUiState,
    packQuantities: ImmutableMap<String, Long>,
    onStepPackVariant: (String, PackSize, Long) -> Unit,
    onQuickOrderBulat: () -> Unit,
    onOpenCart: () -> Unit,
    onSwitchToOwner: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val storefront = storefrontState.storefront
    val totalWeightGrams = remember(packQuantities) { CartCalculator.totalWeightGrams(packQuantities) }
    val subtotal = remember(packQuantities, storefront.pricePerKg, storefront.pricePer500g) {
        CartCalculator.productSubtotal(packQuantities, storefront.pricePerKg, storefront.pricePer500g)
    }
    val bulatVariant = remember(storefront.variants) {
        storefront.variants.firstOrNull { it.key == "bulat" }
    }
    val bulatInStock = bulatVariant?.inStock1Kg == true || bulatVariant?.inStock500g == true

    Box(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = 12.dp,
                bottom = if (totalWeightGrams > 0L) 108.dp else 24.dp,
            ),
            verticalArrangement = Arrangement.spacedBy(16.dp),
        ) {
            item(key = "header") {
                StorefrontHeaderBar(
                    isUsingLiveApi = storefrontState.isUsingLiveApi,
                    servedFromCache = storefrontState.servedFromCache,
                    onSwitchToOwner = onSwitchToOwner,
                )
            }

            item(key = "hero") {
                NaritaSunlitHeroCard(
                    storefront = storefront,
                    hasCartItems = totalWeightGrams > 0L,
                    bulatInStock = bulatInStock,
                    bulatPrefer1Kg = bulatVariant?.inStock1Kg == true,
                    onQuickOrder = onQuickOrderBulat,
                    onOpenCart = onOpenCart,
                )
            }

            item(key = "catalog_heading") {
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
                            text = "Ikan tenggiri asli · Pilih kemasan 500 g atau 1 kg",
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
                val count500g = packQuantities[CartCalculator.packKey(variant.key, PackSize.PACK_500G)] ?: 0L
                val count1Kg = packQuantities[CartCalculator.packKey(variant.key, PackSize.PACK_1KG)] ?: 0L
                VariantProductCard(
                    variant = variant,
                    pricePerKg = storefront.pricePerKg,
                    pricePer500g = storefront.pricePer500g,
                    count500g = count500g,
                    count1Kg = count1Kg,
                    onDeltaPack = { packSize, delta -> onStepPackVariant(variant.key, packSize, delta) },
                )
            }

            item(key = "grosir_heritage") {
                MoroHeritageAndGrosirCard(storefront = storefront)
            }
        }

        AnimatedVisibility(
            visible = totalWeightGrams > 0L,
            enter = slideInVertically(animationSpec = naritaStandardSpring()) { it } + fadeIn(),
            exit = slideOutVertically(animationSpec = naritaStandardSpring()) { it } + fadeOut(),
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .padding(horizontal = 16.dp, vertical = 12.dp),
        ) {
            FloatingBasketBar(
                totalWeightGrams = totalWeightGrams,
                subtotalAmount = subtotal,
                onOpenCart = onOpenCart,
            )
        }
    }
}

@Composable
private fun StorefrontHeaderBar(
    isUsingLiveApi: Boolean,
    servedFromCache: Boolean,
    onSwitchToOwner: () -> Unit,
) {
    val ownerInteraction = remember { MutableInteractionSource() }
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
                    .size(36.dp)
                    .clip(RoundedCornerShape(10.dp)),
            )
            Column {
                Text(
                    text = "Narita.",
                    fontFamily = NaritaDisplayFontFamily,
                    style = MaterialTheme.typography.titleLarge,
                    color = MaterialTheme.colorScheme.onBackground,
                )
                Text(
                    text = when {
                        isUsingLiveApi && servedFromCache -> "Moro · Tersimpan lokal"
                        isUsingLiveApi -> "Moro · Stok langsung"
                        else -> "Moro · Kepulauan Riau"
                    },
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }

        Surface(
            onClick = onSwitchToOwner,
            interactionSource = ownerInteraction,
            shape = RoundedCornerShape(24.dp),
            color = MaterialTheme.colorScheme.surface,
            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
            modifier = Modifier
                .heightIn(min = 48.dp)
                .higPressScale(ownerInteraction),
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 14.dp, vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                Icon(
                    painter = painterResource(id = R.drawable.ic_admin),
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
private fun NaritaSunlitHeroCard(
    storefront: StorefrontResponse,
    hasCartItems: Boolean,
    bulatInStock: Boolean,
    bulatPrefer1Kg: Boolean,
    onQuickOrder: () -> Unit,
    onOpenCart: () -> Unit,
) {
    val extended = LocalNaritaColors.current
    val reducedMotion = LocalReducedMotion.current
    val variants = storefront.variants
    val pagerState = rememberPagerState(pageCount = { variants.size.coerceAtLeast(1) })
    val ctaInteraction = remember { MutableInteractionSource() }
    val haptics = LocalHapticFeedback.current

    val heroTextPrimary = if (extended.isDark) NaritaColors.StoreInkDark else NaritaColors.StoreInkLight
    val heroTextSecondary = if (extended.isDark) NaritaColors.StoreInkDark.copy(alpha = 0.85f) else Color(0xFF5A2B16)

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(26.dp))
            .background(Brush.linearGradient(extended.heroGradient))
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
                    color = heroTextSecondary,
                    modifier = Modifier.weight(1f),
                )
                Surface(
                    shape = RoundedCornerShape(999.dp),
                    color = Color.White.copy(alpha = if (extended.isDark) 0.16f else 0.94f),
                    border = BorderStroke(1.dp, heroTextPrimary.copy(alpha = 0.14f)),
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 9.dp, vertical = 4.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(5.dp),
                    ) {
                        Image(
                            painter = painterResource(id = R.drawable.halal_mark),
                            contentDescription = "Halal",
                            modifier = Modifier.size(16.dp),
                        )
                        Text(
                            text = "Ikan Tenggiri Asli",
                            style = MaterialTheme.typography.labelSmall,
                            color = heroTextPrimary,
                        )
                    }
                }
            }

            Text(
                text = "Kerupuk Atom Narita",
                style = MaterialTheme.typography.displaySmall,
                color = heroTextPrimary,
            )

            Text(
                text = "Gurih renyah khas Pulau Moro. Tersedia kemasan 500 g (${formatRupiah(storefront.pricePer500g)}) dan 1 kg (${formatRupiah(storefront.pricePerKg)}). Pos Reguler mulai ${formatRupiah(storefront.kantorPosMinRatePerKg)}/kg.",
                style = MaterialTheme.typography.bodyMedium,
                color = heroTextSecondary,
            )

            if (variants.isNotEmpty()) {
                HorizontalPager(
                    state = pagerState,
                    contentPadding = PaddingValues(horizontal = 36.dp),
                    pageSpacing = 12.dp,
                    flingBehavior = PagerDefaults.flingBehavior(
                        state = pagerState,
                        snapAnimationSpec = naritaMomentumSpring(),
                    ),
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(148.dp),
                ) { page ->
                    val item = variants[page]
                    val pageOffset = ((pagerState.currentPage - page) + pagerState.currentPageOffsetFraction).absoluteValue
                    val scale = if (reducedMotion) 1f else (1f - (pageOffset * 0.12f)).coerceIn(0.86f, 1f)
                    val alpha = if (reducedMotion) 1f else (1f - (pageOffset * 0.35f)).coerceIn(0.6f, 1f)

                    Surface(
                        modifier = Modifier
                            .fillMaxSize()
                            .graphicsLayer {
                                scaleX = scale
                                scaleY = scale
                                this.alpha = alpha
                            },
                        shape = RoundedCornerShape(18.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        shadowElevation = 4.dp,
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxSize()
                                .padding(10.dp),
                            horizontalArrangement = Arrangement.spacedBy(12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Image(
                                painter = painterResource(id = naritaVariantDrawable(item.key)),
                                contentDescription = item.name,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .size(116.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant),
                            )
                            Column(
                                modifier = Modifier.weight(1f),
                                verticalArrangement = Arrangement.spacedBy(4.dp),
                            ) {
                                Text(
                                    text = item.name,
                                    style = MaterialTheme.typography.titleMedium,
                                    color = MaterialTheme.colorScheme.onSurface,
                                    maxLines = 2,
                                    overflow = TextOverflow.Ellipsis,
                                )
                                Text(
                                    text = item.shape,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                                StatusPill(
                                    text = if (item.inStock) "Tersedia" else "Stok habis",
                                    tone = if (item.inStock) PillTone.SUCCESS else PillTone.ERROR,
                                )
                            }
                        }
                    }
                }

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    repeat(variants.size) { index ->
                        val active = pagerState.currentPage == index
                        Box(
                            modifier = Modifier
                                .padding(horizontal = 3.dp)
                                .size(width = if (active) 18.dp else 6.dp, height = 6.dp)
                                .clip(CircleShape)
                                .background(
                                    if (active) heroTextPrimary else heroTextPrimary.copy(alpha = 0.28f),
                                ),
                        )
                    }
                }
            }

            Row(
                modifier = Modifier.fillMaxWidth(),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                val ctaEnabled = hasCartItems || bulatInStock
                Button(
                    onClick = {
                        haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                        if (hasCartItems) onOpenCart() else onQuickOrder()
                    },
                    enabled = ctaEnabled,
                    interactionSource = ctaInteraction,
                    modifier = Modifier
                        .heightIn(min = 48.dp)
                        .higPressScale(ctaInteraction, enabled = ctaEnabled),
                    shape = RoundedCornerShape(24.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = MaterialTheme.colorScheme.primary,
                        contentColor = MaterialTheme.colorScheme.onPrimary,
                        disabledContainerColor = MaterialTheme.colorScheme.primary.copy(alpha = 0.45f),
                    ),
                    contentPadding = PaddingValues(horizontal = 20.dp, vertical = 12.dp),
                ) {
                    Text(
                        text = when {
                            hasCartItems -> "Lanjutkan pesanan"
                            bulatInStock && bulatPrefer1Kg -> "Pesan 1 kg Bulat"
                            bulatInStock -> "Pesan 500 g Bulat"
                            else -> "Bulat stok habis"
                        },
                        style = MaterialTheme.typography.labelLarge,
                        fontWeight = FontWeight.Bold,
                    )
                }

                Column(horizontalAlignment = Alignment.End) {
                    Text(
                        text = formatRupiah(storefront.pricePer500g),
                        style = MaterialTheme.typography.titleMedium.tabular(),
                        fontWeight = FontWeight.Bold,
                        color = heroTextPrimary,
                    )
                    Text(
                        text = "mulai 500 g · 1 kg ${formatRupiah(storefront.pricePerKg)}",
                        style = MaterialTheme.typography.bodySmall.tabular(),
                        color = heroTextSecondary,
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
    pricePer500g: Long,
    count500g: Long,
    count1Kg: Long,
    onDeltaPack: (PackSize, Long) -> Unit,
) {
    val defaultPack = remember(variant.key, variant.inStock1Kg, variant.inStock500g) {
        if (!variant.inStock1Kg && variant.inStock500g) PackSize.PACK_500G else PackSize.PACK_1KG
    }
    var selectedPack by remember(variant.key, variant.inStock1Kg, variant.inStock500g) {
        mutableStateOf(defaultPack)
    }
    val selectedCount = if (selectedPack == PackSize.PACK_500G) count500g else count1Kg
    val selectedInStock = variant.isPackInStock(selectedPack)
    val variantGrams = (count500g * PackSize.PACK_500G.grams) + (count1Kg * PackSize.PACK_1KG.grams)
    val variantSubtotal = (count500g * pricePer500g) + (count1Kg * pricePerKg)

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(20.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(
            width = if (variantGrams > 0L) 1.5.dp else 1.dp,
            color = if (variantGrams > 0L) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline,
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
                        .size(88.dp)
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
                        // Customer storefront never exposes exact online stock gram/kg counts.
                        StatusPill(
                            text = when {
                                selectedInStock -> "Tersedia"
                                variant.inStock500g && !variant.inStock1Kg -> "Tersedia 500 g"
                                else -> "Stok habis"
                            },
                            tone = if (selectedInStock) PillTone.SUCCESS else if (variant.inStock) PillTone.WARNING else PillTone.ERROR,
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
                        horizontalArrangement = Arrangement.spacedBy(6.dp),
                    ) {
                        val unitPrice = if (selectedPack == PackSize.PACK_500G) pricePer500g else pricePerKg
                        Text(
                            text = "${formatRupiah(unitPrice)} / ${selectedPack.label}",
                            style = MaterialTheme.typography.titleSmall.tabular(),
                            color = MaterialTheme.colorScheme.primary,
                        )
                        if (variantGrams > 0L) {
                            Text(
                                text = "· ${CartCalculator.formatWeightId(variantGrams)} (${formatRupiah(variantSubtotal)})",
                                style = MaterialTheme.typography.labelMedium.tabular(),
                                color = MaterialTheme.colorScheme.onSurface,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                            )
                        }
                    }
                }
            }

            PackSizeSegmentedControl(
                selectedPack = selectedPack,
                pricePer500g = pricePer500g,
                pricePerKg = pricePerKg,
                inStock500g = variant.inStock500g,
                inStock1Kg = variant.inStock1Kg,
                onSelectPack = { selectedPack = it },
            )

            NaritaQuantityStepper(
                count = selectedCount,
                unitLabel = "kemasan ${selectedPack.label}",
                centerDisplay = CartCalculator.formatLineQtyId(selectedPack, selectedCount),
                variantName = variant.name,
                onDelta = { delta -> onDeltaPack(selectedPack, delta) },
                canIncrement = selectedInStock,
                canDecrement = true,
            )
        }
    }
}

@Composable
private fun MoroHeritageAndGrosirCard(storefront: StorefrontResponse) {
    val context = LocalContext.current
    val whatsAppColor = LocalNaritaColors.current.whatsApp
    val waInteraction = remember { MutableInteractionSource() }

    Surface(
        modifier = Modifier.fillMaxWidth(),
        shape = RoundedCornerShape(18.dp),
        color = MaterialTheme.colorScheme.surfaceVariant,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(10.dp),
                verticalAlignment = Alignment.Top,
            ) {
                Icon(
                    painter = painterResource(id = R.drawable.ic_location),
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
                        text = "Ambil gratis di toko Moro · Kantor Pos (Pos Reguler) 500 g–50 kg",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            Button(
                onClick = {
                    val intent = Intent(
                        Intent.ACTION_VIEW,
                        Uri.parse("https://wa.me/6281268415522?text=Halo%20Narita%2C%20saya%20ingin%20tanya%20pesanan%20atau%20grosir%20Kerupuk%20Atom."),
                    )
                    runCatching { context.startActivity(intent) }
                },
                interactionSource = waInteraction,
                modifier = Modifier
                    .fillMaxWidth()
                    .heightIn(min = 48.dp)
                    .higPressScale(waInteraction)
                    .semantics { contentDescription = "Chat WhatsApp Grosir dan Bantuan Narita" },
                shape = RoundedCornerShape(24.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = whatsAppColor,
                    contentColor = Color.White,
                ),
            ) {
                Icon(
                    painter = painterResource(id = R.drawable.ic_whatsapp),
                    contentDescription = null,
                    modifier = Modifier.size(18.dp),
                )
                Spacer(modifier = Modifier.width(8.dp))
                Text(
                    text = "Chat WhatsApp Grosir · +62 812 6841 5522",
                    style = MaterialTheme.typography.labelLarge,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
            }
        }
    }
}
