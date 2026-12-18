package com.narita.kerupukatom.ui.customer

import com.narita.kerupukatom.ui.components.ScreenTitle
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.autofill.ContentType
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.*
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.unit.dp
import com.narita.kerupukatom.R
import com.narita.kerupukatom.data.AccountState
import com.narita.kerupukatom.data.CustomerSession
import com.narita.kerupukatom.data.SocialProviders
import androidx.compose.ui.platform.LocalUriHandler
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

internal fun passwordIssue(password: String, minimum: Int): String? = when {
    password.toByteArray(Charsets.UTF_8).size > 1024 -> "Kata sandi terlalu panjang. Gunakan maksimal 1024 byte."
    minimum > 0 && password.codePointCount(0, password.length) < minimum -> "Minimal $minimum karakter"
    else -> null
}

@Composable
internal fun CustomerAccountScreen(
    state: AccountState,
    authenticate: (String, String, String?, String) -> Unit,
    retry: () -> Unit,
    logout: () -> Unit,
    session: CustomerSession? = null,
) {
    val focus = LocalFocusManager.current
    val scroll = rememberScrollState()
    LaunchedEffect(state.error, state.profile, state.recovering, state.recoveryReference) {
        scroll.scrollTo(0)
    }
    Column(
        Modifier.fillMaxSize().verticalScroll(scroll).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        ScreenTitle("Akun Saya", R.drawable.ic_account)
        if (state.busy) LinearProgressIndicator(Modifier.fillMaxWidth())
        state.error?.let {
            Text(it, Modifier.semantics { liveRegion = LiveRegionMode.Polite }, color = MaterialTheme.colorScheme.error)
        }
        val button = Modifier.fillMaxWidth().heightIn(min = 56.dp)
        if (state.profile != null || state.retryRestore) {
            state.profile?.let { profile ->
                Card(Modifier.fillMaxWidth(), colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceVariant)) {
                    Column(Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(profile.name.ifBlank { "Pelanggan Narita" }, style = MaterialTheme.typography.titleLarge)
                        if (profile.whatsapp.isNotBlank()) Text("WhatsApp · ${profile.whatsapp}")
                    }
                }
            }
            if (state.retryRestore) {
                Button(onClick = retry, enabled = !state.busy, modifier = button) { Text("Coba lagi") }
            }
            OutlinedButton(onClick = logout, enabled = !state.busy, modifier = button) { Text("Keluar") }
            return@Column
        }

        val recovering = state.recovering
        if (state.recoveryReference != null && session != null) {
            Text("Nomor referensi", style = MaterialTheme.typography.titleLarge)
            SelectionContainer { Text(state.recoveryReference) }
            Text("Tunjukkan nomor ini kepada petugas Narita dalam 24 jam. Kata sandi baru berlaku setelah verifikasi. Jangan bagikan kata sandi Anda.")
            Button({ session.setRecoveryMode(false) }, button) { Text("Kembali ke masuk") }
            return@Column
        }
        var register by remember { mutableStateOf(false) }
        var email by remember { mutableStateOf("") }
        var password by remember(register, recovering) { mutableStateOf("") }
        val minimum = when {
            recovering -> 15
            register -> 8
            else -> 0
        }
        val issue = passwordIssue(password, minimum)
        val canSubmit = !state.busy && email.isNotBlank() && password.isNotEmpty() && issue == null
        val social = state.registrationName != null
        var name by remember(state.registrationName) { mutableStateOf(state.registrationName.orEmpty()) }
        var phone by remember(social) { mutableStateOf("") }
        if (!recovering && !social && session != null) {
            var providers by remember { mutableStateOf<SocialProviders?>(null) }
            var retryCount by remember { mutableIntStateOf(0) }
            var failed by remember { mutableStateOf(false) }
            LaunchedEffect(retryCount) {
                failed = false
                try {
                    providers = session.providers()
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    failed = true
                }
            }
            val browser = LocalUriHandler.current
            fun signIn(provider: String) = session.startSocial(provider) { url ->
                withContext(Dispatchers.Main) { browser.openUri(url) }
            }
            if (providers?.google == true) {
                OutlinedButton(
                    { signIn("google") }, button, enabled = !state.busy,
                    colors = ButtonDefaults.outlinedButtonColors(containerColor = Color.White, contentColor = Color(0xFF1F1F1F)),
                ) {
                    Icon(painterResource(R.drawable.google_g), null, Modifier.size(20.dp), tint = Color.Unspecified)
                    Spacer(Modifier.width(10.dp))
                    Text("Masuk dengan Google")
                }
            }
            if (providers?.facebook == true) {
                Button(
                    { signIn("facebook") }, button, enabled = !state.busy,
                    colors = ButtonDefaults.buttonColors(containerColor = Color(0xFF0866FF), contentColor = Color.White),
                ) {
                    Icon(painterResource(R.drawable.ic_facebook), null, Modifier.size(24.dp))
                    Spacer(Modifier.width(10.dp))
                    Text("Masuk dengan Facebook")
                }
            }
            if (failed) TextButton({ retryCount++ }, button) { Text("Muat ulang pilihan masuk") }
        }
        Text(
            when {
                recovering -> "Pulihkan akun"
                social -> "Lengkapi akun"
                register -> "Daftar dengan email"
                else -> "Masuk dengan email"
            },
            style = MaterialTheme.typography.titleLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        if (register || social) {
            OutlinedTextField(
                name, { name = it }, Modifier.fillMaxWidth().semantics { contentType = ContentType.PersonFullName }, enabled = !state.busy,
                label = { Text("Nama lengkap") }, singleLine = true,
            )
            OutlinedTextField(
                phone, { phone = it }, Modifier.fillMaxWidth().semantics { contentType = ContentType.PhoneNumber }, enabled = !state.busy,
                label = { Text("Nomor WhatsApp Indonesia") }, singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone),
            )
        }
        if (social && session != null) {
            Button({
                focus.clearFocus()
                session.completeSocial(name, phone)
            }, button, enabled = !state.busy && name.isNotBlank() && phone.isNotBlank()) { Text("Buat akun") }
            TextButton(session::cancelRegistration, button, enabled = !state.busy) { Text("Batal") }
            return@Column
        }
        OutlinedTextField(
            email, { email = it }, Modifier.fillMaxWidth().semantics { contentType = ContentType.EmailAddress },
            enabled = !state.busy, label = { Text("Email") }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
        )
        OutlinedTextField(
            password, { password = it }, Modifier.fillMaxWidth().semantics {
                contentType = if (register || recovering) ContentType.NewPassword else ContentType.Password
            },
            enabled = !state.busy, label = { Text(if (recovering) "Kata sandi baru" else "Kata sandi") }, singleLine = true,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password),
            visualTransformation = PasswordVisualTransformation(),
            isError = password.isNotEmpty() && issue != null,
            supportingText = when {
                password.isNotEmpty() && issue != null -> { { Text(issue) } }
                recovering -> { { Text("Minimal 15 karakter. Perlu verifikasi petugas Narita.") } }
                register -> { { Text("Minimal 8 karakter") } }
                else -> null
            },
        )
        if (recovering && session != null) {
            Button(
                onClick = {
                    focus.clearFocus()
                    session.requestRecovery(email, password)
                },
                enabled = canSubmit,
                modifier = button,
            ) { Text("Minta pemulihan") }
            TextButton({ session.setRecoveryMode(false) }, button, enabled = !state.busy) { Text("Kembali ke masuk") }
            return@Column
        }
        Button(
            onClick = {
                focus.clearFocus()
                authenticate(email, password, name.takeIf { register }, phone)
            },
            enabled = canSubmit &&
                (!register || (name.isNotBlank() && phone.isNotBlank())),
            modifier = button,
        ) { Text(if (register) "Buat akun" else "Masuk") }
        if (!register && session != null) {
            TextButton({ session.setRecoveryMode(true) }, button, enabled = !state.busy) { Text("Lupa kata sandi?") }
        }
        TextButton(onClick = { register = !register }, enabled = !state.busy, modifier = button) {
            Text(if (register) "Sudah punya akun? Masuk" else "Belum punya akun? Daftar")
        }
    }
}
