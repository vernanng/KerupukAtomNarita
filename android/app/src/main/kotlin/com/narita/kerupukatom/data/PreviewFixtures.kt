package com.narita.kerupukatom.data

import com.narita.kerupukatom.model.AdminOrderTicket
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.AdminStockLine
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.ShopInfo
import com.narita.kerupukatom.model.StorefrontResponse
import com.narita.kerupukatom.model.VariantItem

object PreviewFixtures {
    val shopInfo = ShopInfo(
        name = "Kerupuk Atom Narita",
        street = "Jl. Jend. Sudirman, Moro",
        area = "Kabupaten Karimun, Kepulauan Riau 29663",
        plusCode = "QP35+5VX",
        mapsUrl = "https://maps.app.goo.gl/XA1im9bhXS4HT4hD6?g_st=ic",
    )

    val variants = listOf(
        VariantItem(
            key = "bulat",
            name = "Bulat",
            color = "Keemasan",
            shape = "Bulat",
            description = "Kerupuk Atom Narita varian Bulat dari Pulau Moro. Berbahan ikan tenggiri asli, warna keemasan, berlabel halal, tersedia dalam kemasan 500 g dan 1 kg.",
            imagePath = "/static/varian-bulat.webp?v=4",
            inStock = true,
            inStock500g = true,
            inStock1Kg = true,
        ),
        VariantItem(
            key = "warna-warni-bulat",
            name = "Warna Warni Bulat",
            color = "Krem, merah muda, hijau, kuning",
            shape = "Bulat",
            description = "Kerupuk Atom Narita varian Warna Warni Bulat dari Pulau Moro. Ikan tenggiri asli, berlabel halal, tersedia dalam kemasan 500 g dan 1 kg.",
            imagePath = "/static/varian-warna-warni-bulat.webp?v=4",
            inStock = true,
            inStock500g = true,
            inStock1Kg = false,
        ),
        VariantItem(
            key = "panjang",
            name = "Panjang",
            color = "Putih",
            shape = "Panjang",
            description = "Kerupuk Atom Narita varian Panjang bentuk memanjang warna putih, gurih ikan tenggiri asli.",
            imagePath = "/static/varian-panjang.webp?v=4",
            inStock = true,
            inStock500g = true,
            inStock1Kg = true,
        ),
        VariantItem(
            key = "warna-warni-panjang",
            name = "Warna Warni Panjang",
            color = "Putih, merah muda, hijau, kuning",
            shape = "Panjang",
            description = "Kerupuk Atom Narita varian Warna Warni Panjang dari Pulau Moro, kemasan 500 g dan 1 kg.",
            imagePath = "/static/varian-warna-warni-panjang.webp?v=4",
            inStock = false,
            inStock500g = false,
            inStock1Kg = false,
        ),
    )

    val storefront = StorefrontResponse(
        shop = shopInfo,
        pricePerKg = 120_000L,
        pricePer500g = 60_000L,
        onlinePaymentReady = true,
        kantorPosMinRatePerKg = 19_800L,
        variants = variants,
    )

    val postalResults = listOf(
        PostalDestination(
            village = "Gambir",
            district = "Gambir",
            city = "Jakarta Pusat",
            province = "DKI Jakarta",
            postalCode = "10110",
            provinceCode = "dki_jakarta",
            ratePerKg = 43_650L,
            etaDays = 5,
            selectable = true,
        ),
        PostalDestination(
            village = "Kebon Sirih",
            district = "Menteng",
            city = "Jakarta Pusat",
            province = "DKI Jakarta",
            postalCode = "10340",
            provinceCode = "dki_jakarta",
            ratePerKg = 43_650L,
            etaDays = 5,
            selectable = true,
        ),
        PostalDestination(
            village = "Moro",
            district = "Moro",
            city = "Karimun",
            province = "Kepulauan Riau",
            postalCode = "29663",
            provinceCode = "kepulauan_riau",
            ratePerKg = 19_800L,
            etaDays = 4,
            selectable = true,
        ),
        PostalDestination(
            village = "Kampung Contoh (Perlu Verifikasi)",
            district = "Distrik Sengketa",
            city = "Kabupaten Uji",
            province = "Papua Pegunungan",
            postalCode = "99000",
            provinceCode = "",
            ratePerKg = 0L,
            etaDays = 0,
            selectable = false,
        ),
    )

    val sampleCartQuantities = mapOf(
        "bulat" to 1L,
        "bulat-500g" to 1L,
        "panjang" to 1L,
    )

    val sampleOrders = listOf(
        CustomerOrderCard(
            id = 1042L,
            createdLabel = "Hari ini · 14:20 WIB",
            status = "pending",
            statusLabel = "Menunggu bayar online",
            methodLabel = "Kirim via Kantor Pos · Jakarta Pusat 10110",
            itemsSummary = "Bulat 1 kg · Bulat 1 × 500 g · Panjang 1 kg",
            lines = mapOf("bulat" to 1L, "bulat-500g" to 1L, "panjang" to 1L),
            totalAmount = 430_950L,
            canRecheckPayment = true,
        ),
        CustomerOrderCard(
            id = 1038L,
            createdLabel = "11 Des · 09:45 WIB",
            status = "paid",
            statusLabel = "Siap diambil di toko",
            methodLabel = "Ambil di toko Narita, Moro",
            itemsSummary = "Warna Warni Bulat 2 × 500 g",
            lines = mapOf("warna-warni-bulat-500g" to 2L),
            totalAmount = 120_000L,
            canRecheckPayment = false,
        ),
        CustomerOrderCard(
            id = 1029L,
            createdLabel = "3 Des · 16:05 WIB",
            status = "paid",
            statusLabel = "Selesai · Lunas",
            methodLabel = "Kirim via Kantor Pos · Batam",
            itemsSummary = "Bulat 3 kg · Warna Warni Bulat 1 kg",
            lines = mapOf("bulat" to 3L, "warna-warni-bulat" to 1L),
            totalAmount = 559_200L,
            canRecheckPayment = false,
        ),
    )

    val adminStock = listOf(
        AdminStockLine(key = "bulat", name = "Bulat", kg = 28L, level = "ok"),
        AdminStockLine(key = "warna-warni-bulat", name = "Warna Warni Bulat", kg = 4L, level = "low"),
        AdminStockLine(key = "panjang", name = "Panjang", kg = 14L, level = "ok"),
        AdminStockLine(key = "warna-warni-panjang", name = "Warna Warni Panjang", kg = 0L, level = "sold_out"),
    )

    val adminOrders = listOf(
        AdminOrderTicket(
            id = 1042L,
            total = 430_950L,
            method = "kantor_pos",
            deliveryLabel = "Kantor Pos (Pos Reguler)",
            status = "paid",
            customerLabel = "Account #18 · Rina Sari",
            items = "Bulat 1 kg · Bulat 1 × 500 g · Panjang 1 kg",
            fulfillment = "",
        ),
        AdminOrderTicket(
            id = 1041L,
            total = 120_000L,
            method = "pickup",
            deliveryLabel = "Pickup at the Narita store in Moro",
            status = "pickup_unpaid",
            customerLabel = "Guest · Pak Budi",
            items = "Warna Warni Bulat 2 × 500 g",
            fulfillment = "pickup_ready",
        ),
        AdminOrderTicket(
            id = 1039L,
            total = 360_000L,
            method = "pickup",
            deliveryLabel = "Pickup at the Narita store in Moro",
            status = "paid",
            customerLabel = "Account #12 · Hendra",
            items = "Bulat 1 kg · Panjang 2 kg",
            fulfillment = "pickup_ready",
        ),
    )

    val adminOverview = AdminOverviewResponse(
        ordersReady = true,
        filter = "all",
        totalActionable = 3,
        pickupCount = 2,
        shippingCount = 1,
        filteredTotal = 3,
        totalStockKg = 46L,
        lowStockCount = 1,
        soldOutCount = 1,
        orders = adminOrders,
        stock = adminStock,
    )
}
