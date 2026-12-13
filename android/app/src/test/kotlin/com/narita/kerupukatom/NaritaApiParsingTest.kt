package com.narita.kerupukatom.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class NaritaApiParsingTest {
    @Test
    fun parsesStorefrontPayload() {
        val raw = """
            {
              "shop": {
                "name": "Kerupuk Atom Narita",
                "street": "Jl. Sudirman",
                "area": "Moro",
                "plusCode": "Q5X3+2F",
                "mapsUrl": "https://maps.google.com/?q=narita"
              },
              "pricePerKg": 80000,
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
                  "inStock": true
                }
              ]
            }
        """.trimIndent()

        val parsed = parseStorefrontJson(raw)
        assertEquals(80_000L, parsed.pricePerKg)
        assertTrue(parsed.onlinePaymentReady)
        assertEquals(1, parsed.variants.size)
        assertTrue(parsed.variants[0].inStock)
    }

    @Test
    fun parsesDestinationsAndQuote() {
        val destRaw = """
            [
              {
                "village": "Gambir",
                "district": "Gambir",
                "city": "Jakarta Pusat",
                "province": "DKI Jakarta",
                "postalCode": "10110",
                "provinceCode": "dki_jakarta",
                "ratePerKg": 43650,
                "etaDays": 5,
                "selectable": true
              },
              {
                "village": "Sengketa",
                "district": "Uji",
                "city": "Kabupaten Uji",
                "province": "Papua Pegunungan",
                "postalCode": "99000",
                "provinceCode": "",
                "ratePerKg": 0,
                "etaDays": 0,
                "selectable": false
              }
            ]
        """.trimIndent()
        val dests = parseDestinationsJson(destRaw)
        assertEquals(2, dests.size)
        assertTrue(dests[0].selectable)
        assertFalse(dests[1].selectable)

        val quoteRaw = """
            {
              "provinceCode": "dki_jakarta",
              "provinceName": "DKI Jakarta",
              "weightKg": 2,
              "ratePerKg": 43650,
              "shippingCost": 87300,
              "etaDays": 5
            }
        """.trimIndent()
        val quote = parseShippingQuoteJson(quoteRaw)
        assertEquals(87_300L, quote.shippingCost)
        assertEquals(5, quote.etaDays)
    }

    @Test
    fun parsesAdminOverviewAndStockConflict() {
        val overviewRaw = """
            {
              "ordersReady": true,
              "filter": "pickup",
              "totalActionable": 2,
              "pickupCount": 1,
              "shippingCount": 1,
              "filteredTotal": 1,
              "totalStockKg": 16,
              "lowStockCount": 1,
              "soldOutCount": 2,
              "orders": [
                {
                  "id": 101,
                  "total": 160000,
                  "method": "pickup",
                  "deliveryLabel": "Pickup at the Narita store in Moro",
                  "status": "pickup_unpaid",
                  "customerLabel": "Account #1",
                  "items": "Bulat 2 kg",
                  "fulfillment": "pickup_ready"
                }
              ],
              "stock": [
                {"key": "bulat", "name": "Bulat", "kg": 12, "level": "ok"}
              ]
            }
        """.trimIndent()
        val overview = parseAdminOverviewJson(overviewRaw)
        assertTrue(overview.ordersReady)
        assertEquals("pickup", overview.filter)
        assertEquals(1, overview.orders.size)
        assertEquals(12L, overview.stock[0].kg)

        val conflictRaw = """
            {
              "error": "Stock changed while this form was open.",
              "stock": [
                {"key": "bulat", "name": "Bulat", "kg": 15, "level": "ok"}
              ]
            }
        """.trimIndent()
        val conflict = parseStockConflictJson(conflictRaw)
        assertEquals("Stock changed while this form was open.", conflict.error)
        assertEquals(15L, conflict.stock[0].kg)
    }
}
