package com.narita.kerupukatom.benchmark

import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.data.encodeStorefrontJson
import com.narita.kerupukatom.data.parseStorefrontJson
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.DeliveryOption
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.Dispatcher
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okhttp3.mockwebserver.RecordedRequest
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class NaritaPerformanceBenchmarkTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun benchmarkStorefrontJsonDecodeAndCartMath() {
        val rawStorefront = encodeStorefrontJson(PreviewFixtures.storefront)

        // Warmup JIT
        repeat(200) {
            parseStorefrontJson(rawStorefront)
            CartCalculator.grandTotalGrams(
                quantities = PreviewFixtures.sampleCartQuantities,
                pricePerKg = 120_000L,
                pricePer500g = 60_000L,
                method = DeliveryOption.KANTOR_POS,
                kantorPosRatePerKg = 43_650L,
            )
        }

        val decodeSamplesNs = LongArray(1_000)
        for (i in decodeSamplesNs.indices) {
            val t0 = System.nanoTime()
            parseStorefrontJson(rawStorefront)
            decodeSamplesNs[i] = System.nanoTime() - t0
        }
        decodeSamplesNs.sort()

        val mathSamplesNs = LongArray(5_000)
        for (i in mathSamplesNs.indices) {
            val t0 = System.nanoTime()
            CartCalculator.grandTotalGrams(
                quantities = PreviewFixtures.sampleCartQuantities,
                pricePerKg = 120_000L,
                pricePer500g = 60_000L,
                method = DeliveryOption.KANTOR_POS,
                kantorPosRatePerKg = 43_650L,
            )
            mathSamplesNs[i] = System.nanoTime() - t0
        }
        mathSamplesNs.sort()

        val decodeP50Us = decodeSamplesNs[decodeSamplesNs.size / 2] / 1_000.0
        val decodeP95Us = decodeSamplesNs[(decodeSamplesNs.size * 95) / 100] / 1_000.0
        val mathP50Us = mathSamplesNs[mathSamplesNs.size / 2] / 1_000.0
        val mathP95Us = mathSamplesNs[(mathSamplesNs.size * 95) / 100] / 1_000.0

        println("BENCHMARK_ANDROID_JSON_DECODE: p50=${"%.2f".format(decodeP50Us)}us p95=${"%.2f".format(decodeP95Us)}us")
        println("BENCHMARK_ANDROID_CART_MATH: p50=${"%.2f".format(mathP50Us)}us p95=${"%.2f".format(mathP95Us)}us")

        assertTrue("JSON decode p95 should stay well under 5 ms (got $decodeP95Us us)", decodeP95Us < 5_000.0)
        assertTrue("Cart math p95 should stay well under 500 us (got $mathP95Us us)", mathP95Us < 500.0)
    }

    @Test
    fun benchmarkOkHttpColdVsDiskCacheHit() = runTest {
        val rawStorefront = encodeStorefrontJson(PreviewFixtures.storefront)
        val server = MockWebServer()
        server.dispatcher = object : Dispatcher() {
            override fun dispatch(request: RecordedRequest): MockResponse {
                return if (request.getHeader("If-None-Match") == "\"bench-etag\"") {
                    MockResponse().setResponseCode(304).setHeader("ETag", "\"bench-etag\"")
                } else {
                    MockResponse()
                        .setResponseCode(200)
                        .setHeader("Content-Type", "application/json")
                        .setHeader("Cache-Control", "public, max-age=30")
                        .setHeader("ETag", "\"bench-etag\"")
                        .setBody(rawStorefront)
                }
            }
        }
        server.start()
        try {
            val baseUrl = server.url("/").toString()
            val coldClient = NaritaApiClient(baseUrl, NaritaApiClient.defaultOkHttpClient(cacheDir = null))
            val cachedClient = NaritaApiClient(baseUrl, NaritaApiClient.defaultOkHttpClient(tempFolder.newFolder("bench_cache")))

            // Seed cache + warmup connection pool
            coldClient.fetchStorefrontWithMetrics().getOrThrow()
            cachedClient.fetchStorefrontWithMetrics().getOrThrow()

            val coldSamplesUs = LongArray(60)
            val cacheHitSamplesUs = LongArray(60)
            for (i in coldSamplesUs.indices) {
                val t0 = System.nanoTime()
                coldClient.fetchStorefrontWithMetrics().getOrThrow()
                coldSamplesUs[i] = (System.nanoTime() - t0) / 1_000L

                val t1 = System.nanoTime()
                val res = cachedClient.fetchStorefrontWithMetrics().getOrThrow()
                cacheHitSamplesUs[i] = (System.nanoTime() - t1) / 1_000L
                assertTrue(res.fromCache)
            }
            coldSamplesUs.sort()
            cacheHitSamplesUs.sort()

            val coldP50 = coldSamplesUs[coldSamplesUs.size / 2]
            val coldP95 = coldSamplesUs[(coldSamplesUs.size * 95) / 100]
            val cacheP50 = cacheHitSamplesUs[cacheHitSamplesUs.size / 2]
            val cacheP95 = cacheHitSamplesUs[(cacheHitSamplesUs.size * 95) / 100]

            println("BENCHMARK_ANDROID_OKHTTP_200: p50=${coldP50}us p95=${coldP95}us")
            println("BENCHMARK_ANDROID_OKHTTP_CACHE_HIT: p50=${cacheP50}us p95=${cacheP95}us")

            assertTrue("Cache hit p50 ($cacheP50 us) should be faster than cold 200 ($coldP50 us)", cacheP50 <= coldP50)
        } finally {
            server.shutdown()
        }
    }
}
