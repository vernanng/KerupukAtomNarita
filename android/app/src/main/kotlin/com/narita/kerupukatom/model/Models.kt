package com.narita.kerupukatom.model

import androidx.compose.runtime.Immutable
import kotlinx.serialization.Serializable

enum class PackSize(
    val grams: Long,
    val suffix: String,
    val label: String,
) {
    PACK_500G(grams = 500L, suffix = "-500g", label = "500 g"),
    PACK_1KG(grams = 1000L, suffix = "", label = "1 kg"),
}

@Immutable
@Serializable
data class ShopInfo(
    val name: String,
    val street: String,
    val area: String,
    val plusCode: String,
    val mapsUrl: String,
)

@Immutable
@Serializable
data class VariantItem(
    val key: String,
    val name: String,
    val color: String,
    val shape: String,
    val description: String,
    val imagePath: String,
    val inStock: Boolean,
    val inStock500g: Boolean = inStock,
    val inStock1Kg: Boolean = inStock,
) {
    // If a kilogram is unavailable, at most one half-kilo pack can fit.
    // Larger shared-stock limits are checked by the server at quote time.
    fun canOrder(packSize: PackSize, count: Long): Boolean =
        count in 1L..4294967295L && isPackInStock(packSize) && (inStock1Kg || count == 1L)

    fun isPackInStock(packSize: PackSize): Boolean = when (packSize) {
        PackSize.PACK_500G -> inStock500g
        PackSize.PACK_1KG -> inStock1Kg
    }
}

@Immutable
@Serializable
data class StorefrontResponse(
    val shop: ShopInfo,
    val pricePerKg: Long,
    val pricePer500g: Long,
    val onlinePaymentReady: Boolean,
    val kantorPosMinRatePerKg: Long,
    val variants: List<VariantItem>,
)

@Immutable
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

@Immutable
@Serializable
data class ShippingQuote(
    val provinceCode: String,
    val provinceName: String,
    val weightKg: Long,
    val weightGrams: Long = weightKg * 1000L,
    val billableKg: Long = weightKg,
    val ratePerKg: Long,
    val shippingCost: Long,
    val etaDays: Int,
)

@Immutable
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

@Immutable
@Serializable
data class AdminStockLine(
    val key: String,
    val name: String,
    val kg: Long,
    val level: String,
    val grams: Long = kg * 1000L,
)

@Immutable
@Serializable
data class AdminOverviewResponse(
    val ordersReady: Boolean,
    val filter: String,
    val totalActionable: Int,
    val pickupCount: Int,
    val shippingCount: Int,
    val filteredTotal: Int,
    val totalStockKg: Long,
    val totalStockGrams: Long = totalStockKg * 1000L,
    val lowStockCount: Int,
    val soldOutCount: Int,
    val orders: List<AdminOrderTicket>,
    val stock: List<AdminStockLine>,
)

@Immutable
@Serializable
data class StockEditPayload(
    val variant: String,
    val previousGrams: Long,
    val desiredGrams: Long,
)

@Immutable
@Serializable
data class StockUpdateRequest(
    val edits: List<StockEditPayload>,
)

@Immutable
@Serializable
data class StockUpdateResponse(
    val saved: Boolean,
    val stock: List<AdminStockLine>,
)

@Immutable
@Serializable
data class StockConflictResponse(
    val error: String,
    val stock: List<AdminStockLine> = emptyList(),
)

@Immutable
@Serializable
data class ApiErrorResponse(
    val error: String,
)

enum class CustomerTab {
    HOME,
    CART,
    ORDERS,
    ACCOUNT,
}

enum class DeliveryOption(
    val code: String,
    val title: String,
    val subtitle: String,
) {
    PICKUP(
        code = "pickup",
        title = "Ambil di Toko Moro",
        subtitle = "Gratis ongkir · Bayar saat ambil",
    ),
    KANTOR_POS(
        code = "kantor_pos",
        title = "Kirim via Kantor Pos (Pos Reguler)",
        subtitle = "Seluruh Indonesia (38 provinsi · 500 g–50 kg · Bayar online)",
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

@Immutable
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
    val canPay: Boolean = false,
    val paymentDeadline: java.time.Instant? = null,
    val paymentFollowUp: String? = null,
) {
    fun canPayAt(now: java.time.Instant) =
        !paymentHeld && canPay && status == "pending" && paymentDeadline?.isAfter(now) == true

    val resolutionKey get() = if (status == "late_paid") id to paymentFollowUp else null

    val paymentHeld get() = paymentFollowUp == "contact_store" && (status == "pending" || status == "expired")
    val canRepeatOrder get() = status != "late_paid" && !paymentHeld

    val paymentNotice: String?
        get() = when (status) {
            "pending", "expired" -> if (paymentHeld) "Jangan bayar lagi. Hubungi Narita dengan nomor pesanan ini untuk memeriksa pembayaran sebelumnya." else null
            "late_paid" -> when (paymentFollowUp) {
                "awaiting_stock" -> "Anda memilih menunggu stok pengganti. Jangan bayar lagi."
                "refund_pending" -> "Permintaan pengembalian dana sudah diterima. Tunggu konfirmasi dari Narita. Jangan bayar lagi."
                "refund_failed" -> "Pengembalian dana gagal. Hubungi Narita dengan nomor pesanan ini. Jangan bayar lagi."
                else -> "Pembayaran Anda sudah kami terima setelah batas waktu, tetapi stok belum cukup. Jangan bayar lagi. Buka Pilihan penyelesaian pada rincian pesanan ini."
            }
            "refunded" -> "Pengembalian dana sudah dikonfirmasi. Periksa riwayat transaksi pada metode pembayaran yang Anda gunakan."
            else -> null
        }
}
