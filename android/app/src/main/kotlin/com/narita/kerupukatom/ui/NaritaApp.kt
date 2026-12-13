package com.narita.kerupukatom.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.ReceiptLong
import androidx.compose.material.icons.outlined.Dashboard
import androidx.compose.material.icons.outlined.Inventory2
import androidx.compose.material.icons.outlined.ShoppingCart
import androidx.compose.material.icons.outlined.Storefront
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.data.StockSaveResult
import com.narita.kerupukatom.model.AdminOrderTicket
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.AdminStockLine
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.OwnerTab
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.ShippingQuote
import com.narita.kerupukatom.model.StockEditPayload
import com.narita.kerupukatom.model.StorefrontResponse
import com.narita.kerupukatom.ui.admin.OwnerOverviewScreen
import com.narita.kerupukatom.ui.admin.OwnerStockScreen
import com.narita.kerupukatom.ui.customer.CustomerCartScreen
import com.narita.kerupukatom.ui.customer.CustomerHomeScreen
import com.narita.kerupukatom.ui.customer.CustomerOrdersScreen
import com.narita.kerupukatom.ui.theme.NaritaAdminTheme
import com.narita.kerupukatom.ui.theme.NaritaStorefrontTheme
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class NaritaUiState(
    val mode: AppMode = AppMode.CUSTOMER,
    val customerTab: CustomerTab = CustomerTab.HOME,
    val ownerTab: OwnerTab = OwnerTab.OVERVIEW,
    val baseUrl: String = NaritaApiClient.DEFAULT_BASE_URL,
    val isUsingLiveApi: Boolean = false,
    val storefront: StorefrontResponse = PreviewFixtures.storefront,
    val cartQuantities: Map<String, Long> = emptyMap(),
    val deliveryMethod: DeliveryOption = DeliveryOption.PICKUP,
    val selectedDestination: PostalDestination? = null,
    val liveShippingQuote: ShippingQuote? = null,
    val postalQuery: String = "",
    val postalResults: List<PostalDestination> = emptyList(),
    val postalSearching: Boolean = false,
    val postalError: String? = null,
    val streetAddress: String = "",
    val recipientName: String = "",
    val whatsappPhone: String = "",
    val checkoutBanner: String? = null,
    val customerOrders: List<CustomerOrderCard> = PreviewFixtures.sampleOrders,
    val customerOrderFeedback: String? = null,
    val ownerToken: String = "",
    val adminOverview: AdminOverviewResponse = PreviewFixtures.adminOverview,
    val adminFilter: String = "all",
    val ownerFeedback: String? = null,
    val stockDraft: Map<String, Long> = PreviewFixtures.adminStock.associate { it.key to it.kg },
    val stockSaving: Boolean = false,
    val stockBannerMessage: String? = null,
    val stockBannerIsError: Boolean = false,
)

class NaritaViewModel(
    initialClient: NaritaApiClient = NaritaApiClient(),
) : ViewModel() {
    private var apiClient: NaritaApiClient = initialClient
    private val _uiState = MutableStateFlow(NaritaUiState(postalResults = PreviewFixtures.postalResults))
    val uiState: StateFlow<NaritaUiState> = _uiState.asStateFlow()
    private var postalJob: Job? = null
    private var quoteJob: Job? = null
    private var overviewJob: Job? = null
    private var localAdminOrders: List<AdminOrderTicket> = PreviewFixtures.adminOrders

    init {
        refreshStorefront()
    }

    fun refreshStorefront() {
        viewModelScope.launch {
            apiClient.fetchStorefront().onSuccess { live ->
                _uiState.update { state ->
                    state.copy(
                        storefront = live,
                        isUsingLiveApi = true,
                        postalResults = if (state.postalQuery.trim().length < 3) emptyList() else state.postalResults,
                    )
                }
            }
        }
    }

    fun connectOwnerSession(baseUrl: String, ownerToken: String) {
        val cleanUrl = baseUrl.ifBlank { NaritaApiClient.DEFAULT_BASE_URL }
        apiClient = NaritaApiClient(cleanUrl)
        _uiState.update {
            it.copy(
                baseUrl = cleanUrl,
                ownerToken = ownerToken,
                ownerFeedback = null,
            )
        }
        refreshStorefront()
        if (ownerToken.isNotBlank()) {
            refreshAdminOverview(_uiState.value.adminFilter)
        }
    }

    fun setMode(mode: AppMode) {
        _uiState.update { it.copy(mode = mode) }
        if (mode == AppMode.OWNER && _uiState.value.ownerToken.isNotBlank()) {
            refreshAdminOverview(_uiState.value.adminFilter)
        }
    }

    fun selectCustomerTab(tab: CustomerTab) {
        _uiState.update { it.copy(customerTab = tab, checkoutBanner = null, customerOrderFeedback = null) }
    }

    fun selectOwnerTab(tab: OwnerTab) {
        _uiState.update { it.copy(ownerTab = tab, ownerFeedback = null) }
    }

    fun stepCartVariant(variantKey: String, delta: Long) {
        _uiState.update { state ->
            val current = state.cartQuantities[variantKey] ?: 0L
            val inStock = state.storefront.variants.firstOrNull { it.key == variantKey }?.inStock == true
            if (delta > 0L && !inStock) {
                return@update state
            }
            val updated = CartCalculator.withQuantity(
                quantities = state.cartQuantities,
                variantKey = variantKey,
                newKg = CartCalculator.stepKg(current, delta),
            )
            val newDelivery = reconcileDelivery(state.deliveryMethod, CartCalculator.totalWeightKg(updated))
            state.copy(
                cartQuantities = updated,
                deliveryMethod = newDelivery,
                liveShippingQuote = null,
                checkoutBanner = null,
            )
        }
        refreshLiveQuoteIfNeeded()
    }

    fun quickOrderBulat() {
        _uiState.update { state ->
            val bulatAvailable = state.storefront.variants.any { it.key == "bulat" && it.inStock }
            if (!bulatAvailable) {
                return@update state
            }
            val updated = CartCalculator.withQuantity(state.cartQuantities, "bulat", 1L)
            state.copy(
                cartQuantities = updated,
                deliveryMethod = reconcileDelivery(state.deliveryMethod, CartCalculator.totalWeightKg(updated)),
                liveShippingQuote = null,
                customerTab = CustomerTab.CART,
                checkoutBanner = null,
            )
        }
        refreshLiveQuoteIfNeeded()
    }

    fun clearCart() {
        quoteJob?.cancel()
        _uiState.update {
            it.copy(
                cartQuantities = emptyMap(),
                deliveryMethod = DeliveryOption.PICKUP,
                liveShippingQuote = null,
                checkoutBanner = null,
            )
        }
    }

    fun selectDeliveryMethod(option: DeliveryOption) {
        _uiState.update { it.copy(deliveryMethod = option, liveShippingQuote = null, postalError = null, checkoutBanner = null) }
        refreshLiveQuoteIfNeeded()
    }

    fun onPostalQueryChange(query: String) {
        _uiState.update { it.copy(postalQuery = query, postalError = null) }
        postalJob?.cancel()
        val trimmed = query.trim()
        if (trimmed.length < 3) {
            _uiState.update { state ->
                state.copy(
                    postalResults = if (state.isUsingLiveApi) emptyList() else PreviewFixtures.postalResults,
                    postalSearching = false,
                )
            }
            return
        }
        if (trimmed.length > 80) {
            _uiState.update { it.copy(postalError = "Pencarian maksimal 80 karakter.", postalSearching = false) }
            return
        }
        postalJob = viewModelScope.launch {
            delay(250L)
            _uiState.update { it.copy(postalSearching = true) }
            val result = apiClient.searchDestinations(trimmed)
            result.onSuccess { list ->
                _uiState.update { it.copy(postalResults = list, postalSearching = false) }
            }.onFailure { err ->
                if (!_uiState.value.isUsingLiveApi) {
                    val needle = trimmed.lowercase()
                    val filtered = PreviewFixtures.postalResults.filter {
                        it.village.lowercase().contains(needle) ||
                            it.district.lowercase().contains(needle) ||
                            it.city.lowercase().contains(needle) ||
                            it.province.lowercase().contains(needle) ||
                            it.postalCode.contains(needle)
                    }
                    _uiState.update { it.copy(postalResults = filtered, postalSearching = false) }
                } else {
                    _uiState.update {
                        it.copy(
                            postalError = err.message ?: "Gagal mencari daerah.",
                            postalSearching = false,
                        )
                    }
                }
            }
        }
    }

    fun selectPostalDestination(destination: PostalDestination) {
        _uiState.update {
            it.copy(
                selectedDestination = destination,
                liveShippingQuote = null,
                postalError = null,
            )
        }
        refreshLiveQuoteIfNeeded()
    }

    private fun refreshLiveQuoteIfNeeded() {
        quoteJob?.cancel()
        val state = _uiState.value
        if (!state.isUsingLiveApi || state.deliveryMethod != DeliveryOption.KANTOR_POS) return
        val dest = state.selectedDestination ?: return
        if (dest.provinceCode.isBlank()) return
        val weightKg = CartCalculator.totalWeightKg(state.cartQuantities)
        if (!CartCalculator.isKantorPosEligible(weightKg)) return

        quoteJob = viewModelScope.launch {
            apiClient.quoteShipping(dest.provinceCode, weightKg)
                .onSuccess { quote ->
                    _uiState.update { current ->
                        current.copy(liveShippingQuote = quote, postalError = null)
                    }
                }
                .onFailure { err ->
                    _uiState.update { current ->
                        current.copy(postalError = err.message ?: "Ongkos kirim belum tersedia.")
                    }
                }
        }
    }

    fun updateStreetAddress(value: String) {
        _uiState.update { it.copy(streetAddress = value) }
    }

    fun updateRecipientName(value: String) {
        _uiState.update { it.copy(recipientName = value) }
    }

    fun updateWhatsappPhone(value: String) {
        _uiState.update { it.copy(whatsappPhone = value) }
    }

    fun submitCustomerOrder() {
        _uiState.update { state ->
            val weightKg = CartCalculator.totalWeightKg(state.cartQuantities)
            val rate = state.liveShippingQuote?.ratePerKg ?: state.selectedDestination?.ratePerKg
            val total = CartCalculator.grandTotal(
                quantities = state.cartQuantities,
                pricePerKg = state.storefront.pricePerKg,
                method = state.deliveryMethod,
                kantorPosRatePerKg = rate,
            ) ?: return@update state
            val nextId = (state.customerOrders.maxOfOrNull { it.id } ?: 1042L) + 1L
            val itemsSummary = state.storefront.variants.mapNotNull { variant ->
                val kg = state.cartQuantities[variant.key] ?: 0L
                if (kg > 0L) "${variant.name} $kg kg" else null
            }.joinToString(" · ")
            val isPickup = state.deliveryMethod == DeliveryOption.PICKUP
            val newOrder = CustomerOrderCard(
                id = nextId,
                createdLabel = "Baru saja",
                status = if (isPickup) "pickup_unpaid" else "pending",
                statusLabel = if (isPickup) "Bayar saat ambil di toko" else "Menunggu bayar online",
                methodLabel = if (state.deliveryMethod == DeliveryOption.KANTOR_POS && state.selectedDestination != null) {
                    "Kirim via Kantor Pos · ${state.selectedDestination.city} ${state.selectedDestination.postalCode}"
                } else {
                    state.deliveryMethod.title
                },
                itemsSummary = itemsSummary,
                lines = state.cartQuantities,
                totalAmount = total,
                canRecheckPayment = !isPickup,
            )
            val msg = if (isPickup) {
                "Pesanan #$nextId ($weightKg kg) dicatat untuk ambil di toko."
            } else {
                "Pesanan #$nextId ($weightKg kg) siap dibayar via DOKU."
            }
            state.copy(
                customerOrders = listOf(newOrder) + state.customerOrders,
                cartQuantities = emptyMap(),
                deliveryMethod = DeliveryOption.PICKUP,
                liveShippingQuote = null,
                checkoutBanner = msg,
            )
        }
    }

    fun recheckCustomerOrder(orderId: Long) {
        _uiState.update { state ->
            state.copy(
                customerOrderFeedback = "Status pesanan #$orderId masih menunggu konfirmasi pembayaran DOKU.",
            )
        }
    }

    fun repeatCustomerOrder(order: CustomerOrderCard) {
        _uiState.update { state ->
            val inStockKeys = state.storefront.variants.filter { it.inStock }.map { it.key }.toSet()
            val availableLines = order.lines.filterKeys { it in inStockKeys }
            val skippedOutOfStock = availableLines.size < order.lines.size
            val newDelivery = reconcileDelivery(
                current = state.deliveryMethod,
                weightKg = CartCalculator.totalWeightKg(availableLines),
            )
            val banner = when {
                availableLines.isEmpty() -> "Semua varian dari pesanan #${order.id} sedang habis stok."
                skippedOutOfStock -> "Sebagian varian pesanan #${order.id} habis; varian tersedia disalin ke keranjang."
                else -> "Jumlah dari pesanan #${order.id} disalin ke keranjang."
            }
            state.copy(
                cartQuantities = availableLines,
                deliveryMethod = newDelivery,
                liveShippingQuote = null,
                customerTab = CustomerTab.CART,
                checkoutBanner = banner,
                customerOrderFeedback = null,
            )
        }
        refreshLiveQuoteIfNeeded()
    }

    fun selectAdminFilter(filter: String) {
        _uiState.update { it.copy(adminFilter = filter, ownerFeedback = null) }
        if (_uiState.value.ownerToken.isNotBlank() && _uiState.value.isUsingLiveApi) {
            refreshAdminOverview(filter)
        } else {
            _uiState.update { state ->
                state.copy(
                    adminOverview = buildLocalOverview(localAdminOrders, filter, state.adminOverview.stock),
                )
            }
        }
    }

    private fun refreshAdminOverview(filter: String) {
        val tok = _uiState.value.ownerToken
        if (tok.isBlank()) return
        overviewJob?.cancel()
        overviewJob = viewModelScope.launch {
            apiClient.fetchAdminOverview(tok, filter)
                .onSuccess { liveOverview ->
                    _uiState.update { state ->
                        val hasUnsavedEdits = state.adminOverview.stock.any { line ->
                            (state.stockDraft[line.key] ?: line.kg) != line.kg
                        }
                        state.copy(
                            adminOverview = liveOverview,
                            stockDraft = if (hasUnsavedEdits) state.stockDraft else liveOverview.stock.associate { it.key to it.kg },
                        )
                    }
                }
                .onFailure { err ->
                    _uiState.update { state ->
                        state.copy(ownerFeedback = err.message ?: "Could not load admin overview.")
                    }
                }
        }
    }

    fun applyAdminTicketAction(orderId: Long, action: String) {
        localAdminOrders = when (action) {
            "pickup_ready" -> localAdminOrders.map {
                if (it.id == orderId) it.copy(fulfillment = "pickup_ready") else it
            }
            else -> localAdminOrders.filterNot { it.id == orderId }
        }
        val label = when (action) {
            "pickup_ready" -> "Order #$orderId marked Ready for pickup."
            "pickup_paid" -> "Order #$orderId payment & pickup recorded."
            "pickup_collected" -> "Order #$orderId pickup recorded."
            "dispatched" -> "Order #$orderId marked Dispatched."
            "pickup_cancel" -> "Order #$orderId cancelled and stock released."
            else -> "Order #$orderId updated."
        }
        _uiState.update { state ->
            val updatedOverview = if (state.ownerToken.isBlank() || !state.isUsingLiveApi) {
                buildLocalOverview(localAdminOrders, state.adminFilter, state.adminOverview.stock)
            } else {
                val updatedOrders = when (action) {
                    "pickup_ready" -> state.adminOverview.orders.map {
                        if (it.id == orderId) it.copy(fulfillment = "pickup_ready") else it
                    }
                    else -> state.adminOverview.orders.filterNot { it.id == orderId }
                }
                val removed = state.adminOverview.orders.firstOrNull { it.id == orderId }
                val pickupDelta = if (action != "pickup_ready" && removed?.method == "pickup") 1 else 0
                val shippingDelta = if (action != "pickup_ready" && removed != null && removed.method != "pickup") 1 else 0
                state.adminOverview.copy(
                    orders = updatedOrders,
                    filteredTotal = updatedOrders.size,
                    pickupCount = (state.adminOverview.pickupCount - pickupDelta).coerceAtLeast(0),
                    shippingCount = (state.adminOverview.shippingCount - shippingDelta).coerceAtLeast(0),
                    totalActionable = (state.adminOverview.totalActionable - pickupDelta - shippingDelta).coerceAtLeast(0),
                )
            }
            state.copy(
                ownerFeedback = label,
                adminOverview = updatedOverview,
            )
        }
    }

    fun stepAdminStock(variantKey: String, delta: Long) {
        _uiState.update { state ->
            val current = state.stockDraft[variantKey] ?: 0L
            val next = CartCalculator.stepKg(current, delta)
            state.copy(
                stockDraft = state.stockDraft + (variantKey to next),
                stockBannerMessage = null,
            )
        }
    }

    fun resetAdminStockDraft() {
        _uiState.update { state ->
            state.copy(
                stockDraft = state.adminOverview.stock.associate { it.key to it.kg },
                stockBannerMessage = null,
                stockBannerIsError = false,
            )
        }
    }

    fun saveAdminStock() {
        val state = _uiState.value
        val edits = state.adminOverview.stock.mapNotNull { line ->
            val desired = state.stockDraft[line.key] ?: line.kg
            if (desired != line.kg) {
                StockEditPayload(variant = line.key, previousKg = line.kg, desiredKg = desired)
            } else {
                null
            }
        }
        if (edits.isEmpty()) return

        if (state.ownerToken.isBlank() || !state.isUsingLiveApi) {
            val updatedLines = state.adminOverview.stock.map { line ->
                val nextKg = state.stockDraft[line.key] ?: line.kg
                val level = when {
                    nextKg <= 0L -> "sold_out"
                    nextKg <= 5L -> "low"
                    else -> "ok"
                }
                line.copy(kg = nextKg, level = level)
            }
            _uiState.update {
                it.copy(
                    adminOverview = withUpdatedStock(it.adminOverview, updatedLines),
                    stockBannerMessage = "Online stock saved (local preview).",
                    stockBannerIsError = false,
                )
            }
            return
        }

        _uiState.update { it.copy(stockSaving = true, stockBannerMessage = null) }
        viewModelScope.launch {
            when (val res = apiClient.saveOnlineStock(state.ownerToken, edits)) {
                is StockSaveResult.Success -> {
                    _uiState.update { current ->
                        current.copy(
                            stockSaving = false,
                            adminOverview = withUpdatedStock(current.adminOverview, res.stock),
                            stockDraft = res.stock.associate { it.key to it.kg },
                            stockBannerMessage = "Online stock saved.",
                            stockBannerIsError = false,
                        )
                    }
                }
                is StockSaveResult.Conflict -> {
                    _uiState.update { current ->
                        val refreshed = if (res.latestStock.isNotEmpty()) res.latestStock else current.adminOverview.stock
                        current.copy(
                            stockSaving = false,
                            adminOverview = withUpdatedStock(current.adminOverview, refreshed),
                            stockDraft = refreshed.associate { it.key to it.kg },
                            stockBannerMessage = res.message,
                            stockBannerIsError = true,
                        )
                    }
                }
                is StockSaveResult.Unauthorized -> {
                    _uiState.update {
                        it.copy(
                            stockSaving = false,
                            stockBannerMessage = res.message,
                            stockBannerIsError = true,
                        )
                    }
                }
                is StockSaveResult.Error -> {
                    _uiState.update {
                        it.copy(
                            stockSaving = false,
                            stockBannerMessage = res.message,
                            stockBannerIsError = true,
                        )
                    }
                }
            }
        }
    }

    private fun withUpdatedStock(
        overview: AdminOverviewResponse,
        stock: List<AdminStockLine>,
    ): AdminOverviewResponse =
        overview.copy(
            stock = stock,
            totalStockKg = stock.sumOf { it.kg },
            lowStockCount = stock.count { it.kg in 1L..5L },
            soldOutCount = stock.count { it.kg <= 0L },
        )

    private fun buildLocalOverview(
        allOrders: List<AdminOrderTicket>,
        filter: String,
        stock: List<AdminStockLine>,
    ): AdminOverviewResponse {
        val pickupCount = allOrders.count { it.method == "pickup" }
        val shippingCount = allOrders.count { it.method != "pickup" }
        val filtered = when (filter) {
            "pickup" -> allOrders.filter { it.method == "pickup" }
            "shipping" -> allOrders.filter { it.method != "pickup" }
            else -> allOrders
        }
        return AdminOverviewResponse(
            ordersReady = true,
            filter = filter,
            totalActionable = allOrders.size,
            pickupCount = pickupCount,
            shippingCount = shippingCount,
            filteredTotal = filtered.size,
            totalStockKg = stock.sumOf { it.kg },
            lowStockCount = stock.count { it.kg in 1L..5L },
            soldOutCount = stock.count { it.kg <= 0L },
            orders = filtered,
            stock = stock,
        )
    }

    private fun reconcileDelivery(current: DeliveryOption, weightKg: Long): DeliveryOption =
        when (current) {
            DeliveryOption.KANTOR_POS -> if (CartCalculator.isKantorPosEligible(weightKg)) current else DeliveryOption.PICKUP
            DeliveryOption.BATAM,
            DeliveryOption.KARIMUN,
            DeliveryOption.TANJUNG_BATU,
            -> if (CartCalculator.isRegionalBlockEligible(weightKg)) current else DeliveryOption.PICKUP
            DeliveryOption.PICKUP -> current
        }
}

@Composable
fun NaritaApp(
    viewModel: NaritaViewModel = viewModel(),
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    NaritaAppShell(
        state = state,
        onSwitchMode = viewModel::setMode,
        onSelectCustomerTab = viewModel::selectCustomerTab,
        onSelectOwnerTab = viewModel::selectOwnerTab,
        onStepCartVariant = viewModel::stepCartVariant,
        onQuickOrderBulat = viewModel::quickOrderBulat,
        onClearCart = viewModel::clearCart,
        onSelectDelivery = viewModel::selectDeliveryMethod,
        onPostalQueryChange = viewModel::onPostalQueryChange,
        onSelectDestination = viewModel::selectPostalDestination,
        onStreetChange = viewModel::updateStreetAddress,
        onRecipientChange = viewModel::updateRecipientName,
        onPhoneChange = viewModel::updateWhatsappPhone,
        onSubmitOrder = viewModel::submitCustomerOrder,
        onRecheckOrder = viewModel::recheckCustomerOrder,
        onRepeatOrder = viewModel::repeatCustomerOrder,
        onSelectAdminFilter = viewModel::selectAdminFilter,
        onTicketAction = viewModel::applyAdminTicketAction,
        onSaveConnection = viewModel::connectOwnerSession,
        onStepAdminStock = viewModel::stepAdminStock,
        onResetAdminStock = viewModel::resetAdminStockDraft,
        onSaveAdminStock = viewModel::saveAdminStock,
    )
}

@Composable
fun NaritaAppShell(
    state: NaritaUiState,
    onSwitchMode: (AppMode) -> Unit = {},
    onSelectCustomerTab: (CustomerTab) -> Unit = {},
    onSelectOwnerTab: (OwnerTab) -> Unit = {},
    onStepCartVariant: (String, Long) -> Unit = { _, _ -> },
    onQuickOrderBulat: () -> Unit = {},
    onClearCart: () -> Unit = {},
    onSelectDelivery: (DeliveryOption) -> Unit = {},
    onPostalQueryChange: (String) -> Unit = {},
    onSelectDestination: (PostalDestination) -> Unit = {},
    onStreetChange: (String) -> Unit = {},
    onRecipientChange: (String) -> Unit = {},
    onPhoneChange: (String) -> Unit = {},
    onSubmitOrder: () -> Unit = {},
    onRecheckOrder: (Long) -> Unit = {},
    onRepeatOrder: (CustomerOrderCard) -> Unit = {},
    onSelectAdminFilter: (String) -> Unit = {},
    onTicketAction: (Long, String) -> Unit = { _, _ -> },
    onSaveConnection: (String, String) -> Unit = { _, _ -> },
    onStepAdminStock: (String, Long) -> Unit = { _, _ -> },
    onResetAdminStock: () -> Unit = {},
    onSaveAdminStock: () -> Unit = {},
    darkThemeOverride: Boolean? = null,
) {
    when (state.mode) {
        AppMode.CUSTOMER -> {
            NaritaStorefrontTheme(
                darkTheme = darkThemeOverride ?: isSystemInDarkTheme(),
            ) {
                val totalKg = CartCalculator.totalWeightKg(state.cartQuantities)
                Scaffold(
                    containerColor = MaterialTheme.colorScheme.background,
                    bottomBar = {
                        NavigationBar(
                            containerColor = MaterialTheme.colorScheme.surface,
                        ) {
                            NavigationBarItem(
                                selected = state.customerTab == CustomerTab.HOME,
                                onClick = { onSelectCustomerTab(CustomerTab.HOME) },
                                icon = { Icon(Icons.Outlined.Storefront, contentDescription = null) },
                                label = { Text("Beranda") },
                            )
                            NavigationBarItem(
                                selected = state.customerTab == CustomerTab.CART,
                                onClick = { onSelectCustomerTab(CustomerTab.CART) },
                                icon = {
                                    BadgedBox(
                                        badge = {
                                            if (totalKg > 0L) {
                                                Badge { Text("${totalKg}kg") }
                                            }
                                        },
                                    ) {
                                        Icon(Icons.Outlined.ShoppingCart, contentDescription = null)
                                    }
                                },
                                label = { Text("Keranjang") },
                            )
                            NavigationBarItem(
                                selected = state.customerTab == CustomerTab.ORDERS,
                                onClick = { onSelectCustomerTab(CustomerTab.ORDERS) },
                                icon = { Icon(Icons.AutoMirrored.Outlined.ReceiptLong, contentDescription = null) },
                                label = { Text("Pesanan") },
                            )
                        }
                    },
                ) { innerPadding ->
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(innerPadding)
                            .imePadding(),
                    ) {
                        when (state.customerTab) {
                            CustomerTab.HOME -> CustomerHomeScreen(
                                storefront = state.storefront,
                                cartQuantities = state.cartQuantities,
                                isUsingLiveApi = state.isUsingLiveApi,
                                onStepVariant = onStepCartVariant,
                                onQuickOrderBulat = onQuickOrderBulat,
                                onOpenCart = { onSelectCustomerTab(CustomerTab.CART) },
                                onSwitchToOwner = { onSwitchMode(AppMode.OWNER) },
                            )
                            CustomerTab.CART -> CustomerCartScreen(
                                variants = state.storefront.variants,
                                pricePerKg = state.storefront.pricePerKg,
                                cartQuantities = state.cartQuantities,
                                deliveryMethod = state.deliveryMethod,
                                selectedDestination = state.selectedDestination,
                                liveShippingQuote = state.liveShippingQuote,
                                postalQuery = state.postalQuery,
                                postalResults = state.postalResults,
                                postalSearching = state.postalSearching,
                                postalError = state.postalError,
                                streetAddress = state.streetAddress,
                                recipientName = state.recipientName,
                                whatsappPhone = state.whatsappPhone,
                                checkoutBanner = state.checkoutBanner,
                                onlinePaymentReady = state.storefront.onlinePaymentReady,
                                onStepVariant = onStepCartVariant,
                                onClearCart = onClearCart,
                                onBrowseProducts = { onSelectCustomerTab(CustomerTab.HOME) },
                                onSelectDelivery = onSelectDelivery,
                                onPostalQueryChange = onPostalQueryChange,
                                onSelectDestination = onSelectDestination,
                                onStreetChange = onStreetChange,
                                onRecipientChange = onRecipientChange,
                                onPhoneChange = onPhoneChange,
                                onSubmitOrder = onSubmitOrder,
                            )
                            CustomerTab.ORDERS -> CustomerOrdersScreen(
                                orders = state.customerOrders,
                                shopInfo = state.storefront.shop,
                                orderFeedback = state.customerOrderFeedback,
                                onRecheckPayment = onRecheckOrder,
                                onRepeatOrder = onRepeatOrder,
                            )
                        }
                    }
                }
            }
        }
        AppMode.OWNER -> {
            NaritaAdminTheme(
                darkTheme = darkThemeOverride ?: isSystemInDarkTheme(),
            ) {
                Scaffold(
                    containerColor = MaterialTheme.colorScheme.background,
                    bottomBar = {
                        NavigationBar(
                            containerColor = MaterialTheme.colorScheme.surface,
                        ) {
                            NavigationBarItem(
                                selected = state.ownerTab == OwnerTab.OVERVIEW,
                                onClick = { onSelectOwnerTab(OwnerTab.OVERVIEW) },
                                icon = { Icon(Icons.Outlined.Dashboard, contentDescription = null) },
                                label = { Text("Overview") },
                            )
                            NavigationBarItem(
                                selected = state.ownerTab == OwnerTab.STOCK,
                                onClick = { onSelectOwnerTab(OwnerTab.STOCK) },
                                icon = { Icon(Icons.Outlined.Inventory2, contentDescription = null) },
                                label = { Text("Stock") },
                            )
                        }
                    },
                ) { innerPadding ->
                    Box(
                        modifier = Modifier
                            .fillMaxSize()
                            .padding(innerPadding)
                            .imePadding(),
                    ) {
                        when (state.ownerTab) {
                            OwnerTab.OVERVIEW -> OwnerOverviewScreen(
                                overview = state.adminOverview,
                                selectedFilter = state.adminFilter,
                                ownerFeedback = state.ownerFeedback,
                                baseUrl = state.baseUrl,
                                ownerToken = state.ownerToken,
                                onSelectFilter = onSelectAdminFilter,
                                onTicketAction = onTicketAction,
                                onSaveConnection = onSaveConnection,
                                onOpenStockTab = { onSelectOwnerTab(OwnerTab.STOCK) },
                                onSwitchToStorefront = { onSwitchMode(AppMode.CUSTOMER) },
                            )
                            OwnerTab.STOCK -> OwnerStockScreen(
                                baselineStock = state.adminOverview.stock,
                                draftQuantities = state.stockDraft,
                                saving = state.stockSaving,
                                bannerMessage = state.stockBannerMessage,
                                bannerIsError = state.stockBannerIsError,
                                onStepStock = onStepAdminStock,
                                onResetDraft = onResetAdminStock,
                                onSaveStock = onSaveAdminStock,
                            )
                        }
                    }
                }
            }
        }
    }
}
