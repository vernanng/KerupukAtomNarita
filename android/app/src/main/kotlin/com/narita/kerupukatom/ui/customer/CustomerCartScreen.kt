package com.narita.kerupukatom.ui.customer

import com.narita.kerupukatom.ui.components.ScreenTitle
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.draw.clip
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentType
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.VariantItem
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.higPressScale
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.state.CartUiState
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

private data class CartPackLine(
    val packKey: String,
    val variant: VariantItem,
    val packSize: PackSize,
    val count: Long,
    val unitPrice: Long,
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CustomerCartScreen(
    variants: List<VariantItem>,
    pricePerKg: Long,
    pricePer500g: Long,
    onlinePaymentReady: Boolean,
    cartState: CartUiState,
    onStepPackVariant: (String, PackSize, Long) -> Unit,
    onClearCart: () -> Unit,
    onBrowseProducts: () -> Unit,
    onSelectDelivery: (DeliveryOption) -> Unit,
    onPostalQueryChange: (String) -> Unit,
    onSelectDestination: (PostalDestination) -> Unit,
    onStreetChange: (String) -> Unit,
    onRecipientChange: (String) -> Unit,
    onPhoneChange: (String) -> Unit,
    onSubmitOrder: () -> Unit,
    onRefreshStock: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var showPostalSheet by remember { mutableStateOf(false) }
    val haptics = LocalHapticFeedback.current

    val selectedLines = remember(variants, cartState.packQuantities, pricePerKg, pricePer500g) {
        buildList {
            for (variant in variants) {
                for (pack in listOf(PackSize.PACK_500G, PackSize.PACK_1KG)) {
                    val key = CartCalculator.packKey(variant.key, pack)
                    val count = cartState.packQuantities[key] ?: 0L
                    if (count > 0L) {
                        val unitPrice = if (pack == PackSize.PACK_500G) pricePer500g else pricePerKg
                        add(CartPackLine(key, variant, pack, count, unitPrice))
                    }
                }
            }
        }
    }

    val totalGrams = remember(cartState.packQuantities) { CartCalculator.totalWeightGrams(cartState.packQuantities) }
    val billableKg = remember(totalGrams) { CartCalculator.billableKg(totalGrams) }
    val subtotal = remember(cartState.packQuantities, pricePerKg, pricePer500g) {
        CartCalculator.productSubtotal(cartState.packQuantities, pricePerKg, pricePer500g)
    }

    val missingPack = selectedLines.size != cartState.packQuantities.size
    val available = !missingPack && selectedLines.all { it.variant.canOrder(it.packSize, it.count) }
    val selectedDest = cartState.selectedDestination
    val liveQuote = cartState.liveShippingQuote
    val effectiveRate = liveQuote?.ratePerKg ?: selectedDest?.ratePerKg
    val shippingFee = if (cartState.deliveryMethod == DeliveryOption.KANTOR_POS &&
        liveQuote != null &&
        liveQuote.billableKg == billableKg
    ) {
        liveQuote.shippingCost
    } else {
        CartCalculator.shippingFeeGrams(
            method = cartState.deliveryMethod,
            totalGrams = totalGrams,
            kantorPosRatePerKg = effectiveRate,
        )
    }
    val grandTotal = if (shippingFee != null) subtotal + shippingFee else null
    val phoneError = remember(cartState.whatsappPhone) { CartCalculator.validateWhatsappPhone(cartState.whatsappPhone) }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item(key = "cart_header") {
            ScreenTitle("Keranjang", R.drawable.ic_shopping_bag)
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = if (totalGrams > 0L) {
                            "${CartCalculator.formatWeightId(totalGrams)} dipilih" +
                                if (totalGrams % 1000L != 0L) " · Berat kirim Pos $billableKg kg" else ""
                        } else {
                            "Belum ada varian dipilih"
                        },
                        style = MaterialTheme.typography.bodySmall.tabular(),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (cartState.packQuantities.isNotEmpty()) {
                    TextButton(
                        onClick = onClearCart,
                        modifier = Modifier.heightIn(min = 48.dp),
                    ) {
                        Text("Kosongkan")
                    }
                }
            }
        }

        if (cartState.checkoutBanner != null) {
            item(key = "checkout_banner") {
                Surface(
                    shape = RoundedCornerShape(14.dp),
                    color = NaritaColors.StatusSuccessBg,
                    contentColor = NaritaColors.StatusSuccessFg,
                    modifier = Modifier.fillMaxWidth(),
                ) {
                    Row(
                        modifier = Modifier.padding(14.dp),
                        horizontalArrangement = Arrangement.spacedBy(10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Icon(
                            painter = painterResource(id = R.drawable.ic_check_circle),
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                        )
                        Text(
                            text = cartState.checkoutBanner,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                }
            }
        }

        item(key = "refresh_stock") {
            OutlinedButton(onClick = onRefreshStock, enabled = !cartState.refreshingStock) {
                Text(if (cartState.refreshingStock) "Memeriksa stok…" else "Perbarui stok")
            }
            if (cartState.stockRefreshFailed) {
                Text("Stok belum dapat diperbarui. Periksa koneksi dan coba lagi.",
                    color = MaterialTheme.colorScheme.error)
            }
        }
        if (missingPack) {
            item(key = "missing_pack") {
                Text("Ada kemasan yang tidak ditemukan. Perbarui stok atau kosongkan keranjang.",
                    color = MaterialTheme.colorScheme.error)
            }
        }
        if (selectedLines.isEmpty() && !missingPack) {
            item(key = "empty_cart") {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = MaterialTheme.shapes.extraLarge,
                    color = MaterialTheme.colorScheme.surfaceVariant,
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            painter = painterResource(id = R.drawable.ic_shopping_bag),
                            contentDescription = null,
                            modifier = Modifier.size(56.dp),
                            tint = MaterialTheme.colorScheme.primary,
                        )
                        Text(
                            text = "Keranjang masih kosong",
                            style = MaterialTheme.typography.titleLarge,
                        )
                        Text(
                            text = "Pilih varian dan kemasan dulu, lalu atur pengiriman di sini.",
                            style = MaterialTheme.typography.bodyMedium,
                            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Button(
                            onClick = onBrowseProducts,
                            modifier = Modifier.fillMaxWidth().heightIn(min = 56.dp),
                        ) {
                            Text("Pilih Produk")
                        }
                    }
                }
            }
        } else if (selectedLines.isNotEmpty()) {
            items(selectedLines, key = { it.packKey }) { line ->
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = MaterialTheme.shapes.large,
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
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
                                painter = painterResource(id = naritaVariantDrawable(line.variant.key)),
                                contentDescription = line.variant.name,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .size(58.dp)
                                    .clip(RoundedCornerShape(12.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(line.variant.name, style = MaterialTheme.typography.titleMedium)
                                Text(
                                    text = "${line.packSize.label} · ${line.count} × ${formatRupiah(line.unitPrice)}",
                                    style = MaterialTheme.typography.bodySmall.tabular(),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Text(
                                text = formatRupiah(line.count * line.unitPrice),
                                style = MaterialTheme.typography.titleSmall.tabular(),
                                fontWeight = FontWeight.Bold,
                                color = MaterialTheme.colorScheme.primary,
                            )
                        }
                        if (!line.variant.canOrder(line.packSize, line.count)) {
                            Text("Stok tidak cukup. Kurangi jumlah atau hapus kemasan ini.",
                                color = MaterialTheme.colorScheme.error)
                        }
                        NaritaQuantityStepper(
                            count = line.count,
                            unitLabel = "kemasan ${line.packSize.label}",
                            centerDisplay = line.count.toString(),
                            variantName = line.variant.name,
                            onDelta = { delta -> onStepPackVariant(line.variant.key, line.packSize, delta) },
                            canIncrement = line.variant.canOrder(line.packSize, line.count + 1),
                            canIncrementFive = line.variant.canOrder(line.packSize, line.count + 5),
                            canDecrement = true,
                        )
                    }
                }
            }

            item(key = "delivery_title") {
                Text(
                    text = "Metode Pengiriman",
                    style = MaterialTheme.typography.titleMedium,
                )
            }

            item(key = "delivery_options") {
                val regionalEligible = CartCalculator.isRegionalBlockEligibleGrams(totalGrams)
                val visibleDeliveryOptions = if (regionalEligible) {
                    DeliveryOption.entries
                } else {
                    listOf(DeliveryOption.PICKUP, DeliveryOption.KANTOR_POS)
                }
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    visibleDeliveryOptions.forEach { option ->
                        val eligible = when (option) {
                            DeliveryOption.PICKUP -> true
                            DeliveryOption.KANTOR_POS -> CartCalculator.isKantorPosEligibleGrams(totalGrams)
                            DeliveryOption.BATAM,
                            DeliveryOption.KARIMUN,
                            DeliveryOption.TANJUNG_BATU,
                            -> regionalEligible
                        }
                        val feePreview = CartCalculator.shippingFeeGrams(
                            method = option,
                            totalGrams = totalGrams,
                            kantorPosRatePerKg = effectiveRate,
                        )
                        val selected = option == cartState.deliveryMethod
                        val cardInteraction = remember { MutableInteractionSource() }
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .higPressScale(cardInteraction, enabled = eligible, pressedScale = 0.99f)
                                .clip(RoundedCornerShape(16.dp))
                                .clickable(
                                    interactionSource = cardInteraction,
                                    indication = null,
                                    enabled = eligible,
                                    role = Role.RadioButton,
                                ) {
                                    haptics.performHapticFeedback(HapticFeedbackType.TextHandleMove)
                                    onSelectDelivery(option)
                                },
                            shape = RoundedCornerShape(16.dp),
                            color = if (selected) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
                            else MaterialTheme.colorScheme.surface,
                            border = BorderStroke(
                                width = if (selected) 1.5.dp else 1.dp,
                                color = if (selected) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline,
                            ),
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                RadioButton(
                                    selected = selected,
                                    onClick = null,
                                    enabled = eligible,
                                )
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = option.title,
                                        style = MaterialTheme.typography.titleSmall,
                                        color = if (eligible) MaterialTheme.colorScheme.onSurface
                                        else MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                    Text(
                                        text = option.subtitle,
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                Text(
                                    text = when {
                                        !eligible -> "500 g–50 kg"
                                        feePreview == 0L -> "Gratis"
                                        feePreview != null -> formatRupiah(feePreview)
                                        else -> "Cek ongkir"
                                    },
                                    style = MaterialTheme.typography.labelMedium.tabular(),
                                    color = if (selected) MaterialTheme.colorScheme.primary
                                    else MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                        }
                    }
                    if (!regionalEligible) {
                        Text(
                            text = "Pengiriman Batam, Karimun, dan Tanjung Batu aktif untuk total kelipatan 20 kg.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(horizontal = 4.dp),
                        )
                    }
                }
            }

            if (cartState.deliveryMethod == DeliveryOption.KANTOR_POS) {
                item(key = "kantor_pos_details") {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = MaterialTheme.shapes.large,
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    ) {
                        Column(
                            modifier = Modifier.padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                Icon(
                                    painter = painterResource(id = R.drawable.ic_shipping),
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
                                    modifier = Modifier.size(20.dp),
                                )
                                Text(
                                    text = "Tujuan Kantor Pos (Pos Reguler)",
                                    style = MaterialTheme.typography.titleSmall,
                                )
                            }

                            OutlinedButton(
                                onClick = { showPostalSheet = true },
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .heightIn(min = 48.dp),
                                shape = RoundedCornerShape(12.dp),
                                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                                contentPadding = PaddingValues(horizontal = 12.dp, vertical = 10.dp),
                            ) {
                                Icon(
                                    painter = painterResource(id = R.drawable.ic_search),
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                )
                                Spacer(modifier = Modifier.size(8.dp))
                                Text(
                                    text = selectedDest?.let {
                                        "${it.village}, ${it.city} ${it.postalCode}"
                                    } ?: "Cari daerah atau kode pos",
                                    modifier = Modifier.weight(1f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }

                            if (selectedDest != null) {
                                val displayRate = liveQuote?.ratePerKg ?: selectedDest.ratePerKg
                                val displayEta = liveQuote?.etaDays ?: selectedDest.etaDays
                                Surface(
                                    shape = RoundedCornerShape(12.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Row(
                                        modifier = Modifier.padding(12.dp),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Column(modifier = Modifier.weight(1f)) {
                                            Text(
                                                text = "${selectedDest.district}, ${selectedDest.city}",
                                                style = MaterialTheme.typography.labelLarge,
                                            )
                                            Text(
                                                text = "${selectedDest.province} · Kode pos ${selectedDest.postalCode}",
                                                style = MaterialTheme.typography.bodySmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                        Column(horizontalAlignment = Alignment.End) {
                                            Text(
                                                text = "${formatRupiah(displayRate)}/kg",
                                                style = MaterialTheme.typography.labelLarge.tabular(),
                                                color = MaterialTheme.colorScheme.primary,
                                            )
                                            Text(
                                                text = "Est. $displayEta hari · $billableKg kg",
                                                style = MaterialTheme.typography.bodySmall.tabular(),
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                    }
                                }
                            }

                            if (cartState.postalError != null) {
                                StatusPill(text = cartState.postalError, tone = PillTone.WARNING)
                            }

                            val streetTooShort = cartState.streetAddress.isNotEmpty() &&
                                cartState.streetAddress.trim().length < 5
                            OutlinedTextField(
                                value = cartState.streetAddress,
                                onValueChange = onStreetChange,
                                label = { Text("Alamat jalan & nomor rumah") },
                                placeholder = { Text("Jl. Merdeka No. 12, RT 02/04") },
                                isError = streetTooShort,
                                supportingText = if (streetTooShort) {
                                    { Text("Isi minimal 5 karakter agar paket mudah diantar.") }
                                } else null,
                                modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.AddressStreet },
                                singleLine = true,
                            )
                        }
                    }
                }
            } else if (cartState.deliveryMethod == DeliveryOption.BATAM || cartState.deliveryMethod == DeliveryOption.KARIMUN) {
                item(key = "regional_address") {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = MaterialTheme.shapes.large,
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                    ) {
                        Column(
                            modifier = Modifier.padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Text(
                                text = if (cartState.deliveryMethod == DeliveryOption.BATAM) {
                                    "Alamat Pengantaran Batam"
                                } else {
                                    "Pelabuhan Tujuan di Karimun"
                                },
                                style = MaterialTheme.typography.titleSmall,
                            )
                            OutlinedTextField(
                                value = cartState.streetAddress,
                                onValueChange = onStreetChange,
                                label = {
                                    Text(
                                        if (cartState.deliveryMethod == DeliveryOption.BATAM) "Alamat lengkap di Batam"
                                        else "Nama pelabuhan tujuan",
                                    )
                                },
                                placeholder = {
                                    Text(
                                        if (cartState.deliveryMethod == DeliveryOption.BATAM) "Komplek Nagoya Indah Blok A No. 5"
                                        else "Pelabuhan Domestik Tanjung Balai Karimun",
                                    )
                                },
                                modifier = Modifier.fillMaxWidth().semantics {
                                    if (cartState.deliveryMethod == DeliveryOption.BATAM) contentType = ContentType.PostalAddress
                                },
                                singleLine = true,
                            )
                        }
                    }
                }
            }

            item(key = "recipient_card") {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = MaterialTheme.shapes.large,
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Column(
                        modifier = Modifier.padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Text(
                            text = "Data Penerima",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        OutlinedTextField(
                            value = cartState.recipientName,
                            onValueChange = onRecipientChange,
                            label = { Text("Nama penerima") },
                            modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.PersonFullName },
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = cartState.whatsappPhone,
                            onValueChange = onPhoneChange,
                            label = { Text("Nomor WhatsApp") },
                            placeholder = { Text("081234567890") },
                            isError = phoneError != null,
                            supportingText = phoneError?.let { msg -> { Text(msg) } },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
                            modifier = Modifier.fillMaxWidth().semantics { contentType = ContentType.PhoneNumber },
                            singleLine = true,
                        )
                    }
                }
            }

            item(key = "payment_summary") {
                val ctaInteraction = remember { MutableInteractionSource() }
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(20.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = "Ringkasan Pembayaran",
                            style = MaterialTheme.typography.titleMedium,
                        )
                        SummaryLine("Berat produk", CartCalculator.formatWeightId(totalGrams))
                        if (cartState.deliveryMethod == DeliveryOption.KANTOR_POS) {
                            SummaryLine("Berat tagih Kantor Pos", "$billableKg kg")
                        }
                        SummaryLine("Subtotal produk", formatRupiah(subtotal))
                        SummaryLine(
                            "Ongkos kirim",
                            when {
                                shippingFee == null -> "Pilih tujuan dulu"
                                shippingFee == 0L -> "Gratis"
                                else -> formatRupiah(shippingFee)
                            },
                        )
                        HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                        SummaryLine(
                            label = "Perkiraan total",
                            value = grandTotal?.let(::formatRupiah) ?: "Menunggu ongkir",
                            bold = true,
                        )

                        Spacer(modifier = Modifier.height(4.dp))
                        val isOnline = cartState.deliveryMethod != DeliveryOption.PICKUP
                        val needsAddress = cartState.deliveryMethod == DeliveryOption.KANTOR_POS ||
                            cartState.deliveryMethod == DeliveryOption.BATAM ||
                            cartState.deliveryMethod == DeliveryOption.KARIMUN
                        val ctaEnabled = available && !cartState.refreshingStock && grandTotal != null &&
                            cartState.recipientName.isNotBlank() &&
                            cartState.whatsappPhone.isNotBlank() &&
                            phoneError == null &&
                            (!needsAddress || cartState.streetAddress.trim().length >= 5) &&
                            (!isOnline || onlinePaymentReady)
                        Button(
                            onClick = {
                                haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                                onSubmitOrder()
                            },
                            enabled = ctaEnabled,
                            interactionSource = ctaInteraction,
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 50.dp)
                                .higPressScale(ctaInteraction, enabled = ctaEnabled),
                            shape = RoundedCornerShape(25.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primary,
                                contentColor = MaterialTheme.colorScheme.onPrimary,
                            ),
                        ) {
                            Text(
                                text = if (isOnline && !onlinePaymentReady) "Pembayaran online belum tersedia" else "Tinjau pesanan",
                                style = MaterialTheme.typography.titleSmall,
                                fontWeight = FontWeight.Bold,
                            )
                        }
                    }
                }
            }
        }
    }

    if (showPostalSheet) {
        ModalBottomSheet(
            onDismissRequest = { showPostalSheet = false },
            sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp)
                    .padding(bottom = 24.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                Text(
                    text = "Cari Daerah atau Kode Pos",
                    style = MaterialTheme.typography.titleLarge,
                )
                OutlinedTextField(
                    value = cartState.postalQuery,
                    onValueChange = onPostalQueryChange,
                    label = { Text("Ketik minimal 3 huruf (kelurahan, kota, atau kode pos)") },
                    leadingIcon = {
                        Icon(
                            painter = painterResource(id = R.drawable.ic_search),
                            contentDescription = null,
                            modifier = Modifier.size(20.dp),
                        )
                    },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                )
                if (cartState.postalSearching) {
                    LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                }
                if (cartState.postalError != null) {
                    StatusPill(text = cartState.postalError, tone = PillTone.WARNING)
                }
                if (cartState.postalResults.isEmpty() && !cartState.postalSearching) {
                    Text(
                        text = if (cartState.postalQuery.trim().length < 3) {
                            "Ketik minimal 3 huruf untuk mencari kelurahan, kecamatan, kota, atau kode pos."
                        } else {
                            "Tidak ada daerah yang cocok dengan pencarian Anda."
                        },
                        style = MaterialTheme.typography.bodyMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                        modifier = Modifier.padding(vertical = 12.dp),
                    )
                }
                LazyColumn(
                    modifier = Modifier.heightIn(max = 320.dp),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    items(
                        items = cartState.postalResults,
                        key = { "${it.postalCode}-${it.village}-${it.district}-${it.city}" },
                    ) { dest ->
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .clickable(enabled = dest.selectable) {
                                    onSelectDestination(dest)
                                    showPostalSheet = false
                                },
                            shape = RoundedCornerShape(14.dp),
                            color = MaterialTheme.colorScheme.surface,
                            border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                        ) {
                            Row(
                                modifier = Modifier.padding(12.dp),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically,
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        text = "${dest.village}, ${dest.district}",
                                        style = MaterialTheme.typography.titleSmall,
                                        color = if (dest.selectable) MaterialTheme.colorScheme.onSurface
                                        else MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                    Text(
                                        text = "${dest.city} · ${dest.province} ${dest.postalCode}",
                                        style = MaterialTheme.typography.bodySmall,
                                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    )
                                }
                                if (dest.selectable) {
                                    Column(horizontalAlignment = Alignment.End) {
                                        Text(
                                            text = "${formatRupiah(dest.ratePerKg)}/kg",
                                            style = MaterialTheme.typography.labelLarge.tabular(),
                                            color = MaterialTheme.colorScheme.primary,
                                        )
                                        Text(
                                            text = "${dest.etaDays} hari",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                } else {
                                    StatusPill(text = "Periksa kode pos", tone = PillTone.WARNING)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SummaryLine(
    label: String,
    value: String,
    bold: Boolean = false,
) {
    Row(
        modifier = Modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = label,
            style = if (bold) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyMedium,
            color = if (bold) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(
            text = value,
            style = (if (bold) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyMedium).tabular(),
            fontWeight = if (bold) FontWeight.Bold else FontWeight.SemiBold,
            color = MaterialTheme.colorScheme.onSurface,
        )
    }
}
