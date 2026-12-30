import Foundation
import WidgetKit

// A last observation, never a live connection claim. Keep the old boolean
// readable across upgrades and never persist a node, address or network name.
struct WidgetStatus: Codable {
    static let kind = "app.luma.network"
    static let lifetime: TimeInterval = 1800
    let connected: Bool
    let updated: Date
    let waiting: Bool?

    func label(at date: Date, zh: Bool) -> String {
        let age = date.timeIntervalSince(updated)
        guard age >= -60, age < Self.lifetime else {
            return zh ? "状态已过期，点按查看" : "Status expired · Open Luma"
        }
        if waiting == true { return zh ? "上次状态 · 等待网络" : "Last seen waiting for network" }
        if connected { return zh ? "上次状态 · 已连接" : "Last seen connected" }
        return zh ? "上次状态 · 已断开" : "Last seen disconnected"
    }

    private static var root: URL? {
        guard let id = Bundle.main.object(forInfoDictionaryKey: "LumaGroup") as? String else { return nil }
        return FileManager.default.containerURL(forSecurityApplicationGroupIdentifier: id)
    }
    static var chinese: Bool {
        if let file = root?.appendingPathComponent("ui-language"),
           let language = try? String(contentsOf: file, encoding: .utf8), ["zh","en"].contains(language) {
            return language == "zh"
        }
        return Locale.preferredLanguages.first?.hasPrefix("zh") ?? true
    }

    private static var url: URL? { root?.appendingPathComponent("widget-status.json") }

    static func read() -> WidgetStatus? {
        guard let file = url, let data = try? Data(contentsOf: file) else { return nil }
        return try? JSONDecoder().decode(WidgetStatus.self, from: data)
    }

    static func reload() { WidgetCenter.shared.reloadTimelines(ofKind: kind) }

    static func clear() {
        if let file = url { try? FileManager.default.removeItem(at: file) }
        reload()
    }

    static func publish(_ value: Bool, waiting: Bool = false) {
        let record = WidgetStatus(connected: value, updated: Date(), waiting: waiting)
        guard let file = url, let data = try? JSONEncoder().encode(record) else { return }
        do {
            try data.write(to: file, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
            reload()
        } catch { /* The widget never prevents a VPN transition. */ }
    }
}
