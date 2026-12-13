package com.narita.kerupukatom.ui.previews

import android.content.res.Configuration
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Devices
import androidx.compose.ui.tooling.preview.Preview
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.OwnerTab
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.NaritaUiState

@Preview(
    name = "Customer Home (Light)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerHomePreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.CUSTOMER,
            customerTab = CustomerTab.HOME,
            cartQuantities = PreviewFixtures.sampleCartQuantities,
        ),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Customer Home (Dark)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
    uiMode = Configuration.UI_MODE_NIGHT_YES,
)
@Composable
fun CustomerHomeDarkPreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.CUSTOMER,
            customerTab = CustomerTab.HOME,
            cartQuantities = mapOf("bulat" to 1L),
        ),
        darkThemeOverride = true,
    )
}

@Preview(
    name = "Customer Cart (Kantor Pos)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerCartKantorPosPreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.CUSTOMER,
            customerTab = CustomerTab.CART,
            cartQuantities = PreviewFixtures.sampleCartQuantities,
            deliveryMethod = DeliveryOption.KANTOR_POS,
            selectedDestination = PreviewFixtures.postalResults.first(),
            streetAddress = "Jl. Medan Merdeka Selatan No. 12",
            recipientName = "Rina Sari",
            whatsappPhone = "081234567890",
        ),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Customer Orders",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerOrdersPreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.CUSTOMER,
            customerTab = CustomerTab.ORDERS,
            cartQuantities = PreviewFixtures.sampleCartQuantities,
        ),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Owner Console Overview",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun OwnerConsoleOverviewPreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.OWNER,
            ownerTab = OwnerTab.OVERVIEW,
        ),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Owner Online Stock",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun OwnerOnlineStockPreview() {
    NaritaAppShell(
        state = NaritaUiState(
            mode = AppMode.OWNER,
            ownerTab = OwnerTab.STOCK,
            stockDraft = mapOf(
                "bulat" to 30L,
                "warna-warni-bulat" to 4L,
                "panjang" to 14L,
                "warna-warni-panjang" to 5L,
            ),
        ),
        darkThemeOverride = false,
    )
}
