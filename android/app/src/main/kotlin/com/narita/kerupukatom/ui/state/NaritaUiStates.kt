package com.narita.kerupukatom.ui.state

import androidx.compose.runtime.Immutable
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.OwnerTab
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.ShippingQuote
import com.narita.kerupukatom.model.StockEditPayload
import com.narita.kerupukatom.model.StorefrontResponse
import kotlinx.collections.immutable.ImmutableList
import kotlinx.collections.immutable.ImmutableMap
import kotlinx.collections.immutable.PersistentMap
import kotlinx.collections.immutable.persistentListOf
import kotlinx.collections.immutable.persistentMapOf
import kotlinx.collections.immutable.toImmutableList

@Immutable
data class NavigationUiState(
    val mode: AppMode = AppMode.CUSTOMER,
    val customerTab: CustomerTab = CustomerTab.HOME,
    val ownerTab: OwnerTab = OwnerTab.OVERVIEW,
)

@Immutable
data class StorefrontUiState(
    val storefront: StorefrontResponse = PreviewFixtures.storefront,
    val isUsingLiveApi: Boolean = false,
    val servedFromCache: Boolean = false,
    val selectedPackByVariant: ImmutableMap<String, PackSize> = persistentMapOf(),
    val lastSyncLatencyMs: Long? = null,
)

@Immutable
data class CartUiState(
    val packQuantities: ImmutableMap<String, Long> = persistentMapOf(),
    val deliveryMethod: DeliveryOption = DeliveryOption.PICKUP,
    val selectedDestination: PostalDestination? = null,
    val liveShippingQuote: ShippingQuote? = null,
    val postalQuery: String = "",
    val postalResults: ImmutableList<PostalDestination> = PreviewFixtures.postalResults.toImmutableList(),
    val postalSearching: Boolean = false,
    val postalError: String? = null,
    val streetAddress: String = "",
    val recipientName: String = "",
    val whatsappPhone: String = "",
    val checkoutBanner: String? = null,
)

@Immutable
data class OrdersUiState(
    val orders: ImmutableList<CustomerOrderCard> = persistentListOf(),
    val orderFeedback: String? = null,
    val pending: Boolean = false,
)

@Immutable
data class OwnerUiState(
    val baseUrl: String = NaritaApiClient.DEFAULT_BASE_URL,
    val ownerToken: String = "",
    val adminOverview: AdminOverviewResponse = PreviewFixtures.adminOverview,
    val adminFilter: String = "all",
    val ownerFeedback: String? = null,
    val stockDraft: PersistentMap<String, StockEditPayload> = persistentMapOf(),
    val stockSaving: Boolean = false,
    val stockBannerMessage: String? = null,
    val stockBannerIsError: Boolean = false,
) {
    val canSaveStockDraft: Boolean
        get() = stockDraft.isNotEmpty() && stockDraft.keys.all { variant ->
            adminOverview.stock.any { it.key == variant }
        }

    fun withStockStep(variant: String, delta: Long): OwnerUiState {
        val saved = adminOverview.stock.firstOrNull { it.key == variant }?.grams ?: return this
        val edit = stockDraft[variant]
        val previous = edit?.previousGrams ?: saved
        val desired = CartCalculator.stepCount(edit?.desiredGrams ?: previous, delta * 500L)
        val draft = if (desired == previous && desired == saved) stockDraft.remove(variant)
        else stockDraft.put(variant, StockEditPayload(variant, previous, desired))
        return copy(stockDraft = draft, stockBannerMessage = null)
    }

    fun resetStockDraft(): OwnerUiState = copy(
        stockDraft = persistentMapOf(),
        stockBannerMessage = null,
        stockBannerIsError = false,
    )
}
