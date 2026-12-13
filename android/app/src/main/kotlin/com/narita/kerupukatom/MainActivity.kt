package com.narita.kerupukatom

import android.content.Intent
import android.graphics.Color
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import com.narita.kerupukatom.data.AndroidKeystoreTokenCipher
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.NaritaPreferencesStore
import com.narita.kerupukatom.model.AppMode
import com.narita.kerupukatom.model.CustomerTab
import com.narita.kerupukatom.ui.NaritaApp
import com.narita.kerupukatom.ui.NaritaViewModel
import com.narita.kerupukatom.ui.NaritaViewModelFactory
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

class MainActivity : ComponentActivity() {
    private val viewModel: NaritaViewModel by viewModels {
        NaritaViewModelFactory(
            preferencesStore = NaritaPreferencesStore(applicationContext),
            tokenCipher = AndroidKeystoreTokenCipher(),
            httpClient = NaritaApiClient.defaultOkHttpClient(applicationContext.cacheDir),
        )
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (savedInstanceState == null) handleSignIn(intent)
        val lightBars = SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT)
        enableEdgeToEdge(statusBarStyle = lightBars, navigationBarStyle = lightBars)
        setContent {
            NaritaApp(viewModel = viewModel)
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleSignIn(intent)
    }

    private fun handleSignIn(intent: Intent) {
        if (intent.action != Intent.ACTION_VIEW) return
        val uri = intent.dataString ?: return
        if (!uri.startsWith("narita://auth/callback?")) return
        val model = viewModel
        model.customerSession?.receiveSocial(uri) {
            withContext(Dispatchers.Main) {
                model.setMode(AppMode.CUSTOMER)
                model.selectCustomerTab(CustomerTab.ACCOUNT)
            }
        }
    }
}
