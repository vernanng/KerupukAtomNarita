package com.narita.kerupukatom.ui.customer

import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

class PasswordTest {
    @Test fun countsUnicodeCodePointsAndUtf8Bytes() {
        assertNull(passwordIssue("x", 0))
        for (minimum in listOf(8, 15)) {
            assertNotNull(passwordIssue("🙂".repeat(minimum - 1), minimum))
            assertNull(passwordIssue("🙂".repeat(minimum), minimum))
        }
        assertNull(passwordIssue("🙂".repeat(256), 8))
        assertNotNull(passwordIssue("🙂".repeat(256) + "x", 0))
    }
}
