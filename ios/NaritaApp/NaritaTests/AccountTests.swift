import Foundation
import Testing
@testable import Narita

@MainActor
struct AccountTests {
    @Test func providerChallengesMatchKnownDigests() throws {
        #expect(AccountChallenge.appleNonce("abc") == "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad")
        #expect(AccountChallenge.oauthChallenge("abc") == "ungWv48Bz-pBQUDeXa4iI7ADYaOWF3qctBD_YfIAFa0")
        let nonce = try AccountChallenge.randomHex()
        #expect(nonce.count == 64)
        let onlyHexDigits = nonce.allSatisfy(\.isHexDigit)
        #expect(onlyHexDigits)
    }

    @Test func oauthCallbackRequiresMatchingStateAndSingleCode() throws {
        let good = try #require(URL(string: "narita://auth/callback?state=client&code=session"))
        #expect(try AccountChallenge.oauthCode(from: good, state: "client") == "session")
        for path in [
            "narita://auth/callback?state=other&code=session",
            "narita://auth/callback?state=client&state=other&code=session",
            "narita://auth/callback?state=client&code=session&code=other",
            "narita://auth/callback?state=client&code=session&error=denied",
            "narita://orders/callback?state=client&code=session"
        ] {
            let callback = try #require(URL(string: path))
            #expect(throws: AccountError.self) {
                try AccountChallenge.oauthCode(from: callback, state: "client")
            }
        }
    }
}

extension AccountTests {
    @Test func passwordCountsUnicodeScalarsAndUtf8Bytes() {
        #expect(passwordIssue("x", minimum: 0) == nil)
        for minimum in [8, 15] {
            #expect(passwordIssue(String(repeating: "🙂", count: minimum - 1), minimum: minimum) != nil)
            #expect(passwordIssue(String(repeating: "🙂", count: minimum), minimum: minimum) == nil)
        }
        let limit = String(repeating: "🙂", count: 256)
        #expect(passwordIssue(limit, minimum: 8) == nil)
        #expect(passwordIssue(limit + "x", minimum: 0) != nil)
    }
}
