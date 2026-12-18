package com.narita.kerupukatom.data

import com.narita.kerupukatom.model.*
import com.narita.kerupukatom.ui.state.CartUiState
import kotlinx.collections.immutable.toImmutableMap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.withContext
import java.time.Instant
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

private val guestTokenPattern = Regex("[0-9a-f]{64}")

@Serializable
internal data class OrderLine(val variant: String, val quantity: Long, val pack_grams: Long) {
    val pack get() = PackSize.entries.single { it.grams == pack_grams }
    val key get() = CartCalculator.packKey(variant, pack)
    val summary get() = "${variant.replace('-', ' ')} · $quantity × ${pack.label}"
}

@Serializable
internal data class Basket(
    val items: List<OrderLine>, val delivery_method: String, val recipient_name: String, val whatsapp: String,
    val province: String, val city: String, val postal_code: String, val address: String,
) {
    val method get() = deliveryTitle(delivery_method)
}

private fun Map<String, Long>.orderLines() = map { (key, count) ->
    val (variant, pack) = CartCalculator.splitPackKey(key)
    OrderLine(variant, count, pack.grams)
}.sortedBy { it.key }

@Serializable private class RepeatPreview(val allowed: Set<String>)

internal fun CartUiState.basket(): Basket {
    val dest = selectedDestination.takeIf { deliveryMethod == DeliveryOption.KANTOR_POS }
    val pickup = deliveryMethod == DeliveryOption.PICKUP
    return Basket(
        packQuantities.orderLines(),
        if (pickup) "moro_pickup" else deliveryMethod.code, recipientName.trim(), whatsappPhone.trim(),
        dest?.provinceCode.orEmpty(), dest?.city.orEmpty(), dest?.postalCode.orEmpty(),
        if (pickup || deliveryMethod == DeliveryOption.TANJUNG_BATU) "" else streetAddress.trim(),
    )
}

internal fun CartUiState.receiptMessage(orderID: Long): String {
    val message = "Pesanan #$orderID tercatat."
    return if (packQuantities.isEmpty()) message else "$message Keranjang yang berubah tetap disimpan."
}

private fun deliveryTitle(code: String) = DeliveryOption.entries.single {
    it.code == if (code == "moro_pickup") "pickup" else code
}.title

internal fun CartUiState.withDraft(draft: NaritaDraftSnapshot) = copy(
    packQuantities = draft.cartQuantities.toImmutableMap(), deliveryMethod = draft.deliveryMethod,
    selectedDestination = draft.destination, streetAddress = draft.streetAddress,
    recipientName = draft.recipientName, whatsappPhone = draft.whatsappPhone,
    liveShippingQuote = null, checkoutBanner = null,
)

internal fun CartUiState.afterReservation(submitted: Basket, committed: NaritaDraftSnapshot): CartUiState =
    if (basket() == submitted) withDraft(committed) else this

@Serializable
internal data class PricedPack(val variant: String, val quantity: Long, val pack_grams: Long, val unit_price: Long) {
    val line get() = OrderLine(variant, quantity, pack_grams)
    val amount get() = Math.multiplyExact(quantity, unit_price)
}

@Serializable
internal class OrderQuote(
    val quote_key: String, val subtotal: Long, val shipping_fee: Long, val total: Long,
    val payment_methods: List<String>, val guest_token: String? = null,
    val items: List<PricedPack>? = null,
) {
    fun validate(basket: Basket) {
        require(subtotal > 0 && shipping_fee >= 0 && total > 0 && total - shipping_fee == subtotal)
        require(basket.delivery_method != "moro_pickup" || shipping_fee == 0L)
        // Older servers and saved reviews have no price breakdown.
        val priced = items ?: return
        require(priced.size == basket.items.size && priced.map { it.line }.toSet() == basket.items.toSet())
        var remaining = subtotal
        for (item in priced) {
            require(item.quantity > 0 && item.unit_price > 0 && item.unit_price <= remaining / item.quantity)
            remaining -= item.amount
        }
        require(remaining == 0L)
    }
}

@Serializable
internal class Review(val owner: Long, val basket: Basket, val quote: OrderQuote, val payment: String)

@Serializable
internal data class Receipt(
    val id: Long, val status: String, val total: Long, val delivery_method: String,
    val items: List<OrderLine>, val fulfillment_status: String, val created_at: String,
    val order_access_token: String? = null, val can_pay: Boolean = false, val can_check_payment: Boolean = false,
    // Older cached receipts predate these fields. Require them on new reservations.
    val payment_method: String? = null, val subtotal: Long? = null, val shipping_fee: Long? = null,
    val expires_at: String? = null,
    // Local only. A list refresh is not a provider status inquiry.
    val awaitingPaymentCheck: Boolean = false,
    val payment_follow_up: String? = null,
) {
    // Only a successful inquiry or a non-pending result releases the guard.
    fun withPaymentCheck(required: Boolean): Receipt =
        if (required && status == "pending") copy(can_pay = false, awaitingPaymentCheck = true)
        else copy(awaitingPaymentCheck = false)

    fun card(): CustomerOrderCard {
        val label = when (status) {
            "pickup_unpaid" -> "Bayar saat ambil"
            "paid" -> "Lunas"
            "late_paid" -> "Pembayaran diterima"
            "refunded" -> "Dana dikembalikan"
            "pending" -> if (payment_follow_up == "contact_store") "Perlu pemeriksaan toko" else "Menunggu pembayaran"
            "expired" -> "Kedaluwarsa"
            "cancelled" -> "Dibatalkan"
            else -> "Perlu konfirmasi"
        }
        val fulfillment = when (fulfillment_status) {
            "pickup_ready" -> "Siap diambil"
            "collected" -> "Sudah diambil"
            "dispatched" -> "Sudah dikirim"
            else -> if (status == "pickup_unpaid") "Belum siap diambil" else ""
        }
        return CustomerOrderCard(
            id, created_at.take(10), status, label, listOf(deliveryTitle(delivery_method), fulfillment)
                .filter { it.isNotEmpty() }.joinToString(" · "),
            items.joinToString(" · ") { it.summary }, items.associate { it.key to it.quantity }, total, true, can_pay,
            expires_at?.let { runCatching { Instant.parse(it) }.getOrNull() },
            paymentFollowUp = payment_follow_up,
        )
    }
}

@Serializable
private class OrderPage(val orders: List<Receipt>, val next_offset: Int?)

@Serializable
internal class CheckoutRecord(val pending: Review? = null, val receipts: List<Receipt> = emptyList())

internal class Checkout(
    private val session: CustomerSession,
    private val store: NaritaPreferencesStore,
    private val cipher: TokenCipher = AndroidKeystoreTokenCipher("narita_checkout_v1"),
) {
    class Damaged(val owner: Long, val encrypted: String) : Exception()

    private fun decode(owner: Long, saved: String): CheckoutRecord {
        val raw = cipher.decryptChecked(saved) ?: throw Damaged(owner, saved)
        return try {
            val record = naritaJson.decodeFromString<CheckoutRecord>(raw)
            record.pending?.let { review ->
                require(review.owner == owner)
                require(review.quote.quote_key.matches(Regex("[0-9a-f]{32}")))
                require(if (owner == 0L) guestTokenPattern.matches(review.quote.guest_token.orEmpty())
                        else review.quote.guest_token == null)
                require(review.payment in review.quote.payment_methods)
                review.quote.validate(review.basket)
                require(review.basket.items.isNotEmpty() && review.basket.items.all {
                    it.quantity in 1L..UInt.MAX_VALUE.toLong() && it.pack_grams in listOf(500L, 1000L) && it.variant.isNotBlank()
                })
                require(review.basket.items.distinctBy { it.key }.size == review.basket.items.size)
                review.basket.method
            }
            record.receipts.forEach { it.card() }
            record
        } catch (_: IllegalArgumentException) {
            throw Damaged(owner, saved)
        } catch (_: NoSuchElementException) {
            throw Damaged(owner, saved)
        }
    }

    suspend fun discardDamaged(issue: Damaged) = withContext(Dispatchers.IO) {
        if (!session.isBuyer(issue.owner)) return@withContext
        try {
            decode(issue.owner, issue.encrypted)
        } catch (_: Damaged) {
            store.removeCheckoutIfUnchanged(issue.owner, issue.encrypted) { session.isBuyer(issue.owner) }
        }
    }

    suspend fun load(owner: Long): CheckoutRecord = withContext(Dispatchers.IO) {
        val saved = store.checkout(owner) ?: return@withContext CheckoutRecord()
        decode(owner, saved)
    }

    private suspend fun save(owner: Long, record: CheckoutRecord, clear: ((NaritaDraftSnapshot) -> Boolean)? = null) = withContext(Dispatchers.IO) {
        store.saveCheckout(owner, cipher.encrypt(naritaJson.encodeToString(record)), clear)
    }

    suspend fun repeatPreview(owner: Long, current: Map<String, Long>, add: Map<String, Long>): Set<String> {
        val body = mapOf("current" to current.orderLines(), "add" to add.orderLines())
        val raw = session.orderRequest(owner, "cart/repeat", naritaJson.encodeToString(body))
        return naritaJson.decodeFromString<RepeatPreview>(raw).allowed
    }

    suspend fun quote(owner: Long, basket: Basket): Review {
        val raw = session.orderRequest(owner, "checkout/quotes?include=items", naritaJson.encodeToString(basket))
        val quote = naritaJson.decodeFromString<OrderQuote>(raw)
        require(quote.quote_key.matches(Regex("[0-9a-f]{32}")))
        require(if (owner == 0L) guestTokenPattern.matches(quote.guest_token.orEmpty()) else quote.guest_token == null)
        quote.validate(basket)
        val payment = if (basket.delivery_method == "moro_pickup") "pay_at_store" else "doku"
        require(payment in quote.payment_methods)
        return Review(owner, basket, quote, payment)
    }

    suspend fun reserve(
        review: Review, previous: CheckoutRecord, draftWrites: List<Job> = emptyList(), currentBasket: () -> Basket,
    ): Pair<CheckoutRecord, NaritaDraftSnapshot> {
        val owner = review.owner
        // A fast receipt must not race cart persistence or the debounced contact save.
        draftWrites.joinAll()
        check(session.isBuyer(owner))
        // The Go endpoint uses the quote key as its idempotency key, even after process death.
        save(owner, CheckoutRecord(review, previous.receipts))
        val receipt = try {
            val raw = session.orderRequest(owner, "checkout/quotes/${review.quote.quote_key}/reserve",
                naritaJson.encodeToString(mapOf("payment_method" to review.payment)), review.quote.guest_token)
            naritaJson.decodeFromString<Receipt>(raw).also { require(it.payment_method == review.payment) }
        } catch (e: CustomerSession.Rejected) {
            if (e.clearsReservation) save(owner, CheckoutRecord(receipts = previous.receipts))
            val original = e.original
            if (e.status != 409 || e.code != "payment_method_conflict" ||
                e.quoteKey != review.quote.quote_key || original == null ||
                review.basket.delivery_method != "moro_pickup" || original.payment_method == review.payment ||
                original.payment_method !in listOf("doku", "pay_at_store")) throw e
            original
        }
        require(receipt.id > 0 && receipt.total == review.quote.total)
        require(receipt.subtotal == review.quote.subtotal && receipt.shipping_fee == review.quote.shipping_fee)
        require(receipt.delivery_method == review.basket.delivery_method)
        require(receipt.items.sortedBy { it.key } == review.basket.items.sortedBy { it.key })
        require(if (owner == 0L) guestTokenPattern.matches(receipt.order_access_token.orEmpty()) else receipt.order_access_token == null)
        receipt.card()
        val checking = previous.receipts.any { it.id == receipt.id && it.awaitingPaymentCheck }
        val record = CheckoutRecord(receipts = listOf(receipt.withPaymentCheck(checking)) +
            previous.receipts.filter { it.id != receipt.id })
        // A delayed response may arrive after a cart edit or a change of buyer.
        val committed = save(owner, record) { draft ->
            session.isBuyer(owner) && currentBasket() == review.basket &&
                CartUiState().withDraft(draft).basket() == review.basket
        }
        return record to committed
    }

    suspend fun history(owner: Long, record: CheckoutRecord): CheckoutRecord = withContext(Dispatchers.IO) {
        require(owner > 0)
        val orders = linkedMapOf<Long, Receipt>()
        val checking = record.receipts.filter { it.awaitingPaymentCheck }.map { it.id }.toSet()
        var offset = 0
        while (true) {
            val raw = session.orderRequest(owner, "orders?limit=50&offset=$offset", null)
            val page = naritaJson.decodeFromString<OrderPage>(raw)
            val previousSize = orders.size
            for (order in page.orders) {
                require(order.id > 0 && order.order_access_token == null)
                order.card()
                orders[order.id] = order.withPaymentCheck(order.id in checking)
            }
            val next = page.next_offset ?: break
            require(next > offset && next == offset + page.orders.size && orders.size > previousSize)
            offset = next
        }
        check(session.buyer() == owner)
        val updated = CheckoutRecord(record.pending, orders.values.toList())
        save(owner, updated)
        updated
    }

    suspend fun refresh(owner: Long, record: CheckoutRecord, orderId: Long): CheckoutRecord {
        // The caller may still hold the receipt from before markPaymentStarted.
        val order = record.receipts.single { it.id == orderId }
        val path = "orders/${order.id}"
        var inquiryUnavailable = false
        val raw = if (order.status == "pending" || order.can_check_payment) {
            try {
                session.orderRequest(owner, "$path/check-payment", "{}", order.order_access_token)
            } catch (e: CustomerSession.Rejected) {
                if (e.status != 503) throw e
                inquiryUnavailable = true
                session.orderRequest(owner, path, null, order.order_access_token)
            }
        } else session.orderRequest(owner, path, null, order.order_access_token)
        val updated = naritaJson.decodeFromString<Receipt>(raw)
        require(updated.id == order.id)
        val refreshed = updated.copy(order_access_token = order.order_access_token)
            .withPaymentCheck(inquiryUnavailable && order.awaitingPaymentCheck)
        val result = CheckoutRecord(record.pending, record.receipts.map {
            if (it.id == updated.id) refreshed else it
        })
        save(owner, result)
        return result
    }

    // Persist the need to check status before leaving for DOKU. A killed
    // process must not re-enable a cached pay button on the next launch.
    suspend fun markPaymentStarted(owner: Long, record: CheckoutRecord, order: Receipt): CheckoutRecord {
        require(session.isBuyer(owner) && order in record.receipts)
        val updated = CheckoutRecord(record.pending, record.receipts.map {
            if (it.id == order.id) it.withPaymentCheck(true) else it
        })
        save(owner, updated)
        return updated
    }

    @Serializable private class Link(val payment_url: String, val expires_at: String)

    suspend fun payment(owner: Long, order: Receipt): String {
        val card = order.card()
        check(card.canPayAt(Instant.now()))
        val raw = session.orderRequest(owner, "orders/${order.id}/pay", "{}", order.order_access_token)
        val link = naritaJson.decodeFromString<Link>(raw)
        val now = Instant.now()
        check(card.canPayAt(now) && Instant.parse(link.expires_at).isAfter(now))
        val url = link.payment_url
        require(url.matches(Regex("https://(checkout|jokul|sandbox|staging)[.]doku[.]com/(checkout-link-v2|checkout/link)/[a-zA-Z0-9_-]{1,128}")))
        return url
    }
}
