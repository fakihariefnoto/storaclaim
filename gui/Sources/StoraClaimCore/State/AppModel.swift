import Foundation
import Observation

public enum ActionState: Equatable, Sendable {
    case idle
    case running(String)
    case succeeded(String)
    case failed(String)

    public var isRunning: Bool {
        if case .running = self { return true }
        return false
    }

    public var message: String? {
        switch self {
        case .idle:
            return nil
        case .running(let message), .succeeded(let message), .failed(let message):
            return message
        }
    }
}

public enum BinaryTestResult: Equatable, Sendable {
    case success(path: String, version: String)
    case failure(String)
}

@Observable
@MainActor
public final class AppModel {
    public private(set) var report: ScanReport?
    public private(set) var lastFetchedAt: Date?
    public private(set) var isScanning = false
    public private(set) var scanError: String?
    public private(set) var resolvedBinaryPath: String?
    public private(set) var actionState: ActionState = .idle
    public private(set) var history: [HistorySession] = []
    public private(set) var preferences: Preferences

    @ObservationIgnored private let cli: StoraClaimCLI
    @ObservationIgnored private let store: any ReportStoring
    @ObservationIgnored private let historyProvider: any HistoryProviding
    @ObservationIgnored private let preferencesStore: any PreferencesStoring
    @ObservationIgnored private let locator: any BinaryLocating
    @ObservationIgnored private let now: @Sendable () -> Date
    @ObservationIgnored private var cachedBinary: URL?
    @ObservationIgnored private var scanTask: Task<Void, Never>?

    public init(
        cli: StoraClaimCLI = StoraClaimCLI(),
        store: any ReportStoring = ReportStore(),
        historyProvider: any HistoryProviding = ActionHistoryStore(),
        preferencesStore: any PreferencesStoring = UserDefaultsPreferences(),
        locator: any BinaryLocating = CLILocator(),
        now: @escaping @Sendable () -> Date = { Date() }
    ) {
        self.cli = cli
        self.store = store
        self.historyProvider = historyProvider
        self.preferencesStore = preferencesStore
        self.locator = locator
        self.now = now
        self.preferences = preferencesStore.load()
        if let cached = store.load() {
            self.report = cached.report
            self.lastFetchedAt = cached.fetchedAt
        }
    }

    public var isBusy: Bool {
        isScanning || actionState.isRunning
    }

    public var trashDirectoryPath: String {
        PathFormat.abbreviated(historyProvider.trashDirectory.path)
    }

    // MARK: - Scanning

    /// Scan on app launch / popover open when there is no cached report or
    /// the cache is older than the configured interval.
    public func refreshIfStale() async {
        guard !isScanning else { return }
        if report == nil {
            guard preferences.refreshInterval != .manual else { return }
            await scan()
            return
        }
        guard preferences.refreshInterval != .manual, let fetchedAt = lastFetchedAt else { return }
        guard now().timeIntervalSince(fetchedAt) >= preferences.refreshInterval.rawValue else { return }
        await scan()
    }

    /// Start a scan unless one is already running and wait for it to finish.
    public func scan() async {
        requestScan()
        let task = scanTask
        await task?.value
    }

    /// Start a scan in the background. Overlapping requests coalesce.
    public func requestScan() {
        guard scanTask == nil else { return }
        scanError = nil
        isScanning = true
        scanTask = Task { [weak self] in
            guard let self else { return }
            await self.performScan()
            self.isScanning = false
            self.scanTask = nil
        }
    }

    public func cancelScan() {
        scanTask?.cancel()
    }

    public func shutdown() {
        scanTask?.cancel()
    }

    private func performScan() async {
        do {
            let binary = try await resolveBinary()
            let newReport = try await cli.scan(binary: binary)
            guard !Task.isCancelled else { return }
            let stamp = now()
            report = newReport
            lastFetchedAt = stamp
            try? store.save(newReport, fetchedAt: stamp)
        } catch is CancellationError {
            return
        } catch {
            guard !Task.isCancelled else { return }
            scanError = describe(error)
        }
    }

    // MARK: - Actions

    /// Moves all safe-risk targets into the restorable trash via the CLI.
    /// Caller must have shown an explicit confirmation first.
    public func claimSafe() async {
        guard !isBusy else { return }
        guard let report, report.totals.safe > 0 else { return }
        let cli = self.cli
        await performAction(label: "Claiming safe storage…") { binary in
            let output = try await cli.cleanSafe(binary: binary)
            return Self.summary(from: output) ?? "Claimed safe storage."
        }
    }

    /// Claims one safe/review target after re-checking it against the current
    /// report. Protected, report-only, delegated and danger targets are
    /// refused here even if the UI is bypassed.
    public func claimTarget(_ target: ScanReport.Target) async {
        guard !isBusy else { return }
        guard let current = report?.targets.first(where: { $0.id == target.id }) else {
            actionState = .failed("That target is no longer in the current scan. Refresh and try again.")
            return
        }
        guard current.isClaimable else {
            actionState = .failed("This target can't be claimed from the app.")
            return
        }
        let cli = self.cli
        await performAction(label: "Claiming \(current.title)…") { binary in
            let output = try await cli.clean(binary: binary, targetID: current.id)
            return Self.summary(from: output) ?? "Claimed \(current.title)."
        }
    }

    public func restore(session: String = "latest") async {
        let cli = self.cli
        let label = session == "latest" ? "latest session" : session
        await performAction(
            label: "Restoring \(label)…",
            markRestoredSession: session == "latest" ? nil : session
        ) { binary in
            let output = try await cli.restore(binary: binary, session: session)
            return Self.summary(from: output) ?? "Restored \(label)."
        }
    }

    private func performAction(
        label: String,
        markRestoredSession: String? = nil,
        operation: (URL) async throws -> String
    ) async {
        guard !isBusy else { return }
        actionState = .running(label)
        let binary: URL
        do {
            binary = try await resolveBinary()
        } catch {
            actionState = .failed(describe(error))
            return
        }
        do {
            let message = try await operation(binary)
            if let markRestoredSession {
                historyProvider.markRestored(session: markRestoredSession, at: now())
            }
            actionState = .succeeded(message)
            await scan()
            reloadHistory()
        } catch is CancellationError {
            actionState = .idle
        } catch {
            actionState = .failed(describe(error))
        }
    }

    private static func summary(from output: CommandOutput) -> String? {
        guard let line = output.summaryLine, !line.isEmpty else { return nil }
        return line.prefix(1).uppercased() + line.dropFirst()
    }

    public func resetActionState() {
        if !actionState.isRunning {
            actionState = .idle
        }
    }

    public func clearScanError() {
        scanError = nil
    }

    // MARK: - Action history

    public func reloadHistory() {
        history = historyProvider.loadHistory(now: now())
    }

    // MARK: - Binary resolution & settings

    private func resolveBinary() async throws -> URL {
        let fileManager = FileManager.default
        if let cached = cachedBinary, fileManager.isExecutableFile(atPath: cached.path) {
            resolvedBinaryPath = cached.path
            return cached
        }
        let override = preferences.cliPathOverride.trimmingCharacters(in: .whitespacesAndNewlines)
        if !override.isEmpty {
            let expanded = (override as NSString).expandingTildeInPath
            let url = URL(fileURLWithPath: expanded)
            guard fileManager.isExecutableFile(atPath: url.path) else {
                resolvedBinaryPath = nil
                throw StoraClaimCLIError.binaryNotFound(
                    "Configured storaclaim binary is not executable: \(expanded). Update it in Settings."
                )
            }
            cachedBinary = url
            resolvedBinaryPath = url.path
            return url
        }
        guard let located = await locator.locate(runner: cli.runner) else {
            resolvedBinaryPath = nil
            throw StoraClaimCLIError.binaryNotFound(
                "storaclaim CLI not found. Install it or set the binary path in Settings."
            )
        }
        cachedBinary = located
        resolvedBinaryPath = located.path
        return located
    }

    public func setCLIPathOverride(_ path: String) {
        guard preferences.cliPathOverride != path else { return }
        var copy = preferences
        copy.cliPathOverride = path
        preferences = copy
        preferencesStore.save(copy)
        cachedBinary = nil
        resolvedBinaryPath = nil
    }

    public func setRefreshInterval(_ interval: RefreshInterval) {
        guard preferences.refreshInterval != interval else { return }
        var copy = preferences
        copy.refreshInterval = interval
        preferences = copy
        preferencesStore.save(copy)
    }

    public func setShowReclaimableInMenuBar(_ enabled: Bool) {
        guard preferences.showReclaimableInMenuBar != enabled else { return }
        var copy = preferences
        copy.showReclaimableInMenuBar = enabled
        preferences = copy
        preferencesStore.save(copy)
    }

    /// Checks that a binary path (or auto-detection, when empty) runs and
    /// returns its `storaclaim version` output.
    public func testBinary(_ path: String) async -> BinaryTestResult {
        let trimmed = path.trimmingCharacters(in: .whitespacesAndNewlines)
        let url: URL
        if trimmed.isEmpty {
            guard let located = await locator.locate(runner: cli.runner) else {
                return .failure("No storaclaim binary found in standard locations or login-shell PATH.")
            }
            url = located
        } else {
            let expanded = (trimmed as NSString).expandingTildeInPath
            url = URL(fileURLWithPath: expanded)
            guard FileManager.default.isExecutableFile(atPath: url.path) else {
                return .failure("Not an executable file: \(expanded)")
            }
        }
        do {
            let version = try await cli.version(binary: url)
            return .success(path: url.path, version: version)
        } catch {
            return .failure(describe(error))
        }
    }

    private func describe(_ error: Error) -> String {
        if let localized = error as? LocalizedError, let description = localized.errorDescription {
            return description
        }
        return error.localizedDescription
    }
}
