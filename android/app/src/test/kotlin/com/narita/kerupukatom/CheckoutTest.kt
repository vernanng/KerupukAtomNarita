package com.narita.kerupukatom.data

import com.narita.kerupukatom.ui.customer.loadResolution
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
import java.time.Instant
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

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

    @Test fun paymentFollowUpNeverOverridesSettlement() {
        val late = Receipt(1, "late_paid", 80000, "moro_pickup", emptyList(), "", "2025-01-01")
        val initial = late.card()
        assertNotNull(initial.resolutionKey)
        assertTrue(initial.paymentNotice.orEmpty().contains("Pilihan penyelesaian"))
        assertFalse(initial.paymentNotice.orEmpty().contains("Hubungi Narita"))
        val waiting = initial.copy(paymentFollowUp = "awaiting_stock")
        val refund = initial.copy(paymentFollowUp = "refund_pending")
        assertNotEquals(initial.resolutionKey, waiting.resolutionKey)
        assertNotEquals(initial.resolutionKey, refund.resolutionKey)
        assertNotEquals(refund.resolutionKey, refund.copy(paymentFollowUp = "refund_failed").resolutionKey)
        assertNull(initial.copy(status = "paid").resolutionKey)
        for ((code, message) in mapOf(
            "refund_pending" to "Tunggu konfirmasi",
            "refund_failed" to "Pengembalian dana gagal",
            "awaiting_stock" to "menunggu stok pengganti",
            "unknown" to "stok belum cukup",
        )) {
            val json = """{"id":1,"status":"late_paid","total":80000,"delivery_method":"moro_pickup",
                "items":[],"fulfillment_status":"","created_at":"2025-01-01","payment_follow_up":"$code"}"""
            val card = naritaJson.decodeFromString(Receipt.serializer(), json).card()
            assertTrue(card.paymentNotice.orEmpty().contains(message))
            assertFalse(card.canRepeatOrder)
            assertFalse(card.canPayAt(Instant.EPOCH))
        }
        val held = late.copy(status = "pending", can_pay = true, expires_at = "2030-01-01T00:00:00Z",
            payment_follow_up = "contact_store").card()
        assertFalse(held.canPayAt(Instant.EPOCH))
        assertFalse(held.canRepeatOrder)
        assertTrue(held.paymentNotice.orEmpty().contains("Hubungi Narita"))
        assertNull(late.copy(status = "paid", payment_follow_up = "refund_failed").card().paymentNotice)
    }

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
            val updated = checkout.refresh(0, CheckoutRecord(receipts = listOf(expired)), expired.id)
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
            checkout.refresh(0, updated, late.id)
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
            checkout.refresh(0, CheckoutRecord(receipts = listOf(expired)), expired.id)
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

    @Test fun restoredQuoteValidatesPackPricesBeforeDisplay() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val basket = cart.copy(packQuantities = persistentMapOf("bulat-500g" to 2L),
                deliveryMethod = DeliveryOption.PICKUP).basket()
            val pack = PricedPack("bulat", 2, 500, 60000)
            suspend fun save(items: List<PricedPack>?) {
                val quote = OrderQuote("a".repeat(32), 120000, 0, 120000, listOf("pay_at_store"),
                    "b".repeat(64), items)
                val record = CheckoutRecord(Review(0, basket, quote, "pay_at_store"))
                store.saveCheckout(0, cipher.encrypt(naritaJson.encodeToString(CheckoutRecord.serializer(), record)))
            }
            save(null)
            assertNotNull(checkout.load(0).pending)
            save(listOf(pack))
            assertEquals(120000L, checkout.load(0).pending!!.quote.items!!.single().amount)
            for (bad in listOf(pack.copy(unit_price = Long.MAX_VALUE), pack.copy(unit_price = 59000),
                pack.copy(pack_grams = 1000))) {
                save(listOf(bad))
                val before = store.checkout(0)
                assertTrue(runCatching { checkout.load(0) }.exceptionOrNull() is Checkout.Damaged)
                assertEquals(before, store.checkout(0))
            }
            assertEquals(0, server.requestCount)
        }
    }

    @Test fun malformedCheckoutEnvelopeIsRejectedBeforeOpeningKeystore() {
        val vault = AndroidKeystoreTokenCipher("test-checkout")
        assertNull(vault.decryptPacked(byteArrayOf()))
        assertNull(vault.decryptPacked(byteArrayOf(12) + ByteArray(27)))
        assertNull(vault.decryptPacked(byteArrayOf(11) + ByteArray(64)))
        assertNull(vault.decryptPacked(byteArrayOf(13) + ByteArray(64)))
    }

    @Test fun damagedCheckoutNeedsConfirmationAndCannotRemoveRepairedOrLockedData() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            var locked = false
            val storage = object : TokenCipher by cipher {
                override fun decryptChecked(encoded: String): String? {
                    if (locked) throw IOException("Temporarily unavailable")
                    return if (encoded == "bad-tag") null else cipher.decrypt(encoded)
                }
            }
            val checkout = Checkout(session, store, storage)
            store.saveCartAndDelivery(cart.packQuantities, DeliveryOption.PICKUP)
            store.saveCheckout(7, "other-buyer")
            store.saveCheckout(0, "bad-tag")
            val issue = runCatching { checkout.load(0) }.exceptionOrNull() as Checkout.Damaged
            assertEquals("bad-tag", store.checkout(0))
            locked = true
            assertTrue(runCatching { checkout.discardDamaged(issue) }.exceptionOrNull() is IOException)
            assertEquals("bad-tag", store.checkout(0))
            locked = false
            store.saveCheckout(0, cipher.encrypt("{}"))
            checkout.discardDamaged(issue)
            assertEquals(cipher.encrypt("{}"), store.checkout(0))
            checkout.discardDamaged(Checkout.Damaged(7, "other-buyer"))
            assertEquals("other-buyer", store.checkout(7))
            for (bad in listOf("bad-tag", cipher.encrypt("{"))) {
                store.saveCheckout(0, bad)
                val confirmed = runCatching { checkout.load(0) }.exceptionOrNull() as Checkout.Damaged
                checkout.discardDamaged(confirmed)
                assertNull(store.checkout(0))
                assertNull(checkout.load(0).pending)
            }
            assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            assertEquals(0, server.requestCount)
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
            val review = Review(7, cart.basket(), OrderQuote("a".repeat(32), 180000, 0, 180000, listOf("pay_at_store")), "pay_at_store")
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
            assertEquals("a".repeat(32), cached.pending?.quote?.quote_key)
            assertTrue(checkout.load(0).receipts.isEmpty())
            assertTrue(checkout.load(8).receipts.isEmpty())

            val awaiting = cached.receipts.first().copy(status = "pending", can_pay = true, expires_at = "2099-01-01T00:00:00Z")
            checkout.markPaymentStarted(7, CheckoutRecord(review, listOf(awaiting)), awaiting)
            val raw = naritaJson.encodeToString(Receipt.serializer(), awaiting)
            server.enqueue(MockResponse().setBody("""{"orders":[$raw],"next_offset":null}"""))
            val history = checkout.history(7, checkout.load(7))
            assertFalse(history.receipts.single().can_pay)
            assertTrue(history.receipts.single().awaitingPaymentCheck)
            server.enqueue(MockResponse().setResponseCode(503))
            server.enqueue(MockResponse().setBody(raw))
            checkout.refresh(7, history, history.receipts.single().id)
            val afterOutage = checkout.load(7)
            assertTrue(afterOutage.receipts.single().awaitingPaymentCheck)
            assertFalse(afterOutage.receipts.single().can_pay)
            server.enqueue(MockResponse().setBody(raw))
            val checked = checkout.refresh(7, afterOutage, afterOutage.receipts.single().id)
            assertFalse(checked.receipts.single().awaitingPaymentCheck)
            assertTrue(checked.receipts.single().can_pay)
            assertNotNull(checked.pending)
        }
    }

    @Test fun replayingReservationCannotBypassInterruptedPaymentCheck() = runBlocking {
        MockWebServer().use { server ->
            store.saveCustomerToken(cipher.encrypt("a".repeat(64)))
            server.enqueue(MockResponse().setBody("""{"id":7,"customer_name":"Rika","whatsapp":"081234567890"}"""))
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val basket = cart.basket()
            val quote = OrderQuote("a".repeat(32), 180000, 0, 180000, listOf("pay_at_store", "doku"))
            val order = Receipt(73, "pending", 180000, "moro_pickup", basket.items, "", "2026-12-13",
                can_pay = true, expires_at = "2099-01-01T00:00:00Z", payment_method = "doku",
                subtotal = 180000, shipping_fee = 0)
            val raw = naritaJson.encodeToString(Receipt.serializer(), order)
            for (payment in quote.payment_methods) {
                val pending = Review(7, basket, quote, payment)
                checkout.markPaymentStarted(7, CheckoutRecord(pending, listOf(order)), order)
                val restarted = Checkout(session, store, cipher)
                val saved = restarted.load(7)
                if (payment == "doku") server.enqueue(MockResponse().setBody(raw))
                else server.enqueue(MockResponse().setResponseCode(409).setBody(
                    """{"error":{"message":"conflict","code":"payment_method_conflict","quote_key":"${quote.quote_key}","order":$raw}}"""))
                restarted.reserve(saved.pending!!, saved) { basket }
                val result = restarted.load(7)
                assertNull(result.pending)
                assertTrue(result.receipts.single().awaitingPaymentCheck)
                assertFalse(result.receipts.single().can_pay)
            }
        }
    }

    @Test fun lostPaymentLinkAndUnavailableInquiryStayBlockedUntilChecked() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val order = Receipt(12, "pending", 200000, "kantor_pos", cart.basket().items, "", "2026-12-13",
                "c".repeat(64), can_pay = true, expires_at = "2099-01-01T00:00:00Z")
            val raw = naritaJson.encodeToString(Receipt.serializer(), order.copy(order_access_token = null))
            val checking = checkout.markPaymentStarted(0, CheckoutRecord(receipts = listOf(order)), order)
            server.enqueue(MockResponse().setResponseCode(502))
            server.enqueue(MockResponse().setResponseCode(503))
            server.enqueue(MockResponse().setBody(raw))
            assertTrue(runCatching { checkout.payment(0, order) }.isFailure)
            checkout.refresh(0, checking, order.id)
            val reopened = Checkout(session, store, cipher)
            val saved = reopened.load(0)
            assertTrue(saved.receipts.single().awaitingPaymentCheck)
            assertFalse(saved.receipts.single().can_pay)
            assertEquals(order.order_access_token, saved.receipts.single().order_access_token)
            server.enqueue(MockResponse().setBody(raw))
            val checked = reopened.refresh(0, saved, order.id)
            assertFalse(checked.receipts.single().awaitingPaymentCheck)
            assertTrue(checked.receipts.single().can_pay)
            assertEquals(4, server.requestCount)
            for (suffix in listOf("/pay", "/check-payment", "", "/check-payment")) {
                val request = server.takeRequest()
                assertEquals("/api/v1/orders/12$suffix", request.path)
                assertEquals(order.order_access_token, request.getHeader("X-Order-Token"))
            }
        }
    }

    @Test fun firstCheckAfterOpeningPaymentAsksServerForStatus() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val token = "c".repeat(64)
            val order = Receipt(12, "pending", 200000, "kantor_pos", cart.basket().items,
                "", "2026-12-13", token, can_pay = true, expires_at = "2099-01-01T00:00:00Z")
            val link = "https://sandbox.doku.com/checkout-link-v2/example"
            val deadline = Instant.parse(order.expires_at!!)
            assertTrue(order.card().canPayAt(deadline.minusSeconds(1)))
            assertFalse(order.card().canPayAt(deadline))
            assertFalse(order.copy(status = "paid").card().canPayAt(deadline.minusSeconds(1)))
            for (expiry in listOf(null, "invalid", "2000-01-01T00:00:00Z")) {
                val stale = order.copy(expires_at = expiry)
                assertFalse(stale.card().canPayAt(Instant.now()))
                assertTrue(runCatching { checkout.payment(0, stale) }.isFailure)
            }
            assertEquals(0, server.requestCount)
            server.enqueue(MockResponse().setBody("""{"payment_url":"$link","expires_at":"2000-01-01T00:00:00Z"}"""))
            assertTrue(runCatching { checkout.payment(0, order) }.isFailure)
            assertEquals("/api/v1/orders/12/pay", server.takeRequest().path)
            server.enqueue(MockResponse().setBody("""{"payment_url":"$link","expires_at":"$deadline"}"""))
            checkout.markPaymentStarted(0, CheckoutRecord(receipts = listOf(order)), order)
            assertEquals(link, checkout.payment(0, order))
            assertEquals("/api/v1/orders/12/pay", server.takeRequest().path)
            server.enqueue(MockResponse().setBody("""{"id":12,"status":"paid","total":200000,
                "delivery_method":"kantor_pos","items":[],"fulfillment_status":"","created_at":"2026-12-13"}"""))
            val restarted = Checkout(session, store, cipher)
            val saved = restarted.load(0)
            assertFalse(saved.receipts.single().can_pay)
            assertEquals(token, saved.receipts.single().order_access_token)
            val updated = restarted.refresh(0, saved, saved.receipts.single().id)
            val check = server.takeRequest()
            assertEquals("/api/v1/orders/12/check-payment", check.path)
            assertEquals(token, check.getHeader("X-Order-Token"))
            assertEquals("paid", updated.receipts.single().status)
            assertEquals(token, updated.receipts.single().order_access_token)
            server.enqueue(MockResponse().setResponseCode(503))
            server.enqueue(MockResponse().setBody("""{"id":12,"status":"expired","total":200000,
                "delivery_method":"kantor_pos","items":[],"fulfillment_status":"","created_at":"2026-12-13"}"""))
            val fallback = checkout.refresh(0, CheckoutRecord(receipts = listOf(order)), order.id)
            assertEquals("expired", fallback.receipts.single().status)
        }
    }

    private val receipt = """{"id":73,"status":"pickup_unpaid","total":180000,
        "payment_method":"pay_at_store","subtotal":180000,"shipping_fee":0,
        "delivery_method":"moro_pickup","created_at":"2026-12-13T00:00:00Z","fulfillment_status":"",
        "order_access_token":"${"c".repeat(64)}","items":[{"variant":"bulat","quantity":1,"pack_grams":500},
        {"variant":"bulat","quantity":1,"pack_grams":1000}]}"""

    private suspend fun saveDraft() {
        store.saveCartAndDelivery(cart.packQuantities, DeliveryOption.PICKUP)
        store.saveContactDraft(cart.streetAddress, cart.recipientName, cart.whatsappPhone)
    }

    @Test fun paymentConflictOnlyRecoversTheOriginalQuote() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            saveDraft()
            val key = "a".repeat(32)
            val quote = OrderQuote(key, 180000, 0, 180000, listOf("pay_at_store", "doku"), "b".repeat(64))
            val review = Review(0, cart.basket(), quote, "doku")
            fun conflict(body: String) = MockResponse().setResponseCode(409).setBody(body)
            val response = """{"error":{"code":"payment_method_conflict","message":"conflict",
                "quote_key":"$key","order":$receipt}}"""
            for (body in listOf("""{"error":{"code":"payment_method_conflict","message":"conflict"}}""",
                response.replace(key, "f".repeat(32)), response.replace("180000", "123456"),
                response.replace("pay_at_store", "doku"))) {
                server.enqueue(conflict(body))
                assertTrue(runCatching { checkout.reserve(review, checkout.load(0)) { cart.basket() } }.isFailure)
                assertEquals(key, checkout.load(0).pending?.quote?.quote_key)
                assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            }
            server.enqueue(conflict(response))
            checkout.reserve(review, checkout.load(0)) { cart.basket() }
            val resolved = checkout.load(0)
            assertNull(resolved.pending)
            assertEquals(73L, resolved.receipts.single().id)
            assertEquals("pay_at_store", resolved.receipts.single().payment_method)
            assertEquals("c".repeat(64), resolved.receipts.single().order_access_token)
            assertEquals(5, server.requestCount)
            assertTrue(CustomerSession.Rejected(409, "", "out_of_stock").clearsReservation)
            assertTrue(CustomerSession.Rejected(409, "", "stale_quote").clearsReservation)
            assertFalse(CustomerSession.Rejected(409, "").clearsReservation)
        }
    }

    @Test fun lostResponseReusesGuestQuoteAndClearsOnlyAfterReceipt() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            saveDraft()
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
                checkout.reserve(review, CheckoutRecord()) { cart.basket() }
                fail("Lost response")
            } catch (_: IOException) {}
            assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            val restarted = Checkout(session, store, cipher)
            val retry = restarted.load(0)
            assertEquals(key, retry.pending!!.quote.quote_key)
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
                    restarted.reserve(retry.pending, retry) { cart.basket() }
                    fail("Accepted an inconsistent receipt")
                } catch (_: IllegalArgumentException) {}
                assertEquals(key, checkout.load(0).pending?.quote?.quote_key)
                assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            }
            server.enqueue(MockResponse().setBody(receipt))
            restarted.reserve(retry.pending, retry) { cart.basket() }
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

    @Test fun receiptMentionsOnlyANonEmptyRemainingCart() {
        assertEquals("Pesanan #73 tercatat.", CartUiState().receiptMessage(73))
        assertTrue(cart.receiptMessage(73).contains("Keranjang"))
    }

    @Test fun fastReceiptWaitsForTheLastCartAndContactWrites() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val cartWrite = launch(start = CoroutineStart.LAZY) {
                store.saveCartAndDelivery(cart.packQuantities, DeliveryOption.PICKUP)
            }
            val pendingWrite = launch(start = CoroutineStart.LAZY) {
                store.saveContactDraft(cart.streetAddress, cart.recipientName, cart.whatsappPhone)
            }
            val quote = OrderQuote("a".repeat(32), 180000, 0, 180000, listOf("pay_at_store"), "b".repeat(64))
            val review = Review(0, cart.basket(), quote, "pay_at_store")
            server.enqueue(MockResponse().setBody(receipt))
            val (_, committed) = checkout.reserve(review, CheckoutRecord(), listOf(cartWrite, pendingWrite)) { cart.basket() }
            assertTrue(cartWrite.isCompleted && pendingWrite.isCompleted)
            assertTrue(cart.afterReservation(review.basket, committed).packQuantities.isEmpty())
            assertTrue(store.readInitialSnapshot().cartQuantities.isEmpty())
            assertEquals(cart.recipientName, store.readInitialSnapshot().recipientName)
        }
    }

    @Test fun lateResponsesCannotClearANewerCartOrCrossAccounts() = runBlocking {
        for (switchBuyer in listOf(false, true)) MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            saveDraft()
            val key = "a".repeat(32)
            val quote = OrderQuote(key, 180000, 0, 180000, listOf("pay_at_store"), "b".repeat(64))
            val review = Review(0, cart.basket(), quote, "pay_at_store")
            val waiting = CountDownLatch(1)
            val release = CountDownLatch(1)
            server.dispatcher = object : okhttp3.mockwebserver.Dispatcher() {
                override fun dispatch(request: RecordedRequest): MockResponse {
                    if (request.path == "/api/v1/account") {
                        return MockResponse().setBody("""{"id":7,"customer_name":"Rika","whatsapp":"081234567890"}""")
                    }
                    waiting.countDown()
                    if (!release.await(10, TimeUnit.SECONDS)) return MockResponse().setResponseCode(503)
                    return MockResponse().setBody(receipt)
                }
            }
            val result = async(Dispatchers.IO) {
                runCatching { checkout.reserve(review, CheckoutRecord()) { cart.basket() } }
            }
            val edited = mapOf("bulat" to 3L)
            try {
                assertTrue(waiting.await(5, TimeUnit.SECONDS))
                if (switchBuyer) {
                    store.saveCustomerToken(cipher.encrypt("d".repeat(64)))
                    session.restore()
                    withTimeout(5000) { session.state.first { !it.busy } }
                    assertEquals(7L, session.buyer())
                } else {
                    // Disk changed independently of the UI callback.
                    store.saveCartAndDelivery(edited, DeliveryOption.PICKUP)
                }
            } finally {
                release.countDown()
            }
            val response = result.await()
            if (switchBuyer) {
                assertTrue(response.exceptionOrNull() is IllegalStateException)
                assertEquals(key, checkout.load(0).pending?.quote?.quote_key)
                assertTrue(checkout.load(7).receipts.isEmpty())
                assertEquals(cart.packQuantities, store.readInitialSnapshot().cartQuantities)
            } else {
                val committed = response.getOrThrow().second
                val displayed = cart.afterReservation(review.basket, committed)
                assertEquals(edited, displayed.packQuantities)
                val newer = cart.copy(packQuantities = persistentMapOf("panjang" to 2L))
                assertEquals(newer, newer.afterReservation(review.basket, committed))
                assertEquals(73L, checkout.load(0).receipts.single().id)
                assertEquals(edited, store.readInitialSnapshot().cartQuantities)
                val next = displayed.packQuantities + ("panjang" to 1L)
                store.saveCartAndDelivery(next, displayed.deliveryMethod)
                assertEquals(edited + ("panjang" to 1L), store.readInitialSnapshot().cartQuantities)
            }
        }
    }

    @Test fun unauthorizedRetrySurvivesSameAccountSignIn() = runBlocking {
        MockWebServer().use { server ->
            fun profile() = MockResponse().setBody("""{"id":7,"customer_name":"Rika","whatsapp":"081234567890"}""")
            store.saveCustomerToken(cipher.encrypt("a".repeat(64)))
            server.enqueue(profile())
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val checkout = Checkout(session, store, cipher)
            val quote = OrderQuote("b".repeat(32), 180000, 0, 180000, listOf("pay_at_store"))
            val review = Review(7, cart.basket(), quote, "pay_at_store")
            server.enqueue(MockResponse().setResponseCode(401))
            server.enqueue(MockResponse().setResponseCode(401))
            try {
                checkout.reserve(review, CheckoutRecord()) { cart.basket() }
                fail("Expected an expired session")
            } catch (e: CustomerSession.Rejected) { assertEquals(401, e.status) }
            withTimeout(5000) { session.state.first { !it.busy } }
            assertEquals(0L, session.buyer())
            assertTrue(session.state.value.orderSignInRequired)
            assertNull(checkout.load(0).pending)
            store.saveCustomerToken(cipher.encrypt("c".repeat(64)))
            server.enqueue(profile())
            session.restore()
            withTimeout(5000) { session.state.first { !it.busy } }
            assertEquals(7L, session.buyer())
            assertFalse(session.state.value.orderSignInRequired)
            val restored = Checkout(session, store, cipher).load(session.buyer())
            assertEquals(quote.quote_key, restored.pending?.quote?.quote_key)
        }
    }

    @Test fun resolutionUsesOnlySelectedGuestReceipt() = runBlocking {
        MockWebServer().use { server ->
            val session = CustomerSession(scope, store, http, cipher, server.url("/").toString().dropLast(1))
            session.state.first { !it.busy }
            val token = "c".repeat(64)
            val order = Receipt(2, "late_paid", 80000, "batam", emptyList(), "", "2025-01-01", token)
            val record = CheckoutRecord(receipts = listOf(order.copy(id = 1, order_access_token = "a".repeat(64)), order))
            server.enqueue(MockResponse().setBody(
                """{"id":2,"message":"Pilih","wait_date":"2099-01-02","can_refund":true}"""
            ))
            val offer = session.loadResolution(0, record, 2, null, "")
            assertTrue(offer.can_refund)
            val read = server.takeRequest()
            assertEquals("GET", read.method)
            assertEquals("/api/v1/orders/2/resolution", read.path)
            assertEquals(token, read.getHeader("X-Order-Token"))
            server.enqueue(MockResponse().setBody(
                """{"id":2,"message":"Menunggu","wait_date":"","can_refund":false}"""
            ))
            assertFalse(session.loadResolution(0, record, 2, "wait", offer.wait_date).can_refund)
            val write = server.takeRequest()
            assertEquals("POST", write.method)
            assertEquals(token, write.getHeader("X-Order-Token"))
            assertNull(write.getHeader("Authorization"))
            assertEquals("""{"choice":"wait","date":"2099-01-02"}""", write.body.readUtf8())
        }
    }
}
