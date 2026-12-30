import NetworkExtension

/// The provider can disappear while iOS is switching networks. Resolve each
/// continuation exactly once, including when a late reply follows a timeout.
@MainActor
final class TunnelReply {
    private var pending: CheckedContinuation<String, Error>?
    private var deadline: Task<Void, Never>?

    func send(_ request: String, to session: NETunnelProviderSession, statusOnly: Bool) async throws -> String {
        try await withCheckedThrowingContinuation { continuation in
            pending = continuation
            deadline = Task { @MainActor in
                do { try await Task.sleep(nanoseconds: statusOnly ? 8_000_000_000 : 80_000_000_000) }
                catch { return }
                finish(nil)
            }
            do {
                try session.sendProviderMessage(Data(request.utf8)) { [weak self] data in
                    Task { @MainActor in self?.finish(data) }
                }
            } catch { finish(nil) }
        }
    }

    private func finish(_ data: Data?) {
        deadline?.cancel()
        deadline = nil
        let continuation = pending
        pending = nil
        guard let data = data, let result = String(data: data, encoding: .utf8) else {
            continuation?.resume(throwing: LumaError.unavailable)
            return
        }
        continuation?.resume(returning: result)
    }
}
