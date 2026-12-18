package com.narita.kerupukatom.model

object CartCalculator {
    const val KANTOR_POS_MIN_GRAMS = 500L
    const val KANTOR_POS_MAX_GRAMS = 50_000L
    const val KANTOR_POS_MIN_KG = 1L
    const val KANTOR_POS_MAX_KG = 50L
    const val REGIONAL_BLOCK_GRAMS = 20_000L
    const val REGIONAL_BLOCK_KG = 20L
    const val BATAM_FEE_PER_BLOCK = 40_000L
    const val KARIMUN_FEE_PER_BLOCK = 30_000L
    const val TANJUNG_BATU_FEE_PER_BLOCK = 20_000L

    fun stepCount(current: Long, delta: Long): Long = (current + delta).coerceAtLeast(0L)

    fun stepKg(current: Long, delta: Long): Long = stepCount(current, delta)

    fun canonicalSlug(rawSlug: String): String =
        if (rawSlug == "warna-warna-bulat") "warna-warni-bulat" else rawSlug

    fun packKey(variantKey: String, packSize: PackSize): String =
        canonicalSlug(variantKey) + packSize.suffix

    fun splitPackKey(rawKey: String): Pair<String, PackSize> {
        val trimmed = rawKey.trim()
        return if (trimmed.endsWith(PackSize.PACK_500G.suffix)) {
            canonicalSlug(trimmed.removeSuffix(PackSize.PACK_500G.suffix)) to PackSize.PACK_500G
        } else {
            canonicalSlug(trimmed) to PackSize.PACK_1KG
        }
    }

    fun withQuantity(
        quantities: Map<String, Long>,
        packKey: String,
        newCount: Long,
    ): Map<String, Long> {
        val clamped = newCount.coerceAtLeast(0L)
        val mutable = quantities.toMutableMap()
        if (clamped == 0L) {
            mutable.remove(packKey)
        } else {
            mutable[packKey] = clamped
        }
        return mutable.toMap()
    }

    fun repeatOrder(current: Map<String, Long>, add: Map<String, Long>, allowed: Set<String>): Map<String, Long> {
        val result = current.toMutableMap()
        for ((key, quantity) in add) {
            val (slug, size) = splitPackKey(key)
            if (slug !in allowed) continue
            val pack = packKey(slug, size)
            val existing = result[pack] ?: 0L
            require(quantity in 1L..(UInt.MAX_VALUE.toLong() - existing))
            result[pack] = existing + quantity
        }
        return result
    }

    fun totalWeightGrams(quantities: Map<String, Long>): Long {
        var total = 0L
        for ((rawKey, count) in quantities) {
            if (count <= 0L) continue
            val (_, packSize) = splitPackKey(rawKey)
            total += count * packSize.grams
        }
        return total
    }

    fun billableKg(grams: Long): Long {
        if (grams <= 0L) return 0L
        return (grams + 999L) / 1000L
    }

    fun totalWeightKg(quantities: Map<String, Long>): Long =
        billableKg(totalWeightGrams(quantities))

    fun productSubtotal(
        quantities: Map<String, Long>,
        pricePerKg: Long,
        pricePer500g: Long,
    ): Long {
        var total = 0L
        for ((rawKey, count) in quantities) {
            if (count <= 0L) continue
            val (_, packSize) = splitPackKey(rawKey)
            val unitPrice = when (packSize) {
                PackSize.PACK_500G -> pricePer500g
                PackSize.PACK_1KG -> pricePerKg
            }
            total += count * unitPrice
        }
        return total
    }

    fun isKantorPosEligibleGrams(grams: Long): Boolean {
        val billable = billableKg(grams)
        return grams in KANTOR_POS_MIN_GRAMS..KANTOR_POS_MAX_GRAMS &&
            billable in KANTOR_POS_MIN_KG..KANTOR_POS_MAX_KG
    }

    fun isKantorPosEligible(weightKg: Long): Boolean =
        weightKg in KANTOR_POS_MIN_KG..KANTOR_POS_MAX_KG

    fun isRegionalBlockEligibleGrams(grams: Long): Boolean =
        grams > 0L && grams % REGIONAL_BLOCK_GRAMS == 0L

    fun isRegionalBlockEligible(weightKg: Long): Boolean =
        weightKg > 0L && weightKg % REGIONAL_BLOCK_KG == 0L

    fun shippingFeeGrams(
        method: DeliveryOption,
        totalGrams: Long,
        kantorPosRatePerKg: Long? = null,
    ): Long? {
        if (totalGrams <= 0L) return 0L
        return when (method) {
            DeliveryOption.PICKUP -> 0L
            DeliveryOption.KANTOR_POS -> {
                if (!isKantorPosEligibleGrams(totalGrams) || kantorPosRatePerKg == null) {
                    null
                } else {
                    billableKg(totalGrams) * kantorPosRatePerKg
                }
            }
            DeliveryOption.BATAM -> {
                if (isRegionalBlockEligibleGrams(totalGrams)) (totalGrams / REGIONAL_BLOCK_GRAMS) * BATAM_FEE_PER_BLOCK else null
            }
            DeliveryOption.KARIMUN -> {
                if (isRegionalBlockEligibleGrams(totalGrams)) (totalGrams / REGIONAL_BLOCK_GRAMS) * KARIMUN_FEE_PER_BLOCK else null
            }
            DeliveryOption.TANJUNG_BATU -> {
                if (isRegionalBlockEligibleGrams(totalGrams)) (totalGrams / REGIONAL_BLOCK_GRAMS) * TANJUNG_BATU_FEE_PER_BLOCK else null
            }
        }
    }

    fun shippingFee(
        method: DeliveryOption,
        weightKg: Long,
        kantorPosRatePerKg: Long? = null,
    ): Long? = shippingFeeGrams(method, weightKg * 1000L, kantorPosRatePerKg)

    fun grandTotalGrams(
        quantities: Map<String, Long>,
        pricePerKg: Long,
        pricePer500g: Long,
        method: DeliveryOption,
        kantorPosRatePerKg: Long? = null,
    ): Long? {
        val subtotal = productSubtotal(quantities, pricePerKg, pricePer500g)
        val grams = totalWeightGrams(quantities)
        val shipping = shippingFeeGrams(method, grams, kantorPosRatePerKg) ?: return null
        return subtotal + shipping
    }

    fun formatWeightId(grams: Long): String {
        if (grams <= 0L) return "0 kg"
        if (grams < 1000L) return "$grams g"
        val whole = grams / 1000L
        val rem = grams % 1000L
        return when (rem) {
            0L -> "$whole kg"
            500L -> "$whole,5 kg"
            else -> "$whole,${rem.toString().padStart(3, '0')} kg"
        }
    }

    fun formatWeightEn(grams: Long): String {
        if (grams <= 0L) return "0 kg"
        if (grams < 1000L) return "$grams g"
        val whole = grams / 1000L
        val rem = grams % 1000L
        return when (rem) {
            0L -> "$whole kg"
            500L -> "$whole.5 kg"
            else -> "$whole.${rem.toString().padStart(3, '0')} kg"
        }
    }

    fun formatLineQtyId(packSize: PackSize, count: Long): String = when (packSize) {
        PackSize.PACK_500G -> "$count × 500 g"
        PackSize.PACK_1KG -> "$count kg"
    }

    fun validateWhatsappPhone(raw: String): String? {
        val trimmed = raw.trim()
        if (trimmed.isEmpty()) return null
        val digits = trimmed.filter { it.isDigit() }
        if (digits.length < 9 || digits.length > 15) {
            return "Masukkan nomor WhatsApp aktif (9–15 digit, mis. 081234567890)."
        }
        val normalizedOk = digits.startsWith("08") || digits.startsWith("628") || digits.startsWith("8")
        if (!normalizedOk) {
            return "Gunakan awalan 08 atau +628 agar kurir mudah menghubungi."
        }
        return null
    }
}
