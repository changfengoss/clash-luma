import UIKit
import UniformTypeIdentifiers

/// Read the user-selected document in place. No bookmark, URL or plaintext
/// copy is saved in the shared container. The UI still requires review.
@MainActor
final class ImportPicker: NSObject, UIDocumentPickerDelegate {
    private var pending: CheckedContinuation<String, Never>?
    private weak var picker: UIDocumentPickerViewController?
    private var deadline: Task<Void, Never>?
    private var reading: Task<Void, Never>?
    private var backup = false

    func open(backup: Bool, from host: UIViewController) async -> String {
        guard LocalAccess.accepted(), pending == nil, host.presentedViewController == nil else {
            return #"{"error":"请先完成当前操作"}"#
        }
        self.backup = backup
        // Many providers expose .luma and .yaml as generic data.
        let panel = UIDocumentPickerViewController(forOpeningContentTypes: [.data], asCopy: false)
        panel.allowsMultipleSelection = false
        panel.delegate = self
        picker = panel
        return await withCheckedContinuation { continuation in
            pending = continuation
            deadline = Task { @MainActor [weak self] in
                do { try await Task.sleep(nanoseconds: 75_000_000_000) } catch { return }
                self?.cancel()
            }
            host.present(panel, animated: true)
        }
    }

    func cancel() {
        picker?.dismiss(animated: true)
        finish(#"{"cancelled":true}"#)
    }

    private func finish(_ result: String) {
        deadline?.cancel()
        deadline = nil
        reading?.cancel()
        reading = nil
        picker = nil
        let continuation = pending
        pending = nil
        continuation?.resume(returning: result)
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        if controller === picker { finish(#"{"cancelled":true}"#) }
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        guard controller === picker, pending != nil, reading == nil else { return }
        guard urls.count == 1, let url = urls.first, url.isFileURL, LocalAccess.accepted() else {
            finish(#"{"error":"请选择一个本地文件"}"#)
            return
        }
        let isBackup = backup
        reading = Task { @MainActor [weak self] in
            let result = await Task.detached(priority: .userInitiated) {
                Self.read(url, backup: isBackup)
            }.value
            guard !Task.isCancelled else { return }
            self?.finish(LocalAccess.accepted() ? result : #"{"cancelled":true}"#)
        }
    }

    private nonisolated static func read(_ url: URL, backup: Bool) -> String {
        let access = url.startAccessingSecurityScopedResource()
        defer { if access { url.stopAccessingSecurityScopedResource() } }
        let limit = (backup ? 11 : 2) * 1024 * 1024
        var result = #"{"error":"文件不可读，请选择 UTF-8 文本文件"}"#
        var failure: NSError?
        NSFileCoordinator().coordinate(readingItemAt: url, options: [], error: &failure) { file in
            do {
                let meta = try file.resourceValues(forKeys: [.isRegularFileKey, .isSymbolicLinkKey])
                guard meta.isRegularFile == true, meta.isSymbolicLink != true else { return }
                let handle = try FileHandle(forReadingFrom: file)
                defer { try? handle.close() }
                var data = Data()
                while let chunk = try handle.read(upToCount: min(65536, limit + 1 - data.count)), !chunk.isEmpty {
                    data.append(chunk)
                    if data.count > limit {
                        result = backup ? #"{"error":"备份文件不能超过 11 MiB"}"# : #"{"error":"配置不能超过 2 MiB"}"#
                        return
                    }
                }
                if !backup && data.isEmpty {
                    result = #"{"error":"导入内容为空"}"#
                    return
                }
                guard !data.isEmpty, !data.contains(0), let text = String(data: data, encoding: .utf8) else { return }
                let payload: [String: Any] = ["ok": true, (backup ? "data" : "yaml"): text]
                result = String(decoding: try JSONSerialization.data(withJSONObject: payload), as: UTF8.self)
            } catch { return }
        }
        return result
    }
}
