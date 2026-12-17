package com.narita.kerupukatom.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.ui.state.CartUiState
import kotlinx.collections.immutable.persistentMapOf
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.*
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.IOException

class CheckoutTest {
    @Test fun mixedPackQuoteMustMatchBasketAndTotal() {
        val basket = cart.copy(deliveryMethod = DeliveryOption.KANTOR_POS).basket()
        val half = PricedPack("bulat", 1, 500, 60000)
        val full = PricedPack("bulat", 1, 1000, 120000)
        fun quote(vararg packs: PricedPack, total: Long = 267300) =
            OrderQuote("key", 180000, 87300, total, listOf("doku"), items = packs.toList())
        quote(half, full).validate(basket)
        for (invalid in listOf(quote(half), quote(full, full), quote(half, full, total = 180000),
                quote(half.copy(quantity = 2), full), quote(half.copy(unit_price = Long.MAX_VALUE), full))) {
            assertThrows(IllegalArgumentException::class.java) { invalid.validate(basket) }
        }
        assertThrows(IllegalArgumentException::class.java) { quote(half, full).validate(cart.basket()) }
    }

    @get:Rule val folder = TemporaryFolder()
    private val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
    private val store = NaritaPreferencesStore(PreferenceDataStoreFactory.create(scope = scope) {
        folder.root.resolve("orders.preferences_pb")
    })
    private val cipher = object : TokenCipher {
        override fun encrypt(plaintext: String) = plaintext.reversed()
        override fun decrypt(encoded: String) = encoded.reversed()
    }
    private val cart = CartUiState(packQuantities = persistentMapOf("bulat" to 1L, "bulat-500g" to 1L),
        recipientName = "Rika", whatsappPhone = "081234567890")
    private val http = OkHttpClient.Builder().retryOnConnectionFailure(false).build()

    @org.junit.After fun close() = scope.cancel()

    @Test fun latePaymentRefreshesToConfirmedRefundWithoutPayingAgain() = runBlocking {
        fun response(status: String) = MockResponse().setBody(
            requireNotNull(javaClass.getResourceAsStream("/$status-order.json"))
                .bufferedReader().use { it.readText() }
        )
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val token = "c".repeat(64)
            val expired = Receipt(1, "expired", 2_440_000, "batam", emptyList(),
                "", "2025-01-01", token, can_check_payment = true)
            server.enqueue(response("late_paid"))
            val updated = checkout.refresh(0, CheckoutRecord(receipts = listOf(expired)), expired)
            val check = server.takeRequest()
            assertEquals("POST", check.method)
            assertEquals("/api/v1/orders/1/check-payment", check.path)
            val late = updated.receipts.single()
            val card = late.card()
            assertEquals("Pembayaran diterima", card.statusLabel)
            assertTrue(card.paymentNotice.orEmpty().contains("Jangan bayar lagi"))
            assertFalse(card.canPay)
            assertFalse(card.canRepeatOrder)
            assertTrue(card.canRecheckPayment)

            server.enqueue(response("refunded"))
            checkout.refresh(0, updated, late)
            val refresh = server.takeRequest()
            assertEquals("GET", refresh.method)
            assertEquals("/api/v1/orders/1", refresh.path)
            assertEquals(token, refresh.getHeader("X-Order-Token"))
            val refunded = checkout.load(0).receipts.single().card()
            assertEquals("Dana dikembalikan", refunded.statusLabel)
            assertTrue(refunded.paymentNotice.orEmpty().contains("riwayat transaksi"))
            assertFalse(refunded.canPay)
            assertTrue(refunded.canRepeatOrder)
        }
    }

    @Test fun expiredGuestOrderRefreshesToPaidMixedPacks() = runBlocking {
        val raw = requireNotNull(javaClass.getResourceAsStream("/paid-order.json"))
            .bufferedReader().use { it.readText() }
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val token = "c".repeat(64)
            val expired = Receipt(1, "expired", 2_440_000, "batam", emptyList(),
                "", "2025-01-01", token, can_check_payment = true)
            server.enqueue(MockResponse().setBody(raw))
            checkout.refresh(0, CheckoutRecord(receipts = listOf(expired)), expired)
            val check = server.takeRequest()
            assertEquals("/api/v1/orders/1/check-payment", check.path)
            assertEquals(token, check.getHeader("X-Order-Token"))
            val receipt = checkout.load(0).receipts.single()
            val card = receipt.card()
            assertEquals(token, receipt.order_access_token)
            assertEquals("paid", card.status)
            assertEquals("batam", receipt.delivery_method)
            assertEquals(mapOf("bulat" to 19L, "bulat-500g" to 2L), card.lines)
            assertEquals(20_000L, receipt.items.sumOf { it.pack_grams * it.quantity })
            assertEquals(2_440_000L, card.totalAmount)
            assertFalse(card.canPay)
            assertFalse(receipt.can_check_payment)
        }
    }

    @Test fun changedRecipientOrDeliveryKeepsDraftDistinct() {
        assertNotEquals(cart.basket(), cart.copy(recipientName = "Dian").basket())
        assertNotEquals(cart.basket(), cart.copy(deliveryMethod = DeliveryOption.KANTOR_POS).basket())
    }

    @Test fun accountHistoryCommitsOnlyCompletePagesAndKeepsPendingQuote() = runBlocking {
        MockWebServer().use { server ->
            val token = "a".repeat(64)
            store.saveCustomerToken(cipher.encrypt(token))
            server.enqueue(MockResponse().setBody("""{"id":7,"customer_name":"Rika","whatsapp":"081234567890"}"""))
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            server.takeRequest()
            val checkout = Checkout(session, store, cipher)
            val review = Review(7, cart.basket(), OrderQuote("key", 180000, 0, 180000, listOf("pay_at_store")), "pay_at_store")
            fun page(id: Long, next: Int?) = MockResponse().setBody("""{"orders":[{"id":$id,"status":"paid",
                "total":180000,"delivery_method":"moro_pickup","items":[],"fulfillment_status":"",
                "created_at":"2026-12-13"}],"next_offset":$next}""")
            server.enqueue(page(12, 1))
            server.enqueue(page(9, null))
            checkout.history(7, CheckoutRecord(review))
            repeat(2) {
                val request = server.takeRequest()
                assertEquals("/api/v1/orders?limit=50&offset=$it", request.path)
                assertEquals("Bearer $token", request.getHeader("Authorization"))
            }
            server.enqueue(page(13, 1))
            server.enqueue(MockResponse().setResponseCode(503))
            try {
                checkout.history(7, checkout.load(7))
                fail("Incomplete history")
            } catch (_: CustomerSession.Rejected) {}
            val cached = checkout.load(7)
            assertEquals(listOf(12L, 9L), cached.receipts.map { it.id })
            assertEquals("key", cached.pending?.quote?.quote_key)
            assertTrue(checkout.load(0).receipts.isEmpty())
            assertTrue(checkout.load(8).receipts.isEmpty())
        }
    }

    @Test fun firstCheckAfterOpeningPaymentAsksServerForStatus() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val token = "c".repeat(64)
            val order = Receipt(12, "pending", 200000, "kantor_pos", cart.basket().items,
                "", "2026-12-13", token, can_pay = true)
            val link = "https://sandbox.doku.com/checkout-link-v2/example"
            server.enqueue(MockResponse().setBody("""{"payment_url":"$link"}"""))
            assertEquals(link, checkout.payment(0, order))
            assertEquals("/api/v1/orders/12/pay", server.takeRequest().path)
            server.enqueue(MockResponse().setBody("""{"id":12,"status":"paid","total":200000,
                "delivery_method":"kantor_pos","items":[],"fulfillment_status":"","created_at":"2026-12-13"}"""))
            val updated = checkout.refresh(0, CheckoutRecord(receipts = listOf(order)), order)
            val check = server.takeRequest()
            assertEquals("/api/v1/orders/12/check-payment", check.path)
            assertEquals(token, check.getHeader("X-Order-Token"))
            assertEquals("paid", updated.receipts.single().status)
            assertEquals(token, updated.receipts.single().order_access_token)
            server.enqueue(MockResponse().setResponseCode(503))
            server.enqueue(MockResponse().setBody("""{"id":12,"status":"expired","total":200000,
                "delivery_method":"kantor_pos","items":[],"fulfillment_status":"","created_at":"2026-12-13"}"""))
            val fallback = checkout.refresh(0, CheckoutRecord(receipts = listOf(order)), order)
            assertEquals("expired", fallback.receipts.single().status)
        }
    }

    @Test fun lostResponseReusesGuestQuoteAndClearsOnlyAfterReceipt() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            store.saveCartAndDelivery(cart.packQuantities, DeliveryOption.PICKUP)
            val key = "a".repeat(32)
            val guest = "b".repeat(64)
            server.enqueue(MockResponse().setBody("""{"quote_key":"$key","guest_token":"$guest","subtotal":180000,
                "shipping_fee":0,"total":180000,"payment_methods":["pay_at_store"]}"""))
            val review = checkout.quote(0, cart.basket())
            val request = server.takeRequest()
            assertNull(request.getHeader("Authorization"))
            assertEquals(cart.basket(), naritaJson.decodeFromString<Basket>(request.body.readUtf8()))
            server.enqueue(MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST))
            try {
                checkout.reserve(review, CheckoutRecord(), true)
                fail("Lost response")
            } catch (_: IOException) {}
            assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            val retry = checkout.load(0)
            assertEquals(key, retry.pending!!.quote.quote_key)
            val receipt = """{"id":73,"status":"pickup_unpaid","total":180000,
                "payment_method":"pay_at_store","subtotal":180000,"shipping_fee":0,
                "delivery_method":"moro_pickup","created_at":"2026-12-13T00:00:00Z","fulfillment_status":"",
                "order_access_token":"${"c".repeat(64)}","items":[{"variant":"bulat","quantity":1,"pack_grams":500},
                {"variant":"bulat","quantity":1,"pack_grams":1000}]}"""
            val duplicate = """{"variant":"bulat","quantity":1,"pack_grams":500}"""
            val mismatches = listOf(
                receipt.replace("c".repeat(64), "z".repeat(64)),
                receipt.replace(duplicate, "$duplicate,$duplicate"),
                receipt.replace("pay_at_store", "doku"),
                receipt.replace("moro_pickup", "kantor_pos"),
                receipt.replace("shipping_fee", "missing_fee"),
            )
            for (invalid in mismatches) {
                server.enqueue(MockResponse().setBody(invalid))
                try {
                    checkout.reserve(retry.pending, retry, true)
                    fail("Accepted an inconsistent receipt")
                } catch (_: IllegalArgumentException) {}
                assertEquals(key, checkout.load(0).pending?.quote?.quote_key)
                assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            }
            server.enqueue(MockResponse().setBody(receipt))
            checkout.reserve(retry.pending, retry, true)
            repeat(2 + mismatches.size) {
                val sent = server.takeRequest()
                assertEquals("/api/v1/checkout/quotes/$key/reserve", sent.path)
                assertEquals(guest, sent.getHeader("X-Guest-Token"))
                assertEquals("""{"payment_method":"pay_at_store"}""", sent.body.readUtf8())
            }
            assertNull(checkout.load(0).pending)
            assertEquals(73L, checkout.load(0).receipts.single().id)
            assertTrue(checkout.load(1).receipts.isEmpty())
            assertTrue(store.readInitialSnapshot().cartQuantities.isEmpty())
        }
    }
}
