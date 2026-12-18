package com.narita.kerupukatom.ui

import com.narita.kerupukatom.ui.customer.ResolutionPanel
import com.narita.kerupukatom.ui.customer.loadResolution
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
import com.narita.kerupukatom.data.receiptMessage
import com.narita.kerupukatom.data.afterReservation
import com.narita.kerupukatom.data.withDraft
import com.narita.kerupukatom.data.Review
import com.narita.kerupukatom.ui.customer.CheckoutDialog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.collectLatest
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.unit.dp
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.compose.viewModel
import com.narita.kerupukatom.R
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.NaritaPreferencesStore
import com.narita.kerupukatom.data.PreviewFixtures
import com.narita.kerupukatom.model.CartCalculator
import com.narita.kerupukatom.model.CustomerOrderCard
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.PackSize
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.ui.customer.CustomerCartScreen
import com.narita.kerupukatom.ui.customer.CustomerHomeScreen
import com.narita.kerupukatom.ui.customer.CustomerOrdersScreen
import com.narita.kerupukatom.ui.state.CartUiState
import com.narita.kerupukatom.ui.state.NavigationUiState
import com.narita.kerupukatom.ui.state.OrdersUiState
import com.narita.kerupukatom.ui.state.StorefrontUiState
import com.narita.kerupukatom.ui.theme.NaritaStorefrontTheme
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
    private val httpClient: OkHttpClient = NaritaApiClient.defaultOkHttpClient(),
    initialClient: NaritaApiClient? = null,
) : ViewModel() {
    internal val customerSession = preferencesStore?.let { CustomerSession(viewModelScope, it, httpClient) }
    private val apiClient: NaritaApiClient = initialClient ?: NaritaApiClient(httpClient = httpClient)

    private val _navState = MutableStateFlow(NavigationUiState())
    val navState: StateFlow<NavigationUiState> = _navState.asStateFlow()

    private val _storefrontState = MutableStateFlow(StorefrontUiState())
    val storefrontState: StateFlow<StorefrontUiState> = _storefrontState.asStateFlow()

    private val _cartState = MutableStateFlow(CartUiState())
    val cartState: StateFlow<CartUiState> = _cartState.asStateFlow()

    private val _ordersState = MutableStateFlow(OrdersUiState())
    val ordersState: StateFlow<OrdersUiState> = _ordersState.asStateFlow()

    private val checkout = customerSession?.let { Checkout(it, checkNotNull(preferencesStore)) }
    internal var review by mutableStateOf<Review?>(null)
        private set
    internal var damagedCheckout by mutableStateOf<Checkout.Damaged?>(null)
        private set
    internal var checkoutBusy by mutableStateOf(false)
        private set
    internal var checkoutError by mutableStateOf<String?>(null)
        private set
    internal var retryReservation by mutableStateOf(false)
        private set

    private var storefrontJob: Job? = null
    private var postalJob: Job? = null
    private var quoteJob: Job? = null
    private var cartSaveJob: Job? = null
    private var draftSaveJob: Job? = null

    init {
        if (preferencesStore != null) {
            viewModelScope.launch {
                val snap = preferencesStore.readInitialSnapshot()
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
                    it.withDraft(snap).copy(deliveryMethod = reconciledDelivery)
                }
                refreshStorefront()
                observeReceipts()
            }
        } else {
            refreshStorefront()
        }
    }

    fun refreshStorefront(forceNetwork: Boolean = false) {
        storefrontJob?.cancel()
        storefrontJob = viewModelScope.launch {
            _cartState.update { it.copy(refreshingStock = true, stockRefreshFailed = false) }
            apiClient.fetchStorefrontWithMetrics(forceNetwork).onFailure {
                _cartState.update { it.copy(refreshingStock = false, stockRefreshFailed = true) }
            }.onSuccess { fetched ->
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
                        refreshingStock = false,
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

    private var ordersVisit = 0L

    fun selectCustomerTab(tab: CustomerTab) {
        if (tab != CustomerTab.ORDERS) ordersVisit++
        _navState.update { it.copy(customerTab = tab) }
        _cartState.update { it.copy(checkoutBanner = null) }
        _ordersState.update { it.copy(orderFeedback = null) }
    }

    fun stepPackVariant(variantKey: String, packSize: PackSize, delta: Long) {
        val canonicalKey = CartCalculator.canonicalSlug(variantKey)
        val packKey = CartCalculator.packKey(canonicalKey, packSize)
        val variant = _storefrontState.value.storefront.variants.firstOrNull { it.key == canonicalKey }
        _cartState.update { state ->
            val current = state.packQuantities[packKey] ?: 0L
            if (delta > 0L && variant?.canOrder(packSize, current + delta) != true) return@update state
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
        stepPackVariant(bulat.key, packSize, 1L)
        _navState.update { it.copy(customerTab = CustomerTab.CART) }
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
            damagedCheckout = null
            _ordersState.value = OrdersUiState()
            review = null
            retryReservation = false
            checkoutError = if (account.orderSignInRequired && !account.busy)
                "Sesi berakhir. Masuk kembali di Akun untuk memeriksa pesanan." else null
            if (account.busy || account.retryRestore) return@collectLatest
            try {
                val owner = session.buyer()
                val record = checkout!!.load(owner)
                if (!session.isBuyer(owner)) return@collectLatest
                showReceipts(owner, record)
                if (account.orderSignInRequired) return@collectLatest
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
        if (customerSession?.isBuyer(owner) != true) return
        _ordersState.value = OrdersUiState(record.receipts.map { it.card() }.toImmutableList(), message, record.pending != null)
    }

    fun discardDamagedCheckout() {
        val issue = damagedCheckout ?: return
        if (checkoutBusy || checkout == null || customerSession?.isBuyer(issue.owner) != true) return
        checkoutBusy = true
        damagedCheckout = null
        viewModelScope.launch {
            try {
                checkout.discardDamaged(issue)
                val record = checkout.load(issue.owner)
                if (customerSession.isBuyer(issue.owner)) {
                    showReceipts(issue.owner, record)
                    review = record.pending
                    retryReservation = record.pending != null
                    checkoutError = if (review == null) "Periksa pesanan sebelum memesan lagi." else null
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                if (customerSession.isBuyer(issue.owner)) checkoutError = "Data belum dapat dibuka. Coba lagi."
            } finally {
                checkoutBusy = false
            }
        }
    }

    fun dismissReview() {
        if (checkoutBusy) return
        damagedCheckout = null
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

    private fun orderAction(reserving: Boolean = false, action: suspend Checkout.(Long, CheckoutRecord) -> Unit) {
        if (checkoutBusy || checkout == null || customerSession == null) return
        val account = customerSession.state.value
        if (account.busy || account.retryRestore) {
            checkoutError = "Periksa koneksi dan sesi Anda di Akun."
            return
        }
        checkoutBusy = true
        checkoutError = null
        val owner = account.profile?.id ?: 0L
        viewModelScope.launch {
            try {
                check(owner == customerSession.buyer())
                val record = checkout.load(owner)
                if (customerSession.isBuyer(owner)) checkout.action(owner, record)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Checkout.Damaged) {
                if (!customerSession.isBuyer(owner)) return@launch
                review = null
                damagedCheckout = e
            } catch (e: CustomerSession.Rejected) {
                if (!customerSession.isBuyer(owner)) return@launch
                if (e.clearsReservation && (reserving || review == null)) {
                    if (review != null) _ordersState.update { it.copy(pending = false) }
                    review = null
                    retryReservation = false
                    refreshStorefront(forceNetwork = true)
                }
                checkoutError = e.message
            } catch (_: Exception) {
                if (!customerSession.isBuyer(owner)) return@launch
                checkoutError = if (retryReservation && review != null)
                    "Konfirmasi belum diterima. Coba lagi untuk memeriksa pesanan yang sama."
                else "Permintaan belum berhasil. Periksa koneksi dan coba lagi."
            } finally {
                checkoutBusy = false
            }
        }
    }

    fun submitCustomerOrder() = orderAction { owner, record ->
        val selected = record.pending ?: quote(owner, cartState.value.basket())
        if (customerSession?.isBuyer(owner) != true) return@orderAction
        retryReservation = record.pending != null
        review = selected
    }

    fun confirmCustomerOrder() = orderAction(reserving = true) { owner, record ->
        val selected = review ?: return@orderAction
        check(selected.owner == owner)
        if (record.pending == null && selected.basket != cartState.value.basket()) {
            review = null
            checkoutError = "Keranjang berubah. Tinjau kembali pesanan."
            return@orderAction
        }
        check(record.pending == null || record.pending.quote.quote_key == selected.quote.quote_key)
        retryReservation = true
        _ordersState.update { it.copy(pending = true) }
        val writes = listOfNotNull(cartSaveJob, draftSaveJob)
        val (result, committed) = reserve(selected, record, writes) { cartState.value.basket() }
        if (customerSession?.isBuyer(owner) != true) return@orderAction
        retryReservation = false
        review = null
        if (selected.basket == cartState.value.basket()) {
            _cartState.update { it.afterReservation(selected.basket, committed) }
            refreshLiveQuoteIfNeeded()
        }
        val receipt = result.receipts.first()
        val message = cartState.value.receiptMessage(receipt.id)
        val method = if (receipt.payment_method == "doku") "DOKU" else "bayar saat ambil"
        showReceipts(owner, result, if (receipt.payment_method == selected.payment) message
            else "$message Pesanan sudah dibuat sebelumnya dengan metode $method. Periksa status sebelum membayar.")
        _navState.update { it.copy(customerTab = CustomerTab.ORDERS) }
        refreshStorefront(forceNetwork = true)
    }

    internal suspend fun resolution(owner: Long, id: Long, choice: String?, date: String) =
        checkNotNull(customerSession).loadResolution(owner, checkNotNull(checkout).load(owner), id, choice, date)

    fun recheckCustomerOrder(orderId: Long) = orderAction { owner, record ->
        val updated = refresh(owner, record, orderId)
        val message = if (updated.receipts.single { it.id == orderId }.awaitingPaymentCheck)
            "Pembayaran belum dapat diperiksa. Coba periksa status lagi nanti."
        else "Status pesanan #$orderId diperbarui."
        showReceipts(owner, updated, message)
    }

    private var browserPayment: Pair<Long, Long>? = null

    fun paymentBrowserReturned() {
        val (owner, orderId) = browserPayment ?: return
        browserPayment = null
        viewModelScope.launch {
            snapshotFlow { checkoutBusy }.first { !it }
            if (customerSession?.isBuyer(owner) == true) recheckCustomerOrder(orderId)
        }
    }

    fun payOrder(orderId: Long, open: (String) -> Unit) = orderAction { owner, record ->
        val order = record.receipts.single { it.id == orderId }
        val visit = ordersVisit
        val checking = markPaymentStarted(owner, record, order)
        if (customerSession?.isBuyer(owner) != true) return@orderAction
        showReceipts(owner, checking, "Periksa status pesanan #$orderId setelah pembayaran.")
        if (visit != ordersVisit) return@orderAction
        val url = try {
            payment(owner, order)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            // The link response may have been lost after the server created
            // an attempt. Reconcile this order without requesting another link.
            if (customerSession?.isBuyer(owner) != true) return@orderAction
            val updated = refresh(owner, checking, orderId)
            showReceipts(owner, updated, "Halaman pembayaran tidak dibuka. Periksa status pesanan #$orderId.")
            return@orderAction
        }
        if (visit != ordersVisit || customerSession?.isBuyer(owner) != true) return@orderAction
        try {
            open(url)
            browserPayment = owner to orderId
        } catch (_: IllegalArgumentException) {
            checkoutError = "Halaman DOKU tidak dapat dibuka. Pastikan peramban tersedia, lalu coba lagi."
        }
    }

    fun repeatCustomerOrder(order: CustomerOrderCard) = repeatCustomerOrder(order, ordersVisit)

    private fun repeatCustomerOrder(order: CustomerOrderCard, visit: Long) = orderAction { owner, record ->
        if (visit != ordersVisit) return@orderAction
        if (!order.canRepeatOrder || record.receipts.none { it.card() == order }) return@orderAction
        val current = cartState.value.packQuantities
        fun feedback(message: String) = _ordersState.update { it.copy(orderFeedback = message) }
        feedback("Memeriksa stok…")
        val allowed = try {
            repeatPreview(owner, current, order.lines)
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            if (visit == ordersVisit && customerSession?.isBuyer(owner) == true) feedback("Stok belum dapat diperiksa. Coba lagi.")
            return@orderAction
        }
        if (customerSession?.isBuyer(owner) != true) return@orderAction
        if (visit != ordersVisit || _navState.value.customerTab != CustomerTab.ORDERS) return@orderAction
        if (current != cartState.value.packQuantities) {
            feedback("Keranjang tidak diubah. Coba lagi untuk menambahkan pesanan.")
            return@orderAction
        }
        val updated = CartCalculator.repeatOrder(current, order.lines, allowed)
        if (updated == current) {
            feedback("Stok tidak cukup. Keranjang tidak diubah.")
            return@orderAction
        }
        val partial = order.lines.keys.any { CartCalculator.splitPackKey(it).first !in allowed }
        _cartState.update {
            it.copy(
                packQuantities = updated.toImmutableMap(),
                deliveryMethod = reconcileDelivery(it.deliveryMethod, CartCalculator.totalWeightGrams(updated)),
                liveShippingQuote = null,
                checkoutBanner = if (partial) "Hanya varian dengan stok cukup yang ditambahkan."
                    else "Pesanan #${order.id} ditambahkan ke keranjang.",
            )
        }
        _ordersState.update { it.copy(orderFeedback = null) }
        _navState.update { it.copy(customerTab = CustomerTab.CART) }
        persistCart()
        refreshLiveQuoteIfNeeded()
    }

    private fun persistCart() {
        val store = preferencesStore ?: return
        val cart = _cartState.value
        cartSaveJob = viewModelScope.launch {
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
    private val httpClient: OkHttpClient,
) : ViewModelProvider.Factory {
    @Suppress("UNCHECKED_CAST")
    override fun <T : ViewModel> create(modelClass: Class<T>): T =
        NaritaViewModel(
            preferencesStore = preferencesStore,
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

    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { viewModel.paymentBrowserReturned() }
    val uri = LocalUriHandler.current
    val account = viewModel.customerSession?.state?.collectAsStateWithLifecycle()?.value
    val buyer = account?.takeUnless { it.busy || it.retryRestore }?.profile?.id
    if (buyer != null && navState.customerTab == CustomerTab.ORDERS) {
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
        accountScreen = {
            viewModel.customerSession?.let { session ->
                val account by session.state.collectAsStateWithLifecycle()
                CustomerAccountScreen(account, session::authenticate, session::restore, session::logout, session)
            }
        },
        onSelectCustomerTab = viewModel::selectCustomerTab,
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
        onRefreshStock = { viewModel.refreshStorefront(forceNetwork = true) },
        onRefreshHistory = { viewModel.refreshHistory() },
        signedIn = buyer != null,
        resolutionPanel = { id ->
            val owner = buyer ?: 0L
            androidx.compose.runtime.key(owner, id) {
                ResolutionPanel(id) { choice, date ->
                    viewModel.resolution(owner, id, choice, date).also {
                        if (!it.can_refund && viewModel.customerSession?.isBuyer(owner) == true) {
                            viewModel.recheckCustomerOrder(id)
                        }
                    }
                }
            }
        },
        onRepeatOrder = viewModel::repeatCustomerOrder,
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
    accountScreen: @Composable () -> Unit = {},
    onSelectCustomerTab: (CustomerTab) -> Unit = {},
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
    onRefreshStock: () -> Unit = {},
    onRefreshHistory: () -> Unit = {},
    signedIn: Boolean = false,
    resolutionPanel: @Composable (Long) -> Unit = {},
    onRepeatOrder: (CustomerOrderCard) -> Unit = {},
) {
    NaritaStorefrontTheme {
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
                        onRefreshStock = onRefreshStock,
                    )
                    CustomerTab.ORDERS -> CustomerOrdersScreen(
                        resolutionPanel = resolutionPanel,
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
