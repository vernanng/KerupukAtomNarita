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
import com.narita.kerupukatom.ui.state.CartUiState
import com.narita.kerupukatom.ui.state.NavigationUiState
import com.narita.kerupukatom.ui.state.OwnerUiState
import kotlinx.collections.immutable.toImmutableMap

@Preview(
    name = "Customer Home (Light)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerHomePreview() {
    NaritaAppShell(
        navState = NavigationUiState(mode = AppMode.CUSTOMER, customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap()),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Customer Home (Dark Warm Espresso)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
    uiMode = Configuration.UI_MODE_NIGHT_YES,
)
@Composable
fun CustomerHomeDarkPreview() {
    NaritaAppShell(
        navState = NavigationUiState(mode = AppMode.CUSTOMER, customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = mapOf("bulat-500g" to 1L).toImmutableMap()),
        darkThemeOverride = true,
    )
}

@Preview(
    name = "Customer Home (Large Accessibility Font)",
    device = Devices.PIXEL_7,
    fontScale = 1.5f,
    showSystemUi = true,
)
@Composable
fun CustomerHomeLargeFontPreview() {
    NaritaAppShell(
        navState = NavigationUiState(mode = AppMode.CUSTOMER, customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = mapOf("bulat" to 1L).toImmutableMap()),
        darkThemeOverride = false,
    )
}

@Preview(
    name = "Customer Cart (Kantor Pos 500g + 1kg)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerCartKantorPosPreview() {
    NaritaAppShell(
        navState = NavigationUiState(mode = AppMode.CUSTOMER, customerTab = CustomerTab.CART),
        cartState = CartUiState(
            packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap(),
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
        navState = NavigationUiState(mode = AppMode.CUSTOMER, customerTab = CustomerTab.ORDERS),
        cartState = CartUiState(packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap()),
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
        navState = NavigationUiState(mode = AppMode.OWNER, ownerTab = OwnerTab.OVERVIEW),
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
        navState = NavigationUiState(mode = AppMode.OWNER, ownerTab = OwnerTab.STOCK),
        ownerState = OwnerUiState(
            stockDraft = mapOf(
                "bulat" to 30_500L,
                "warna-warni-bulat" to 4_000L,
                "panjang" to 14_000L,
                "warna-warni-panjang" to 5_000L,
            ).toImmutableMap(),
        ),
        darkThemeOverride = false,
    )
}
