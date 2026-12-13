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

    @Test fun changedRecipientOrDeliveryKeepsDraftDistinct() {
        assertNotEquals(cart.basket(), cart.copy(recipientName = "Dian").basket())
        assertNotEquals(cart.basket(), cart.copy(deliveryMethod = DeliveryOption.KANTOR_POS).basket())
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
            server.enqueue(MockResponse().setBody("""{"id":73,"status":"pickup_unpaid","total":180000,
                "delivery_method":"moro_pickup","created_at":"2026-12-13T00:00:00Z","fulfillment_status":"",
                "order_access_token":"${"c".repeat(64)}","items":[{"variant":"bulat","quantity":1,"pack_grams":500},
                {"variant":"bulat","quantity":1,"pack_grams":1000}]}"""))
            checkout.reserve(retry.pending, retry, true)
            repeat(2) {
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
