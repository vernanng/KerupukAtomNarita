package com.narita.kerupukatom.data

import com.narita.kerupukatom.model.StockEditPayload
import kotlinx.coroutines.test.runTest
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class NaritaApiParsingTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun parsesStorefront500gAnd1KgPayload() {
        val raw = """
            {
              "shop": {
                "name": "Kerupuk Atom Narita",
                "street": "Jl. Sudirman",
                "area": "Moro",
                "plusCode": "Q5X3+2F",
                "mapsUrl": "https://maps.google.com/?q=narita"
              },
              "pricePerKg": 120000,
              "pricePer500g": 65000,
              "onlinePaymentReady": true,
              "kantorPosMinRatePerKg": 19800,
              "variants": [
                {
                  "key": "bulat",
                  "name": "Bulat",
                  "color": "Keemasan",
                  "shape": "Bulat",
                  "description": "Deskripsi",
                  "imagePath": "/static/varian-bulat.webp?v=4",
                  "inStock": true,
                  "inStock500g": true,
                  "inStock1Kg": false
                }
              ]
            }
        """.trimIndent()

        val parsed = parseStorefrontJson(raw)
        assertEquals(120_000L, parsed.pricePerKg)
        assertEquals(65_000L, parsed.pricePer500g)
        assertTrue(parsed.onlinePaymentReady)
        assertEquals(1, parsed.variants.size)
        assertTrue(parsed.variants[0].inStock)
        assertTrue(parsed.variants[0].inStock500g)
        assertFalse(parsed.variants[0].inStock1Kg)
    }

    @Test
    fun okHttpCachesStorefrontWithEtagAndQuotesGrams() = runTest {
        val server = MockWebServer()
        val storefrontJson = """
            {
              "shop": {
                "name": "Kerupuk Atom Narita",
                "street": "Jl. Sudirman",
                "area": "Moro",
                "plusCode": "Q5X3+2F",
                "mapsUrl": "https://maps.google.com/?q=narita"
              },
              "pricePerKg": 120000,
              "pricePer500g": 60000,
              "onlinePaymentReady": true,
              "kantorPosMinRatePerKg": 19800,
              "variants": []
            }
        """.trimIndent()
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setHeader("Content-Type", "application/json")
                .setHeader("Cache-Control", "public, max-age=0")
                .setHeader("ETag", "\"v1-narita\"")
                .setBody(storefrontJson),
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(304)
                .setHeader("ETag", "\"v1-narita\""),
        )
        server.enqueue(
            MockResponse()
                .setResponseCode(200)
                .setHeader("Content-Type", "application/json")
                .setBody(
                    """
                    {
                      "provinceCode": "dki_jakarta",
                      "provinceName": "DKI Jakarta",
                      "weightKg": 2,
                      "weightGrams": 1500,
                      "billableKg": 2,
                      "ratePerKg": 43650,
                      "shippingCost": 87300,
                      "etaDays": 5
                    }
                    """.trimIndent(),
                ),
        )
        server.start()
        try {
            val cacheDir = tempFolder.newFolder("http_cache")
            val client = NaritaApiClient(
                baseUrl = server.url("/").toString(),
                httpClient = NaritaApiClient.defaultOkHttpClient(cacheDir),
            )

            val first = client.fetchStorefrontWithMetrics().getOrThrow()
            assertFalse(first.fromCache)
            assertEquals(120_000L, first.storefront.pricePerKg)
            assertEquals(60_000L, first.storefront.pricePer500g)
            val firstReq = server.takeRequest()
            assertEquals("android", firstReq.getHeader("X-Client-Platform"))

            val second = client.fetchStorefrontWithMetrics().getOrThrow()
            assertTrue(second.fromCache)
            assertEquals(304, second.networkStatus)
            val secondReq = server.takeRequest()
            assertEquals("\"v1-narita\"", secondReq.getHeader("If-None-Match"))

            val quote = client.quoteShippingGrams("dki_jakarta", 1500L).getOrThrow()
            assertEquals(1500L, quote.weightGrams)
            assertEquals(2L, quote.billableKg)
            assertEquals(87_300L, quote.shippingCost)
            val quoteReq = server.takeRequest()
            assertTrue(quoteReq.path!!.contains("grams=1500"))
        } finally {
            server.shutdown()
        }
    }

    @Test
    fun parsesExactAdminOverviewStock() {
        val overview = parseAdminOverviewJson(
            """
            {
              "ordersReady": true,
              "filter": "all",
              "totalActionable": 0,
              "pickupCount": 0,
              "shippingCount": 0,
              "filteredTotal": 0,
              "totalStockKg": 12,
              "totalStockGrams": 12500,
              "lowStockCount": 0,
              "soldOutCount": 0,
              "orders": [],
              "stock": [{"key": "bulat", "name": "Bulat", "kg": 12, "grams": 12500, "level": "ok"}]
            }
            """.trimIndent(),
        )
        assertEquals(12_500L, overview.totalStockGrams)
        assertEquals(12_500L, overview.stock.single().grams)
    }

    @Test
    fun handlesAdminStockConflict() = runTest {
        val server = MockWebServer()
        server.enqueue(
            MockResponse()
                .setResponseCode(409)
                .setBody(
                    """
                    {
                      "error": "Stock changed while this form was open.",
                      "stock": [
                        {"key": "bulat", "name": "Bulat", "kg": 15, "grams": 15500, "level": "ok"}
                      ]
                    }
                    """.trimIndent(),
                ),
        )
        server.start()
        try {
            val client = NaritaApiClient(baseUrl = server.url("/").toString())
            val res = client.saveOnlineStock(
                ownerToken = "a".repeat(64),
                edits = listOf(StockEditPayload("bulat", 10_500L, 12_500L)),
            )
            assertTrue(res is StockSaveResult.Conflict)
            val conflict = res as StockSaveResult.Conflict
            assertEquals(15_500L, conflict.latestStock[0].grams)
            assertEquals("""{"edits":[{"variant":"bulat","previousGrams":10500,"desiredGrams":12500}]}""",
                server.takeRequest().body.readUtf8())
        } finally {
            server.shutdown()
        }
    }
}
