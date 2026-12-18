package com.narita.kerupukatom.ui.customer

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import com.narita.kerupukatom.data.CheckoutRecord
import com.narita.kerupukatom.data.CustomerSession
import com.narita.kerupukatom.data.naritaJson
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.encodeToString

@Serializable
internal data class Resolution(
    val id: Long, val message: String, val wait_date: String, val can_refund: Boolean,
)

internal suspend fun CustomerSession.loadResolution(
    owner: Long, record: CheckoutRecord, id: Long, choice: String?, date: String,
): Resolution {
    val order = record.receipts.single { it.id == id && it.status == "late_paid" }
    require((owner == 0L) == (order.order_access_token != null))
    val body = choice?.let { naritaJson.encodeToString(mapOf("choice" to it, "date" to date)) }
    val raw = orderRequest(owner, "orders/$id/resolution", body, order.order_access_token)
    return naritaJson.decodeFromString<Resolution>(raw).also { require(it.id == id) }
}

@Composable
internal fun ResolutionPanel(id: Long, request: suspend (String?, String) -> Resolution) {
    val scope = rememberCoroutineScope()
    var progress by remember { mutableStateOf<Resolution?>(null) }
    var pending by remember { mutableStateOf<String?>(null) }
    var busy by remember { mutableStateOf(false) }
    var failed by remember { mutableStateOf(false) }

    fun update(choice: String? = null) {
        if (busy) return
        val date = if (choice == "wait") checkNotNull(progress).wait_date else ""
        pending = null
        busy = true
        failed = false
        progress = null
        scope.launch {
            try {
                progress = request(choice, date)
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                failed = true
            } finally {
                busy = false
            }
        }
    }

    if (failed) Text("Status belum dapat dipastikan. Periksa kembali sebelum memilih.")
    OutlinedButton(onClick = { update() }, enabled = !busy) {
        Text(if (busy) "Memuat…" else if (progress == null) "Pilihan penyelesaian" else "Perbarui penyelesaian")
    }
    progress?.let { result ->
        Text(result.message)
        if (result.wait_date.isNotEmpty()) {
            Button(onClick = { pending = "wait" }) { Text("Tunggu hingga ${result.wait_date} (WIB)") }
        }
        if (result.can_refund) {
            OutlinedButton(onClick = { pending = "refund" }) { Text("Minta pengembalian dana penuh") }
        }
        pending?.let { choice ->
            val action = if (choice == "wait") "Tunggu hingga ${result.wait_date} (WIB)" else "Minta pengembalian dana penuh"
            AlertDialog(
                onDismissRequest = { pending = null },
                title = { Text("$action untuk pesanan #$id?") },
                text = { Text("Pilihan yang dikirim tidak dapat diubah di aplikasi.") },
                confirmButton = { TextButton(onClick = { update(choice) }) { Text("Konfirmasi") } },
                dismissButton = { TextButton(onClick = { pending = null }) { Text("Batal") } },
            )
        }
    }
}
