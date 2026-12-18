package com.narita.kerupukatom.ui.customer

import com.narita.kerupukatom.ui.components.ScreenTitle
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlinx.coroutines.delay
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.ShopInfo
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.components.higPressScale
import com.narita.kerupukatom.ui.state.OrdersUiState
import com.narita.kerupukatom.ui.theme.tabular

@Composable
fun CustomerOrdersScreen(
    ordersState: OrdersUiState,
    shopInfo: ShopInfo,
    onResumeCheckout: () -> Unit,
    onPay: (Long) -> Unit,
    onRecheckPayment: (Long) -> Unit,
    onRepeatOrder: (CustomerOrderCard) -> Unit,
    modifier: Modifier = Modifier,
    onRefreshHistory: (() -> Unit)? = null,
    resolutionPanel: @Composable (Long) -> Unit = {},
) {
    var unpaidOnly by remember { mutableStateOf(false) }
    var search by remember(onRefreshHistory == null) { mutableStateOf("") }
    val orders = ordersState.orders
    val now by produceState(Instant.now(), orders) {
        do {
            value = Instant.now()
            if (orders.none { it.status == "pending" && it.paymentDeadline?.isAfter(value) == true }) break
            delay(1000)
        } while (true)
    }
    val deadlineFormat = remember {
        DateTimeFormatter.ofPattern("dd MMM yyyy, HH:mm:ss z", Locale.forLanguageTag("id-ID"))
            .withZone(ZoneId.systemDefault())
    }
    val visibleOrders = remember(orders, unpaidOnly, search) {
        orders.filter {
            (!unpaidOnly || it.status == "pending" || it.status == "pickup_unpaid") &&
                it.id.toString().contains(search)
        }
    }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item(key = "orders_header") {
            Column {
                ScreenTitle("Pesanan Saya", R.drawable.ic_receipt)
                Text(
                    text = if (onRefreshHistory == null) "Pesanan yang dibuat di perangkat ini" else "Pesanan dari semua perangkat",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                if (onRefreshHistory != null) {
                    OutlinedButton(onClick = onRefreshHistory) { Text("Perbarui pesanan") }
                } else if (orders.isNotEmpty()) {
                    androidx.compose.material3.OutlinedTextField(
                        value = search,
                        onValueChange = { search = it.filter(Char::isDigit).take(19) },
                        label = { Text("Cari nomor pesanan tamu") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth(),
                    )
                }
            }
        }

        item(key = "orders_filter") {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                FilterChip(
                    shape = MaterialTheme.shapes.large,
                    modifier = Modifier.heightIn(min = 48.dp),
                    selected = !unpaidOnly,
                    onClick = { unpaidOnly = false },
                    label = { Text("Terbaru (${orders.size})") },
                )
                FilterChip(
                    shape = MaterialTheme.shapes.large,
                    modifier = Modifier.heightIn(min = 48.dp),
                    selected = unpaidOnly,
                    onClick = { unpaidOnly = true },
                    label = { Text("Belum dibayar") },
                )
            }
        }

        if (ordersState.orderFeedback != null) {
            item(key = "orders_feedback") {
                StatusPill(text = ordersState.orderFeedback, tone = PillTone.INFO)
            }
        }

        if (ordersState.pending) {
            item(key = "pending_checkout") {
                Button(onClick = onResumeCheckout, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                    Text("Lanjutkan konfirmasi")
                }
            }
        }
        if (visibleOrders.isEmpty() && !ordersState.pending) {
            item(key = "orders_empty") {
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = MaterialTheme.shapes.large,
                    color = MaterialTheme.colorScheme.surfaceVariant,
                ) {
                    Column(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(24.dp),
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Icon(
                            painter = painterResource(id = R.drawable.ic_receipt),
                            contentDescription = null,
                            tint = MaterialTheme.colorScheme.primary,
                            modifier = Modifier.size(56.dp),
                        )
                        Text(
                            text = if (search.isNotEmpty()) "Pesanan tidak ditemukan" else if (unpaidOnly) "Tidak ada tagihan aktif" else "Belum ada pesanan",
                            style = MaterialTheme.typography.titleLarge,
                        )
                        Text(
                            text = if (search.isNotEmpty()) {
                                "Periksa nomor dan filter pesanan di perangkat ini."
                            } else if (unpaidOnly) {
                                "Tidak ada tagihan yang menunggu pembayaran saat ini."
                            } else {
                                "Pesanan Anda akan muncul di sini setelah checkout."
                            },
                            style = MaterialTheme.typography.bodyMedium,
                            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        } else {
            items(visibleOrders, key = { it.id }) { order ->
                val repeatInteraction = remember { MutableInteractionSource() }
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = MaterialTheme.shapes.large,
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
                ) {
                    Column(
                        modifier = Modifier.padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Column {
                                Text(
                                    text = "Pesanan #${order.id}",
                                    style = MaterialTheme.typography.titleMedium.tabular(),
                                )
                                Text(
                                    text = order.createdLabel,
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            StatusPill(
                                text = order.statusLabel,
                                tone = when (order.status) {
                                    "paid" -> PillTone.SUCCESS
                                    "pending", "pickup_unpaid", "late_paid" -> PillTone.WARNING
                                    else -> PillTone.NEUTRAL
                                },
                            )
                        }

                        order.paymentNotice?.let { notice ->
                            Text(text = notice, style = MaterialTheme.typography.bodyMedium)
                        }
                        Text(
                            text = order.itemsSummary,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                        Text(
                            text = order.methodLabel,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )

                        HorizontalDivider()
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                        ) {
                            Text("Total pesanan", style = MaterialTheme.typography.bodyMedium)
                            Text(
                                text = formatRupiah(order.totalAmount),
                                style = MaterialTheme.typography.titleMedium.tabular(),
                                fontWeight = FontWeight.Bold,
                            )
                        }
                        if (order.status == "pending" && !order.paymentHeld) {
                            val deadline = order.paymentDeadline
                            val message = when {
                                deadline == null -> "Batas pembayaran belum tersedia. Periksa status pesanan."
                                !deadline.isAfter(now) -> "Batas pembayaran telah lewat. Periksa status pesanan."
                                !order.canPay -> "Batas pembayaran: ${deadlineFormat.format(deadline)}. Periksa status pesanan."
                                else -> "Batas pembayaran: ${deadlineFormat.format(deadline)}"
                            }
                            Text(message, style = MaterialTheme.typography.bodyMedium)
                        }
                        if (order.canPayAt(now)) {
                            Button(
                                onClick = { onPay(order.id) },
                                modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp),
                                shape = MaterialTheme.shapes.small,
                            ) {
                                Text("Bayar via DOKU")
                            }
                        }
                        order.resolutionKey?.let { resolutionKey ->
                            androidx.compose.runtime.key(resolutionKey) { resolutionPanel(order.id) }
                        }
                        FlowRow(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.spacedBy(8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            if (order.canRecheckPayment) {
                                OutlinedButton(
                                    onClick = { onRecheckPayment(order.id) },
                                    modifier = Modifier.weight(1f).heightIn(min = 48.dp),
                                    shape = MaterialTheme.shapes.small,
                                    contentPadding = PaddingValues(8.dp),
                                ) {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_refresh),
                                        contentDescription = null,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Spacer(modifier = Modifier.size(4.dp))
                                    Text("Periksa status", style = MaterialTheme.typography.labelMedium)
                                }
                            }
                            if (order.canRepeatOrder) {
                                OutlinedButton(
                                    onClick = { onRepeatOrder(order) },
                                    interactionSource = repeatInteraction,
                                    modifier = Modifier
                                        .weight(1f)
                                        .heightIn(min = 48.dp)
                                        .higPressScale(repeatInteraction),
                                    shape = MaterialTheme.shapes.small,
                                    contentPadding = PaddingValues(8.dp),
                                ) {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_replay),
                                        contentDescription = null,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Spacer(modifier = Modifier.size(4.dp))
                                    Text("Pesan lagi", style = MaterialTheme.typography.labelMedium)
                                }
                            }
                        }
                    }
                }
            }
        }

        item(key = "orders_help") {
            Surface(
                modifier = Modifier.fillMaxWidth(),
                shape = MaterialTheme.shapes.large,
                color = MaterialTheme.colorScheme.surfaceVariant,
                border = BorderStroke(1.dp, MaterialTheme.colorScheme.outlineVariant),
            ) {
                Row(
                    modifier = Modifier.padding(14.dp),
                    horizontalArrangement = Arrangement.spacedBy(12.dp),
                    verticalAlignment = Alignment.Top,
                ) {
                    Icon(
                        painter = painterResource(id = R.drawable.ic_whatsapp),
                        contentDescription = null,
                        tint = MaterialTheme.colorScheme.primary,
                        modifier = Modifier.size(20.dp),
                    )
                    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                        Text(
                            text = "Bantuan & Grosir Narita",
                            style = MaterialTheme.typography.titleSmall,
                        )
                        Text(
                            text = "WhatsApp resmi: +62 812 6841 5522 · store@kerupuknarita.com",
                            style = MaterialTheme.typography.bodySmall,
                        )
                        Text(
                            text = "${shopInfo.street}, ${shopInfo.area}",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        }
    }
}
