package com.narita.kerupukatom.model

import kotlinx.serialization.Serializable

@Serializable
data class ShopInfo(
    val name: String,
    val street: String,
    val area: String,
    val plusCode: String,
    val mapsUrl: String,
)

@Serializable
data class VariantItem(
    val key: String,
    val name: String,
    val color: String,
    val shape: String,
    val description: String,
    val imagePath: String,
    val inStock: Boolean,
)

@Serializable
data class StorefrontResponse(
    val shop: ShopInfo,
    val pricePerKg: Long,
    val onlinePaymentReady: Boolean,
    val kantorPosMinRatePerKg: Long,
    val variants: List<VariantItem>,
)

@Serializable
data class PostalDestination(
    val village: String,
    val district: String,
    val city: String,
    val province: String,
    val postalCode: String,
    val provinceCode: String,
    val ratePerKg: Long,
    val etaDays: Int,
    val selectable: Boolean,
)

@Serializable
data class ShippingQuote(
    val provinceCode: String,
    val provinceName: String,
    val weightKg: Long,
    val ratePerKg: Long,
    val shippingCost: Long,
    val etaDays: Int,
)

@Serializable
data class AdminOrderTicket(
    val id: Long,
    val total: Long,
    val method: String,
    val deliveryLabel: String,
    val status: String,
    val customerLabel: String,
    val items: String,
    val fulfillment: String = "",
)

@Serializable
data class AdminStockLine(
    val key: String,
    val name: String,
    val kg: Long,
    val level: String,
)

@Serializable
data class AdminOverviewResponse(
    val ordersReady: Boolean,
    val filter: String,
    val totalActionable: Int,
    val pickupCount: Int,
    val shippingCount: Int,
    val filteredTotal: Int,
    val totalStockKg: Long,
    val lowStockCount: Int,
    val soldOutCount: Int,
    val orders: List<AdminOrderTicket>,
    val stock: List<AdminStockLine>,
)

@Serializable
data class StockEditPayload(
    val variant: String,
    val previousKg: Long,
    val desiredKg: Long,
)

@Serializable
data class StockUpdateRequest(
    val edits: List<StockEditPayload>,
)

@Serializable
data class StockUpdateResponse(
    val saved: Boolean,
    val stock: List<AdminStockLine>,
)

@Serializable
data class StockConflictResponse(
    val error: String,
    val stock: List<AdminStockLine> = emptyList(),
)

@Serializable
data class ApiErrorResponse(
    val error: String,
)

enum class AppMode {
    CUSTOMER,
    OWNER,
}

enum class CustomerTab {
    HOME,
    CART,
    ORDERS,
}

enum class OwnerTab {
    OVERVIEW,
    STOCK,
}

enum class DeliveryOption(
    val code: String,
    val title: String,
    val subtitle: String,
) {
    PICKUP(
        code = "pickup",
        title = "Ambil di Toko Moro",
        subtitle = "Gratis · Bayar saat ambil atau bayar online",
    ),
    KANTOR_POS(
        code = "kantor_pos",
        title = "Kirim via Kantor Pos (Pos Reguler)",
        subtitle = "Seluruh Indonesia (38 provinsi · 1–50 kg · Bayar online)",
    ),
    BATAM(
        code = "batam",
        title = "Antar ke Alamat Batam",
        subtitle = "Rp 40.000 per 20 kg · Kelipatan 20 kg",
    ),
    KARIMUN(
        code = "karimun",
        title = "Ambil di Pelabuhan Karimun",
        subtitle = "Rp 30.000 per 20 kg · Kelipatan 20 kg",
    ),
    TANJUNG_BATU(
        code = "tanjung_batu",
        title = "Ambil di Pelabuhan Tanjung Batu",
        subtitle = "Rp 20.000 per 20 kg · Kelipatan 20 kg",
    ),
}

data class CartState(
    val quantities: Map<String, Long> = emptyMap(),
    val pricePerKg: Long = 80_000L,
)

data class CustomerOrderCard(
    val id: Long,
    val createdLabel: String,
    val status: String,
    val statusLabel: String,
    val methodLabel: String,
    val itemsSummary: String,
    val lines: Map<String, Long>,
    val totalAmount: Long,
    val canRecheckPayment: Boolean,
)
