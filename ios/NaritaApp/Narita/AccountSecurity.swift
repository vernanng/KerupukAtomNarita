import AuthenticationServices
import CryptoKit
import Foundation
import Security

enum KeychainStore {
    nonisolated struct Session: Codable {
        let token: String
        let appleUserID: String?
    }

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

    static func read(account: String) -> String? {
        session(account: account)?.token
    }

    @concurrent static func customerSession() async -> Session? {
        session(account: "customer-session")
    }

    static func save(_ token: String?, account: String = "customer-session") throws {
        try save(token, appleUserID: nil, account: account)
    }

    static func save(_ token: String?, appleUserID: String?) throws {
        try save(token, appleUserID: appleUserID, account: "customer-session")
    }

    private static func save(_ token: String?, appleUserID: String?, account: String) throws {
        let key = key(account: account)
        guard let token else {
            let status = SecItemDelete(key as CFDictionary)
            guard status == errSecSuccess || status == errSecItemNotFound else {
                throw AccountError.keychain
            }
            return
        }

        let data = try JSONEncoder().encode(Session(token: token, appleUserID: appleUserID))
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
        var query = key(account: account)
        query[kSecReturnData as String] = true
        query[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        guard SecItemCopyMatching(query as CFDictionary, &result) == errSecSuccess,
              let data = result as? Data else { return nil }
        return try? JSONDecoder().decode(Session.self, from: data)
    }
}

enum AccountError: LocalizedError {
    case secureRandom, keychain, provider, invalidResponse

    var errorDescription: String? {
        switch self {
        case .secureRandom: "Sesi masuk tidak dapat dimulai. Coba lagi."
        case .keychain: "Sesi tidak dapat disimpan atau dihapus dari perangkat."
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
        try? KeychainStore.save(nil)
    }
}
