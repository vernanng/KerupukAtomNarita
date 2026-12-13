package com.narita.kerupukatom.data

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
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
    @Serializable class Detail(val message: String)
}

data class AccountState(
    val profile: CustomerProfile? = null,
    val busy: Boolean = false,
    val retryRestore: Boolean = false,
    val error: String? = null,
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

    fun restore() = runAction(restoring = true) {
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
        AccountState(error = "Silakan masuk kembali.")
    }

    fun authenticate(email: String, password: String, name: String?, phone: String) = runAction {
        val fields = mutableMapOf("email" to email.trim(), "password" to password)
        if (name != null) {
            fields["customer_name"] = name.trim()
            fields["whatsapp"] = phone.trim()
        }
        val mode = if (name == null) "login" else "register"
        val raw = request("auth/email/$mode", naritaJson.encodeToString(fields))
        val session = naritaJson.decodeFromString<SessionResponse>(raw)
        require(session.token.matches(Regex("[a-fA-F0-9]{64}")))
        store.saveCustomerToken(cipher.encrypt(session.token))
        token = session.token
        AccountState(session.account)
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

    internal class Rejected(val status: Int, message: String) : IOException(message)

    fun buyer(): Long {
        val account = current.value
        check(!account.busy && !account.retryRestore)
        return account.profile?.id?.also { require(it > 0) } ?: 0
    }

    suspend fun orderRequest(owner: Long, path: String, body: String?, guest: String? = null): String {
        check(owner == buyer())
        val bearer = if (owner == 0L) null else checkNotNull(token)
        return try {
            withContext(Dispatchers.IO) { request(path, body, bearer, guest) }
        } catch (e: Rejected) {
            if (e.status == 401 && bearer != null && token == bearer) restore()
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
                val message = runCatching { naritaJson.decodeFromString<AccountError>(raw).error.message }
                    .getOrDefault("Permintaan gagal. Coba lagi.")
                throw Rejected(response.code, message)
            }
            raw
        }
    }
}
