package com.narita.kerupukatom.ui.customer

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.LocalShipping
import androidx.compose.material.icons.outlined.Search
import androidx.compose.material.icons.outlined.ShoppingBag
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.ShippingQuote
import com.narita.kerupukatom.model.VariantItem
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.NaritaQuantityStepper
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.naritaVariantDrawable
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun CustomerCartScreen(
    variants: List<VariantItem>,
    pricePerKg: Long,
    cartQuantities: Map<String, Long>,
    deliveryMethod: DeliveryOption,
    selectedDestination: PostalDestination?,
    liveShippingQuote: ShippingQuote?,
    postalQuery: String,
    postalResults: List<PostalDestination>,
    postalSearching: Boolean,
    postalError: String?,
    streetAddress: String,
    recipientName: String,
    whatsappPhone: String,
    checkoutBanner: String?,
    onlinePaymentReady: Boolean,
    onStepVariant: (String, Long) -> Unit,
    onClearCart: () -> Unit,
    onBrowseProducts: () -> Unit,
    onSelectDelivery: (DeliveryOption) -> Unit,
    onPostalQueryChange: (String) -> Unit,
    onSelectDestination: (PostalDestination) -> Unit,
    onStreetChange: (String) -> Unit,
    onRecipientChange: (String) -> Unit,
    onPhoneChange: (String) -> Unit,
    onSubmitOrder: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var showPostalSheet by remember { mutableStateOf(false) }

    val selectedLines = variants.mapNotNull { variant ->
        val kg = cartQuantities[variant.key] ?: 0L
        if (kg > 0L) variant to kg else null
    }
    val totalWeightKg = CartCalculator.totalWeightKg(cartQuantities)
    val subtotal = CartCalculator.productSubtotal(cartQuantities, pricePerKg)
    val effectiveRate = liveShippingQuote?.ratePerKg ?: selectedDestination?.ratePerKg
    val shippingFee = if (deliveryMethod == DeliveryOption.KANTOR_POS &&
        liveShippingQuote != null &&
        liveShippingQuote.weightKg == totalWeightKg
    ) {
        liveShippingQuote.shippingCost
    } else {
        CartCalculator.shippingFee(
            method = deliveryMethod,
            weightKg = totalWeightKg,
            kantorPosRatePerKg = effectiveRate,
        )
    }
    val grandTotal = if (shippingFee != null) subtotal + shippingFee else null

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        text = "Keranjang & Pengiriman",
                        style = MaterialTheme.typography.headlineSmall,
                        color = MaterialTheme.colorScheme.onBackground,
                    )
                    Text(
                        text = if (totalWeightKg > 0L) "$totalWeightKg kg dipilih" else "Belum ada varian dipilih",
                        style = MaterialTheme.typography.bodySmall.tabular(),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                if (selectedLines.isNotEmpty()) {
                    TextButton(
                        onClick = onClearCart,
                        modifier = Modifier.heightIn(min = 48.dp),
                    ) {
                        Text("Kosongkan")
                    }
                }
            }
        }

        if (checkoutBanner != null) {
            item {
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
                        Icon(Icons.Outlined.CheckCircle, contentDescription = null)
                        Text(
                            text = checkoutBanner,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                    }
                }
            }
        }

        if (selectedLines.isEmpty()) {
            item {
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
                        verticalArrangement = Arrangement.spacedBy(10.dp),
                    ) {
                        Icon(
                            imageVector = Icons.Outlined.ShoppingBag,
                            contentDescription = null,
                            modifier = Modifier.size(36.dp),
                            tint = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Text(
                            text = "Keranjang masih kosong",
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Text(
                            text = "Pilih varian kerupuk atom ikan tenggiri dari beranda sebelum mengatur pengiriman.",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Button(
                            onClick = onBrowseProducts,
                            modifier = Modifier.heightIn(min = 48.dp),
                            shape = RoundedCornerShape(24.dp),
                        ) {
                            Text("Pilih Produk")
                        }
                    }
                }
            }
        } else {
            items(selectedLines, key = { it.first.key }) { (variant, kg) ->
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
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
                                painter = painterResource(id = naritaVariantDrawable(variant.key)),
                                contentDescription = variant.name,
                                contentScale = ContentScale.Crop,
                                modifier = Modifier
                                    .size(56.dp)
                                    .clip(RoundedCornerShape(10.dp))
                                    .background(MaterialTheme.colorScheme.surfaceVariant),
                            )
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    text = variant.name,
                                    style = MaterialTheme.typography.titleSmall,
                                )
                                Text(
                                    text = "$kg kg × ${formatRupiah(pricePerKg)}",
                                    style = MaterialTheme.typography.bodySmall.tabular(),
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Text(
                                text = formatRupiah(kg * pricePerKg),
                                style = MaterialTheme.typography.titleSmall.tabular(),
                                fontWeight = FontWeight.Bold,
                            )
                        }
                        NaritaQuantityStepper(
                            kg = kg,
                            variantName = variant.name,
                            onDelta = { delta -> onStepVariant(variant.key, delta) },
                            canIncrement = variant.inStock,
                            canDecrement = true,
                        )
                    }
                }
            }

            item {
                Text(
                    text = "Metode Pengiriman",
                    style = MaterialTheme.typography.titleMedium,
                )
            }

            item {
                val regionalEligible = CartCalculator.isRegionalBlockEligible(totalWeightKg)
                val visibleDeliveryOptions = if (regionalEligible) {
                    DeliveryOption.entries
                } else {
                    listOf(DeliveryOption.PICKUP, DeliveryOption.KANTOR_POS)
                }
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    visibleDeliveryOptions.forEach { option ->
                        val eligible = when (option) {
                            DeliveryOption.PICKUP -> true
                            DeliveryOption.KANTOR_POS -> CartCalculator.isKantorPosEligible(totalWeightKg)
                            DeliveryOption.BATAM,
                            DeliveryOption.KARIMUN,
                            DeliveryOption.TANJUNG_BATU,
                            -> regionalEligible
                        }
                        val feePreview = CartCalculator.shippingFee(
                            method = option,
                            weightKg = totalWeightKg,
                            kantorPosRatePerKg = effectiveRate,
                        )
                        val selected = option == deliveryMethod
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(14.dp))
                                .clickable(enabled = eligible) { onSelectDelivery(option) },
                            shape = RoundedCornerShape(14.dp),
                            color = if (selected) MaterialTheme.colorScheme.primaryContainer.copy(alpha = 0.45f)
                            else MaterialTheme.colorScheme.surface,
                            border = BorderStroke(
                                width = if (selected) 1.5.dp else 1.dp,
                                color = if (selected) MaterialTheme.colorScheme.primary
                                else MaterialTheme.colorScheme.outline,
                            ),
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                                verticalAlignment = Alignment.CenterVertically,
                                horizontalArrangement = Arrangement.spacedBy(8.dp),
                            ) {
                                RadioButton(
                                    selected = selected,
                                    onClick = if (eligible) ({ onSelectDelivery(option) }) else null,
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
                                        !eligible -> "1–50 kg"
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

            if (deliveryMethod == DeliveryOption.KANTOR_POS) {
                item {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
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
                                    imageVector = Icons.Outlined.LocalShipping,
                                    contentDescription = null,
                                    tint = MaterialTheme.colorScheme.primary,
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
                                    imageVector = Icons.Outlined.Search,
                                    contentDescription = null,
                                    modifier = Modifier.size(18.dp),
                                )
                                Spacer(modifier = Modifier.size(8.dp))
                                Text(
                                    text = selectedDestination?.let {
                                        "${it.village}, ${it.city} ${it.postalCode}"
                                    } ?: "Cari daerah atau kode pos",
                                    modifier = Modifier.weight(1f),
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                )
                            }

                            if (selectedDestination != null) {
                                val displayRate = liveShippingQuote?.ratePerKg ?: selectedDestination.ratePerKg
                                val displayEta = liveShippingQuote?.etaDays ?: selectedDestination.etaDays
                                Surface(
                                    shape = RoundedCornerShape(10.dp),
                                    color = MaterialTheme.colorScheme.surfaceVariant,
                                    modifier = Modifier.fillMaxWidth(),
                                ) {
                                    Row(
                                        modifier = Modifier.padding(10.dp),
                                        horizontalArrangement = Arrangement.SpaceBetween,
                                        verticalAlignment = Alignment.CenterVertically,
                                    ) {
                                        Column(modifier = Modifier.weight(1f)) {
                                            Text(
                                                text = "${selectedDestination.district}, ${selectedDestination.city}",
                                                style = MaterialTheme.typography.labelLarge,
                                            )
                                            Text(
                                                text = "${selectedDestination.province} · Kode pos ${selectedDestination.postalCode}",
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
                                                text = "Est. $displayEta hari",
                                                style = MaterialTheme.typography.bodySmall,
                                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                            )
                                        }
                                    }
                                }
                            }

                            if (postalError != null) {
                                StatusPill(text = postalError, tone = PillTone.WARNING)
                            }

                            OutlinedTextField(
                                value = streetAddress,
                                onValueChange = onStreetChange,
                                label = { Text("Alamat jalan & nomor rumah") },
                                placeholder = { Text("Jl. Merdeka No. 12, RT 02/04") },
                                modifier = Modifier.fillMaxWidth(),
                                singleLine = true,
                            )
                        }
                    }
                }
            } else if (deliveryMethod == DeliveryOption.BATAM || deliveryMethod == DeliveryOption.KARIMUN) {
                item {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = RoundedCornerShape(16.dp),
                        color = MaterialTheme.colorScheme.surface,
                        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                    ) {
                        Column(
                            modifier = Modifier.padding(14.dp),
                            verticalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Text(
                                text = if (deliveryMethod == DeliveryOption.BATAM) {
                                    "Alamat Pengantaran Batam"
                                } else {
                                    "Pelabuhan Tujuan di Karimun"
                                },
                                style = MaterialTheme.typography.titleSmall,
                            )
                            OutlinedTextField(
                                value = streetAddress,
                                onValueChange = onStreetChange,
                                label = {
                                    Text(
                                        if (deliveryMethod == DeliveryOption.BATAM) "Alamat lengkap di Batam"
                                        else "Nama pelabuhan tujuan",
                                    )
                                },
                                placeholder = {
                                    Text(
                                        if (deliveryMethod == DeliveryOption.BATAM) "Komplek Nagoya Indah Blok A No. 5"
                                        else "Pelabuhan Domestik Tanjung Balai Karimun",
                                    )
                                },
                                modifier = Modifier.fillMaxWidth(),
                                singleLine = true,
                            )
                        }
                    }
                }
            }

            item {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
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
                            value = recipientName,
                            onValueChange = onRecipientChange,
                            label = { Text("Nama penerima") },
                            modifier = Modifier.fillMaxWidth(),
                            singleLine = true,
                        )
                        OutlinedTextField(
                            value = whatsappPhone,
                            onValueChange = onPhoneChange,
                            label = { Text("Nomor WhatsApp") },
                            placeholder = { Text("081234567890") },
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
                            modifier = Modifier.fillMaxWidth(),
                            singleLine = true,
                        )
                    }
                }
            }

            item {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(18.dp),
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                ) {
                    Column(
                        modifier = Modifier.padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            text = "Ringkasan Pembayaran",
                            style = MaterialTheme.typography.titleMedium,
                        )
                        SummaryLine("Berat total", "$totalWeightKg kg")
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
                            label = "Total bayar",
                            value = grandTotal?.let(::formatRupiah) ?: "Menunggu ongkir",
                            bold = true,
                        )

                        Spacer(modifier = Modifier.height(4.dp))
                        val isOnline = deliveryMethod != DeliveryOption.PICKUP
                        val needsAddress = deliveryMethod == DeliveryOption.KANTOR_POS ||
                            deliveryMethod == DeliveryOption.BATAM ||
                            deliveryMethod == DeliveryOption.KARIMUN
                        val ctaEnabled = grandTotal != null &&
                            recipientName.isNotBlank() &&
                            whatsappPhone.isNotBlank() &&
                            (!needsAddress || streetAddress.isNotBlank()) &&
                            (!isOnline || onlinePaymentReady)
                        Button(
                            onClick = onSubmitOrder,
                            enabled = ctaEnabled,
                            modifier = Modifier
                                .fillMaxWidth()
                                .heightIn(min = 50.dp),
                            shape = RoundedCornerShape(25.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = MaterialTheme.colorScheme.primary,
                                contentColor = MaterialTheme.colorScheme.onPrimary,
                            ),
                        ) {
                            Text(
                                text = if (isOnline) "Bayar online via DOKU" else "Buat pesanan",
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
                    value = postalQuery,
                    onValueChange = onPostalQueryChange,
                    label = { Text("Ketik minimal 3 huruf (kelurahan, kota, atau kode pos)") },
                    leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null) },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                )
                if (postalSearching) {
                    LinearProgressIndicator(modifier = Modifier.fillMaxWidth())
                }
                if (postalError != null) {
                    StatusPill(text = postalError, tone = PillTone.WARNING)
                }
                if (postalResults.isEmpty() && !postalSearching) {
                    Text(
                        text = if (postalQuery.trim().length < 3) {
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
                        items = postalResults,
                        key = { "${it.postalCode}-${it.village}-${it.district}-${it.city}" },
                    ) { dest ->
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(12.dp))
                                .clickable(enabled = dest.selectable) {
                                    onSelectDestination(dest)
                                    showPostalSheet = false
                                },
                            shape = RoundedCornerShape(12.dp),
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
