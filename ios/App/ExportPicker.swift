import UIKit

@MainActor
final class ExportPicker: NSObject, UIDocumentPickerDelegate {
    private var pending: CheckedContinuation<String, Never>?
    private weak var picker: UIDocumentPickerViewController?
    private var scratch: URL?
    private var timeout: Task<Void, Never>?

    func save(_ text: String, csv: Bool, from host: UIViewController) async -> String {
        guard pending == nil, host.presentedViewController == nil, LocalAccess.accepted() else {
            return #"{"error":"请先完成文件选择"}"#
        }
        let file = FileManager.default.temporaryDirectory.appendingPathComponent("Luma-" + UUID().uuidString)
            .appendingPathExtension(csv ? "csv" : "luma")
        do {
            try Data(text.utf8).write(to: file, options: [.atomic, .completeFileProtection])
        } catch { return #"{"error":"无法创建导出文件"}"# }
        scratch = file
        let panel = UIDocumentPickerViewController(forExporting: [file], asCopy: true)
        picker = panel
        panel.delegate = self
        return await withCheckedContinuation { continuation in
            pending = continuation
            timeout = Task { @MainActor [weak self] in
                do { try await Task.sleep(nanoseconds: 75_000_000_000) } catch { return }
                self?.cancel()
            }
            host.present(panel, animated: true)
        }
    }
    func cancel() {
        picker?.dismiss(animated: true)
        finish(false)
    }
    private func finish(_ saved: Bool) {
        timeout?.cancel()
        timeout = nil
        if let scratch = scratch { try? FileManager.default.removeItem(at: scratch) }
        scratch = nil
        picker = nil
        let continuation = pending
        pending = nil
        continuation?.resume(returning: saved ? #"{"ok":true}"# : #"{"cancelled":true}"#)
    }
    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        if controller === picker { finish(false) }
    }
    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        if controller === picker { finish(!urls.isEmpty) }
    }
}
