package com.narita.kerupukatom.model

import kotlin.math.abs

fun formatRupiah(amount: Long): String {
    val raw = abs(amount).toString()
    val formatted = buildString(raw.length + raw.length / 3 + 4) {
        if (amount < 0) append('-')
        append("Rp ")
        for (i in raw.indices) {
            if (i > 0 && (raw.length - i) % 3 == 0) {
                append('.')
            }
            append(raw[i])
        }
    }
    return formatted
}

fun formatCompactRupiah(amount: Long): String {
    val absVal = abs(amount)
    val prefix = if (amount < 0) "-Rp " else "Rp "
    return if (absVal >= 1_000L && absVal % 1_000L == 0L && absVal < 1_000_000L) {
        "$prefix${absVal / 1_000L} rb"
    } else {
        formatRupiah(amount)
    }
}
