import UIKit
import WebKit
import NetworkExtension
import Mobile

@main
final class AppDelegate: UIResponder, UIApplicationDelegate {
    static let shortcuts = [("route", "切换节点", "Switch node", "arrow.left.arrow.right"),
                             ("actions", "快捷操作", "Quick actions", "bolt"),
                             ("scenes", "网络场景", "Network scenes", "network"),
                             ("dns", "DNS 分析", "DNS analysis", "magnifyingglass")]

    func application(_ application: UIApplication,
                     didFinishLaunchingWithOptions options: [UIApplication.LaunchOptionsKey: Any]?) -> Bool {
        Self.refreshShortcuts(application)
        return true
    }

    static func refreshShortcuts(_ application: UIApplication) {
        let zh = WidgetStatus.chinese
        application.shortcutItems = Self.shortcuts.map { item in
            UIApplicationShortcutItem(type: "luma." + item.0, localizedTitle: zh ? item.1 : item.2,
                                      localizedSubtitle: nil, icon: UIApplicationShortcutIcon(systemImageName: item.3),
                                      userInfo: nil)
        }
    }
}

final class SceneDelegate: UIResponder, UIWindowSceneDelegate {
    var window: UIWindow?
    private var panel: PanelController? { window?.rootViewController as? PanelController }

    func scene(_ scene: UIScene, willConnectTo session: UISceneSession,
               options connectionOptions: UIScene.ConnectionOptions) {
        guard let scene = scene as? UIWindowScene else { return }
        let window = UIWindow(windowScene: scene)
        window.rootViewController = PanelController()
        self.window = window
        window.makeKeyAndVisible()
        if let shortcut = connectionOptions.shortcutItem {
            _ = openShortcut(shortcut)
        } else {
            openLinks(connectionOptions.urlContexts)
        }
    }

    private func openShortcut(_ item: UIApplicationShortcutItem) -> Bool {
        guard let panel = panel,
              let shortcut = AppDelegate.shortcuts.first(where: { item.type == "luma." + $0.0 }) else { return false }
        panel.receive("luma://quick/" + shortcut.0)
        return true
    }

    private func openLinks(_ contexts: Set<UIOpenURLContext>) {
        for context in contexts {
            let url = context.url
            guard ["clash", "luma"].contains(url.scheme?.lowercased() ?? ""),
                  url.absoluteString.utf8.count <= 32768 else { continue }
            panel?.receive(url.absoluteString)
            return
        }
    }

    func scene(_ scene: UIScene, openURLContexts contexts: Set<UIOpenURLContext>) {
        openLinks(contexts)
    }

    func windowScene(_ windowScene: UIWindowScene, performActionFor shortcutItem: UIApplicationShortcutItem,
                     completionHandler: @escaping (Bool) -> Void) {
        completionHandler(openShortcut(shortcutItem))
    }

    func sceneDidBecomeActive(_ scene: UIScene) { panel?.foreground() }
    func sceneWillResignActive(_ scene: UIScene) { panel?.background() }

    func sceneDidDisconnect(_ scene: UIScene) {
        panel?.disconnect()
        window = nil
    }
}

final class PanelController: UIViewController, WKScriptMessageHandler, WKNavigationDelegate {
    private var web: WKWebView!
    private var incoming: String?
    private var active = false
    private var pageReady = false

    func receive(_ value: String) {
        incoming = value
        deliverImport()
    }
    func webView(_ webView: WKWebView, didStartProvisionalNavigation navigation: WKNavigation!) {
        pageReady = false
    }
    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        pageReady = true
        updateVisibility()
        deliverImport()
    }
    private func deliverImport() {
        guard active, pageReady, let value = incoming, web.url?.isFileURL == true else { return }
        incoming = nil
        web.callAsyncJavaScript("window.lumaReceive(value)", arguments: ["value": value],
                                in: nil, in: .page, completionHandler: nil)
    }
    private let qrScanner = QRScanner()
    private let importPicker = ImportPicker()
    private let exportPicker = ExportPicker()
    private var manager: NETunnelProviderManager?
    private var lastReload: Date?
    private var pendingReload = false
    private var providerID: String { (Bundle.main.bundleIdentifier ?? "") + ".tunnel" }
    private let state = #"{"action":"state"}"#

    private var darkPage: Bool?
    override var preferredStatusBarStyle: UIStatusBarStyle {
        guard let darkPage else { return .default }
        return darkPage ? .lightContent : .darkContent
    }

    override func viewDidLoad() {
        super.viewDidLoad()
        let config = WKWebViewConfiguration()
        config.websiteDataStore = .nonPersistent()
        config.userContentController.add(self, name: "luma")
        config.userContentController.add(self, name: "appearance")
        web = WKWebView(frame: view.bounds, configuration: config)
        web.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        web.scrollView.contentInsetAdjustmentBehavior = .never
        web.navigationDelegate = self
        view.addSubview(web)
        guard let url = Bundle.main.url(forResource: "index", withExtension: "html", subdirectory: "ui") else { return }
        web.loadFileURL(url, allowingReadAccessTo: url.deletingLastPathComponent())
        NotificationCenter.default.addObserver(self, selector: #selector(powerChanged),
            name: .NSProcessInfoPowerStateDidChange, object: nil)
        NotificationCenter.default.addObserver(self, selector: #selector(vpnChanged(_:)),
            name: .NEVPNStatusDidChange, object: nil)
    }

    @objc private func vpnChanged(_ notification: Notification) {
        guard let connection = notification.object as? NEVPNConnection else { return }
        DispatchQueue.main.async { [weak self] in
            guard let self, connection === self.manager?.connection, LocalAccess.accepted() else { return }
            if connection.status == .disconnected || connection.status == .invalid {
                self.reconcileWidget(connection)
            }
            guard self.active, self.pageReady else { return }
            self.web.evaluateJavaScript("window.lumaVPNChanged && window.lumaVPNChanged()", completionHandler: nil)
        }
    }

    private func reconcileWidget(_ connection: NEVPNConnection) {
        // Reconcile a stale snapshot after an extension is terminated by iOS.
        guard connection.status == .disconnected || connection.status == .invalid else { return }
        if WidgetStatus.read()?.connected == true { WidgetStatus.publish(false) }
    }

    @objc private func powerChanged() {
        DispatchQueue.main.async { [weak self] in
            guard self?.active == true, self?.pageReady == true else { return }
            let low = ProcessInfo.processInfo.isLowPowerModeEnabled
            self?.web.evaluateJavaScript("window.lumaPowerSaving && window.lumaPowerSaving(\(low))", completionHandler: nil)
        }
    }

    private func updateVisibility() {
        guard pageReady else { return }
        web.evaluateJavaScript("window.lumaVisibility && window.lumaVisibility(\(active))", completionHandler: nil)
        if active { powerChanged() }
    }

    func background() {
        active = false
        qrScanner.cancel()
        updateVisibility()
    }

    // A scene owns its WebKit bridge. Disconnecting it must not stop the VPN.
    func disconnect() {
        background()
        pageReady = false
        incoming = nil
        importPicker.cancel()
        exportPicker.cancel()
        NotificationCenter.default.removeObserver(self)
        web?.navigationDelegate = nil
        web?.configuration.userContentController.removeScriptMessageHandler(forName: "luma")
        web?.configuration.userContentController.removeScriptMessageHandler(forName: "appearance")
    }

    // The extension owns the VPN. Restoring a terminated WebKit process
    // reloads the local controls only, never starts a second tunnel.
    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        pageReady = false
        qrScanner.cancel()
        importPicker.cancel()
        exportPicker.cancel()
        pendingReload = true
        if active { foreground() }
    }

    func foreground() {
        active = true
        if pendingReload {
            pendingReload = false
            let interval = lastReload.map { Date().timeIntervalSince($0) } ?? 12
            lastReload = Date()
            if interval < 10 {
                let zh = (try? LocalAccess.language()) == "zh"
                let notice = UIAlertController(title: "Luma", message: zh ? "重新载入界面？" : "Reload the interface?", preferredStyle: .alert)
                notice.addAction(UIAlertAction(title: zh ? "重新载入" : "Reload", style: .default) { [weak self] _ in self?.web.reload() })
                present(notice, animated: true)
            } else {
                web.reload()
            }
        } else {
            updateVisibility()
            deliverImport()
        }
    }

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        decisionHandler(action.request.url?.isFileURL == true ? .allow : .cancel)
    }

    func userContentController(_ controller: WKUserContentController, didReceive message: WKScriptMessage) {
        guard message.frameInfo.isMainFrame, message.frameInfo.request.url?.isFileURL == true else { return }
        if message.name == "appearance", let dark = message.body as? Bool {
            darkPage = dark
            web.scrollView.backgroundColor = dark ? UIColor(red: 19/255, green: 22/255, blue: 34/255, alpha: 1)
                                                   : UIColor(red: 245/255, green: 246/255, blue: 252/255, alpha: 1)
            setNeedsStatusBarAppearanceUpdate()
            return
        }
        guard let body = message.body as? [String: Any], let id = body["id"] as? Int,
              let data = body["data"] as? String else { return }
        Task { @MainActor in
            let reply: String
            do {
                let result = try await process(data)
                if let payload = try? JSONSerialization.jsonObject(with: Data(data.utf8)) as? [String: Any],
                   let action = payload["action"] as? String, ["backup", "exportUsage"].contains(action),
                   let file = try? JSONSerialization.jsonObject(with: Data(result.utf8)) as? [String: Any],
                   let content = file["data"] as? String {
                    reply = await exportPicker.save(content, csv: action == "exportUsage", from: self)
                } else { reply = result }
            }
            catch { reply = #"{"error":"无法完成操作，请检查 VPN 权限、签名和配置。"}"# }
            _ = try? await web.callAsyncJavaScript("window.lumaReply(id, reply)",
                arguments: ["id": id, "reply": reply], in: nil, contentWorld: .page)
        }
    }

    private func loadManager() async throws -> NETunnelProviderManager {
        if let manager = manager { return manager }
        #if targetEnvironment(simulator)
        // The simulator cannot read Network Extension preferences. Keep the
        // real profile library and use an unconfigured manager for its status.
        let result = NETunnelProviderManager()
        #else
        let all = try await NETunnelProviderManager.loadAllFromPreferences()
        let result = all.first {
            ($0.protocolConfiguration as? NETunnelProviderProtocol)?.providerBundleIdentifier == providerID
        } ?? NETunnelProviderManager()
        if let manager { return manager }
        #endif
        manager = result
        reconcileWidget(result.connection)
        return result
    }

    private func process(_ body: String) async throws -> String {
        guard let object = try JSONSerialization.jsonObject(with: Data(body.utf8)) as? [String: Any],
              let action = object["action"] as? String else { throw LumaError.invalidMessage }
        if action == "privacyStatus" { return try LocalAccess.status() }
        if action == "language" {
            guard let value = object["value"] as? String, ["zh", "en"].contains(value)
                else { throw LumaError.invalidMessage }
            try value.write(to: LocalAccess.directory().appendingPathComponent("ui-language"),
                            atomically: true, encoding: .utf8)
            AppDelegate.refreshShortcuts(.shared)
            WidgetStatus.reload()
            return try LocalAccess.status()
        }
        if action == "privacyConsent" {
            guard let enabled = object["enabled"] as? Bool,
                  object["revision"] as? Int == LocalAccess.revision else { throw LumaError.invalidMessage }
            if !enabled {
                let manager = try await loadManager()
                if ![.invalid, .disconnected].contains(manager.connection.status) {
                    return #"{"error":"请先断开 VPN 再撤回同意"}"#
                }
            }
            if !enabled {
                _ = await Task.detached { MobileCall(#"{"action":"autoArchive","enabled":false}"#) }.value
            }
            if !enabled { WidgetStatus.clear() }
            let consent = enabled ? String(LocalAccess.revision) : "0"
            try consent.write(to: LocalAccess.directory().appendingPathComponent("privacy-consent"),
                              atomically: true, encoding: .utf8)
            return try LocalAccess.status()
        }
        guard LocalAccess.accepted() else { throw LumaError.configuration }
        if action == "openSupport" {
            guard let url = URL(string: "https://github.com/changfengoss/clash-luma/blob/main/SPONSORS.md"),
                  await UIApplication.shared.open(url) else { return #"{"error":"无法打开浏览器，请复制链接"}"# }
            return "{}"
        }
        if action == "refreshPolicy" {
            let url = try LocalAccess.directory().appendingPathComponent("ui-refresh")
            if let value = object["value"] {
                guard let choice = value as? String, ["auto", "normal", "reduced"].contains(choice)
                    else { throw LumaError.invalidMessage }
                try choice.write(to: url, atomically: true, encoding: .utf8)
            }
            let choice = (try? String(contentsOf: url, encoding: .utf8)) ?? "auto"
            let result: [String: Any] = ["policy": choice, "lowPower": ProcessInfo.processInfo.isLowPowerModeEnabled]
            return String(decoding: try JSONSerialization.data(withJSONObject: result), as: UTF8.self)
        }
        #if targetEnvironment(simulator)
        if action == "start" {
            return WidgetStatus.chinese
                ? #"{"error":"模拟器可导入和管理配置。请在真机上连接 VPN。"}"#
                : #"{"error":"You can import and manage profiles in the simulator. Use a physical device to connect to the VPN."}"#
        }
        #endif
        let m = try await loadManager()
        if action == "start" {
            guard [.invalid, .disconnected].contains(m.connection.status) else { throw LumaError.transition }
            // Validate the shared catalog before iOS asks to add a VPN. The
            // provider validates again, including starts from System Settings.
            let check = try await Task.detached(priority: .userInitiated) {
                try configureEngine()
                return MobileCall(#"{"action":"vpnCheck"}"#)
            }.value
            guard let result = try JSONSerialization.jsonObject(with: Data(check.utf8)) as? [String: Any],
                  result["ok"] as? Bool == true else { return check }
            guard active, LocalAccess.accepted(), [.invalid, .disconnected].contains(m.connection.status)
                else { throw LumaError.transition }
            let p = NETunnelProviderProtocol()
            p.providerBundleIdentifier = providerID
            p.serverAddress = "Luma"
            m.protocolConfiguration = p
            m.localizedDescription = "Luma"
            m.isEnabled = true
            try await m.saveToPreferences()
            try await m.loadFromPreferences()
            try m.connection.startVPNTunnel()
            try await wait(m.connection, for: .connected)
        } else if action == "stop" {
            m.connection.stopVPNTunnel()
            try await wait(m.connection, for: .disconnected)
        }
        if action == "state" {
            switch m.connection.status {
            case .connecting: return #"{"vpnTransition":"connecting"}"#
            case .disconnecting: return #"{"vpnTransition":"disconnecting"}"#
            case .reasserting: return #"{"vpnTransition":"reasserting"}"#
            default: break
            }
        }
        switch m.connection.status {
        case .connected, .reasserting:
            guard let session = m.connection as? NETunnelProviderSession else { throw LumaError.unavailable }
            guard ["sceneApply", "sceneSave", "sceneDelete", "scenePause", "dnsLog", "dnsQuery", "dnsClear", "dnsCapture", "dnsFlush", "start", "state", "mode", "select", "favorite", "delay", "monitor", "diagnose", "privacyCheck", "nodeSummary", "nodeInfo", "nodeLabel", "bulkFavorite", "batch", "subsetBatch", "cancelBatch", "speed", "cancelSpeed", "usageReport", "exportUsage", "budget", "layout", "exitCheck", "matchImport", "connections", "disconnect", "disconnectAll", "resourceList", "resourceUpdate", "geoList", "geoFetch", "geoPolicy", "geoStatus", "geoPause"].contains(action) else {
                return #"{"error":"请先断开 VPN 再管理配置"}"#
            }
            let request = action == "start" ? state : body
            return try await TunnelReply().send(request, to: session, statusOnly: action == "state")
        case .invalid, .disconnected:
            if action == "openConfigFile" || action == "pickBackup" {
                return await importPicker.open(backup: action == "pickBackup", from: self)
            }
            if action == "scanQR" { return await qrScanner.scan(from: self) }
            let request = action == "stop" ? state : body
            // Never open or decrypt the App Group catalog on the UI thread.
            let configured = m.isEnabled && m.protocolConfiguration != nil
            return try await Task.detached(priority: .userInitiated) {
                try configureEngine()
                let reply = MobileCall(request)
                guard action == "state" || action == "stop",
                      var status = try? JSONSerialization.jsonObject(with: Data(reply.utf8)) as? [String: Any]
                      else { return reply }
                status["vpnAuthorized"] = configured
                return String(decoding: try JSONSerialization.data(withJSONObject: status), as: UTF8.self)
            }.value
        default: throw LumaError.transition
        }
    }

    private func wait(_ connection: NEVPNConnection, for status: NEVPNStatus) async throws {
        for _ in 0..<150 {
            if connection.status == status { return }
            try await Task.sleep(nanoseconds: 200_000_000)
        }
        throw LumaError.transition
    }
}
