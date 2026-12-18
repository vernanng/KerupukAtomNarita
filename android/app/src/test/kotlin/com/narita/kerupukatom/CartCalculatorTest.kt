package com.narita.kerupukatom.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CartCalculatorTest {
    @Test fun repeatAddsOnlyApprovedVarietiesWithoutReplacingExistingPacks() {
        val cart = mapOf("bulat" to 1L, "panjang" to 2L)
        val add = mapOf("bulat" to 1L, "bulat-500g" to 1L, "panjang" to 3L)
        assertEquals(cart, CartCalculator.repeatOrder(cart, add, emptySet()))
        assertEquals(cart + ("panjang" to 5L), CartCalculator.repeatOrder(cart, add, setOf("panjang")))
        val result = CartCalculator.repeatOrder(cart, add, setOf("bulat"))
        assertEquals(mapOf("bulat" to 2L, "bulat-500g" to 1L, "panjang" to 2L), result)
        assertEquals(4500L, CartCalculator.totalWeightGrams(result))
        assertEquals(add, CartCalculator.repeatOrder(emptyMap(), add, setOf("bulat", "panjang")))
    }

    @Test fun onlyOneHalfPackFitsBelowOneKilogram() {
        val item = VariantItem("bulat", "Bulat", "", "", "", "", true, inStock1Kg = false)
        assertTrue(item.canOrder(PackSize.PACK_500G, 1))
        assertFalse(item.canOrder(PackSize.PACK_500G, 2))
        assertFalse(item.canOrder(PackSize.PACK_1KG, 1))
        assertFalse(item.copy(inStock500g = false).canOrder(PackSize.PACK_500G, 1))
        assertTrue(item.copy(inStock1Kg = true).canOrder(PackSize.PACK_500G, 2))
    }

    @Test
    fun stepCountClampsAtZero() {
        assertEquals(0L, CartCalculator.stepCount(1L, -5L))
        assertEquals(6L, CartCalculator.stepCount(1L, 5L))
        assertEquals(0L, CartCalculator.stepCount(0L, -1L))
    }

    @Test
    fun calculatesMixed500gAnd1KgSubtotalAndWeights() {
        var cart = emptyMap<String, Long>()
        cart = CartCalculator.withQuantity(cart, CartCalculator.packKey("bulat", PackSize.PACK_1KG), 1L)
        cart = CartCalculator.withQuantity(cart, CartCalculator.packKey("bulat", PackSize.PACK_500G), 1L)
        cart = CartCalculator.withQuantity(cart, CartCalculator.packKey("panjang", PackSize.PACK_500G), 1L)

        assertEquals(2_000L, CartCalculator.totalWeightGrams(cart))
        assertEquals(2L, CartCalculator.billableKg(2_000L))
        assertEquals(250_000L, CartCalculator.productSubtotal(cart, 120_000L, 65_000L))
        assertEquals("2 kg", CartCalculator.formatWeightId(2_000L))

        cart = CartCalculator.withQuantity(cart, CartCalculator.packKey("panjang", PackSize.PACK_500G), 0L)
        assertEquals(1_500L, CartCalculator.totalWeightGrams(cart))
        assertEquals(2L, CartCalculator.billableKg(1_500L))
        assertEquals(185_000L, CartCalculator.productSubtotal(cart, 120_000L, 65_000L))
        assertEquals("1,5 kg", CartCalculator.formatWeightId(1_500L))
        assertEquals("1.5 kg", CartCalculator.formatWeightEn(1_500L))
    }

    @Test
    fun validatesKantorPos500gCeilingAndRegionalShippingRules() {
        assertTrue(CartCalculator.isKantorPosEligibleGrams(500L))
        assertTrue(CartCalculator.isKantorPosEligibleGrams(50_000L))
        assertFalse(CartCalculator.isKantorPosEligibleGrams(0L))
        assertFalse(CartCalculator.isKantorPosEligibleGrams(50_500L))

        val qty1500g = mapOf("bulat" to 1L, "bulat-500g" to 1L)
        assertEquals(0L, CartCalculator.shippingFeeGrams(DeliveryOption.PICKUP, 1_500L))
        // 1500 g bills as 2 whole kg for Pos Reguler
        assertEquals(87_300L, CartCalculator.shippingFeeGrams(DeliveryOption.KANTOR_POS, 1_500L, 43_650L))
        assertNull(CartCalculator.shippingFeeGrams(DeliveryOption.KANTOR_POS, 1_500L, null))
        assertNull(CartCalculator.shippingFeeGrams(DeliveryOption.BATAM, 1_500L))
        assertEquals(
            272_300L,
            CartCalculator.grandTotalGrams(
                quantities = qty1500g,
                pricePerKg = 120_000L,
                pricePer500g = 65_000L,
                method = DeliveryOption.KANTOR_POS,
                kantorPosRatePerKg = 43_650L,
            ),
        )

        val qty40kg = mapOf("bulat" to 40L)
        assertEquals(80_000L, CartCalculator.shippingFeeGrams(DeliveryOption.BATAM, 40_000L))
        assertEquals(60_000L, CartCalculator.shippingFeeGrams(DeliveryOption.KARIMUN, 40_000L))
        assertEquals(40_000L, CartCalculator.shippingFeeGrams(DeliveryOption.TANJUNG_BATU, 40_000L))
        assertEquals(
            4_880_000L,
            CartCalculator.grandTotalGrams(qty40kg, 120_000L, 60_000L, DeliveryOption.BATAM),
        )
    }

    @Test
    fun validatesIndonesianWhatsappNumbers() {
        assertNull(CartCalculator.validateWhatsappPhone(""))
        assertNull(CartCalculator.validateWhatsappPhone("081234567890"))
        assertNull(CartCalculator.validateWhatsappPhone("+62 812-6841-5522"))
        assertNotNull(CartCalculator.validateWhatsappPhone("0812"))
        assertNotNull(CartCalculator.validateWhatsappPhone("02112345678"))
    }
}
