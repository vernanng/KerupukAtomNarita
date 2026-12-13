package com.narita.kerupukatom.model

import kotlin.math.abs

fun formatRupiah(amount: Long): String {
    val raw = abs(amount).toString()
    val formatted = buildString {
        for (i in raw.indices) {
            if (i > 0 && (raw.length - i) % 3 == 0) {
                append('.')
            }
            append(raw[i])
        }
    }
    return if (amount < 0) "-Rp $formatted" else "Rp $formatted"
}
