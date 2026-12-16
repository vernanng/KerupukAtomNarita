package com.narita.kerupukatom.benchmark

import androidx.benchmark.macro.junit4.BaselineProfileRule
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.uiautomator.By
import androidx.test.uiautomator.Direction
import androidx.test.uiautomator.Until
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class BaselineProfileGenerator {
    @get:Rule
    val rule = BaselineProfileRule()

    @Test
    fun generateNaritaProfile() {
        rule.collect(
            packageName = "com.narita.kerupukatom",
            includeInStartupProfile = true,
        ) {
            pressHome()
            startActivityAndWait()
            device.wait(Until.hasObject(By.text("Produk Kami")), 5_000)
            device.findObject(By.scrollable(true))?.apply {
                setGestureMargin(device.displayWidth / 5)
                fling(Direction.DOWN)
                device.waitForIdle()
                fling(Direction.UP)
            }
            device.findObject(By.desc("Tambah 1 kemasan 1 kg Bulat"))?.click()
            device.waitForIdle()
            device.findObject(By.text("Keranjang"))?.click()
            device.waitForIdle()
            device.findObject(By.text("Pesanan"))?.click()
            device.waitForIdle()
        }
    }
}
