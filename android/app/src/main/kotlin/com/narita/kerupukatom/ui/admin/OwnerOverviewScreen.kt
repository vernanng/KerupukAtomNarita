package com.narita.kerupukatom.ui.admin

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.isSystemInDarkTheme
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
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.CheckCircle
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material.icons.outlined.Storefront
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.rememberModalBottomSheetState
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
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.model.AdminOrderTicket
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.components.PillTone
import com.narita.kerupukatom.ui.components.StatusPill
import com.narita.kerupukatom.ui.theme.NaritaColors
import com.narita.kerupukatom.ui.theme.tabular

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OwnerOverviewScreen(
    overview: AdminOverviewResponse,
    selectedFilter: String,
    ownerFeedback: String?,
    baseUrl: String,
    ownerToken: String,
    onSelectFilter: (String) -> Unit,
    onTicketAction: (Long, String) -> Unit,
    onSaveConnection: (String, String) -> Unit,
    onOpenStockTab: () -> Unit,
    onSwitchToStorefront: () -> Unit,
    modifier: Modifier = Modifier,
) {
    var activeTicket by remember { mutableStateOf<AdminOrderTicket?>(null) }
    var showConnectionSheet by remember { mutableStateOf(false) }

    LazyColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 14.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(20.dp))
                    .background(Brush.linearGradient(NaritaColors.AdminHeaderGradient))
                    .padding(18.dp),
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Row(
                            modifier = Modifier.weight(1f),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            Image(
                                painter = painterResource(id = R.drawable.ic_narita_mark),
                                contentDescription = "Narita mark",
                                modifier = Modifier
                                    .size(30.dp)
                                    .clip(RoundedCornerShape(8.dp)),
                            )
                            Column {
                                Text(
                                    text = "Admin Console",
                                    style = MaterialTheme.typography.titleLarge,
                                    color = Color.White,
                                )
                                Text(
                                    text = if (ownerToken.isNotBlank()) "Connected · Owner" else "Narita · Owner",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = Color.White.copy(alpha = 0.82f),
                                    maxLines = 1,
                                )
                            }
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Surface(
                                onClick = { showConnectionSheet = true },
                                shape = RoundedCornerShape(20.dp),
                                color = Color.White.copy(alpha = 0.16f),
                                border = BorderStroke(1.dp, Color.White.copy(alpha = 0.3f)),
                                modifier = Modifier.heightIn(min = 40.dp),
                            ) {
                                Box(
                                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 8.dp),
                                    contentAlignment = Alignment.Center,
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Settings,
                                        contentDescription = "Server and owner token",
                                        tint = Color.White,
                                        modifier = Modifier.size(18.dp),
                                    )
                                }
                            }
                            Surface(
                                onClick = onSwitchToStorefront,
                                shape = RoundedCornerShape(20.dp),
                                color = Color.White.copy(alpha = 0.16f),
                                border = BorderStroke(1.dp, Color.White.copy(alpha = 0.3f)),
                                modifier = Modifier.heightIn(min = 40.dp),
                            ) {
                                Row(
                                    modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(6.dp),
                                ) {
                                    Icon(
                                        imageVector = Icons.Outlined.Storefront,
                                        contentDescription = null,
                                        tint = Color.White,
                                        modifier = Modifier.size(16.dp),
                                    )
                                    Text(
                                        text = "Storefront",
                                        style = MaterialTheme.typography.labelMedium,
                                        color = Color.White,
                                    )
                                }
                            }
                        }
                    }
                    Text(
                        text = "${overview.totalActionable} actionable ${if (overview.totalActionable == 1) "order" else "orders"} · ${overview.totalStockKg} kg online stock",
                        style = MaterialTheme.typography.bodyMedium.tabular(),
                        color = Color.White.copy(alpha = 0.92f),
                    )
                }
            }
        }

        if (ownerFeedback != null) {
            item {
                StatusPill(
                    text = ownerFeedback,
                    tone = if (ownerFeedback.contains("error", ignoreCase = true) ||
                        ownerFeedback.contains("required", ignoreCase = true) ||
                        ownerFeedback.contains("failed", ignoreCase = true) ||
                        ownerFeedback.contains("unavailable", ignoreCase = true)
                    ) PillTone.ERROR else PillTone.SUCCESS,
                )
            }
        }

        item {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    AdminStatCard(
                        title = "Needs attention",
                        value = "${overview.totalActionable} ${if (overview.totalActionable == 1) "order" else "orders"}",
                        subtitle = "Oldest queue tickets first",
                        onClick = { onSelectFilter("all") },
                        modifier = Modifier.weight(1f),
                    )
                    AdminStatCard(
                        title = "Store pickup",
                        value = "${overview.pickupCount} ${if (overview.pickupCount == 1) "ticket" else "tickets"}",
                        subtitle = "Moro counter collection",
                        onClick = { onSelectFilter("pickup") },
                        modifier = Modifier.weight(1f),
                    )
                }
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                ) {
                    AdminStatCard(
                        title = "Delivery & ports",
                        value = "${overview.shippingCount} ${if (overview.shippingCount == 1) "ticket" else "tickets"}",
                        subtitle = "Kantor Pos & regional",
                        onClick = { onSelectFilter("shipping") },
                        modifier = Modifier.weight(1f),
                    )
                    AdminStatCard(
                        title = "Online stock",
                        value = "${overview.totalStockKg} kg",
                        subtitle = "${overview.lowStockCount} low · ${overview.soldOutCount} sold out",
                        onClick = onOpenStockTab,
                        modifier = Modifier.weight(1f),
                    )
                }
            }
        }

        item {
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(
                        selected = selectedFilter == "all",
                        onClick = { onSelectFilter("all") },
                        label = { Text("All (${overview.totalActionable})") },
                    )
                    FilterChip(
                        selected = selectedFilter == "pickup",
                        onClick = { onSelectFilter("pickup") },
                        label = { Text("Store pickup (${overview.pickupCount})") },
                    )
                    FilterChip(
                        selected = selectedFilter == "shipping",
                        onClick = { onSelectFilter("shipping") },
                        label = { Text("Delivery (${overview.shippingCount})") },
                    )
                }
                if (overview.filteredTotal > overview.orders.size) {
                    Text(
                        text = "Showing oldest ${overview.orders.size} of ${overview.filteredTotal} matching orders",
                        style = MaterialTheme.typography.bodySmall.tabular(),
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }

        if (overview.orders.isEmpty()) {
            item {
                val emptyIconTint = if (isSystemInDarkTheme()) Color(0xFF34D399) else NaritaColors.StatusSuccessFg
                Surface(
                    modifier = Modifier.fillMaxWidth(),
                    shape = RoundedCornerShape(16.dp),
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
                            imageVector = Icons.Outlined.CheckCircle,
                            contentDescription = null,
                            tint = emptyIconTint,
                            modifier = Modifier.size(32.dp),
                        )
                        Text(
                            text = "You're all caught up.",
                            style = MaterialTheme.typography.titleMedium,
                        )
                        Text(
                            text = "No actionable orders match the selected filter.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }
        } else {
            items(overview.orders, key = { it.id }) { ticket ->
                Surface(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(16.dp))
                        .clickable { activeTicket = ticket },
                    shape = RoundedCornerShape(16.dp),
                    color = MaterialTheme.colorScheme.surface,
                    border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
                ) {
                    Column(
                        modifier = Modifier.padding(14.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Row(
                            modifier = Modifier.fillMaxWidth(),
                            horizontalArrangement = Arrangement.SpaceBetween,
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Text(
                                text = "#${ticket.id} · ${ticket.customerLabel}",
                                style = MaterialTheme.typography.titleSmall.tabular(),
                                modifier = Modifier.weight(1f),
                            )
                            Text(
                                text = formatRupiah(ticket.total),
                                style = MaterialTheme.typography.titleSmall.tabular(),
                                fontWeight = FontWeight.Bold,
                            )
                        }
                        Text(
                            text = ticket.items,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Medium,
                        )
                        Text(
                            text = ticket.deliveryLabel,
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            StatusPill(
                                text = when (ticket.status) {
                                    "paid" -> "Paid"
                                    "pickup_unpaid" -> "Unpaid · pay at pickup"
                                    "late_paid" -> "Late paid · needs date"
                                    else -> "Pending payment"
                                },
                                tone = when (ticket.status) {
                                    "paid" -> PillTone.SUCCESS
                                    "pickup_unpaid", "pending", "late_paid" -> PillTone.WARNING
                                    else -> PillTone.NEUTRAL
                                },
                            )
                            if (ticket.fulfillment == "pickup_ready") {
                                StatusPill(text = "Ready for pickup", tone = PillTone.SUCCESS)
                            }
                        }
                    }
                }
            }
        }
    }

    activeTicket?.let { ticket ->
        ModalBottomSheet(
            onDismissRequest = { activeTicket = null },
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
                    text = "Order #${ticket.id}",
                    style = MaterialTheme.typography.headlineSmall.tabular(),
                )
                Text(
                    text = "${ticket.customerLabel} · ${formatRupiah(ticket.total)}",
                    style = MaterialTheme.typography.titleSmall.tabular(),
                )
                Text(
                    text = "${ticket.items}\n${ticket.deliveryLabel}",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )

                val canMarkPickupReady = ticket.method == "pickup" &&
                    ticket.fulfillment != "pickup_ready" &&
                    (ticket.status == "paid" || ticket.status == "pickup_unpaid")
                val canRecordPaymentAndPickup = ticket.method == "pickup" && ticket.status == "pickup_unpaid"
                val canRecordPrepaidPickup = ticket.method == "pickup" &&
                    ticket.status == "paid" &&
                    ticket.fulfillment == "pickup_ready"
                val canDispatch = ticket.method != "pickup" && ticket.status == "paid"
                val canCancelPickup = ticket.method == "pickup" && ticket.status == "pickup_unpaid"

                if (canMarkPickupReady) {
                    Button(
                        onClick = {
                            onTicketAction(ticket.id, "pickup_ready")
                            activeTicket = null
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text("Ready for pickup")
                    }
                }
                if (canRecordPaymentAndPickup) {
                    Button(
                        onClick = {
                            onTicketAction(ticket.id, "pickup_paid")
                            activeTicket = null
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text("Record payment & pickup")
                    }
                }
                if (canRecordPrepaidPickup) {
                    Button(
                        onClick = {
                            onTicketAction(ticket.id, "pickup_collected")
                            activeTicket = null
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text("Record pickup")
                    }
                }
                if (canDispatch) {
                    Button(
                        onClick = {
                            onTicketAction(ticket.id, "dispatched")
                            activeTicket = null
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                    ) {
                        Text("Dispatched to carrier")
                    }
                }
                if (canCancelPickup) {
                    OutlinedButton(
                        onClick = {
                            onTicketAction(ticket.id, "pickup_cancel")
                            activeTicket = null
                        },
                        modifier = Modifier
                            .fillMaxWidth()
                            .heightIn(min = 48.dp),
                        colors = ButtonDefaults.outlinedButtonColors(
                            contentColor = NaritaColors.StatusErrorFg,
                        ),
                    ) {
                        Text("Cancel order & release stock")
                    }
                }
                if (!canMarkPickupReady && !canRecordPaymentAndPickup && !canRecordPrepaidPickup && !canDispatch && !canCancelPickup) {
                    Text(
                        text = "This order is awaiting payment verification or resolution before fulfillment actions are available.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
            }
        }
    }

    if (showConnectionSheet) {
        var draftUrl by remember(baseUrl) { mutableStateOf(baseUrl) }
        var draftToken by remember(ownerToken) { mutableStateOf(ownerToken) }
        ModalBottomSheet(
            onDismissRequest = { showConnectionSheet = false },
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
                    text = "API & Owner Session",
                    style = MaterialTheme.typography.titleLarge,
                )
                Text(
                    text = "Connect to your Go server and verified owner Bearer session token to inspect live orders and update SQLite stock.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedTextField(
                    value = draftUrl,
                    onValueChange = { draftUrl = it },
                    label = { Text("Server base URL") },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                )
                OutlinedTextField(
                    value = draftToken,
                    onValueChange = { draftToken = it },
                    label = { Text("Owner Bearer token (64-char hex)") },
                    modifier = Modifier.fillMaxWidth(),
                    singleLine = true,
                )
                Button(
                    onClick = {
                        onSaveConnection(draftUrl.trim(), draftToken.trim())
                        showConnectionSheet = false
                    },
                    modifier = Modifier
                        .fillMaxWidth()
                        .heightIn(min = 48.dp),
                ) {
                    Text("Connect & sync")
                }
            }
        }
    }
}

@Composable
private fun AdminStatCard(
    title: String,
    value: String,
    subtitle: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick),
        shape = RoundedCornerShape(14.dp),
        color = MaterialTheme.colorScheme.surface,
        border = BorderStroke(1.dp, MaterialTheme.colorScheme.outline),
    ) {
        Column(
            modifier = Modifier.padding(14.dp),
            verticalArrangement = Arrangement.spacedBy(4.dp),
        ) {
            Text(
                text = title,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = value,
                style = MaterialTheme.typography.titleLarge.tabular(),
                fontWeight = FontWeight.Bold,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = subtitle,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}
