package com.narita.kerupukatom.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CartCalculatorTest {
    @Test
    fun stepKgClampsAtZero() {
        assertEquals(0L, CartCalculator.stepKg(1L, -5L))
        assertEquals(6L, CartCalculator.stepKg(1L, 5L))
        assertEquals(0L, CartCalculator.stepKg(0L, -1L))
    }

    @Test
    fun calculatesSubtotalAndWithQuantity() {
        var cart = emptyMap<String, Long>()
        cart = CartCalculator.withQuantity(cart, "bulat", 2L)
        cart = CartCalculator.withQuantity(cart, "panjang", 1L)
        assertEquals(3L, CartCalculator.totalWeightKg(cart))
        assertEquals(240_000L, CartCalculator.productSubtotal(cart))

        cart = CartCalculator.withQuantity(cart, "panjang", 0L)
        assertEquals(2L, CartCalculator.totalWeightKg(cart))
        assertEquals(160_000L, CartCalculator.productSubtotal(cart))
    }

    @Test
    fun validatesKantorPosAndRegionalShippingRules() {
        assertTrue(CartCalculator.isKantorPosEligible(1L))
        assertTrue(CartCalculator.isKantorPosEligible(50L))
        assertFalse(CartCalculator.isKantorPosEligible(0L))
        assertFalse(CartCalculator.isKantorPosEligible(51L))

        val qty2kg = mapOf("bulat" to 2L)
        assertEquals(0L, CartCalculator.shippingFee(DeliveryOption.PICKUP, 2L))
        assertEquals(87_300L, CartCalculator.shippingFee(DeliveryOption.KANTOR_POS, 2L, 43_650L))
        assertNull(CartCalculator.shippingFee(DeliveryOption.KANTOR_POS, 2L, null))
        assertNull(CartCalculator.shippingFee(DeliveryOption.BATAM, 2L))
        assertEquals(247_300L, CartCalculator.grandTotal(qty2kg, 80_000L, DeliveryOption.KANTOR_POS, 43_650L))

        val qty40kg = mapOf("bulat" to 40L)
        assertEquals(80_000L, CartCalculator.shippingFee(DeliveryOption.BATAM, 40L))
        assertEquals(60_000L, CartCalculator.shippingFee(DeliveryOption.KARIMUN, 40L))
        assertEquals(40_000L, CartCalculator.shippingFee(DeliveryOption.TANJUNG_BATU, 40L))
        assertEquals(3_280_000L, CartCalculator.grandTotal(qty40kg, 80_000L, DeliveryOption.BATAM))
    }
}
