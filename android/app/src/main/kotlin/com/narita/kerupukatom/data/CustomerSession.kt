package com.narita.kerupukatom.data

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.IOException
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

@Serializable
internal class SocialProviders(val google: Boolean = false, val facebook: Boolean = false)

@Serializable
private class OAuthFlow(val state: String, val verifier: String, val provider: String, val expires: Long)

@Serializable
private class Registration(val needs_registration: Boolean = false, val registration_ticket: String = "",
    val suggested_name: String = "", val provider: String = "")

private val hexToken = Regex("[a-f0-9]{64}")
private val callback = Regex("""narita://auth/callback\?(code=[a-f0-9]{64}|error=canceled|error=unavailable)&state=([a-f0-9]{64})""")

@Serializable
data class CustomerProfile(
    @SerialName("customer_name") val name: String,
    val whatsapp: String,
    val id: Long = 0,
)

@Serializable
private class SessionResponse(
    @SerialName("session_token") val token: String,
    val account: CustomerProfile,
)

@Serializable
private class AccountError(val error: Detail) {
    @Serializable class Detail(
        val message: String, val code: String? = null,
        val quote_key: String? = null, val order: Receipt? = null,
    )
}

data class AccountState(
    val profile: CustomerProfile? = null,
    val busy: Boolean = false,
    val retryRestore: Boolean = false,
    val error: String? = null,
    val registrationName: String? = null,
    val recovering: Boolean = false,
    val recoveryReference: String? = null,
    val orderSignInRequired: Boolean = false,
)

internal class CustomerSession(
    private val scope: CoroutineScope,
    private val store: NaritaPreferencesStore,
    client: OkHttpClient,
    private val cipher: TokenCipher = AndroidKeystoreTokenCipher("narita_customer_v1"),
    private val origin: String = NaritaApiClient.DEFAULT_BASE_URL,
) {
    // Account credentials must never follow the editable owner server or redirects.
    private val http = client.newBuilder().followRedirects(false).cache(null).build()
    private val current = MutableStateFlow(AccountState())
    val state = current.asStateFlow()
    private var token: String? = null
    private var registration: Registration? = null

    init { restore() }

    private fun runAction(restoring: Boolean = false, action: suspend () -> AccountState) {
        val previous = current.value
        if (previous.busy) return
        current.value = previous.copy(busy = true, error = null)
        scope.launch(Dispatchers.IO) {
            current.value = try {
                action()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                previous.copy(
                    retryRestore = restoring || previous.retryRestore,
                    error = when (e) {
                        is Rejected -> e.message
                        is IOException -> "Tidak dapat terhubung ke Narita. Coba lagi."
                        else -> "Sesi tidak dapat diproses. Coba lagi."
                    },
                )
            }
        }
    }

    fun restore() = restoreSession(afterOrderRejection = false)

    private fun restoreSession(afterOrderRejection: Boolean) = runAction(restoring = true) {
        val saved = store.customerToken() ?: return@runAction AccountState()
        val bearer = cipher.decrypt(saved)
        if (bearer != null) {
            token = bearer
            try {
                val raw = request("account", bearer = bearer)
                return@runAction AccountState(naritaJson.decodeFromString<CustomerProfile>(raw))
            } catch (e: Rejected) {
                if (e.status != 401) throw e
            }
        }
        store.saveCustomerToken(null)
        token = null
        AccountState(error = "Silakan masuk kembali.", orderSignInRequired = afterOrderRejection)
    }

    fun setRecoveryMode(enabled: Boolean) {
        if (current.value.busy || token != null || registration != null) return
        current.value = AccountState(recovering = enabled)
    }

    fun requestRecovery(email: String, password: String) = runAction {
        check(current.value.recovering && current.value.recoveryReference == null)
        val body = naritaJson.encodeToString(mapOf("email" to email.trim(), "password" to password))
        val receipt = naritaJson.decodeFromString<Map<String, String>>(request("auth/email/recover", body))
        val reference = receipt.getValue("reference")
        require(reference.matches(Regex("[a-f0-9]{24}")))
        AccountState(recovering = true, recoveryReference = reference)
    }

    fun authenticate(email: String, password: String, name: String?, phone: String) = runAction {
        val fields = mutableMapOf("email" to email.trim(), "password" to password)
        if (name != null) {
            fields["customer_name"] = name.trim()
            fields["whatsapp"] = phone.trim()
        }
        val mode = if (name == null) "login" else "register"
        val raw = request("auth/email/$mode", naritaJson.encodeToString(fields))
        acceptSession(raw)
    }

    private suspend fun acceptSession(raw: String): AccountState {
        val session = naritaJson.decodeFromString<SessionResponse>(raw)
        require(session.token.matches(Regex("[a-fA-F0-9]{64}")))
        store.saveCustomerToken(cipher.encrypt(session.token))
        token = session.token
        registration = null
        return AccountState(session.account)
    }

    suspend fun providers(): SocialProviders = withContext(Dispatchers.IO) {
        naritaJson.decodeFromString<SocialProviders>(request("bootstrap?platform=android"))
    }

    fun startSocial(provider: String, open: suspend (String) -> Unit) = runAction {
        require(provider == "google" || provider == "facebook")
        check(token == null)
        val random = SecureRandom()
        fun secret() = ByteArray(32).also(random::nextBytes).joinToString("") { "%02x".format(it) }
        val flow = OAuthFlow(secret(), secret(), provider, System.currentTimeMillis() + 600_000)
        val digest = MessageDigest.getInstance("SHA-256").digest(flow.verifier.toByteArray())
        val challenge = Base64.getUrlEncoder().withoutPadding().encodeToString(digest)
        store.saveOAuthFlow(cipher.encrypt(naritaJson.encodeToString(flow)))
        open("$origin/api/v1/auth/oauth/$provider/start?state=${flow.state}&code_challenge=$challenge")
        AccountState()
    }

    fun receiveSocial(uri: String, onMatched: suspend () -> Unit) = scope.launch {
        val account = state.first { !it.busy }
        if (account.profile != null || account.retryRestore || account.registrationName != null) return@launch
        runAction {
            val match = callback.matchEntire(uri)
            val flow = store.oauthFlow()?.let(cipher::decrypt)?.let { naritaJson.decodeFromString<OAuthFlow>(it) }
            if (match == null || flow == null || flow.state != match.groupValues[2] || flow.expires < System.currentTimeMillis()) {
                return@runAction account.copy(error = "Tautan masuk tidak valid atau kedaluwarsa. Coba lagi.")
            }
            store.saveOAuthFlow(null)
            onMatched()
            val result = match.groupValues[1]
            if (result == "error=canceled") return@runAction account.copy(error = "Masuk dibatalkan.")
            if (result == "error=unavailable") return@runAction account.copy(error = "Layanan masuk tidak tersedia.")
            val raw = request("auth/oauth/exchange", naritaJson.encodeToString(mapOf(
                "code" to result.removePrefix("code="), "code_verifier" to flow.verifier)))
            val next = naritaJson.decodeFromString<Registration>(raw)
            if (!next.needs_registration) return@runAction acceptSession(raw)
            require(next.provider == flow.provider && next.registration_ticket.matches(hexToken))
            registration = next
            AccountState(registrationName = next.suggested_name)
        }
    }

    fun completeSocial(name: String, phone: String) = runAction {
        val pending = checkNotNull(registration)
        acceptSession(request("auth/oauth/complete", naritaJson.encodeToString(mapOf(
            "provider" to pending.provider, "registration_ticket" to pending.registration_ticket,
            "customer_name" to name.trim(), "whatsapp" to phone.trim()))))
    }

    fun cancelRegistration() {
        if (current.value.busy || registration == null) return
        registration = null
        current.value = AccountState()
    }

    fun logout() = runAction {
        store.saveCustomerToken(null)
        val old = token
        token = null
        current.value = AccountState(busy = true)
        try {
            if (old != null) request("auth/logout", "{}", old)
            AccountState()
        } catch (e: IOException) {
            if (e is Rejected && e.status == 401) return@runAction AccountState()
            AccountState(error = "Anda keluar dari perangkat ini. Sesi di server mungkin masih aktif.")
        }
    }

    internal class Rejected(
        val status: Int, message: String, val code: String? = null,
        val quoteKey: String? = null, val original: Receipt? = null,
    ) : IOException(message) {
        val clearsReservation get() = status == 400 || status == 404 ||
            (status == 409 && code in listOf("out_of_stock", "stale_quote"))
    }

    fun buyer(): Long {
        val account = current.value
        check(!account.busy && !account.retryRestore)
        return account.profile?.id?.also { require(it > 0) } ?: 0
    }

    fun isBuyer(owner: Long): Boolean {
        val account = current.value
        return !account.busy && !account.retryRestore && (account.profile?.id ?: 0L) == owner
    }

    suspend fun orderRequest(owner: Long, path: String, body: String?, guest: String? = null): String {
        check(owner == buyer())
        val bearer = if (owner == 0L) null else checkNotNull(token)
        return try {
            val response = withContext(Dispatchers.IO) { request(path, body, bearer, guest) }
            check(isBuyer(owner) && (bearer == null || token == bearer))
            response
        } catch (e: Rejected) {
            check(isBuyer(owner) && (bearer == null || token == bearer))
            if (e.status == 401 && bearer != null) restoreSession(afterOrderRejection = true)
            throw e
        }
    }

    private fun request(path: String, body: String? = null, bearer: String? = null, guest: String? = null): String {
        val request = Request.Builder().url("$origin/api/v1/$path").apply {
            if (body != null) post(body.toRequestBody("application/json".toMediaType()))
            if (bearer != null) header("Authorization", "Bearer $bearer")
            if (guest != null) header(if (path.startsWith("orders/")) "X-Order-Token" else "X-Guest-Token", guest)
        }.build()
        return http.newCall(request).execute().use { response ->
            val raw = response.body?.string().orEmpty()
            if (!response.isSuccessful) {
                val error = runCatching { naritaJson.decodeFromString<AccountError>(raw).error }.getOrNull()
                throw Rejected(response.code, error?.message ?: "Permintaan gagal. Coba lagi.",
                    error?.code, error?.quote_key, error?.order)
            }
            raw
        }
    }
}
