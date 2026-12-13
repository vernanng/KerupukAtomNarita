package com.narita.kerupukatom

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import com.narita.kerupukatom.data.AndroidKeystoreTokenCipher
import com.narita.kerupukatom.data.NaritaApiClient
import com.narita.kerupukatom.data.NaritaPreferencesStore
import com.narita.kerupukatom.ui.NaritaApp
import com.narita.kerupukatom.ui.NaritaViewModel
import com.narita.kerupukatom.ui.NaritaViewModelFactory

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
        enableEdgeToEdge()
        setContent {
            NaritaApp(viewModel = viewModel)
        }
    }
}
