package com.narita.kerupukatom.model

import org.junit.Assert.assertEquals
import org.junit.Test

class RupiahFormatTest {
    @Test
    fun formatsPositiveZeroAndNegativeRupiah() {
        assertEquals("Rp 80.000", formatRupiah(80_000L))
        assertEquals("Rp 240.000", formatRupiah(240_000L))
        assertEquals("Rp 0", formatRupiah(0L))
        assertEquals("-Rp 5.000", formatRupiah(-5_000L))
        assertEquals("Rp 1.250.000", formatRupiah(1_250_000L))
    }
}
