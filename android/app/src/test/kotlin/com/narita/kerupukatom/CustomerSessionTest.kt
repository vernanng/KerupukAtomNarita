package com.narita.kerupukatom.data

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.first
import okhttp3.OkHttpClient
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.SocketPolicy
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

internal fun mobileContract(name: String): String =
    requireNotNull(CustomerSessionTest::class.java.getResource("/$name.json")).readText()

class CustomerSessionTest {
    @get:Rule val folder = TemporaryFolder()

    private val token = "a".repeat(64)
    private val profile = """{"customer_name":"Rika","whatsapp":"+628123456789"}"""
    private val cipher = object : TokenCipher {
        override fun encrypt(plaintext: String) = if (plaintext == token) "sealed" else error("Bad token")
        override fun decrypt(encoded: String) = if (encoded == "sealed") token else null
    }

    private suspend fun CustomerSession.idle() = withTimeout(5000) { state.first { !it.busy } }

    @Test fun recoveryRequiresAValidReceiptAndDoesNotSignIn() = runBlocking {
        MockWebServer().use { server ->
            val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
            try {
                val store = NaritaPreferencesStore(PreferenceDataStoreFactory.create(scope = scope) {
                    folder.root.resolve("recovery.preferences_pb")
                })
                val session = CustomerSession(scope, store, OkHttpClient(), cipher, server.url("/").toString().dropLast(1))
                session.idle()
                session.setRecoveryMode(true)
                suspend fun send(response: MockResponse): AccountState {
                    server.enqueue(response)
                    session.requestRecovery("shopper@example.test", "new shopper password")
                    val result = session.idle()
                    assertEquals("/api/v1/auth/email/recover", server.takeRequest().path)
                    assertNull(store.customerToken())
                    assertNull(result.profile)
                    return result
                }
                assertNotNull(send(MockResponse().setResponseCode(404)).error)
                assertNotNull(send(MockResponse().setResponseCode(202).setBody("""{"reference":"bad"}""")).error)
                val reference = "b".repeat(24)
                val receipt = send(MockResponse().setResponseCode(202).setBody("""{"reference":"$reference"}"""))
                assertEquals(reference, receipt.recoveryReference)
                session.setRecoveryMode(false)
                assertEquals(AccountState(), session.idle())
            } finally {
                scope.cancel()
            }
        }
    }

    @Test fun socialLoginAndRegistrationRequireTheOriginalBrowserState() = runBlocking {
        MockWebServer().use { server ->
            val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
            try {
                val store = NaritaPreferencesStore(PreferenceDataStoreFactory.create(scope = scope) {
                    folder.root.resolve("social.preferences_pb")
                })
                val vault = object : TokenCipher {
                    override fun encrypt(plaintext: String) = plaintext.reversed()
                    override fun decrypt(encoded: String) = encoded.reversed()
                }
                val http = OkHttpClient()
                fun session() = CustomerSession(scope, store, http, vault, server.url("/").toString().dropLast(1))
                var customer = session()
                customer.idle()
                server.enqueue(MockResponse().setBody(mobileContract("bootstrap-android")))
                val providers = customer.providers()
                assertTrue(providers.google && providers.facebook)
                assertEquals("/api/v1/bootstrap?platform=android", server.takeRequest().path)
                suspend fun start(provider: String): Map<String, String> {
                    var url = ""
                    customer.startSocial(provider) { url = it }
                    assertNull(customer.idle().error)
                    assertTrue(url.startsWith(server.url("/api/v1/auth/oauth/$provider/start").toString() + "?"))
                    return url.substringAfter('?').split('&').associate { it.substringBefore('=') to it.substringAfter('=') }
                }
                var matched = 0
                suspend fun finish(result: String, state: String): AccountState {
                    customer.receiveSocial("narita://auth/callback?$result&state=$state") { matched++ }.join()
                    return customer.idle()
                }
                val google = start("google")
                val code = "code=" + "c".repeat(64)
                assertNotNull(finish(code, token).error)
                assertNotNull(finish("$code&$code", google.getValue("state")).error)
                assertEquals(1, server.requestCount)
                assertEquals(0, matched)
                customer = session()
                customer.idle()
                customer.setRecoveryMode(true)
                assertTrue(finish(code, token).recovering)
                val success = """{"session_token":"$token","account":$profile}"""
                server.enqueue(MockResponse().setBody(success))
                assertEquals("Rika", finish(code, google.getValue("state")).profile?.name)
                assertEquals(1, matched)
                val exchange = server.takeRequest()
                assertEquals("/api/v1/auth/oauth/exchange", exchange.path)
                val fields = naritaJson.decodeFromString<Map<String, String>>(exchange.body.readUtf8())
                val digest = java.security.MessageDigest.getInstance("SHA-256").digest(fields.getValue("code_verifier").toByteArray())
                assertEquals(google["code_challenge"], java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(digest))
                assertNull(store.oauthFlow())
                server.enqueue(MockResponse().setBody("{}"))
                customer.logout()
                customer.idle()
                server.takeRequest()
                assertNotNull(finish(code, google.getValue("state")).error)
                val pending = start("facebook").getValue("state")
                customer.setRecoveryMode(true)
                val reference = "d".repeat(24)
                server.enqueue(MockResponse().setResponseCode(202).setBody("""{"reference":"$reference"}"""))
                customer.requestRecovery("shopper@example.test", "new shopper password")
                assertEquals(reference, customer.idle().recoveryReference)
                server.takeRequest()
                val canceled = finish("error=canceled", pending)
                assertEquals("Masuk dibatalkan.", canceled.error)
                assertEquals(reference, canceled.recoveryReference)
                customer.setRecoveryMode(false)
                val state = start("facebook").getValue("state")
                server.enqueue(MockResponse().setResponseCode(202).setBody("""{"needs_registration":true,
                    "registration_ticket":"$token","provider":"facebook","suggested_name":"Rika"}"""))
                assertEquals("Rika", finish(code, state).registrationName)
                server.takeRequest()
                assertNull(store.customerToken())
                server.enqueue(MockResponse().setBody(success))
                customer.completeSocial("Rika", "081234567890")
                assertEquals("Rika", customer.idle().profile?.name)
                val complete = server.takeRequest()
                assertEquals("/api/v1/auth/oauth/complete", complete.path)
                assertTrue(complete.body.readUtf8().contains("facebook"))
            } finally {
                scope.cancel()
            }
        }
    }

    @Test
    fun restoreRetriesAndExpiryLeaveOwnerUntouched() = runBlocking {
        MockWebServer().use { server ->
            val origin = server.url("/").toString().removeSuffix("/")
            val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
            try {
                val store = NaritaPreferencesStore(PreferenceDataStoreFactory.create(scope = scope) {
                    folder.root.resolve("session.preferences_pb")
                })
                store.saveCachedStorefront(PreviewFixtures.storefront)
                store.saveConnection("https://owner.invalid", "owner")
                assertNull(store.readInitialSnapshot().cachedStorefront)
                store.saveConnection(NaritaApiClient.DEFAULT_BASE_URL, "owner")
                assertNull(store.readInitialSnapshot().cachedStorefront)
                store.saveCachedStorefront(PreviewFixtures.storefront)
                assertNotNull(store.readInitialSnapshot().cachedStorefront)
                val http = OkHttpClient()
                fun session() = CustomerSession(scope, store, http, cipher, origin)
                val first = session()
                assertNull(first.idle().profile)
                server.enqueue(MockResponse().setResponseCode(401).setBody("""{"error":{"message":"Ditolak"}}"""))
                first.authenticate("a@example.test", "wrong", null, "")
                assertEquals("Ditolak", first.idle().error)
                assertNull(store.customerToken())
                assertEquals("/api/v1/auth/email/login", server.takeRequest().path)

                server.enqueue(MockResponse().setBody(mobileContract("session")))
                first.authenticate("a@example.test", "password", "Rika", "08123456789")
                val expected = CustomerProfile("Rika", "+628123456789", 1L)
                assertEquals(expected, first.idle().profile)
                assertEquals("/api/v1/auth/email/register", server.takeRequest().path)
                assertEquals("sealed", store.customerToken())

                server.enqueue(MockResponse().setResponseCode(503))
                val reopened = session()
                assertTrue(reopened.idle().retryRestore)
                assertEquals("Bearer $token", server.takeRequest().getHeader("Authorization"))
                assertEquals("sealed", store.customerToken())
                server.enqueue(MockResponse().setBody(mobileContract("account")))
                reopened.restore()
                assertEquals(expected, reopened.idle().profile)
                assertEquals("/api/v1/account", server.takeRequest().path)

                server.enqueue(MockResponse().setResponseCode(401))
                val expired = session().idle()
                assertNull(expired.profile)
                assertFalse(expired.retryRestore)
                assertNull(store.customerToken())
                server.takeRequest()

                store.saveCustomerToken("sealed")
                server.enqueue(MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST))
                val offline = CustomerSession(scope, store, http.newBuilder()
                    .retryOnConnectionFailure(false).build(), cipher, origin)
                assertTrue(offline.idle().retryRestore)
                assertEquals("sealed", store.customerToken())
                server.takeRequest()
                server.enqueue(MockResponse().setSocketPolicy(SocketPolicy.DISCONNECT_AFTER_REQUEST))
                offline.logout()
                assertTrue(offline.idle().error.orEmpty().contains("mungkin masih aktif"))
                assertNull(store.customerToken())
                assertEquals("/api/v1/auth/logout", server.takeRequest().path)
                assertEquals("owner", store.readInitialSnapshot().encryptedOwnerToken)
            } finally {
                scope.cancel()
            }
        }
    }
}
