package com.narita.kerupukatom.ui.previews

import android.content.res.Configuration
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Devices
import androidx.compose.ui.tooling.preview.Preview
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.ui.NaritaAppShell
import com.narita.kerupukatom.ui.state.CartUiState
import com.narita.kerupukatom.ui.state.NavigationUiState
import kotlinx.collections.immutable.toImmutableMap

@Preview(
    name = "Customer Home (Light)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
)
@Composable
fun CustomerHomePreview() {
    NaritaAppShell(
        navState = NavigationUiState(customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap()),
    )
}

@Preview(
    name = "Customer Home (Light with system dark mode)",
    device = Devices.PIXEL_7,
    showSystemUi = true,
    uiMode = Configuration.UI_MODE_NIGHT_YES,
)
@Composable
fun CustomerHomeSystemNightPreview() {
    NaritaAppShell(
        navState = NavigationUiState(customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = mapOf("bulat-500g" to 1L).toImmutableMap()),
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
        navState = NavigationUiState(customerTab = CustomerTab.HOME),
        cartState = CartUiState(packQuantities = mapOf("bulat" to 1L).toImmutableMap()),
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
        navState = NavigationUiState(customerTab = CustomerTab.CART),
        cartState = CartUiState(
            packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap(),
            deliveryMethod = DeliveryOption.KANTOR_POS,
            selectedDestination = PreviewFixtures.postalResults.first(),
            streetAddress = "Jl. Medan Merdeka Selatan No. 12",
            recipientName = "Rina Sari",
            whatsappPhone = "081234567890",
        ),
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
        navState = NavigationUiState(customerTab = CustomerTab.ORDERS),
        cartState = CartUiState(packQuantities = PreviewFixtures.sampleCartQuantities.toImmutableMap()),
    )
}
