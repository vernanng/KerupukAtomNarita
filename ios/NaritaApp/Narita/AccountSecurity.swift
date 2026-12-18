import AuthenticationServices
import CryptoKit
import Foundation
import LocalAuthentication
import Security

enum KeychainStore {
    nonisolated struct Session: Codable {
        let token: String
        let appleUserID: String?
    }

    nonisolated enum SavedSignIn {
        case regular(Session?)
        case protected

        init(protectedStatus: OSStatus, regularSession: @autoclosure () -> Session?) {
            self = protectedStatus == errSecItemNotFound ? .regular(regularSession()) : .protected
        }
    }

    nonisolated private static let customerAccount = "customer-session"
    nonisolated private static let protectedAccount = "customer-session-protected"

    nonisolated private static func key(account: String) -> [String: Any] {
        var service = Bundle.main.bundleIdentifier ?? "Narita"
        #if DEBUG
        service += ".debug." + API.base.absoluteString
        #endif
        return [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: service,
            kSecAttrAccount as String: account
        ]
    }

    // List only metadata for this app and server. Never prompt for a protected sign-in.
    @concurrent static func guestOrderIDs() async -> [Int] {
        var query = key(account: "")
        query.removeValue(forKey: kSecAttrAccount as String)
        let context = LAContext()
        context.interactionNotAllowed = true
        query[kSecUseAuthenticationContext as String] = context
        query[kSecReturnAttributes as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitAll
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecSuccess, let rows = result as? [[String: Any]] {
            return guestIDs(in: rows.compactMap { $0[kSecAttrAccount as String] as? String })
        }
        // Preserve access to the previous shortcut if enumeration is unavailable.
        guard let raw = session(account: "last-guest-order")?.token, let id = Int(raw), id > 0 else { return [] }
        return [id]
    }

    nonisolated static func guestIDs(in accounts: [String]) -> [Int] {
        let prefix = "guest-order-"
        let ids = accounts.compactMap { account -> Int? in
            guard account.hasPrefix(prefix), let id = Int(account.dropFirst(prefix.count)),
                  id > 0, account == prefix + String(id) else { return nil }
            return id
        }
        return Set(ids).sorted(by: >)
    }

    static func read(account: String) -> String? {
        session(account: account)?.token
    }

    @concurrent static func customerSession() async -> SavedSignIn {
        let context = LAContext()
        context.interactionNotAllowed = true
        var query = key(account: protectedAccount)
        query[kSecUseAuthenticationContext as String] = context
        query[kSecReturnAttributes as String] = true
        var attributes: CFTypeRef?
        return SavedSignIn(
            protectedStatus: SecItemCopyMatching(query as CFDictionary, &attributes),
            regularSession: session(account: customerAccount)
        )
    }

    static var canUseFaceID: Bool {
        let context = LAContext()
        return context.canEvaluatePolicy(.deviceOwnerAuthenticationWithBiometrics, error: nil)
            && context.biometryType == .faceID
    }

    @concurrent static func unlockCustomerSession() async throws -> Session {
        let context = LAContext()
        context.localizedReason = "Buka sesi masuk yang tersimpan."
        var query = key(account: protectedAccount)
        query[kSecUseAuthenticationContext as String] = context
        query[kSecReturnData as String] = true
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecUserCanceled { throw CancellationError() }
        guard status == errSecSuccess, let data = result as? Data,
              let session = try? JSONDecoder().decode(Session.self, from: data) else {
            throw AccountError.deviceUnlock
        }
        return session
    }

    static func protectCustomerSession(token: String) throws {
        guard let session = session(account: customerAccount), session.token == token,
              let access = SecAccessControlCreateWithFlags(
                  nil, kSecAttrAccessibleWhenPasscodeSetThisDeviceOnly, .userPresence, nil
              ) else { throw AccountError.keychain }
        var query = key(account: protectedAccount)
        query[kSecAttrAccessControl as String] = access
        query[kSecValueData as String] = try JSONEncoder().encode(session)
        guard SecItemAdd(query as CFDictionary, nil) == errSecSuccess else { throw AccountError.keychain }
        do {
            try remove(account: customerAccount)
        } catch {
            try? remove(account: protectedAccount)
            throw error
        }
    }

    static func unprotectCustomerSession(_ session: Session) throws {
        try store(session, account: customerAccount)
        do {
            try remove(account: protectedAccount)
        } catch {
            try? remove(account: customerAccount)
            throw error
        }
    }

    static func saveCustomerSession(_ token: String, appleUserID: String?) throws {
        try unprotectCustomerSession(Session(token: token, appleUserID: appleUserID))
    }

    static func clearCustomerSession() throws {
        try remove(account: customerAccount)
        try remove(account: protectedAccount)
    }

    static func save(_ token: String, account: String) throws {
        try store(Session(token: token, appleUserID: nil), account: account)
    }

    static func remove(account: String) throws {
        let status = SecItemDelete(key(account: account) as CFDictionary)
        guard status == errSecSuccess || status == errSecItemNotFound else { throw AccountError.keychain }
    }

    private static func store(_ session: Session, account: String) throws {
        let key = key(account: account)
        let data = try JSONEncoder().encode(session)
        let values = [
            kSecValueData as String: data,
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        ] as [String: Any]
        var status = SecItemUpdate(key as CFDictionary, values as CFDictionary)
        if status == errSecItemNotFound {
            status = SecItemAdd(key.merging(values) { _, value in value } as CFDictionary, nil)
        }
        guard status == errSecSuccess else { throw AccountError.keychain }
    }

    nonisolated private static func session(account: String) -> Session? {
        try? readSession(account: account)
    }

    // Recovery must distinguish a missing item from inaccessible or damaged data.
    nonisolated static func readSession(account: String) throws -> Session? {
        var query = key(account: account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        let status = SecItemCopyMatching(query as CFDictionary, &result)
        if status == errSecItemNotFound { return nil }
        guard status == errSecSuccess, let data = result as? Data else { throw AccountError.keychain }
        return try JSONDecoder().decode(Session.self, from: data)
    }
}

enum AccountError: LocalizedError {
    case secureRandom, keychain, deviceUnlock, provider, invalidResponse

    var errorDescription: String? {
        switch self {
        case .secureRandom: "Sesi masuk tidak dapat dimulai. Coba lagi."
        case .keychain: "Sesi tidak dapat disimpan atau dihapus dari perangkat."
        case .deviceUnlock: "Sesi tersimpan tidak dapat dibuka. Coba lagi atau masuk dengan cara lain."
        case .provider: "Masuk dengan penyedia ini gagal. Coba lagi."
        case .invalidResponse: "Tanggapan masuk belum lengkap. Coba lagi."
        }
    }
}

enum AccountChallenge {
    static func randomHex() throws -> String {
        var bytes = [UInt8](repeating: 0, count: 32)
        guard SecRandomCopyBytes(kSecRandomDefault, bytes.count, &bytes) == errSecSuccess else {
            throw AccountError.secureRandom
        }
        return bytes.map { String(format: "%02x", $0) }.joined()
    }

    static func appleNonce(_ raw: String) -> String {
        SHA256.hash(data: Data(raw.utf8)).map { String(format: "%02x", $0) }.joined()
    }

    static func oauthChallenge(_ verifier: String) -> String {
        Data(SHA256.hash(data: Data(verifier.utf8))).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    static func oauthCode(from callback: URL, state: String) throws -> String {
        guard callback.scheme == "narita", callback.host == "auth", callback.path == "/callback",
              let items = URLComponents(url: callback, resolvingAgainstBaseURL: false)?.queryItems,
              items.filter({ $0.name == "state" }).map(\.value) == [state],
              !items.contains(where: { $0.name == "error" }) else { throw AccountError.provider }
        let codes = items.filter { $0.name == "code" }
        guard codes.count == 1, let code = codes.first?.value, !code.isEmpty else {
            throw AccountError.provider
        }
        return code
    }
}

extension Shop {
    func checkAppleSession(_ session: KeychainStore.Session?) async {
        guard let token, token == session?.token, let userID = session?.appleUserID,
              let state = try? await ASAuthorizationAppleIDProvider().credentialState(forUserID: userID),
              !Task.isCancelled, token == self.token,
              state == .revoked || state == .notFound else { return }
        let _: EmptyResponse? = try? await request("/api/v1/auth/logout", method: "POST")
        guard token == self.token else { return }
        self.token = nil
        try? KeychainStore.clearCustomerSession()
    }
}
