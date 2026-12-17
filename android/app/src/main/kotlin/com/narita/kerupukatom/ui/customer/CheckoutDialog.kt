package com.narita.kerupukatom.ui.customer

import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.formatRupiah
import com.narita.kerupukatom.ui.NaritaViewModel

@Composable
internal fun CheckoutDialog(vm: NaritaViewModel) {
    val review = vm.review
    val error = vm.checkoutError
    val busy = vm.checkoutBusy
    if (vm.damagedCheckout != null && !busy) {
        AlertDialog(
            onDismissRequest = vm::dismissReview,
            title = { Text("Hapus data pesanan yang rusak di perangkat ini?") },
            text = {
                Text("Periksa pesanan atau hubungi toko dahulu agar tidak memesan dua kali. " +
                    "Menghapus data tidak membatalkan pesanan. Akses ke struk tamu bisa hilang permanen.")
            },
            confirmButton = {
                TextButton(onClick = vm::discardDamagedCheckout) { Text("Sudah saya periksa, hapus data") }
            },
            dismissButton = { TextButton(onClick = vm::dismissReview) { Text("Batal") } },
        )
        return
    }
    if (review == null && error == null && !busy) return
    AlertDialog(
        onDismissRequest = vm::dismissReview,
        title = {
            Text(when {
                busy -> "Mohon tunggu"
                review == null -> "Periksa pesanan"
                vm.retryReservation -> "Konfirmasi tertunda"
                else -> "Tinjau pesanan"
            })
        },
        text = {
            Column(Modifier.verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                if (busy) LinearProgressIndicator(Modifier.fillMaxWidth())
                if (error != null) Text(error, color = MaterialTheme.colorScheme.error)
                if (review != null) {
                    val basket = review.basket
                    val quote = review.quote
                    Text(basket.method, style = MaterialTheme.typography.titleMedium)
                    Text("${basket.recipient_name} · ${basket.whatsapp}")
                    if (review.owner == 0L) Text("Pesanan tamu")
                    if (basket.address.isNotBlank()) Text(listOf(basket.address, basket.city, basket.postal_code)
                        .filter { it.isNotBlank() }.joinToString(", "))
                    HorizontalDivider()
                    basket.items.forEach { line ->
                        val price = quote.items?.firstOrNull { it.line == line }
                        Text(line.summary + (price?.let { " · ${formatRupiah(it.amount)}" } ?: ""))
                    }
                    val grams = basket.items.sumOf { it.quantity * it.pack_grams }
                    Text("Berat pesanan ${CartCalculator.formatWeightId(grams)}")
                    if (basket.delivery_method == "kantor_pos" && grams % 1000L != 0L) {
                        Text("Berat tagih Kantor Pos ${CartCalculator.billableKg(grams)} kg")
                    }
                    Text("Subtotal ${formatRupiah(quote.subtotal)}")
                    Text("Ongkir ${formatRupiah(quote.shipping_fee)}")
                    Text("Total ${formatRupiah(quote.total)}", style = MaterialTheme.typography.titleLarge)
                    Text(if (review.payment == "pay_at_store") "Bayar saat ambil di toko" else "Bayar via DOKU setelah konfirmasi")
                    if (vm.retryReservation) Text("Coba lagi untuk menyelesaikan pesanan ini tanpa membuat pesanan baru.")
                }
            }
        },
        confirmButton = {
            if (!busy && review != null) {
                Button(onClick = vm::confirmCustomerOrder) {
                    Text(if (vm.retryReservation) "Coba lagi" else "Konfirmasi pesanan")
                }
            }
        },
        dismissButton = {
            if (!busy) TextButton(onClick = vm::dismissReview) {
                Text(if (review != null && !vm.retryReservation) "Ubah" else "Tutup")
            }
        },
    )
}
