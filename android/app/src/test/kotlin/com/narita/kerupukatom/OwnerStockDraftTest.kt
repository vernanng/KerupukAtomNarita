package com.narita.kerupukatom.ui.state

import com.narita.kerupukatom.model.StockEditPayload
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class OwnerStockDraftTest {
    @Test
    fun refreshedStockKeepsOnlyEditedRowsOnTheirOriginalBaseline() {
        val initial = OwnerUiState()
        val original = initial.adminOverview.stock.first { it.key == "bulat" }.grams
        val drafted = initial.withStockStep("bulat", 1L)
        val liveStock = initial.adminOverview.stock.map { line ->
            when (line.key) {
                "bulat" -> line.copy(grams = original + 500L)
                "panjang" -> line.copy(grams = 13_500L)
                else -> line
            }
        }
        val refreshed = drafted.copy(adminOverview = initial.adminOverview.copy(stock = liveStock))
        assertEquals(StockEditPayload("bulat", original, original + 500L), refreshed.stockDraft["bulat"])
        assertEquals(
            StockEditPayload("panjang", 13_500L, 14_000L),
            refreshed.withStockStep("panjang", 1L).stockDraft["panjang"],
        )

        val reset = refreshed.resetStockDraft()
        assertTrue(reset.stockDraft.isEmpty())
        assertEquals(liveStock, reset.adminOverview.stock)
        assertEquals(
            StockEditPayload("bulat", original + 500L, original + 1_000L),
            reset.withStockStep("bulat", 1L).stockDraft["bulat"],
        )
    }

    @Test
    fun steppingBackToOriginalKeepsDraftAfterStockChanges() {
        val initial = OwnerUiState()
        val original = initial.adminOverview.stock.first { it.key == "bulat" }.grams
        val drafted = initial.withStockStep("bulat", 1L)
        assertTrue(drafted.withStockStep("bulat", -1L).stockDraft.isEmpty())

        val newStock = initial.adminOverview.stock.map { line ->
            if (line.key == "bulat") line.copy(grams = original - 500L) else line
        }
        val refreshed = drafted.copy(adminOverview = initial.adminOverview.copy(stock = newStock))
        assertEquals(
            StockEditPayload("bulat", original, original),
            refreshed.withStockStep("bulat", -1L).stockDraft["bulat"],
        )
    }

    @Test
    fun cantSaveUntilEveryEditedVariantHasRefreshedStock() {
        val initial = OwnerUiState().withStockStep("bulat", 1L)
        assertTrue(initial.canSaveStockDraft)
        val missingStock = listOf(emptyList(), initial.adminOverview.stock.filterNot { it.key == "bulat" })
        for (stock in missingStock) {
            val unavailable = initial.copy(adminOverview = initial.adminOverview.copy(stock = stock))
            assertFalse(unavailable.canSaveStockDraft)
            assertEquals(initial.stockDraft, unavailable.stockDraft)
            assertTrue(unavailable.copy(adminOverview = initial.adminOverview).canSaveStockDraft)
        }
    }
}
