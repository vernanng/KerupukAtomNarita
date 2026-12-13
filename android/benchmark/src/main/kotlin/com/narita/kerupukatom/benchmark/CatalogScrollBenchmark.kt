package com.narita.kerupukatom.benchmark

import androidx.benchmark.macro.CompilationMode
import androidx.benchmark.macro.FrameTimingMetric
import androidx.benchmark.macro.StartupMode
import androidx.benchmark.macro.junit4.MacrobenchmarkRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.uiautomator.By
import androidx.test.uiautomator.Direction
import androidx.test.uiautomator.Until
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class CatalogScrollBenchmark {
    @get:Rule
    val benchmarkRule = MacrobenchmarkRule()

    @Test
    fun scrollCatalogAndStepQuantities() = benchmarkRule.measureRepeated(
        packageName = "com.narita.kerupukatom",
        metrics = listOf(FrameTimingMetric()),
        iterations = 5,
        startupMode = StartupMode.WARM,
        compilationMode = CompilationMode.Partial(),
        setupBlock = {
            pressHome()
            startActivityAndWait()
        },
    ) {
        device.wait(Until.hasObject(By.text("Produk Kami")), 5_000)
        val feed = device.findObject(By.scrollable(true))
        if (feed != null) {
            feed.setGestureMargin(device.displayWidth / 5)
            feed.fling(Direction.DOWN)
            device.waitForIdle()
            feed.fling(Direction.UP)
            device.waitForIdle()
        }
        device.findObject(By.desc("Tambah 1 kemasan 1 kg Bulat"))?.click()
        device.waitForIdle()
    }
}
