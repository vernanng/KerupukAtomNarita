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

class CustomerSessionTest {
    @get:Rule val folder = TemporaryFolder()

    private val token = "a".repeat(64)
    private val profile = """{"customer_name":"Rika","whatsapp":"+628123456789"}"""
    private val cipher = object : TokenCipher {
        override fun encrypt(plaintext: String) = if (plaintext == token) "sealed" else error("Bad token")
        override fun decrypt(encoded: String) = if (encoded == "sealed") token else null
    }

    private suspend fun CustomerSession.idle() = withTimeout(5000) { state.first { !it.busy } }

    @Test
    fun restoreRetriesAndExpiryLeaveOwnerUntouched() = runBlocking {
        MockWebServer().use { server ->
            val origin = server.url("/").toString().removeSuffix("/")
            val scope = CoroutineScope(Dispatchers.IO + SupervisorJob())
            try {
                val store = NaritaPreferencesStore(PreferenceDataStoreFactory.create(scope = scope) {
                    folder.root.resolve("session.preferences_pb")
                })
                store.saveConnection("https://owner.invalid", "owner")
                val http = OkHttpClient()
                fun session() = CustomerSession(scope, store, http, cipher, origin)
                val first = session()
                assertNull(first.idle().profile)
                server.enqueue(MockResponse().setResponseCode(401).setBody("""{"error":{"message":"Ditolak"}}"""))
                first.authenticate("a@example.test", "wrong", null, "")
                assertEquals("Ditolak", first.idle().error)
                assertNull(store.customerToken())
                assertEquals("/api/v1/auth/email/login", server.takeRequest().path)

                server.enqueue(MockResponse().setBody("""{"session_token":"$token","account":$profile}"""))
                first.authenticate("a@example.test", "password", "Rika", "08123456789")
                assertEquals("Rika", first.idle().profile?.name)
                assertEquals("/api/v1/auth/email/register", server.takeRequest().path)
                assertEquals("sealed", store.customerToken())

                server.enqueue(MockResponse().setResponseCode(503))
                val reopened = session()
                assertTrue(reopened.idle().retryRestore)
                assertEquals("Bearer $token", server.takeRequest().getHeader("Authorization"))
                assertEquals("sealed", store.customerToken())
                server.enqueue(MockResponse().setBody(profile))
                reopened.restore()
                assertEquals("Rika", reopened.idle().profile?.name)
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
