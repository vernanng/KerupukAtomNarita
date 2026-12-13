package com.narita.kerupukatom.ui.customer

import android.content.Intent
import android.net.Uri
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.OutlinedIconButton
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.sp
import kotlinx.coroutines.launch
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
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.platform.LocalContext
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
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.state.StorefrontUiState
import com.narita.kerupukatom.ui.theme.LocalNaritaColors
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular
import kotlinx.collections.immutable.ImmutableMap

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

    val list = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val reducedMotion = LocalReducedMotion.current
    Column(modifier = modifier.fillMaxSize()) {
        LazyColumn(
            state = list,
            modifier = Modifier.weight(1f).testTag("storefront"),
            contentPadding = PaddingValues(
                start = 16.dp,
                end = 16.dp,
                top = 12.dp,
                bottom = 24.dp,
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
                StorefrontHero(
                    storefront = storefront,
                    hasCartItems = totalWeightGrams > 0L,
                    bulatInStock = bulatInStock,
                    bulatPrefer1Kg = bulatVariant?.inStock1Kg == true,
                    onQuickOrder = onQuickOrderBulat,
                    onOpenCart = onOpenCart,
                    onShowVariant = { index ->
                        scope.launch {
                            // Header, hero and catalog heading precede the product rows.
                            if (reducedMotion) list.scrollToItem(3 + index)
                            else list.animateScrollToItem(3 + index)
                        }
                    },
                )
            }

            item(key = "catalog_heading") {
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    Text(
                        text = "Produk Kami",
                        style = MaterialTheme.typography.headlineMedium,
                        modifier = Modifier.semantics { heading() },
                    )
                    Text(
                        text = "Pilih kemasan 500 g atau 1 kg untuk setiap varian.",
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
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

        if (totalWeightGrams > 0L) {
            FloatingBasketBar(
                modifier = Modifier.testTag("basket").padding(horizontal = 12.dp, vertical = 6.dp),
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
                    text = "Narita",
                    fontWeight = FontWeight.Black,
                    style = MaterialTheme.typography.titleLarge,
                    color = MaterialTheme.colorScheme.primary,
                )
                Text(
                    text = when {
                        isUsingLiveApi && servedFromCache -> "Moro · Tersimpan lokal"
                        isUsingLiveApi -> "Moro · Stok langsung"
                        else -> "Pulau Moro"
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
private fun StorefrontHero(
    storefront: StorefrontResponse,
    hasCartItems: Boolean,
    bulatInStock: Boolean,
    bulatPrefer1Kg: Boolean,
    onQuickOrder: () -> Unit,
    onOpenCart: () -> Unit,
    onShowVariant: (Int) -> Unit,
) {
    val variants = storefront.variants
    val pager = rememberPagerState(pageCount = { variants.size })
    val scope = rememberCoroutineScope()
    val reducedMotion = LocalReducedMotion.current
    val current = variants.getOrNull(pager.currentPage)
    val quick = current?.key == "bulat"
    val enabled = hasCartItems || (current != null && (!quick || bulatInStock))
    val price = if (bulatPrefer1Kg) storefront.pricePerKg else storefront.pricePer500g

    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(32.dp))
            .background(Brush.linearGradient(LocalNaritaColors.current.heroGradient))
            .padding(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Text(
            "MORO · KEPULAUAN RIAU",
            color = Color.White,
            style = MaterialTheme.typography.labelMedium,
            letterSpacing = 1.6.sp,
        )
        Text(
            "Kerupuk Atom",
            modifier = Modifier.semantics { heading() },
            color = Color.White,
            style = MaterialTheme.typography.displaySmall,
            fontSize = 39.sp,
            lineHeight = 40.sp,
            textAlign = TextAlign.Center,
        )
        Text("Ikan Tenggiri Asli", color = Color.White, style = MaterialTheme.typography.titleMedium)
        if (current != null) {
            HorizontalPager(
                state = pager,
                flingBehavior = PagerDefaults.flingBehavior(
                    state = pager,
                    snapAnimationSpec = naritaMomentumSpring(),
                ),
                contentPadding = PaddingValues(horizontal = 48.dp),
                pageSpacing = 12.dp,
                modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
            ) { page ->
                Image(
                    painter = painterResource(naritaVariantDrawable(variants[page].key)),
                    contentDescription = null,
                    contentScale = ContentScale.Crop,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(204.dp)
                        .clip(RoundedCornerShape(if (page == pager.currentPage) 40.dp else 16.dp)),
                )
            }
            Row(verticalAlignment = Alignment.CenterVertically) {
                @Composable
                fun Arrow(delta: Int) {
                    val label = if (delta < 0) "Varian sebelumnya" else "Varian berikutnya"
                    OutlinedIconButton(
                        onClick = {
                            val next = (pager.currentPage + delta).mod(variants.size)
                            scope.launch {
                                if (reducedMotion) pager.scrollToPage(next) else pager.animateScrollToPage(next)
                            }
                        },
                        modifier = Modifier.size(48.dp).semantics { contentDescription = label },
                        border = BorderStroke(1.dp, Color.White.copy(alpha = .6f)),
                    ) {
                        Text(if (delta < 0) "←" else "→", color = Color.White, fontSize = 22.sp)
                    }
                }
                if (variants.size > 1) Arrow(-1)
                Text(
                    current.name + if (current.inStock) "" else " · Stok habis",
                    modifier = Modifier.weight(1f),
                    color = Color.White,
                    style = MaterialTheme.typography.titleMedium,
                    textAlign = TextAlign.Center,
                )
                if (variants.size > 1) Arrow(1)
            }
        }
        Button(
            onClick = {
                when {
                    hasCartItems -> onOpenCart()
                    quick -> onQuickOrder()
                    else -> onShowVariant(pager.currentPage)
                }
            },
            enabled = enabled,
            modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
            colors = ButtonDefaults.buttonColors(
                containerColor = Color.White,
                contentColor = NaritaColors.StoreInkLight,
                disabledContainerColor = NaritaColors.StoreBlush,
                disabledContentColor = NaritaColors.StoreRedPressed,
            ),
        ) {
            Text(
                when {
                    hasCartItems -> "Lanjutkan pesanan"
                    current == null -> "Produk belum tersedia"
                    !quick -> "Lihat pilihan kemasan"
                    !bulatInStock -> "Bulat stok habis"
                    bulatPrefer1Kg -> "Pesan 1 kg Bulat"
                    else -> "Pesan 500 g Bulat"
                },
                style = MaterialTheme.typography.labelLarge,
                fontWeight = FontWeight.Bold,
                textAlign = TextAlign.Center,
                modifier = Modifier.weight(1f, fill = false),
            )
            if (!hasCartItems && quick && bulatInStock) {
                Text(
                    formatRupiah(price),
                    modifier = Modifier.padding(start = 12.dp),
                    style = MaterialTheme.typography.labelLarge.tabular(),
                    color = NaritaColors.StoreRed,
                    fontWeight = FontWeight.Bold,
                )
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
    var selectedPack by rememberSaveable(variant.key, variant.inStock1Kg, variant.inStock500g) {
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
            color = if (variantGrams > 0L) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outlineVariant,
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
                    contentDescription = null,
                    contentScale = ContentScale.Fit,
                    modifier = Modifier
                        .size(88.dp)
                        .clip(RoundedCornerShape(14.dp))
                        .background(MaterialTheme.colorScheme.surfaceVariant),
                )

                Column(
                    modifier = Modifier.weight(1f),
                    verticalArrangement = Arrangement.spacedBy(4.dp),
                ) {
                    Text(variant.name, style = MaterialTheme.typography.titleLarge)
                    Text(
                        variant.color,
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                    StatusPill(
                        text = if (selectedInStock) "Tersedia" else "Stok habis",
                        tone = if (selectedInStock) PillTone.SUCCESS else PillTone.ERROR,
                    )
                }
            }
            if (variantGrams > 0L) {
                Text(
                    "${CartCalculator.formatWeightId(variantGrams)} · ${formatRupiah(variantSubtotal)}",
                    style = MaterialTheme.typography.titleMedium.tabular(),
                    color = MaterialTheme.colorScheme.primary,
                )
            }

            PackSizeSegmentedControl(
                modifier = Modifier.testTag("packs-${variant.key}"),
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
                centerDisplay = selectedCount.toString(),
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
                        text = "Ambil gratis di toko Moro · Pos Reguler mulai ${formatRupiah(storefront.kantorPosMinRatePerKg)}/kg (500 g–50 kg)",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically) {
                Image(painterResource(R.drawable.halal_mark), "Halal", Modifier.size(36.dp))
                Text(
                    "Dibuat di Pulau Moro dengan resep keluarga Narita.",
                    modifier = Modifier.padding(start = 10.dp),
                    style = MaterialTheme.typography.bodyMedium,
                )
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
