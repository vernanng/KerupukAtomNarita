package com.narita.kerupukatom.ui

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.snapshotFlow
import kotlinx.coroutines.flow.first
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalUriHandler
import com.narita.kerupukatom.data.Checkout
import com.narita.kerupukatom.data.CheckoutRecord
import com.narita.kerupukatom.data.basket
import com.narita.kerupukatom.data.Review
import com.narita.kerupukatom.ui.customer.CheckoutDialog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.collectLatest
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.narita.kerupukatom.R
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.NaritaPreferencesStore
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.data.StockSaveResult
import com.narita.kerupukatom.data.TokenCipher
import com.narita.kerupukatom.model.AdminOrderTicket
import com.narita.kerupukatom.model.AdminOverviewResponse
import com.narita.kerupukatom.model.AdminStockLine
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.OwnerTab
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.ui.admin.OwnerOverviewScreen
import com.narita.kerupukatom.ui.admin.OwnerStockScreen
import com.narita.kerupukatom.ui.customer.CustomerCartScreen
import com.narita.kerupukatom.ui.customer.CustomerHomeScreen
import com.narita.kerupukatom.ui.customer.CustomerOrdersScreen
import com.narita.kerupukatom.ui.state.CartUiState
import com.narita.kerupukatom.ui.state.NavigationUiState
import com.narita.kerupukatom.ui.state.OrdersUiState
import com.narita.kerupukatom.ui.state.OwnerUiState
import com.narita.kerupukatom.ui.state.StorefrontUiState
import com.narita.kerupukatom.ui.theme.NaritaAdminTheme
import com.narita.kerupukatom.ui.theme.NaritaStorefrontTheme
import kotlinx.collections.immutable.persistentMapOf
import kotlinx.collections.immutable.toImmutableList
import kotlinx.collections.immutable.toImmutableMap
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import com.narita.kerupukatom.data.CustomerSession
import com.narita.kerupukatom.ui.customer.CustomerAccountScreen

class NaritaViewModel(
    private val preferencesStore: NaritaPreferencesStore? = null,
    private val tokenCipher: TokenCipher? = null,
    private val httpClient: OkHttpClient = NaritaApiClient.defaultOkHttpClient(),
    initialClient: NaritaApiClient? = null,
) : ViewModel() {
    internal val customerSession = preferencesStore?.let { CustomerSession(viewModelScope, it, httpClient) }
    private var apiClient: NaritaApiClient = initialClient ?: NaritaApiClient(httpClient = httpClient)

    private val _navState = MutableStateFlow(NavigationUiState())
    val navState: StateFlow<NavigationUiState> = _navState.asStateFlow()

    private val _storefrontState = MutableStateFlow(StorefrontUiState())
    val storefrontState: StateFlow<StorefrontUiState> = _storefrontState.asStateFlow()

    private val _cartState = MutableStateFlow(CartUiState())
    val cartState: StateFlow<CartUiState> = _cartState.asStateFlow()

    private val _ordersState = MutableStateFlow(OrdersUiState())
    val ordersState: StateFlow<OrdersUiState> = _ordersState.asStateFlow()

    private val _ownerState = MutableStateFlow(OwnerUiState())
    val ownerState: StateFlow<OwnerUiState> = _ownerState.asStateFlow()

    private val checkout = customerSession?.let { Checkout(it, checkNotNull(preferencesStore)) }
    internal var review by mutableStateOf<Review?>(null)
        private set
    internal var checkoutBusy by mutableStateOf(false)
        private set
    internal var checkoutError by mutableStateOf<String?>(null)
        private set
    internal var retryReservation by mutableStateOf(false)
        private set

    private var postalJob: Job? = null
    private var quoteJob: Job? = null
    private var overviewJob: Job? = null
    private var draftSaveJob: Job? = null
    private var localAdminOrders: List<AdminOrderTicket> = PreviewFixtures.adminOrders

    init {
        if (preferencesStore != null) {
            viewModelScope.launch {
                val snap = preferencesStore.readInitialSnapshot()
                val decryptedToken = snap.encryptedOwnerToken?.let { tokenCipher?.decrypt(it) }.orEmpty()
                if (snap.baseUrl != _ownerState.value.baseUrl) {
                    apiClient = NaritaApiClient(snap.baseUrl, httpClient)
                }
                if (snap.cachedStorefront != null) {
                    _storefrontState.update {
                        it.copy(
                            storefront = snap.cachedStorefront,
                            servedFromCache = true,
                        )
                    }
                }
                _cartState.update {
                    val reconciledDelivery = reconcileDelivery(
                        snap.deliveryMethod,
                        CartCalculator.totalWeightGrams(snap.cartQuantities),
                    )
                    it.copy(
                        packQuantities = snap.cartQuantities.toImmutableMap(),
                        deliveryMethod = reconciledDelivery,
                        selectedDestination = snap.destination,
                        streetAddress = snap.streetAddress,
                        recipientName = snap.recipientName,
                        whatsappPhone = snap.whatsappPhone,
                    )
                }
                _ownerState.update {
                    it.copy(
                        baseUrl = snap.baseUrl,
                        ownerToken = decryptedToken,
                    )
                }
                refreshStorefront()
                observeReceipts()
            }
        } else {
            refreshStorefront()
        }
    }

    fun refreshStorefront(forceNetwork: Boolean = false) {
        viewModelScope.launch {
            apiClient.fetchStorefrontWithMetrics(forceNetwork).onSuccess { fetched ->
                _storefrontState.update { state ->
                    state.copy(
                        storefront = fetched.storefront,
                        isUsingLiveApi = true,
                        servedFromCache = fetched.fromCache,
                        lastSyncLatencyMs = fetched.durationMs,
                    )
                }
                _cartState.update { state ->
                    state.copy(
                        postalResults = if (state.postalQuery.trim().length < 3) {
                            emptyList<PostalDestination>().toImmutableList()
                        } else {
                            state.postalResults
                        },
                    )
                }
                preferencesStore?.saveCachedStorefront(fetched.storefront)
            }
        }
    }

    fun connectOwnerSession(baseUrl: String, ownerToken: String) {
        val cleanUrl = baseUrl.ifBlank { NaritaApiClient.DEFAULT_BASE_URL }
        val cleanToken = ownerToken.trim()
        apiClient = NaritaApiClient(cleanUrl, httpClient)
        _ownerState.update {
            it.copy(
                baseUrl = cleanUrl,
                ownerToken = cleanToken,
                ownerFeedback = null,
            )
        }
        viewModelScope.launch {
            val encrypted = if (cleanToken.isNotBlank()) tokenCipher?.encrypt(cleanToken) else null
            preferencesStore?.saveConnection(cleanUrl, encrypted)
        }
        refreshStorefront()
        if (cleanToken.isNotBlank()) {
            refreshAdminOverview(_ownerState.value.adminFilter)
        }
    }

    fun setMode(mode: AppMode) {
        _navState.update { it.copy(mode = mode) }
        if (mode == AppMode.OWNER && _ownerState.value.ownerToken.isNotBlank()) {
            refreshAdminOverview(_ownerState.value.adminFilter)
        }
    }

    fun selectCustomerTab(tab: CustomerTab) {
        _navState.update { it.copy(customerTab = tab) }
        _cartState.update { it.copy(checkoutBanner = null) }
        _ordersState.update { it.copy(orderFeedback = null) }
    }

    fun selectOwnerTab(tab: OwnerTab) {
        _navState.update { it.copy(ownerTab = tab) }
        _ownerState.update { it.copy(ownerFeedback = null) }
    }

    fun stepPackVariant(variantKey: String, packSize: PackSize, delta: Long) {
        val canonicalKey = CartCalculator.canonicalSlug(variantKey)
        val packKey = CartCalculator.packKey(canonicalKey, packSize)
        val variant = _storefrontState.value.storefront.variants.firstOrNull { it.key == canonicalKey }
        val inStock = variant?.isPackInStock(packSize) == true
        if (delta > 0L && !inStock) return

        _cartState.update { state ->
            val current = state.packQuantities[packKey] ?: 0L
            val updated = CartCalculator.withQuantity(
                quantities = state.packQuantities,
                packKey = packKey,
                newCount = CartCalculator.stepCount(current, delta),
            )
            val newDelivery = reconcileDelivery(state.deliveryMethod, CartCalculator.totalWeightGrams(updated))
            state.copy(
                packQuantities = updated.toImmutableMap(),
                deliveryMethod = newDelivery,
                liveShippingQuote = null,
                checkoutBanner = null,
            )
        }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    fun quickOrderBulat() {
        val bulat = _storefrontState.value.storefront.variants.firstOrNull { it.key == "bulat" } ?: return
        val packSize = when {
            bulat.inStock1Kg -> PackSize.PACK_1KG
            bulat.inStock500g -> PackSize.PACK_500G
            else -> return
        }
        val packKey = CartCalculator.packKey("bulat", packSize)
        _cartState.update { state ->
            val updated = CartCalculator.withQuantity(state.packQuantities, packKey, 1L)
            state.copy(
                packQuantities = updated.toImmutableMap(),
                deliveryMethod = reconcileDelivery(state.deliveryMethod, CartCalculator.totalWeightGrams(updated)),
                liveShippingQuote = null,
                checkoutBanner = null,
            )
        }
        _navState.update { it.copy(customerTab = CustomerTab.CART) }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    fun clearCart() {
        quoteJob?.cancel()
        _cartState.update {
            it.copy(
                packQuantities = emptyMap<String, Long>().toImmutableMap(),
                deliveryMethod = DeliveryOption.PICKUP,
                liveShippingQuote = null,
                checkoutBanner = null,
            )
        }
        persistCart()
    }

    fun selectDeliveryMethod(option: DeliveryOption) {
        _cartState.update {
            it.copy(
                deliveryMethod = option,
                liveShippingQuote = null,
                postalError = null,
                checkoutBanner = null,
            )
        }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    fun onPostalQueryChange(query: String) {
        _cartState.update { it.copy(postalQuery = query, postalError = null) }
        postalJob?.cancel()
        val trimmed = query.trim()
        if (trimmed.length < 3) {
            val isLive = _storefrontState.value.isUsingLiveApi
            _cartState.update { state ->
                state.copy(
                    postalResults = if (isLive) emptyList<PostalDestination>().toImmutableList()
                    else PreviewFixtures.postalResults.toImmutableList(),
                    postalSearching = false,
                )
            }
            return
        }
        if (trimmed.length > 80) {
            _cartState.update { it.copy(postalError = "Pencarian maksimal 80 karakter.", postalSearching = false) }
            return
        }
        postalJob = viewModelScope.launch {
            delay(200L)
            _cartState.update { it.copy(postalSearching = true) }
            val result = apiClient.searchDestinations(trimmed)
            result.onSuccess { list ->
                _cartState.update { it.copy(postalResults = list.toImmutableList(), postalSearching = false) }
            }.onFailure { err ->
                if (!_storefrontState.value.isUsingLiveApi) {
                    val needle = trimmed.lowercase()
                    val filtered = PreviewFixtures.postalResults.filter {
                        it.village.lowercase().contains(needle) ||
                            it.district.lowercase().contains(needle) ||
                            it.city.lowercase().contains(needle) ||
                            it.province.lowercase().contains(needle) ||
                            it.postalCode.contains(needle)
                    }
                    _cartState.update { it.copy(postalResults = filtered.toImmutableList(), postalSearching = false) }
                } else {
                    _cartState.update {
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
        _cartState.update {
            it.copy(
                selectedDestination = destination,
                liveShippingQuote = null,
                postalError = null,
            )
        }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    private fun refreshLiveQuoteIfNeeded() {
        quoteJob?.cancel()
        val isLive = _storefrontState.value.isUsingLiveApi
        val state = _cartState.value
        if (!isLive || state.deliveryMethod != DeliveryOption.KANTOR_POS) return
        val dest = state.selectedDestination ?: return
        if (dest.provinceCode.isBlank()) return
        val totalGrams = CartCalculator.totalWeightGrams(state.packQuantities)
        if (!CartCalculator.isKantorPosEligibleGrams(totalGrams)) return

        quoteJob = viewModelScope.launch {
            apiClient.quoteShippingGrams(dest.provinceCode, totalGrams)
                .onSuccess { quote ->
                    _cartState.update { current ->
                        current.copy(liveShippingQuote = quote, postalError = null)
                    }
                }
                .onFailure { err ->
                    _cartState.update { current ->
                        current.copy(postalError = err.message ?: "Ongkos kirim belum tersedia.")
                    }
                }
        }
    }

    fun updateStreetAddress(value: String) {
        _cartState.update { it.copy(streetAddress = value) }
        persistContactDraft()
    }

    fun updateRecipientName(value: String) {
        _cartState.update { it.copy(recipientName = value) }
        persistContactDraft()
    }

    fun updateWhatsappPhone(value: String) {
        _cartState.update { it.copy(whatsappPhone = value) }
        persistContactDraft()
    }

    private suspend fun observeReceipts() {
        val session = customerSession ?: return
        session.state.collectLatest { account ->
            _ordersState.value = OrdersUiState()
            review = null
            retryReservation = false
            if (account.busy || account.retryRestore) return@collectLatest
            try {
                val owner = session.buyer()
                val record = checkout!!.load(owner)
                showReceipts(owner, record)
                review = record.pending
                retryReservation = record.pending != null
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                _ordersState.value = OrdersUiState(orderFeedback = "Pesanan tersimpan tidak dapat dibuka.")
            }
        }
    }

    private fun showReceipts(owner: Long, record: CheckoutRecord, message: String? = null) {
        val account = customerSession?.state?.value ?: return
        if (account.busy || account.retryRestore || (account.profile?.id ?: 0L) != owner) return
        _ordersState.value = OrdersUiState(record.receipts.map { it.card() }.toImmutableList(), message, record.pending != null)
    }

    fun dismissReview() {
        if (checkoutBusy) return
        review = null
        checkoutError = null
    }

    fun refreshHistory(feedback: String? = null) = orderAction { owner, record ->
        if (owner == 0L) return@orderAction
        try {
            val updated = history(owner, record)
            showReceipts(owner, updated, feedback)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            if (customerSession?.state?.value?.profile?.id == owner) {
                _ordersState.update { it.copy(orderFeedback = "Pesanan belum diperbarui. Coba lagi.") }
            }
        }
    }

    private fun orderAction(action: suspend Checkout.(Long, CheckoutRecord) -> Unit) {
        if (checkoutBusy || checkout == null || customerSession == null) return
        val account = customerSession.state.value
        if (account.busy || account.retryRestore) {
            checkoutError = "Periksa koneksi dan sesi Anda di Akun."
            return
        }
        checkoutBusy = true
        checkoutError = null
        viewModelScope.launch {
            try {
                val owner = customerSession.buyer()
                checkout.action(owner, checkout.load(owner))
            } catch (e: CancellationException) {
                throw e
            } catch (e: CustomerSession.Rejected) {
                if (e.status in listOf(400, 401, 404, 409)) {
                    if (review != null) _ordersState.update { it.copy(pending = false) }
                    review = null
                    retryReservation = false
                    refreshStorefront(forceNetwork = true)
                }
                checkoutError = e.message
            } catch (_: Exception) {
                checkoutError = if (retryReservation && review != null)
                    "Konfirmasi belum diterima. Coba lagi untuk memeriksa pesanan yang sama."
                else "Permintaan belum berhasil. Periksa koneksi dan coba lagi."
            } finally {
                checkoutBusy = false
            }
        }
    }

    fun submitCustomerOrder() = orderAction { owner, record ->
        if (record.pending == null && ownerState.value.baseUrl.trimEnd('/') != NaritaApiClient.DEFAULT_BASE_URL) {
            checkoutError = "Gunakan server toko bawaan untuk melanjutkan pesanan."
            return@orderAction
        }
        retryReservation = record.pending != null
        review = record.pending ?: quote(owner, cartState.value.basket())
    }

    fun confirmCustomerOrder() = orderAction { owner, record ->
        val selected = review ?: return@orderAction
        check(selected.owner == owner)
        val cart = cartState.value
        val clear = selected.basket == cart.basket()
        if (record.pending == null && !clear) {
            review = null
            checkoutError = "Keranjang berubah. Tinjau kembali pesanan."
            return@orderAction
        }
        check(record.pending == null || record.pending.quote.quote_key == selected.quote.quote_key)
        retryReservation = true
        _ordersState.update { it.copy(pending = true) }
        val result = reserve(selected, record, clear)
        retryReservation = false
        review = null
        if (clear) {
            quoteJob?.cancel()
            _cartState.update { it.copy(packQuantities = emptyMap<String, Long>().toImmutableMap(),
                deliveryMethod = DeliveryOption.PICKUP, selectedDestination = null, liveShippingQuote = null, checkoutBanner = null) }
        }
        val message = "Pesanan #${result.receipts.first().id} tercatat."
        showReceipts(owner, result, if (clear) message else "$message Keranjang yang berubah tetap disimpan.")
        _navState.update { it.copy(customerTab = CustomerTab.ORDERS) }
        refreshStorefront(forceNetwork = true)
    }

    fun recheckCustomerOrder(orderId: Long) = orderAction { owner, record ->
        val order = record.receipts.single { it.id == orderId }
        showReceipts(owner, refresh(owner, record, order), "Status pesanan #$orderId diperbarui.")
    }

    fun payOrder(orderId: Long, open: (String) -> Unit) = orderAction { owner, record ->
        open(payment(owner, record.receipts.single { it.id == orderId && it.can_pay }))
    }

    fun repeatCustomerOrder(order: CustomerOrderCard) {
        val variantsBySlug = _storefrontState.value.storefront.variants.associateBy { it.key }
        val availableLines = order.lines.filter { (rawKey, qty) ->
            if (qty <= 0L) return@filter false
            val (slug, packSize) = CartCalculator.splitPackKey(rawKey)
            variantsBySlug[slug]?.isPackInStock(packSize) == true
        }
        val skippedOutOfStock = availableLines.size < order.lines.size
        val newDelivery = reconcileDelivery(
            current = _cartState.value.deliveryMethod,
            totalGrams = CartCalculator.totalWeightGrams(availableLines),
        )
        val banner = when {
            availableLines.isEmpty() -> "Semua varian dari pesanan #${order.id} sedang habis stok."
            skippedOutOfStock -> "Sebagian varian pesanan #${order.id} habis; varian tersedia disalin ke keranjang."
            else -> "Jumlah dari pesanan #${order.id} disalin ke keranjang."
        }
        _cartState.update {
            it.copy(
                packQuantities = availableLines.toImmutableMap(),
                deliveryMethod = newDelivery,
                liveShippingQuote = null,
                checkoutBanner = banner,
            )
        }
        _ordersState.update { it.copy(orderFeedback = null) }
        _navState.update { it.copy(customerTab = CustomerTab.CART) }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    fun selectAdminFilter(filter: String) {
        _ownerState.update { it.copy(adminFilter = filter, ownerFeedback = null) }
        if (_ownerState.value.ownerToken.isNotBlank() && _storefrontState.value.isUsingLiveApi) {
            refreshAdminOverview(filter)
        } else {
            _ownerState.update { state ->
                state.copy(
                    adminOverview = buildLocalOverview(localAdminOrders, filter, state.adminOverview.stock),
                )
            }
        }
    }

    private fun refreshAdminOverview(filter: String) {
        val tok = _ownerState.value.ownerToken
        if (tok.isBlank()) return
        overviewJob?.cancel()
        overviewJob = viewModelScope.launch {
            apiClient.fetchAdminOverview(tok, filter)
                .onSuccess { liveOverview ->
                    _ownerState.update { it.copy(adminOverview = liveOverview) }
                }
                .onFailure { err ->
                    _ownerState.update { state ->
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
        _ownerState.update { state ->
            val updatedOverview = if (state.ownerToken.isBlank() || !_storefrontState.value.isUsingLiveApi) {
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
        _ownerState.update { it.withStockStep(variantKey, delta) }
    }

    fun resetAdminStockDraft() {
        _ownerState.update { it.resetStockDraft() }
    }

    fun saveAdminStock() {
        val state = _ownerState.value
        if (!state.canSaveStockDraft) return
        val edits = state.stockDraft.values.toList()

        if (state.ownerToken.isBlank() || !_storefrontState.value.isUsingLiveApi) {
            val updatedLines = state.adminOverview.stock.map { line ->
                val nextGrams = state.stockDraft[line.key]?.desiredGrams ?: line.grams
                val level = when {
                    nextGrams <= 0L -> "sold_out"
                    nextGrams <= 5000L -> "low"
                    else -> "ok"
                }
                line.copy(kg = nextGrams / 1000L, grams = nextGrams, level = level)
            }
            _ownerState.update {
                it.copy(
                    adminOverview = withUpdatedStock(it.adminOverview, updatedLines),
                    stockDraft = persistentMapOf(),
                    stockBannerMessage = "Online stock saved (local preview).",
                    stockBannerIsError = false,
                )
            }
            return
        }

        _ownerState.update { it.copy(stockSaving = true, stockBannerMessage = null) }
        viewModelScope.launch {
            when (val res = apiClient.saveOnlineStock(state.ownerToken, edits)) {
                is StockSaveResult.Success -> {
                    _ownerState.update { current ->
                        current.copy(
                            stockSaving = false,
                            adminOverview = withUpdatedStock(current.adminOverview, res.stock),
                            stockDraft = persistentMapOf(),
                            stockBannerMessage = "Online stock saved.",
                            stockBannerIsError = false,
                        )
                    }
                }
                is StockSaveResult.Conflict -> {
                    _ownerState.update { current ->
                        val refreshed = if (res.latestStock.isNotEmpty()) res.latestStock else current.adminOverview.stock
                        current.copy(
                            stockSaving = false,
                            adminOverview = withUpdatedStock(current.adminOverview, refreshed),
                            stockDraft = persistentMapOf(),
                            stockBannerMessage = res.message,
                            stockBannerIsError = true,
                        )
                    }
                }
                is StockSaveResult.Unauthorized -> {
                    _ownerState.update {
                        it.copy(
                            stockSaving = false,
                            stockBannerMessage = res.message,
                            stockBannerIsError = true,
                        )
                    }
                }
                is StockSaveResult.Error -> {
                    _ownerState.update {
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

    private fun persistCart() {
        val store = preferencesStore ?: return
        val cart = _cartState.value
        viewModelScope.launch {
            store.saveCartAndDelivery(cart.packQuantities, cart.deliveryMethod, cart.selectedDestination)
        }
    }

    private fun persistContactDraft() {
        val store = preferencesStore ?: return
        draftSaveJob?.cancel()
        draftSaveJob = viewModelScope.launch {
            delay(300L)
            val cart = _cartState.value
            store.saveContactDraft(cart.streetAddress, cart.recipientName, cart.whatsappPhone)
        }
    }

    private fun withUpdatedStock(
        overview: AdminOverviewResponse,
        stock: List<AdminStockLine>,
    ): AdminOverviewResponse =
        overview.copy(
            stock = stock,
            totalStockKg = stock.sumOf { it.grams } / 1000L,
            totalStockGrams = stock.sumOf { it.grams },
            lowStockCount = stock.count { it.grams in 1L..5000L },
            soldOutCount = stock.count { it.grams == 0L },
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
            totalStockKg = stock.sumOf { it.grams } / 1000L,
            totalStockGrams = stock.sumOf { it.grams },
            lowStockCount = stock.count { it.grams in 1L..5000L },
            soldOutCount = stock.count { it.grams == 0L },
            orders = filtered,
            stock = stock,
        )
    }

    private fun reconcileDelivery(current: DeliveryOption, totalGrams: Long): DeliveryOption =
        when (current) {
            DeliveryOption.KANTOR_POS -> if (CartCalculator.isKantorPosEligibleGrams(totalGrams)) current else DeliveryOption.PICKUP
            DeliveryOption.BATAM,
            DeliveryOption.KARIMUN,
            DeliveryOption.TANJUNG_BATU,
            -> if (CartCalculator.isRegionalBlockEligibleGrams(totalGrams)) current else DeliveryOption.PICKUP
            DeliveryOption.PICKUP -> current
        }
}

class NaritaViewModelFactory(
    private val preferencesStore: NaritaPreferencesStore,
    private val tokenCipher: TokenCipher,
    private val httpClient: OkHttpClient,
) : ViewModelProvider.Factory {
    @Suppress("UNCHECKED_CAST")
    override fun <T : ViewModel> create(modelClass: Class<T>): T =
        NaritaViewModel(
            preferencesStore = preferencesStore,
            tokenCipher = tokenCipher,
            httpClient = httpClient,
        ) as T
}

@Composable
fun NaritaApp(
    viewModel: NaritaViewModel = viewModel(),
) {
    val navState by viewModel.navState.collectAsStateWithLifecycle()
    val storefrontState by viewModel.storefrontState.collectAsStateWithLifecycle()
    val cartState by viewModel.cartState.collectAsStateWithLifecycle()
    val ordersState by viewModel.ordersState.collectAsStateWithLifecycle()
    val ownerState by viewModel.ownerState.collectAsStateWithLifecycle()

    val uri = LocalUriHandler.current
    val account = viewModel.customerSession?.state?.collectAsStateWithLifecycle()?.value
    val buyer = account?.takeUnless { it.busy || it.retryRestore }?.profile?.id
    if (buyer != null && navState.mode == AppMode.CUSTOMER && navState.customerTab == CustomerTab.ORDERS) {
        LaunchedEffect(buyer) {
            snapshotFlow { viewModel.checkoutBusy }.first { !it }
            viewModel.refreshHistory(viewModel.ordersState.value.orderFeedback)
        }
    }
    NaritaAppShell(
        checkoutDialog = { CheckoutDialog(viewModel) },
        onPay = { viewModel.payOrder(it, uri::openUri) },
        navState = navState,
        storefrontState = storefrontState,
        cartState = cartState,
        ordersState = ordersState,
        ownerState = ownerState,
        accountScreen = {
            viewModel.customerSession?.let { session ->
                val account by session.state.collectAsStateWithLifecycle()
                CustomerAccountScreen(account, session::authenticate, session::restore, session::logout)
            }
        },
        onSwitchMode = viewModel::setMode,
        onSelectCustomerTab = viewModel::selectCustomerTab,
        onSelectOwnerTab = viewModel::selectOwnerTab,
        onStepPackVariant = viewModel::stepPackVariant,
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
        onRefreshHistory = { viewModel.refreshHistory() },
        signedIn = buyer != null,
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
private fun naritaNavigationColors() = NavigationBarItemDefaults.colors(
    indicatorColor = MaterialTheme.colorScheme.primary,
    selectedIconColor = MaterialTheme.colorScheme.onPrimary,
    selectedTextColor = MaterialTheme.colorScheme.primary,
)

@Composable
fun NaritaAppShell(
    navState: NavigationUiState = NavigationUiState(),
    storefrontState: StorefrontUiState = StorefrontUiState(),
    cartState: CartUiState = CartUiState(),
    ordersState: OrdersUiState = OrdersUiState(),
    ownerState: OwnerUiState = OwnerUiState(),
    accountScreen: @Composable () -> Unit = {},
    onSwitchMode: (AppMode) -> Unit = {},
    onSelectCustomerTab: (CustomerTab) -> Unit = {},
    onSelectOwnerTab: (OwnerTab) -> Unit = {},
    onStepPackVariant: (String, PackSize, Long) -> Unit = { _, _, _ -> },
    onQuickOrderBulat: () -> Unit = {},
    onClearCart: () -> Unit = {},
    onSelectDelivery: (DeliveryOption) -> Unit = {},
    onPostalQueryChange: (String) -> Unit = {},
    onSelectDestination: (PostalDestination) -> Unit = {},
    onStreetChange: (String) -> Unit = {},
    onRecipientChange: (String) -> Unit = {},
    onPhoneChange: (String) -> Unit = {},
    onSubmitOrder: () -> Unit = {},
    checkoutDialog: @Composable () -> Unit = {},
    onPay: (Long) -> Unit = {},
    onRecheckOrder: (Long) -> Unit = {},
    onRefreshHistory: () -> Unit = {},
    signedIn: Boolean = false,
    onRepeatOrder: (CustomerOrderCard) -> Unit = {},
    onSelectAdminFilter: (String) -> Unit = {},
    onTicketAction: (Long, String) -> Unit = { _, _ -> },
    onSaveConnection: (String, String) -> Unit = { _, _ -> },
    onStepAdminStock: (String, Long) -> Unit = { _, _ -> },
    onResetAdminStock: () -> Unit = {},
    onSaveAdminStock: () -> Unit = {},
    darkThemeOverride: Boolean? = null,
) {
    when (navState.mode) {
        AppMode.CUSTOMER -> {
            NaritaStorefrontTheme(
                darkTheme = darkThemeOverride ?: isSystemInDarkTheme(),
            ) {
                checkoutDialog()
                val totalGrams = CartCalculator.totalWeightGrams(cartState.packQuantities)
                Scaffold(
                    containerColor = MaterialTheme.colorScheme.background,
                    bottomBar = {
                        val navigationColors = naritaNavigationColors()
                        NavigationBar(
                            containerColor = MaterialTheme.colorScheme.surfaceContainer,
                        ) {
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.customerTab == CustomerTab.HOME,
                                onClick = { onSelectCustomerTab(CustomerTab.HOME) },
                                icon = {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_storefront),
                                        contentDescription = null,
                                        modifier = Modifier.size(24.dp),
                                    )
                                },
                                label = { Text("Beranda") },
                            )
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.customerTab == CustomerTab.CART,
                                onClick = { onSelectCustomerTab(CustomerTab.CART) },
                                icon = {
                                    BadgedBox(
                                        badge = {
                                            if (totalGrams > 0L) {
                                                Badge(
                                                    containerColor = MaterialTheme.colorScheme.onSurface,
                                                    contentColor = MaterialTheme.colorScheme.surface,
                                                ) {
                                                    Text(CartCalculator.formatWeightId(totalGrams))
                                                }
                                            }
                                        },
                                    ) {
                                        Icon(
                                            painter = painterResource(id = R.drawable.ic_shopping_bag),
                                            contentDescription = null,
                                            modifier = Modifier.size(24.dp),
                                        )
                                    }
                                },
                                label = { Text("Keranjang") },
                            )
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.customerTab == CustomerTab.ORDERS,
                                onClick = { onSelectCustomerTab(CustomerTab.ORDERS) },
                                icon = {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_receipt),
                                        contentDescription = null,
                                        modifier = Modifier.size(24.dp),
                                    )
                                },
                                label = { Text("Pesanan") },
                            )
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.customerTab == CustomerTab.ACCOUNT,
                                onClick = { onSelectCustomerTab(CustomerTab.ACCOUNT) },
                                icon = { Icon(painterResource(R.drawable.ic_account), contentDescription = null) },
                                label = { Text("Akun") },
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
                        when (navState.customerTab) {
                            CustomerTab.ACCOUNT -> accountScreen()
                            CustomerTab.HOME -> CustomerHomeScreen(
                                storefrontState = storefrontState,
                                packQuantities = cartState.packQuantities,
                                onStepPackVariant = onStepPackVariant,
                                onQuickOrderBulat = onQuickOrderBulat,
                                onOpenCart = { onSelectCustomerTab(CustomerTab.CART) },
                                onSwitchToOwner = { onSwitchMode(AppMode.OWNER) },
                            )
                            CustomerTab.CART -> CustomerCartScreen(
                                variants = storefrontState.storefront.variants,
                                pricePerKg = storefrontState.storefront.pricePerKg,
                                pricePer500g = storefrontState.storefront.pricePer500g,
                                onlinePaymentReady = storefrontState.storefront.onlinePaymentReady,
                                cartState = cartState,
                                onStepPackVariant = onStepPackVariant,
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
                                onRefreshHistory = if (signedIn) onRefreshHistory else null,
                                ordersState = ordersState,
                                shopInfo = storefrontState.storefront.shop,
                                onResumeCheckout = onSubmitOrder,
                                onPay = onPay,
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
                        val navigationColors = naritaNavigationColors()
                        NavigationBar(
                            containerColor = MaterialTheme.colorScheme.surfaceContainer,
                        ) {
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.ownerTab == OwnerTab.OVERVIEW,
                                onClick = { onSelectOwnerTab(OwnerTab.OVERVIEW) },
                                icon = {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_dashboard),
                                        contentDescription = null,
                                        modifier = Modifier.size(24.dp),
                                    )
                                },
                                label = { Text("Overview") },
                            )
                            NavigationBarItem(
                                colors = navigationColors,
                                selected = navState.ownerTab == OwnerTab.STOCK,
                                onClick = { onSelectOwnerTab(OwnerTab.STOCK) },
                                icon = {
                                    Icon(
                                        painter = painterResource(id = R.drawable.ic_inventory),
                                        contentDescription = null,
                                        modifier = Modifier.size(24.dp),
                                    )
                                },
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
                        when (navState.ownerTab) {
                            OwnerTab.OVERVIEW -> OwnerOverviewScreen(
                                ownerState = ownerState,
                                onSelectFilter = onSelectAdminFilter,
                                onTicketAction = onTicketAction,
                                onSaveConnection = onSaveConnection,
                                onOpenStockTab = { onSelectOwnerTab(OwnerTab.STOCK) },
                                onSwitchToStorefront = { onSwitchMode(AppMode.CUSTOMER) },
                            )
                            OwnerTab.STOCK -> OwnerStockScreen(
                                ownerState = ownerState,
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
