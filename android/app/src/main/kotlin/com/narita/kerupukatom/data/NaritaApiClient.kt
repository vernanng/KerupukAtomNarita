package com.narita.kerupukatom.data

import com.narita.kerupukatom.BuildConfig
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.AdminStockLine
import com.narita.kerupukatom.model.ApiErrorResponse
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.ShippingQuote
import com.narita.kerupukatom.model.StockConflictResponse
import com.narita.kerupukatom.model.StockEditPayload
import com.narita.kerupukatom.model.StockUpdateRequest
import com.narita.kerupukatom.model.StockUpdateResponse
import com.narita.kerupukatom.model.StorefrontResponse
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.encodeToString
import kotlinx.serialization.json.Json
import okhttp3.Cache
import okhttp3.ConnectionPool
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit

internal val naritaJson = Json {
    ignoreUnknownKeys = true
    encodeDefaults = true
}

internal fun parseStorefrontJson(raw: String): StorefrontResponse =
    naritaJson.decodeFromString(StorefrontResponse.serializer(), raw)

internal fun encodeStorefrontJson(value: StorefrontResponse): String =
    naritaJson.encodeToString(StorefrontResponse.serializer(), value)

internal fun parseDestinationsJson(raw: String): List<PostalDestination> =
    naritaJson.decodeFromString(raw)

internal fun parseShippingQuoteJson(raw: String): ShippingQuote =
    naritaJson.decodeFromString(ShippingQuote.serializer(), raw)

internal fun parseAdminOverviewJson(raw: String): AdminOverviewResponse =
    naritaJson.decodeFromString(AdminOverviewResponse.serializer(), raw)

internal fun parseStockUpdateJson(raw: String): StockUpdateResponse =
    naritaJson.decodeFromString(StockUpdateResponse.serializer(), raw)

internal fun parseStockConflictJson(raw: String): StockConflictResponse =
    naritaJson.decodeFromString(StockConflictResponse.serializer(), raw)

internal fun parseApiErrorJson(raw: String): String? =
    runCatching { naritaJson.decodeFromString(ApiErrorResponse.serializer(), raw).error }.getOrNull()

data class StorefrontFetchResult(
    val storefront: StorefrontResponse,
    val fromCache: Boolean,
    val networkStatus: Int,
    val durationMs: Long,
)

sealed interface StockSaveResult {
    data class Success(val stock: List<AdminStockLine>) : StockSaveResult
    data class Conflict(val message: String, val latestStock: List<AdminStockLine>) : StockSaveResult
    data class Unauthorized(val message: String) : StockSaveResult
    data class Error(val message: String) : StockSaveResult
}

class NaritaApiClient(
    private val baseUrl: String = DEFAULT_BASE_URL,
    private val httpClient: OkHttpClient = defaultOkHttpClient(),
) {
    suspend fun fetchStorefront(): Result<StorefrontResponse> =
        fetchStorefrontWithMetrics().map { it.storefront }

    suspend fun fetchStorefrontWithMetrics(forceNetwork: Boolean = false): Result<StorefrontFetchResult> = withContext(Dispatchers.IO) {
        runCatching {
            val startNs = System.nanoTime()
            val req = Request.Builder()
                .url(buildUrl("/api/v1/storefront"))
                .apply { if (forceNetwork) cacheControl(okhttp3.CacheControl.FORCE_NETWORK) }
                .header("Accept", "application/json")
                .header("X-Client-Platform", "android")
                .get()
                .build()
            httpClient.newCall(req).execute().use { response ->
                val body = response.body?.string().orEmpty()
                if (!response.isSuccessful) {
                    throw IOException(parseApiErrorJson(body) ?: "Gagal memuat katalog (${response.code}).")
                }
                val elapsedMs = (System.nanoTime() - startNs) / 1_000_000L
                val servedFromCache = response.cacheResponse != null &&
                    (response.networkResponse == null || response.networkResponse?.code == 304)
                StorefrontFetchResult(
                    storefront = parseStorefrontJson(body),
                    fromCache = servedFromCache,
                    networkStatus = response.networkResponse?.code ?: response.code,
                    durationMs = elapsedMs,
                )
            }
        }
    }

    suspend fun searchDestinations(query: String): Result<List<PostalDestination>> = withContext(Dispatchers.IO) {
        runCatching {
            val url = buildUrl("/api/v1/shipping/destinations")
                .newBuilder()
                .addQueryParameter("q", query)
                .build()
            val req = Request.Builder()
                .url(url)
                .header("Accept", "application/json")
                .header("X-Client-Platform", "android")
                .get()
                .build()
            httpClient.newCall(req).execute().use { response ->
                val body = response.body?.string().orEmpty()
                if (!response.isSuccessful) {
                    throw IOException(parseApiErrorJson(body) ?: "Pencarian alamat gagal (${response.code}).")
                }
                parseDestinationsJson(body)
            }
        }
    }

    suspend fun quoteShippingGrams(provinceCode: String, totalGrams: Long): Result<ShippingQuote> =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = buildUrl("/api/v1/shipping/quote")
                    .newBuilder()
                    .addQueryParameter("province", provinceCode)
                    .addQueryParameter("grams", totalGrams.toString())
                    .build()
                val req = Request.Builder()
                    .url(url)
                    .header("Accept", "application/json")
                    .header("X-Client-Platform", "android")
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { response ->
                    val body = response.body?.string().orEmpty()
                    if (!response.isSuccessful) {
                        throw IOException(parseApiErrorJson(body) ?: "Ongkos kirim belum tersedia (${response.code}).")
                    }
                    parseShippingQuoteJson(body)
                }
            }
        }

    suspend fun quoteShipping(provinceCode: String, weightKg: Long): Result<ShippingQuote> =
        quoteShippingGrams(provinceCode, weightKg * 1000L)

    suspend fun fetchAdminOverview(ownerToken: String, filter: String = "all"): Result<AdminOverviewResponse> =
        withContext(Dispatchers.IO) {
            runCatching {
                val url = buildUrl("/api/v1/admin/overview")
                    .newBuilder()
                    .addQueryParameter("filter", filter)
                    .build()
                val req = Request.Builder()
                    .url(url)
                    .header("Accept", "application/json")
                    .header("X-Client-Platform", "android")
                    .header("Cache-Control", "no-store")
                    .apply {
                        if (ownerToken.isNotBlank()) {
                            header("Authorization", "Bearer ${ownerToken.trim()}")
                        }
                    }
                    .get()
                    .build()
                httpClient.newCall(req).execute().use { response ->
                    val body = response.body?.string().orEmpty()
                    if (!response.isSuccessful) {
                        throw IOException(parseApiErrorJson(body) ?: "Admin overview error (${response.code}).")
                    }
                    parseAdminOverviewJson(body)
                }
            }
        }

    suspend fun saveOnlineStock(ownerToken: String, edits: List<StockEditPayload>): StockSaveResult =
        withContext(Dispatchers.IO) {
            try {
                val payload = naritaJson.encodeToString(StockUpdateRequest.serializer(), StockUpdateRequest(edits))
                val req = Request.Builder()
                    .url(buildUrl("/api/v1/admin/stock"))
                    .header("Accept", "application/json")
                    .header("X-Client-Platform", "android")
                    .apply {
                        if (ownerToken.isNotBlank()) {
                            header("Authorization", "Bearer ${ownerToken.trim()}")
                        }
                    }
                    .post(payload.toRequestBody(JSON_MEDIA_TYPE))
                    .build()
                httpClient.newCall(req).execute().use { response ->
                    val body = response.body?.string().orEmpty()
                    when (response.code) {
                        in 200..299 -> StockSaveResult.Success(parseStockUpdateJson(body).stock)
                        409 -> {
                            val conflict = parseStockConflictJson(body)
                            StockSaveResult.Conflict(conflict.error, conflict.stock)
                        }
                        401, 403 -> StockSaveResult.Unauthorized(
                            parseApiErrorJson(body) ?: "Verified owner access is required.",
                        )
                        else -> StockSaveResult.Error(
                            parseApiErrorJson(body) ?: "Could not save stock (${response.code}).",
                        )
                    }
                }
            } catch (err: Exception) {
                StockSaveResult.Error(err.message ?: "Network error while saving stock.")
            }
        }

    private fun buildUrl(path: String) = (baseUrl.trimEnd('/') + path).toHttpUrl()

    companion object {
        private val JSON_MEDIA_TYPE = "application/json; charset=utf-8".toMediaType()
        private const val DISK_CACHE_BYTES = 5L * 1024L * 1024L

        val DEFAULT_BASE_URL: String =
            if (BuildConfig.DEBUG) "http://10.0.2.2:8080" else "https://kerupukatomnarita.com"

        fun defaultOkHttpClient(cacheDir: File? = null): OkHttpClient =
            OkHttpClient.Builder()
                .connectionPool(ConnectionPool(5, 5, TimeUnit.MINUTES))
                .connectTimeout(5, TimeUnit.SECONDS)
                .readTimeout(8, TimeUnit.SECONDS)
                .writeTimeout(8, TimeUnit.SECONDS)
                .apply {
                    if (cacheDir != null) {
                        cache(Cache(File(cacheDir, "narita_http_cache"), DISK_CACHE_BYTES))
                    }
                }
                .build()
    }
}
