import Foundation
import Security
import Mobile

enum LumaError: Error {
    case configuration, unavailable, transition, invalidMessage
}

enum LocalAccess {
    static let revision = 3

    static func directory() throws -> URL {
        guard let group = Bundle.main.object(forInfoDictionaryKey: "LumaGroup") as? String,
              let root = FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: group)
        else { throw LumaError.configuration }
        return root
    }

    static func accepted() -> Bool {
        guard let url = try? directory().appendingPathComponent("privacy-consent"),
              let saved = try? String(contentsOf: url, encoding: .utf8) else { return false }
        return saved == String(revision)
    }

    static func language() throws -> String {
        let url = try directory().appendingPathComponent("ui-language")
        return (try? String(contentsOf: url, encoding: .utf8)) ??
            (Locale.preferredLanguages.first?.hasPrefix("zh") == true ? "zh" : "en")
    }

    static func status() throws -> String {
        let language = try language()
        let fields: [String: Any] = ["accepted": accepted(), "revision": revision,
                                     "language": language, "store": true]
        return String(decoding: try JSONSerialization.data(withJSONObject: fields), as: UTF8.self)
    }

    private static func loadKey() throws -> Data {
        guard let group = Bundle.main.object(forInfoDictionaryKey: "LumaKeyGroup") as? String
        else { throw LumaError.configuration }
        let query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrAccessGroup as String: group,
            kSecAttrService as String: "app.luma.device-profile",
            kSecAttrAccount as String: "key-v1"
        ]
        var lookup = query
        lookup[kSecReturnData as String] = true
        var item: CFTypeRef?
        let code = SecItemCopyMatching(lookup as CFDictionary, &item)
        if code == errSecSuccess, let key = item as? Data, key.count == 32 { return key }
        guard code == errSecItemNotFound else { throw LumaError.configuration }
        var key = Data(count: 32)
        let generated = key.withUnsafeMutableBytes { (ptr: UnsafeMutableRawBufferPointer) in
            SecRandomCopyBytes(kSecRandomDefault, ptr.count, ptr.baseAddress!)
        }
        guard generated == errSecSuccess else { throw LumaError.configuration }
        var add = query
        add[kSecValueData as String] = key
        add[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
        let saved = SecItemAdd(add as CFDictionary, nil)
        if saved == errSecDuplicateItem {
            guard SecItemCopyMatching(lookup as CFDictionary, &item) == errSecSuccess,
                  let existing = item as? Data, existing.count == 32 else { throw LumaError.configuration }
            return existing
        }
        guard saved == errSecSuccess else { throw LumaError.configuration }
        return key
    }

    private static let lock = NSLock()
    private static var ready = false

    static func configure() throws {
        lock.lock()
        defer { lock.unlock() }
        guard accepted() else { throw LumaError.configuration }
        if ready { return }
        var dir = try directory().appendingPathComponent("Luma", isDirectory: true)
        try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
        var metadata = URLResourceValues()
        metadata.isExcludedFromBackup = true
        try dir.setResourceValues(metadata)
        var error: NSError?
        guard MobileConfigureSecure(dir.path, try loadKey(), true, &error) else {
            throw error ?? NSError(domain: "Luma", code: 1)
        }
        ready = true
    }
}

func configureEngine() throws {
    try LocalAccess.configure()
}
