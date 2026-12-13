package com.narita.kerupukatom.model

object CartCalculator {
    const val DEFAULT_PRICE_PER_KG = 80_000L
    const val KANTOR_POS_MIN_KG = 1L
    const val KANTOR_POS_MAX_KG = 50L
    const val REGIONAL_BLOCK_KG = 20L
    const val BATAM_FEE_PER_BLOCK = 40_000L
    const val KARIMUN_FEE_PER_BLOCK = 30_000L
    const val TANJUNG_BATU_FEE_PER_BLOCK = 20_000L

    fun stepKg(current: Long, delta: Long): Long = (current + delta).coerceAtLeast(0L)

    fun withQuantity(
        quantities: Map<String, Long>,
        variantKey: String,
        newKg: Long,
    ): Map<String, Long> {
        val clamped = newKg.coerceAtLeast(0L)
        val mutable = quantities.toMutableMap()
        if (clamped == 0L) {
            mutable.remove(variantKey)
        } else {
            mutable[variantKey] = clamped
        }
        return mutable.toMap()
    }

    fun totalWeightKg(quantities: Map<String, Long>): Long =
        quantities.values.filter { it > 0L }.sum()

    fun productSubtotal(
        quantities: Map<String, Long>,
        pricePerKg: Long = DEFAULT_PRICE_PER_KG,
    ): Long = totalWeightKg(quantities) * pricePerKg

    fun isKantorPosEligible(weightKg: Long): Boolean =
        weightKg in KANTOR_POS_MIN_KG..KANTOR_POS_MAX_KG

    fun isRegionalBlockEligible(weightKg: Long): Boolean =
        weightKg > 0L && weightKg % REGIONAL_BLOCK_KG == 0L

    fun shippingFee(
        method: DeliveryOption,
        weightKg: Long,
        kantorPosRatePerKg: Long? = null,
    ): Long? {
        if (weightKg <= 0L) return 0L
        return when (method) {
            DeliveryOption.PICKUP -> 0L
            DeliveryOption.KANTOR_POS -> {
                if (!isKantorPosEligible(weightKg) || kantorPosRatePerKg == null) {
                    null
                } else {
                    weightKg * kantorPosRatePerKg
                }
            }
            DeliveryOption.BATAM -> {
                if (isRegionalBlockEligible(weightKg)) (weightKg / REGIONAL_BLOCK_KG) * BATAM_FEE_PER_BLOCK else null
            }
            DeliveryOption.KARIMUN -> {
                if (isRegionalBlockEligible(weightKg)) (weightKg / REGIONAL_BLOCK_KG) * KARIMUN_FEE_PER_BLOCK else null
            }
            DeliveryOption.TANJUNG_BATU -> {
                if (isRegionalBlockEligible(weightKg)) (weightKg / REGIONAL_BLOCK_KG) * TANJUNG_BATU_FEE_PER_BLOCK else null
            }
        }
    }

    fun grandTotal(
        quantities: Map<String, Long>,
        pricePerKg: Long,
        method: DeliveryOption,
        kantorPosRatePerKg: Long? = null,
    ): Long? {
        val subtotal = productSubtotal(quantities, pricePerKg)
        val weightKg = totalWeightKg(quantities)
        val shipping = shippingFee(method, weightKg, kantorPosRatePerKg) ?: return null
        return subtotal + shipping
    }
}
