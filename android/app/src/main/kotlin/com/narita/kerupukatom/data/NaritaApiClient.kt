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
import kotlinx.serialization.json.Json
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

internal val naritaJson = Json {
    ignoreUnknownKeys = true
}

internal fun parseStorefrontJson(raw: String): StorefrontResponse =
    naritaJson.decodeFromString(StorefrontResponse.serializer(), raw)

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

sealed interface StockSaveResult {
    data class Success(val stock: List<AdminStockLine>) : StockSaveResult
    data class Conflict(val message: String, val latestStock: List<AdminStockLine>) : StockSaveResult
    data class Unauthorized(val message: String) : StockSaveResult
    data class Error(val message: String) : StockSaveResult
}

class NaritaApiClient(
    private val baseUrl: String = DEFAULT_BASE_URL,
) {
    suspend fun fetchStorefront(): Result<StorefrontResponse> = withContext(Dispatchers.IO) {
        runCatching {
            val res = execute("GET", "/api/v1/storefront")
            if (res.code !in 200..299) {
                throw IOException(parseApiErrorJson(res.body) ?: "Gagal memuat katalog (${res.code}).")
            }
            parseStorefrontJson(res.body)
        }
    }

    suspend fun searchDestinations(query: String): Result<List<PostalDestination>> = withContext(Dispatchers.IO) {
        runCatching {
            val encoded = URLEncoder.encode(query, "UTF-8")
            val res = execute("GET", "/api/v1/shipping/destinations?q=$encoded")
            if (res.code !in 200..299) {
                throw IOException(parseApiErrorJson(res.body) ?: "Pencarian alamat gagal (${res.code}).")
            }
            parseDestinationsJson(res.body)
        }
    }

    suspend fun quoteShipping(provinceCode: String, weightKg: Long): Result<ShippingQuote> = withContext(Dispatchers.IO) {
        runCatching {
            val encodedProv = URLEncoder.encode(provinceCode, "UTF-8")
            val res = execute("GET", "/api/v1/shipping/quote?province=$encodedProv&weight=$weightKg")
            if (res.code !in 200..299) {
                throw IOException(parseApiErrorJson(res.body) ?: "Ongkos kirim belum tersedia (${res.code}).")
            }
            parseShippingQuoteJson(res.body)
        }
    }

    suspend fun fetchAdminOverview(ownerToken: String, filter: String = "all"): Result<AdminOverviewResponse> =
        withContext(Dispatchers.IO) {
            runCatching {
                val encodedFilter = URLEncoder.encode(filter, "UTF-8")
                val res = execute("GET", "/api/v1/admin/overview?filter=$encodedFilter", bearerToken = ownerToken)
                if (res.code !in 200..299) {
                    throw IOException(parseApiErrorJson(res.body) ?: "Admin overview error (${res.code}).")
                }
                parseAdminOverviewJson(res.body)
            }
        }

    suspend fun saveOnlineStock(ownerToken: String, edits: List<StockEditPayload>): StockSaveResult =
        withContext(Dispatchers.IO) {
            try {
                val payload = naritaJson.encodeToString(StockUpdateRequest.serializer(), StockUpdateRequest(edits))
                val res = execute("POST", "/api/v1/admin/stock", bearerToken = ownerToken, jsonBody = payload)
                when (res.code) {
                    in 200..299 -> StockSaveResult.Success(parseStockUpdateJson(res.body).stock)
                    409 -> {
                        val conflict = parseStockConflictJson(res.body)
                        StockSaveResult.Conflict(conflict.error, conflict.stock)
                    }
                    401, 403 -> StockSaveResult.Unauthorized(
                        parseApiErrorJson(res.body) ?: "Verified owner access is required.",
                    )
                    else -> StockSaveResult.Error(
                        parseApiErrorJson(res.body) ?: "Could not save stock (${res.code}).",
                    )
                }
            } catch (err: Exception) {
                StockSaveResult.Error(err.message ?: "Network error while saving stock.")
            }
        }

    private data class HttpResult(val code: Int, val body: String)

    private fun execute(
        method: String,
        path: String,
        bearerToken: String? = null,
        jsonBody: String? = null,
    ): HttpResult {
        val url = URL(baseUrl.trimEnd('/') + path)
        val conn = (url.openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = 5_000
            readTimeout = 8_000
            setRequestProperty("Accept", "application/json")
            if (!bearerToken.isNullOrBlank()) {
                setRequestProperty("Authorization", "Bearer ${bearerToken.trim()}")
            }
            if (jsonBody != null) {
                doOutput = true
                setRequestProperty("Content-Type", "application/json; charset=utf-8")
            }
        }
        return try {
            if (jsonBody != null) {
                conn.outputStream.use { it.write(jsonBody.toByteArray(Charsets.UTF_8)) }
            }
            val code = conn.responseCode
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val body = stream?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }.orEmpty()
            HttpResult(code, body)
        } finally {
            conn.disconnect()
        }
    }

    companion object {
        val DEFAULT_BASE_URL: String =
            if (BuildConfig.DEBUG) "http://10.0.2.2:8080" else "https://kerupuknarita.com"
    }
}
