import Foundation
import NetworkExtension
import Network
import Mobile

final class PacketTunnelProvider: NEPacketTunnelProvider {
    private let control = DispatchQueue(label: "app.luma.tunnel")
    private let writer = DispatchQueue(label: "app.luma.packets")
    private var session: UUID?
    // Only the control queue mutates path and session state. Do not use a
    // request to a third-party site to decide whether a path is available.
    private var monitor: NWPathMonitor?
    private var previousPath: Network.NWPath?
    private var scheduled: DispatchWorkItem?
    private var revision: UInt64 = 0
    private var sleeping = false
    private var phase = "online"
    private var refreshes = 0
    private var widgetWaiting: Bool?
    private var widgetDate = Date.distantPast

    // On the tunnel queue, coalesce identical updates. No background timer.
    private func updateWidget() {
        guard session != nil, !sleeping, phase == "online" || phase == "offline" else { return }
        let waiting = phase == "offline"
        let elapsed = Date().timeIntervalSince(widgetDate)
        guard widgetWaiting != waiting || elapsed >= WidgetStatus.lifetime / 2 || elapsed < 0 else { return }
        widgetWaiting = waiting
        widgetDate = Date()
        WidgetStatus.publish(true, waiting: waiting)
    }

    private func cancelRefresh() {
        revision &+= 1
        scheduled?.cancel()
        scheduled = nil
    }

    private func reportTransport() {
        guard let path = previousPath, path.status == .satisfied else { return }
        let kinds = [(NWInterface.InterfaceType.wifi, "wifi"), (.cellular, "cellular"), (.wiredEthernet, "wired")]
        let active = kinds.filter { path.usesInterfaceType($0.0) }
        MobileSetTransport(active.count == 1 ? active[0].1 : "")
    }

    private func refresh(_ token: UUID) {
        cancelRefresh()
        guard !sleeping, session == token else { return }
        guard previousPath?.status == .satisfied else {
            MobileNetworkUnavailable()
            phase = "offline"
            updateWidget()
            return
        }
        // Invalidate old-path results before the debounce window starts.
        MobileNetworkUnavailable()
        phase = "refreshing"
        let generation = revision
        let work = DispatchWorkItem { [weak self] in
            guard let self = self, self.session == token, self.revision == generation else { return }
            MobileNetworkChanged()
            self.reportTransport()
            self.refreshes += 1
            self.phase = "online"
            self.updateWidget()
            self.scheduled = nil
        }
        scheduled = work
        control.asyncAfter(deadline: .now() + .milliseconds(600), execute: work)
    }

    private func watchNetwork(_ token: UUID) {
        let watcher = NWPathMonitor()
        monitor = watcher
        previousPath = nil
        sleeping = false
        phase = "online"
        refreshes = 0
        watcher.pathUpdateHandler = { [weak self] path in
            guard let self = self, self.session == token else { return }
            let old = self.previousPath
            self.previousPath = path
            MobileSetWifiReady(path.status == .satisfied && path.usesInterfaceType(.wifi) && !path.isExpensive && !path.isConstrained)
            if old == nil && path.status == .satisfied && self.phase == "online" && !self.sleeping {
                self.phase = "online"
                self.reportTransport()
                return
            }
            if old != path { self.refresh(token) }
        }
        watcher.start(queue: control)
    }

    override func sleep(completionHandler: @escaping () -> Void) {
        control.async {
            self.sleeping = true
            self.cancelRefresh()
            if self.session != nil { MobileNetworkUnavailable() }
            completionHandler()
        }
    }

    override func wake() {
        control.async {
            self.sleeping = false
            if let token = self.session { self.refresh(token) }
        }
    }

    private func endSession() {
        widgetWaiting = nil
        WidgetStatus.publish(false)
        session = nil
        cancelRefresh()
        monitor?.cancel()
        monitor = nil
        previousPath = nil
        MobileStop()
    }

    override func startTunnel(options: [String: NSObject]?, completionHandler: @escaping (Error?) -> Void) {
        let settings = NEPacketTunnelNetworkSettings(tunnelRemoteAddress: "10.63.0.2")
        let v4 = NEIPv4Settings(addresses: ["10.63.0.1"], subnetMasks: ["255.255.255.252"])
        v4.includedRoutes = [.default()]
        settings.ipv4Settings = v4
        let v6 = NEIPv6Settings(addresses: ["fd63:1::1"], networkPrefixLengths: [126])
        v6.includedRoutes = [.default()]
        settings.ipv6Settings = v6
        let dns = NEDNSSettings(servers: ["10.63.0.2"])
        dns.matchDomains = [""]
        settings.dnsSettings = dns
        settings.mtu = 1400
        control.async {
            do {
                guard self.session == nil else { throw LumaError.transition }
                try configureEngine()
                var error: NSError?
                guard MobileStartPackets(&error) else {
                    throw error ?? NSError(domain: "Luma", code: 2)
                }
                let token = UUID()
                self.session = token
                self.setTunnelNetworkSettings(settings) { error in
                    self.control.async {
                        guard self.session == token else {
                            completionHandler(LumaError.transition)
                            return
                        }
                        if let error = error {
                            MobileStop()
                            self.session = nil
                            completionHandler(error)
                            return
                        }
                        self.watchNetwork(token)
                        self.updateWidget()
                        self.read(token)
                        let serial = MobilePacketSession()
                        self.writer.async {
                            var rejected = 0
                            while let data = MobileOutputBatch(serial), !data.isEmpty {
                                if autoreleasepool(invoking: { self.writeBatch(data, session: serial) }) {
                                    rejected = 0
                                } else {
                                    rejected += 1
                                    // Stop a persistently broken packet flow, without
                                    // leaving an apparently working VPN in the UI.
                                    if rejected >= 8 {
                                        self.control.async {
                                            guard self.session == token else { return }
                                            self.endSession()
                                            self.cancelTunnelWithError(LumaError.unavailable)
                                        }
                                        return
                                    }
                                }
                            }
                        }
                        completionHandler(nil)
                    }
                }
            } catch { completionHandler(error) }
        }
    }

    // Never forward a partial frame or packets belonging to a previous tunnel.
    private func writeBatch(_ data: Data, session: Int64) -> Bool {
        var frames = [Data]()
        var families = [NSNumber]()
        var cursor = data.startIndex
        while cursor < data.endIndex {
            guard data.endIndex - cursor >= 3, frames.count < 16 else { return false }
            let count = Int(data[cursor]) * 256 + Int(data[cursor + 1])
            cursor += 2
            let version = data[cursor] >> 4
            guard version == 4 || version == 6, count >= (version == 6 ? 40 : 20),
                  count <= 1400, count <= data.endIndex - cursor else { return false }
            frames.append(data[cursor..<(cursor + count)])
            families.append(NSNumber(value: version == 6 ? AF_INET6 : AF_INET))
            cursor += count
        }
        guard !frames.isEmpty, MobilePacketSession() == session else { return false }
        return packetFlow.writePackets(frames, withProtocols: families)
    }

    private func read(_ token: UUID) {
        packetFlow.readPackets { [weak self] packets, _ in
            guard let self = self else { return }
            self.control.async {
                guard self.session == token else { return }
                for packet in packets { MobileInput(packet) }
                self.read(token)
            }
        }
    }

    override func handleAppMessage(_ messageData: Data, completionHandler: ((Data?) -> Void)?) {
        guard let request = String(data: messageData, encoding: .utf8),
              let object = try? JSONSerialization.jsonObject(with: messageData) as? [String: Any],
              let action = object["action"] as? String,
              ["sceneApply", "sceneSave", "sceneDelete", "scenePause", "dnsLog", "dnsQuery", "dnsClear", "dnsCapture", "dnsFlush", "state", "mode", "select", "delay", "favorite", "monitor", "diagnose", "privacyCheck", "nodeSummary", "nodeInfo", "nodeLabel", "bulkFavorite", "batch", "subsetBatch", "cancelBatch", "speed", "cancelSpeed", "usageReport", "exportUsage", "budget", "layout", "exitCheck", "matchImport", "connections", "disconnect", "disconnectAll", "resourceList", "resourceUpdate", "geoList", "geoFetch", "geoPolicy", "geoStatus", "geoPause"].contains(action)
        else { completionHandler?(nil); return }
        // A long-running delay test must not block packet ingestion.
        control.async {
            guard let token = self.session, LocalAccess.accepted() else {
                completionHandler?(nil)
                return
            }
            DispatchQueue.global(qos: .utility).async {
                let data = Data(MobileCall(request).utf8)
                self.control.async {
                    guard self.session == token else { completionHandler?(nil); return }
                    if action == "state",
                       var fields = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                        self.updateWidget()
                        fields["vpnPhase"] = self.phase
                        fields["refreshes"] = self.refreshes
                        completionHandler?(try? JSONSerialization.data(withJSONObject: fields))
                    } else {
                        completionHandler?(data)
                    }
                }
            }
        }
    }

    override func stopTunnel(with reason: NEProviderStopReason, completionHandler: @escaping () -> Void) {
        control.async {
            self.endSession()
            self.writer.async { completionHandler() }
        }
    }
}
