package com.narita.kerupukatom.data

import android.content.Context
import androidx.compose.runtime.Immutable
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import com.narita.kerupukatom.model.DeliveryOption
import com.narita.kerupukatom.model.PostalDestination
import com.narita.kerupukatom.model.StorefrontResponse
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.serialization.encodeToString

private val Context.naritaDataStore: DataStore<Preferences> by preferencesDataStore(name = "narita_store_prefs")

@Immutable
data class NaritaDraftSnapshot(
    val cachedStorefront: StorefrontResponse? = null,
    val cartQuantities: Map<String, Long> = emptyMap(),
    val deliveryMethod: DeliveryOption = DeliveryOption.PICKUP,
    val destination: PostalDestination? = null,
    val streetAddress: String = "",
    val recipientName: String = "",
    val whatsappPhone: String = "",
    val encryptedOwnerToken: String? = null,
)

class NaritaPreferencesStore(
    private val dataStore: DataStore<Preferences>,
) {
    constructor(context: Context) : this(context.applicationContext.naritaDataStore)

    val snapshotFlow: Flow<NaritaDraftSnapshot> = dataStore.data.map { prefs ->
        // A legacy server selection may not match the last successful catalog fetch.
        val storefront = prefs[KEY_CACHED_STOREFRONT]?.takeIf { prefs[KEY_BASE_URL] == null }?.let { raw ->
            runCatching { parseStorefrontJson(raw) }.getOrNull()
        }
        draft(prefs).copy(cachedStorefront = storefront)
    }

    private fun draft(prefs: Preferences): NaritaDraftSnapshot {
        val cart = prefs[KEY_CART_QUANTITIES]?.let { raw ->
            runCatching { naritaJson.decodeFromString<Map<String, Long>>(raw) }.getOrNull()
        }.orEmpty().filterValues { it > 0L }
        val delivery = prefs[KEY_DELIVERY_METHOD]?.let { code ->
            DeliveryOption.entries.firstOrNull { it.code == code }
        } ?: DeliveryOption.PICKUP

        return NaritaDraftSnapshot(
            cartQuantities = cart,
            deliveryMethod = delivery,
            destination = prefs[DESTINATION]?.let { runCatching { naritaJson.decodeFromString<PostalDestination>(it) }.getOrNull() },
            streetAddress = prefs[KEY_STREET_ADDRESS].orEmpty(),
            recipientName = prefs[KEY_RECIPIENT_NAME].orEmpty(),
            whatsappPhone = prefs[KEY_WHATSAPP_PHONE].orEmpty(),
            encryptedOwnerToken = prefs[KEY_ENCRYPTED_OWNER_TOKEN],
        )
    }

    suspend fun readInitialSnapshot(): NaritaDraftSnapshot = snapshotFlow.first()

    suspend fun customerToken(): String? = dataStore.data.first()[CUSTOMER_TOKEN]

    internal suspend fun checkout(owner: Long) = dataStore.data.first()[stringPreferencesKey("checkout_$owner")]

    internal suspend fun removeCheckoutIfUnchanged(owner: Long, expected: String, stillBuyer: () -> Boolean) {
        val key = stringPreferencesKey("checkout_$owner")
        dataStore.edit { prefs ->
            if (stillBuyer() && prefs[key] == expected) prefs.remove(key)
        }
    }

    internal suspend fun saveCheckout(
        owner: Long, encrypted: String, clearCart: ((NaritaDraftSnapshot) -> Boolean)? = null,
    ): NaritaDraftSnapshot {
        val committed = dataStore.edit { prefs ->
            prefs[stringPreferencesKey("checkout_$owner")] = encrypted
            if (clearCart != null && clearCart(draft(prefs))) {
                prefs.remove(KEY_CART_QUANTITIES)
                prefs.remove(KEY_DELIVERY_METHOD)
                prefs.remove(DESTINATION)
            }
        }
        return draft(committed)
    }

    internal suspend fun oauthFlow() = dataStore.data.first()[OAUTH_FLOW]

    internal suspend fun saveOAuthFlow(value: String?) {
        dataStore.edit { if (value == null) it.remove(OAUTH_FLOW) else it[OAUTH_FLOW] = value }
    }

    suspend fun saveCustomerToken(encrypted: String?) {
        dataStore.edit { prefs ->
            prefs.remove(OAUTH_FLOW)
            if (encrypted == null) prefs.remove(CUSTOMER_TOKEN) else prefs[CUSTOMER_TOKEN] = encrypted
        }
    }

    suspend fun saveCachedStorefront(storefront: StorefrontResponse) {
        val raw = encodeStorefrontJson(storefront)
        dataStore.edit { prefs ->
            prefs[KEY_CACHED_STOREFRONT] = raw
            prefs.remove(KEY_BASE_URL)
        }
    }

    suspend fun saveCartAndDelivery(
        quantities: Map<String, Long>,
        deliveryMethod: DeliveryOption,
        destination: PostalDestination? = null,
    ) {
        val cleaned = quantities.filterValues { it > 0L }
        val raw = naritaJson.encodeToString(cleaned)
        dataStore.edit { prefs ->
            prefs[KEY_CART_QUANTITIES] = raw
            prefs[KEY_DELIVERY_METHOD] = deliveryMethod.code
            if (destination == null) prefs.remove(DESTINATION) else prefs[DESTINATION] = naritaJson.encodeToString(destination)
        }
    }

    suspend fun saveContactDraft(
        streetAddress: String,
        recipientName: String,
        whatsappPhone: String,
    ) {
        dataStore.edit { prefs ->
            prefs[KEY_STREET_ADDRESS] = streetAddress
            prefs[KEY_RECIPIENT_NAME] = recipientName
            prefs[KEY_WHATSAPP_PHONE] = whatsappPhone
        }
    }

    suspend fun saveConnection(baseUrl: String, encryptedOwnerToken: String?) {
        dataStore.edit { prefs ->
            prefs[KEY_BASE_URL] = baseUrl
            if (encryptedOwnerToken.isNullOrBlank()) {
                prefs.remove(KEY_ENCRYPTED_OWNER_TOKEN)
            } else {
                prefs[KEY_ENCRYPTED_OWNER_TOKEN] = encryptedOwnerToken
            }
        }
    }

    private companion object {
        val DESTINATION = stringPreferencesKey("postal_destination")
        val CUSTOMER_TOKEN = stringPreferencesKey("encrypted_customer_token")
        val OAUTH_FLOW = stringPreferencesKey("encrypted_oauth_flow")
        val KEY_CACHED_STOREFRONT = stringPreferencesKey("cached_storefront_v2")
        val KEY_CART_QUANTITIES = stringPreferencesKey("cart_quantities_v2")
        val KEY_DELIVERY_METHOD = stringPreferencesKey("delivery_method")
        val KEY_STREET_ADDRESS = stringPreferencesKey("street_address")
        val KEY_RECIPIENT_NAME = stringPreferencesKey("recipient_name")
        val KEY_WHATSAPP_PHONE = stringPreferencesKey("whatsapp_phone")
        val KEY_BASE_URL = stringPreferencesKey("base_url")
        val KEY_ENCRYPTED_OWNER_TOKEN = stringPreferencesKey("encrypted_owner_token")
    }
}
