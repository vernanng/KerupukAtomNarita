import AuthenticationServices
import LocalAuthentication
import SwiftUI

struct CustomerProfile: Decodable {
    let customer_name: String
    let whatsapp: String
    let whatsapp_opt_in: Bool
    let providers: [String]
}

struct AccountAuthResponse: Decodable {
    let session_token: String?
    let account: CustomerProfile?
    let needs_registration: Bool?
    let registration_ticket: String?
    let suggested_name: String?
}

private struct RecoveryReceipt: Decodable {
    let reference: String
}

private struct AccountRegistration: Identifiable {
    let ticket: String
    let provider: String
    let appleUserID: String?

    var id: String { ticket }
}

func passwordIssue(_ password: String, minimum: Int) -> String? {
    if password.utf8.count > 1024 { return "Kata sandi terlalu panjang. Gunakan maksimal 1024 byte." }
    if password.unicodeScalars.count < minimum { return "Gunakan minimal \(minimum) karakter." }
    return nil
}

struct AccountView: View {
    private var minimum: Int { recovering ? 15 : (emailRegistration ? 8 : 0) }
    private var canSubmitEmail: Bool {
        !email.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty &&
            !password.isEmpty && passwordIssue(password, minimum: minimum) == nil
    }

    @ViewBuilder private var passwordHint: some View {
        if let issue = passwordIssue(password, minimum: minimum) {
            Text(issue).font(.footnote).foregroundStyle(password.isEmpty ? Color.secondary : Brand.red)
        }
    }

    @Environment(Shop.self) private var shop
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.webAuthenticationSession) private var webAuthenticationSession
    @FocusState private var fieldFocused: Bool
    @State private var profile: CustomerProfile?
    @State private var registration: AccountRegistration?
    @State private var email = ""
    @State private var password = ""
    @State private var name = ""
    @State private var whatsapp = ""
    @State private var rawNonce: String?
    @State private var busy = false
    @State private var emailRegistration = false
    @State private var recovering = false
    @State private var receipt: RecoveryReceipt?
    @State private var confirmDeletion = false
    @State private var wholesale = false
    @State private var errorMessage: String?
    @State private var notice: String?

    var body: some View {
        Form {
            if let errorMessage {
                Section {
                    Label(errorMessage, systemImage: "exclamationmark.circle")
                        .foregroundStyle(.red)
                }
            }
            if let notice {
                Section {
                    Label(notice, systemImage: "checkmark.circle")
                        .foregroundStyle(.secondary)
                }
            }
            if busy {
                ProgressView("Mohon tunggu…")
            }
            if shop.token == nil {
                if recovering {
                    recovery
                } else {
                    if shop.protectsSavedSignIn { savedSignInUnlock }
                    signIn
                }
            } else if let profile {
                signedIn(profile)
            } else if !busy {
                Section {
                    Text("Muat profil untuk melihat akun Anda.")
                    Button("Muat ulang") { run { try await loadProfile() } }
                }
            }
            information
        }
        .scrollContentBackground(.hidden)
        .background(Brand.cream)
        .navigationTitle(recovering ? "Pulihkan akun" : (shop.token == nil ? "Masuk" : "Akun"))
        .tint(Brand.red)
        .naritaKeyboardDone(focused: $fieldFocused)
        .sheet(isPresented: $wholesale) {
            GrosirSheet(whatsappNumber: shop.config?.whatsapp)
        }
        .task(id: shop.token) {
            guard shop.token != nil else {
                profile = nil
                return
            }
            do { try await loadProfile() }
            catch is CancellationError {}
            catch { show(error) }
        }
        .sheet(item: $registration) { ticket in
            completeRegistration(ticket)
                .interactiveDismissDisabled(busy)
        }
        .confirmationDialog("Hapus akun Anda?", isPresented: $confirmDeletion, titleVisibility: .visible) {
            Button("Hapus akun", role: .destructive) {
                run {
                    let _: EmptyResponse = try await shop.request("/api/v1/account", method: "DELETE")
                    try clearSession()
                    notice = "Akun Anda telah dihapus."
                }
            }
            Button("Batal", role: .cancel) {}
        } message: {
            Text("Tindakan ini tidak dapat dibatalkan. Anda akan keluar dari akun.")
        }
    }

    private var savedSignInUnlock: some View {
        Section {
            Button("Buka dengan Face ID", systemImage: "faceid") {
                run {
                    let session = try await KeychainStore.unlockCustomerSession()
                    guard shop.protectsSavedSignIn, shop.token == nil else { return }
                    shop.restoreSavedSession(session.token)
                    await shop.checkAppleSession(session)
                }
            }
            .disabled(busy)
        } footer: {
            Text("Jika Face ID tidak dapat digunakan, ikuti pilihan kode sandi perangkat atau masuk dengan cara lain di bawah.")
        }
    }

    @ViewBuilder private var signIn: some View {
        Section {
            VStack(spacing: 10) {
                NaritaMarkBadge(size: 60)
                    .rotationEffect(.degrees(-7))
                    .shadow(color: .brown.opacity(0.22), radius: 6, y: 4)
                Text("Kerupuk Atom Narita")
                    .font(.custom("LilitaOne", size: 28, relativeTo: .title))
                    .foregroundStyle(Brand.ink)
                Text("Simpan kontak dan lihat riwayat pesanan Anda.")
                    .font(.subheadline)
                    .foregroundStyle(Brand.muted)
            }
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity)
            .padding(.vertical, 20)
            .environment(\.colorScheme, .light)
            .listRowBackground(MoroSun())
            .listRowSeparator(.hidden)

            Button {
                shop.tab = 1
            } label: {
                Label("Belanja sebagai tamu", systemImage: "bag")
                    .font(.subheadline.weight(.semibold))
                    .frame(maxWidth: .infinity, minHeight: 40)
            }
            .buttonStyle(.bordered)
            .tint(Brand.red)
            .listRowBackground(Color.clear)
        }
        if let config = shop.config {
            #if DEBUG && targetEnvironment(simulator)
            if CommandLine.arguments.contains("--mock-apple"), API.base.host == "127.0.0.1" {
                Section("Simulator") {
                    Button("Simulasi masuk dengan Apple") {
                        run {
                            let response: AccountAuthResponse = try await shop.request("/debug/apple", method: "POST")
                            try accept(response, provider: "apple")
                        }
                    }
                    .accessibilityIdentifier("mock-apple")
                }
            }
            #endif
            if config.apple || config.google || config.facebook {
                Section {
                    if config.apple { appleButton(linking: false) }
                    if config.google {
                        Button {
                            openOAuth("google")
                        } label: {
                            Label("Lanjutkan dengan Google", systemImage: "globe")
                                .font(.headline)
                                .frame(maxWidth: .infinity, minHeight: 48)
                        }
                        .buttonStyle(.bordered)
                    }
                    if config.facebook {
                        Button {
                            openOAuth("facebook")
                        } label: {
                            Label("Lanjutkan dengan Facebook", systemImage: "person.2.fill")
                                .font(.headline)
                                .frame(maxWidth: .infinity, minHeight: 48)
                        }
                        .buttonStyle(.bordered)
                    }
                }
                .disabled(busy)
            }
            if config.email {
                Section(emailRegistration ? "Daftar dengan email" : "Masuk dengan email") {
                    emailField
                    SecureField("Kata sandi", text: $password)
                        .textContentType(emailRegistration ? .newPassword : .password)
                        .focused($fieldFocused)
                    passwordHint
                    if emailRegistration { contactFields }
                    Button {
                        fieldFocused = false
                        signInWithEmail()
                    } label: {
                        Text(emailRegistration ? "Daftar" : "Masuk")
                            .font(.headline)
                            .frame(maxWidth: .infinity, minHeight: 30)
                    }
                    .buttonStyle(.borderedProminent)
                    .controlSize(.large)
                    .disabled(!canSubmitEmail || (emailRegistration && !contactComplete))
                    if !emailRegistration {
                        Button("Lupa kata sandi?") {
                            fieldFocused = false
                            password = ""
                            errorMessage = nil
                            notice = nil
                            recovering = true
                        }
                    }
                    Button(emailRegistration ? "Sudah punya akun? Masuk" : "Daftar akun baru") {
                        emailRegistration.toggle()
                        password = ""
                        errorMessage = nil
                    }
                }
                .disabled(busy)
            }
            if !config.apple && !config.google && !config.facebook && !config.email {
                Section {
                    Text("Masuk belum tersedia. Anda tetap dapat berbelanja sebagai tamu.")
                        .foregroundStyle(.secondary)
                }
            }
        } else {
            Section {
                Text("Pilihan masuk belum tersedia. Coba buka tab Akun lagi.")
                    .foregroundStyle(.secondary)
            }
        }
    }

    private var emailField: some View {
        TextField("Alamat email", text: $email)
            .keyboardType(.emailAddress)
            .textContentType(.username)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .focused($fieldFocused)
    }

    private var recovery: some View {
        Section {
            if let receipt {
                Text("Nomor referensi")
                    .font(.headline)
                Text(verbatim: receipt.reference)
                    .monospaced()
                    .textSelection(.enabled)
                Text("Simpan nomor ini dan tunjukkan kepada petugas Narita dalam 24 jam. Jangan bagikan kata sandi atau gunakan nomor dari orang lain.")
                Text("Jika email terdaftar, petugas akan memeriksa kepemilikan akun. Setelah disetujui, semua perangkat akan keluar. Masuk lagi dengan kata sandi baru.")
            } else {
                Text("Masukkan email akun Anda dan buat kata sandi baru. Kata sandi lama tetap berlaku sampai petugas Narita memverifikasi Anda dan menyetujui permintaan.")
                emailField
                SecureField("Kata sandi baru", text: $password)
                    .textContentType(.newPassword)
                    .focused($fieldFocused)
                passwordHint
                Button("Ajukan pemulihan") {
                    fieldFocused = false
                    run {
                        receipt = try await shop.request("/api/v1/auth/email/recover", method: "POST",
                            body: ["email": email.trimmingCharacters(in: .whitespacesAndNewlines), "password": password])
                        password = ""
                    }
                }
                .buttonStyle(.borderedProminent)
                .disabled(!canSubmitEmail)
            }
            Button("Kembali ke Masuk") {
                fieldFocused = false
                password = ""
                receipt = nil
                errorMessage = nil
                recovering = false
            }
        }
        .disabled(busy)
    }

    private func signedIn(_ customer: CustomerProfile) -> some View {
        Group {
            Section {
                HStack(spacing: 14) {
                    let initial = String(customer.customer_name.trimmingCharacters(in: .whitespacesAndNewlines).prefix(1)).uppercased()
                    Text(initial.isEmpty ? "N" : initial)
                        .font(.title2.bold())
                        .foregroundStyle(.white)
                        .frame(width: 48, height: 48)
                        .background(Brand.red, in: Circle())
                    VStack(alignment: .leading, spacing: 2) {
                        Text(customer.customer_name)
                            .font(.headline)
                        Text(customer.whatsapp)
                            .font(.subheadline)
                            .foregroundStyle(Brand.muted)
                    }
                }
                .padding(.vertical, 8)
                .listRowBackground(Brand.goldSoft)
            }
            Section("Profil") {
                contactFields
                Button {
                    fieldFocused = false
                    run {
                        let updated: CustomerProfile = try await shop.request(
                            "/api/v1/account", method: "PATCH",
                            body: ["customer_name": name, "whatsapp": whatsapp]
                        )
                        apply(updated)
                        notice = "Profil telah disimpan."
                    }
                } label: {
                    Text("Simpan profil")
                        .font(.headline)
                        .frame(maxWidth: .infinity, minHeight: 28)
                }
                .buttonStyle(.borderedProminent)
                .disabled(!contactComplete || (name == customer.customer_name && whatsapp == customer.whatsapp))
            }
            Section("Metode masuk") {
                if !customer.providers.isEmpty {
                    Text(customer.providers.map(providerName).joined(separator: ", "))
                }
                if shop.config?.apple == true && !customer.providers.contains("apple") {
                    Text("Hubungkan Apple")
                    appleButton(linking: true)
                }
            }
            if shop.protectsSavedSignIn || KeychainStore.canUseFaceID {
                Section {
                    Button(shop.protectsSavedSignIn ? "Nonaktifkan Face ID" : "Aktifkan Face ID", systemImage: "faceid") {
                        run { try await changeSavedSignInProtection() }
                    }
                } footer: {
                    Text("Face ID melindungi sesi tersimpan saat Anda membuka kembali aplikasi.")
                }
            }
            Section {
                Toggle("Promo WhatsApp", isOn: Binding(
                    get: { profile?.whatsapp_opt_in ?? false },
                    set: { enabled in
                        run {
                            let updated: CustomerProfile = try await shop.request(
                                "/api/v1/account/whatsapp-consent", method: "PATCH",
                                body: ["whatsapp_opt_in": enabled]
                            )
                            profile = updated
                        }
                    }
                ))
            } footer: {
                Text("Aktifkan untuk menerima promo dan kabar produk melalui WhatsApp.")
            }
            Section {
                Button("Keluar") {
                    run {
                        do {
                            let _: EmptyResponse = try await shop.request("/api/v1/auth/logout", method: "POST")
                        } catch let error as APIError where error.status == 401 {
                            // An expired session has already been invalidated.
                        }
                        try clearSession()
                    }
                }
                Button("Hapus akun", role: .destructive) { confirmDeletion = true }
            }
        }
        .disabled(busy)
    }

    private func changeSavedSignInProtection() async throws {
        guard let token = shop.token else { return }
        if shop.protectsSavedSignIn {
            let session = try await KeychainStore.unlockCustomerSession()
            guard shop.token == token, shop.protectsSavedSignIn, session.token == token else { return }
            try KeychainStore.unprotectCustomerSession(session)
            shop.protectsSavedSignIn = false
            notice = "Face ID dinonaktifkan."
        } else {
            let context = LAContext()
            guard try await context.evaluatePolicy(
                .deviceOwnerAuthenticationWithBiometrics,
                localizedReason: "Lindungi sesi masuk yang tersimpan dengan Face ID."
            ) else { throw AccountError.deviceUnlock }
            guard shop.token == token, !shop.protectsSavedSignIn else { return }
            try KeychainStore.protectCustomerSession(token: token)
            shop.protectsSavedSignIn = true
            notice = "Face ID diaktifkan."
        }
    }

    private var contactFields: some View {
        Group {
            TextField("Nama lengkap", text: $name)
                .textContentType(.name)
                .focused($fieldFocused)
            TextField("Nomor WhatsApp", text: $whatsapp)
                .keyboardType(.phonePad)
                .textContentType(.telephoneNumber)
                .focused($fieldFocused)
        }
    }

    private var contactComplete: Bool {
        !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !whatsapp.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var information: some View {
        Section("Informasi toko") {
            if let number = shop.config?.whatsapp, !number.isEmpty,
               let url = URL(string: "https://wa.me/\(number)") {
                Link(destination: url) {
                    Label("Hubungi kami di WhatsApp", systemImage: "message.fill")
                        .foregroundStyle(Brand.whatsapp)
                }
            }
            Button {
                wholesale = true
            } label: {
                Label("Grosir", systemImage: "shippingbox")
                    .foregroundStyle(Brand.ink)
            }
            ForEach([
                ("Kebijakan pengiriman", "/policies/shipping-policy", "truck.box"),
                ("Kebijakan privasi", "/policies/privacy-policy", "hand.raised")
            ], id: \.1) { label, path, icon in
                if let url = URL(string: path, relativeTo: API.base)?.absoluteURL {
                    Link(destination: url) {
                        Label(label, systemImage: icon)
                            .foregroundStyle(Brand.ink)
                    }
                }
            }
        }
    }

    private func completeRegistration(_ ticket: AccountRegistration) -> some View {
        NavigationStack {
            Form {
                if let errorMessage {
                    Label(errorMessage, systemImage: "exclamationmark.circle")
                        .foregroundStyle(.red)
                }
                Section {
                    contactFields
                    Button("Selesaikan pendaftaran") {
                        run {
                            var body = ["registration_ticket": ticket.ticket, "customer_name": name, "whatsapp": whatsapp]
                            let endpoint: String
                            if ticket.provider == "apple" {
                                endpoint = "/api/v1/auth/apple/complete"
                            } else {
                                endpoint = "/api/v1/auth/oauth/complete"
                                body["provider"] = ticket.provider
                            }
                            let result: AccountAuthResponse = try await shop.request(endpoint, method: "POST", body: body)
                            try accept(result, provider: ticket.provider, appleUserID: ticket.appleUserID)
                        }
                    }
                    .disabled(!contactComplete || busy)
                }
                .disabled(busy)
                if busy { ProgressView("Mohon tunggu…") }
            }
            .scrollContentBackground(.hidden)
            .background(Brand.cream)
            .navigationTitle("Lengkapi akun")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("Batal") {
                        registration = nil
                        errorMessage = nil
                    }
                    .disabled(busy)
                }
            }
        }
    }

    private func appleButton(linking: Bool) -> some View {
        SignInWithAppleButton(linking ? .continue : .signIn) { request in
            errorMessage = nil
            rawNonce = nil
            do {
                let nonce = try AccountChallenge.randomHex()
                rawNonce = nonce
                request.requestedScopes = [.fullName, .email]
                request.nonce = AccountChallenge.appleNonce(nonce)
            } catch {
                show(error)
            }
        } onCompletion: { result in
            let nonce = rawNonce
            rawNonce = nil
            guard let nonce else { return }
            run {
                let authorization = try result.get()
                guard let credential = authorization.credential as? ASAuthorizationAppleIDCredential,
                      let tokenData = credential.identityToken,
                      let token = String(data: tokenData, encoding: .utf8),
                      let codeData = credential.authorizationCode,
                      let code = String(data: codeData, encoding: .utf8) else { throw AccountError.invalidResponse }
                let body = [
                    "identity_token": token, "authorization_code": code, "raw_nonce": nonce,
                    "suggested_name": credential.fullName.map { PersonNameComponentsFormatter().string(from: $0) } ?? ""
                ]
                if linking {
                    let updated: CustomerProfile = try await shop.request(
                        "/api/v1/account/identities/apple", method: "POST", body: body
                    )
                    profile = updated
                    notice = "Apple telah dihubungkan."
                } else {
                    let response: AccountAuthResponse = try await shop.request("/api/v1/auth/apple", method: "POST", body: body)
                    try accept(response, provider: "apple", appleUserID: credential.user)
                }
            }
        }
        .signInWithAppleButtonStyle(colorScheme == .dark ? .white : .black)
        .frame(height: 50)
    }

    private func openOAuth(_ provider: String) {
        run {
            let state = try AccountChallenge.randomHex()
            let verifier = try AccountChallenge.randomHex()
            guard let endpoint = URL(string: "/api/v1/auth/oauth/\(provider)/start", relativeTo: API.base),
                  var url = URLComponents(url: endpoint, resolvingAgainstBaseURL: true) else {
                throw AccountError.provider
            }
            url.queryItems = [
                URLQueryItem(name: "state", value: state),
                URLQueryItem(name: "code_challenge", value: AccountChallenge.oauthChallenge(verifier))
            ]
            guard let start = url.url else { throw AccountError.provider }
            let callback = try await webAuthenticationSession.authenticate(using: start, callbackURLScheme: "narita")
            let code = try AccountChallenge.oauthCode(from: callback, state: state)
            let response: AccountAuthResponse = try await shop.request(
                "/api/v1/auth/oauth/exchange", method: "POST",
                body: ["code": code, "code_verifier": verifier]
            )
            try accept(response, provider: provider)
        }
    }

    private func signInWithEmail() {
        run {
            var body = ["email": email.trimmingCharacters(in: .whitespacesAndNewlines), "password": password]
            let action = emailRegistration ? "register" : "login"
            if emailRegistration {
                body["customer_name"] = name
                body["whatsapp"] = whatsapp
            }
            let response: AccountAuthResponse = try await shop.request(
                "/api/v1/auth/email/\(action)", method: "POST", body: body
            )
            try accept(response, provider: "email")
        }
    }

    private func accept(_ response: AccountAuthResponse, provider: String, appleUserID: String? = nil) throws {
        if response.needs_registration == true, let ticket = response.registration_ticket {
            name = response.suggested_name ?? ""
            whatsapp = ""
            registration = AccountRegistration(ticket: ticket, provider: provider, appleUserID: appleUserID)
        } else if let token = response.session_token, let customer = response.account {
            try KeychainStore.saveCustomerSession(token, appleUserID: appleUserID)
            shop.protectsSavedSignIn = false
            apply(customer)
            shop.token = token
            registration = nil
            email = ""
            password = ""
            emailRegistration = false
        } else {
            throw AccountError.invalidResponse
        }
    }

    private func loadProfile() async throws {
        guard let token = shop.token, profile == nil else { return }
        let customer: CustomerProfile = try await shop.request("/api/v1/account")
        try Task.checkCancellation()
        guard shop.token == token else { return }
        apply(customer)
    }

    private func apply(_ customer: CustomerProfile) {
        profile = customer
        name = customer.customer_name
        whatsapp = customer.whatsapp
    }

    private func clearSession() throws {
        shop.token = nil
        profile = nil
        name = ""
        whatsapp = ""
        try KeychainStore.clearCustomerSession()
    }

    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        errorMessage = nil
        notice = nil
        Task {
            defer { busy = false }
            do { try await action() }
            catch is CancellationError {}
            catch let error as LAError where error.code == .userCancel {}
            catch is LAError { show(AccountError.deviceUnlock) }
            catch let error as ASAuthorizationError where error.code == .canceled {}
            catch let error as ASWebAuthenticationSessionError where error.code == .canceledLogin {}
            catch { show(error) }
        }
    }

    private func show(_ error: Error) {
        if let error = error as? APIError {
            errorMessage = error.message
        } else if let error = error as? AccountError {
            errorMessage = error.localizedDescription
        } else {
            errorMessage = "Permintaan gagal. Periksa koneksi lalu coba lagi."
        }
    }

    private func providerName(_ provider: String) -> String {
        switch provider {
        case "email": "Email"
        case "apple": "Apple"
        case "google": "Google"
        case "facebook": "Facebook"
        default: provider
        }
    }
}
