import UIKit
import AVFoundation
import Vision
import VisionKit

// Keep dismissal controls outside VisionKit's preview and its gesture recognizers.
// A full-screen modal has no navigation stack to handle a left-edge swipe.
@MainActor
final class QRScannerScreen: UIViewController, UIGestureRecognizerDelegate {
    private let preview: UIViewController
    var onCancel: (() -> Void)?

    init(preview: UIViewController) {
        self.preview = preview
        super.init(nibName: nil, bundle: nil)
        modalPresentationStyle = .fullScreen
        overrideUserInterfaceStyle = .dark
    }

    @available(*, unavailable)
    required init?(coder: NSCoder) { fatalError() }

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        let chinese = (try? LocalAccess.language()) == "zh"
        let title = UILabel()
        title.text = chinese ? "扫一扫" : "Scan QR code"
        title.textAlignment = .center
        title.font = .preferredFont(forTextStyle: .headline)
        title.adjustsFontSizeToFitWidth = true
        title.minimumScaleFactor = 0.65

        func button(_ symbol: String, _ label: String, _ id: String) -> UIButton {
            let control = UIButton(type: .system)
            control.setImage(UIImage(systemName: symbol), for: .normal)
            control.tintColor = .white
            control.accessibilityLabel = label
            control.accessibilityIdentifier = id
            control.addTarget(self, action: #selector(cancel), for: .touchUpInside)
            control.widthAnchor.constraint(equalToConstant: 48).isActive = true
            return control
        }
        let back = button("chevron.left", chinese ? "返回" : "Back", "qr.back")
        let close = button("xmark", chinese ? "关闭" : "Close", "qr.close")
        let bar = UIStackView(arrangedSubviews: [back, title, close])
        bar.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(bar)

        addChild(preview)
        let content = preview.view!
        content.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(content)
        let safe = view.safeAreaLayoutGuide
        NSLayoutConstraint.activate([
            bar.topAnchor.constraint(equalTo: safe.topAnchor),
            bar.leadingAnchor.constraint(equalTo: safe.leadingAnchor, constant: 8),
            bar.trailingAnchor.constraint(equalTo: safe.trailingAnchor, constant: -8),
            bar.heightAnchor.constraint(equalToConstant: 52),
            content.topAnchor.constraint(equalTo: bar.bottomAnchor),
            content.leadingAnchor.constraint(equalTo: view.leadingAnchor),
            content.trailingAnchor.constraint(equalTo: view.trailingAnchor),
            content.bottomAnchor.constraint(equalTo: view.bottomAnchor)
        ])
        preview.didMove(toParent: self)

        let edge = UIScreenEdgePanGestureRecognizer(target: self, action: #selector(swipedBack(_:)))
        edge.edges = .left
        edge.delegate = self
        view.addGestureRecognizer(edge)
    }

    func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer,
                           shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer) -> Bool {
        true
    }

    @objc private func swipedBack(_ pan: UIScreenEdgePanGestureRecognizer) {
        if pan.state == .ended && pan.translation(in: view).x >= 32 { cancel() }
    }

    @objc private func cancel() { onCancel?() }

    override func accessibilityPerformEscape() -> Bool {
        cancel()
        return true
    }
}

// VisionKit supplies an on-device QR-only scanner on supported iPhones and
// iPads. The picker in the editor is independent of camera permission.
@MainActor
final class QRScanner: NSObject, DataScannerViewControllerDelegate {
    private struct Candidate: Encodable {
        let code: String
        let x, y: CGFloat
    }
    private var candidates = [Candidate]()
    private var settle: Task<Void, Never>?
    private var scanner: DataScannerViewController?
    private var screen: QRScannerScreen?
    private var result: CheckedContinuation<String, Never>?
    private var timeout: Task<Void, Never>?
    private var requesting = false
    private let unavailable = #"{"error":"相机不可用，请改用选图"}"#

    func scan(from host: UIViewController) async -> String {
        guard !requesting, result == nil, DataScannerViewController.isSupported,
              host.presentedViewController == nil else { return unavailable }
        requesting = true
        defer { requesting = false }
        let deadline = ProcessInfo.processInfo.systemUptime + 75
        let granted = await AVCaptureDevice.requestAccess(for: .video)
        guard granted else { return #"{"error":"未获得相机权限，可改用选图"}"# }
        let remaining = deadline - ProcessInfo.processInfo.systemUptime
        guard remaining > 0 else { return #"{"error":"扫码超时，请重试或选图"}"# }
        guard DataScannerViewController.isAvailable, LocalAccess.accepted(),
              let scene = host.viewIfLoaded?.window?.windowScene, host.presentedViewController == nil,
              scene.activationState == .foregroundActive || scene.activationState == .foregroundInactive
        else { return unavailable }
        let camera = DataScannerViewController(recognizedDataTypes: [.barcode(symbologies: [.qr])],
            qualityLevel: .balanced, recognizesMultipleItems: true, isHighFrameRateTrackingEnabled: false,
            isPinchToZoomEnabled: true, isGuidanceEnabled: true, isHighlightingEnabled: true)
        camera.delegate = self
        let panel = QRScannerScreen(preview: camera)
        panel.onCancel = { [weak self] in self?.cancel() }
        return await withCheckedContinuation { continuation in
            result = continuation
            scanner = camera
            screen = panel
            timeout = Task { @MainActor [weak self] in
                do { try await Task.sleep(nanoseconds: UInt64(remaining * 1_000_000_000)) } catch { return }
                guard !Task.isCancelled else { return }
                self?.finish(#"{"error":"扫码超时，请重试或选图"}"#)
            }
            host.present(panel, animated: false) { [weak self, weak camera] in
                guard let self, let camera, self.scanner === camera else { return }
                do { try camera.startScanning() }
                catch { self.finish(self.unavailable) }
            }
        }
    }

    func cancel() { finish("{}") }

    private func finish(_ response: String) {
        guard let current = scanner, let panel = screen, let reply = result else { return }
        panel.onCancel = nil
        screen = nil
        result = nil
        scanner = nil
        settle?.cancel()
        settle = nil
        candidates.removeAll()
        timeout?.cancel()
        timeout = nil
        current.delegate = nil
        current.stopScanning()
        // Resume only after the presenting controller can accept another scan.
        panel.dismiss(animated: false) { reply.resume(returning: response) }
    }

    func dataScanner(_ dataScanner: DataScannerViewController, didAdd addedItems: [RecognizedItem],
                     allItems: [RecognizedItem]) {
        guard dataScanner === scanner else { return }
        let frame = dataScanner.view.bounds
        guard frame.width > 0, frame.height > 0 else { return }
        for item in allItems {
            guard candidates.count < 12, case .barcode(let barcode) = item,
                  let code = barcode.payloadStringValue?.trimmingCharacters(in: .whitespacesAndNewlines),
                  !code.isEmpty, !candidates.contains(where: { $0.code == code }) else { continue }
            let bounds = barcode.bounds
            candidates.append(Candidate(code: code,
                x: ((bounds.topLeft.x + bounds.bottomRight.x) / 2 - frame.minX) / frame.width,
                y: ((bounds.topLeft.y + bounds.bottomRight.y) / 2 - frame.minY) / frame.height))
        }
        // VisionKit can add adjacent symbols in separate callbacks. Keep the
        // window anchored to the first hit so moving the camera cannot extend it.
        guard !candidates.isEmpty, settle == nil else { return }
        settle = Task { @MainActor [weak self, weak dataScanner] in
            do { try await Task.sleep(nanoseconds: 500_000_000) } catch { return }
            guard let self, let dataScanner, self.scanner === dataScanner else { return }
            do {
                let data = try JSONEncoder().encode(["codes": self.candidates])
                self.finish(String(decoding: data, as: UTF8.self))
            } catch { self.finish(self.unavailable) }
        }
    }

    func dataScanner(_ dataScanner: DataScannerViewController,
                     becameUnavailableWithError error: DataScannerViewController.ScanningUnavailable) {
        if dataScanner === scanner { finish(unavailable) }
    }
}
