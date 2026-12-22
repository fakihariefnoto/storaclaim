import Foundation
import Testing
@testable import StoraClaimCore

func fixtureData(_ name: String) throws -> Data {
    let url = try #require(
        Bundle.module.url(forResource: name, withExtension: "json", subdirectory: "Fixtures"),
        "missing fixture \(name).json"
    )
    return try Data(contentsOf: url)
}

func fixtureReport() throws -> ScanReport {
    try ScanReport.decode(from: try fixtureData("scan-v1"))
}

final class MockProcessRunner: ProcessRunning, @unchecked Sendable {
    private let lock = NSLock()
    private var storedRequests: [ProcessRequest] = []
    private let handler: @Sendable (ProcessRequest) throws -> ProcessResult

    init(handler: @escaping @Sendable (ProcessRequest) throws -> ProcessResult) {
        self.handler = handler
    }

    var requests: [ProcessRequest] {
        lock.withLock { storedRequests }
    }

    func run(_ request: ProcessRequest) async throws -> ProcessResult {
        lock.withLock { storedRequests.append(request) }
        return try handler(request)
    }
}

final class InMemoryReportStore: ReportStoring, @unchecked Sendable {
    private let lock = NSLock()
    private var stored: StoredReport?

    init(initial: StoredReport? = nil) {
        self.stored = initial
    }

    func load() -> StoredReport? {
        lock.withLock { stored }
    }

    func save(_ report: ScanReport, fetchedAt: Date) throws {
        lock.withLock {
            stored = StoredReport(report: report, fetchedAt: fetchedAt)
        }
    }
}

final class InMemoryPreferences: PreferencesStoring, @unchecked Sendable {
    private let lock = NSLock()
    private var stored: Preferences

    init(_ preferences: Preferences = Preferences()) {
        self.stored = preferences
    }

    func load() -> Preferences {
        lock.withLock { stored }
    }

    func save(_ preferences: Preferences) {
        lock.withLock { stored = preferences }
    }
}

struct FixedLocator: BinaryLocating {
    let url: URL?

    func locate(runner: any ProcessRunning) async -> URL? {
        url
    }
}

final class StubHistoryProvider: HistoryProviding, @unchecked Sendable {
    let trashDirectory: URL
    private let lock = NSLock()
    private var stored: [HistorySession]
    private var restoredCalls: [String] = []

    init(
        history: [HistorySession] = [],
        trashDirectory: URL = URL(fileURLWithPath: "/tmp/StoraClaimTestTrash")
    ) {
        self.trashDirectory = trashDirectory
        self.stored = history
    }

    var markRestoredCalls: [String] {
        lock.withLock { restoredCalls }
    }

    func loadHistory(now: Date) -> [HistorySession] {
        lock.withLock { stored }
    }

    func markRestored(session: String, at date: Date) {
        lock.withLock {
            restoredCalls.append(session)
        }
    }
}

final class MutableSessionLoader: SessionLoading, @unchecked Sendable {
    let trashDirectory: URL
    private let lock = NSLock()
    private var manifests: [SessionManifest]

    init(
        trashDirectory: URL = URL(fileURLWithPath: "/tmp/StoraClaimTestTrash"),
        manifests: [SessionManifest] = []
    ) {
        self.trashDirectory = trashDirectory
        self.manifests = manifests
    }

    func loadSessions() -> [SessionManifest] {
        lock.withLock { manifests }
    }

    func set(_ manifests: [SessionManifest]) {
        lock.withLock { self.manifests = manifests }
    }
}

final class InMemoryHistoryLogStore: HistoryStoring, @unchecked Sendable {
    private let lock = NSLock()
    private var log: HistoryLog

    init(_ log: HistoryLog = HistoryLog()) {
        self.log = log
    }

    func load() -> HistoryLog {
        lock.withLock { log }
    }

    func save(_ log: HistoryLog) throws {
        lock.withLock { self.log = log }
    }
}

final class PathExistence: @unchecked Sendable {
    private let lock = NSLock()
    private var paths: Set<String>

    init(_ paths: Set<String> = []) {
        self.paths = paths
    }

    func contains(_ path: String) -> Bool {
        lock.withLock { paths.contains(path) }
    }

    func add(_ path: String) {
        lock.withLock { _ = paths.insert(path) }
    }

    func remove(_ path: String) {
        lock.withLock { _ = paths.remove(path) }
    }
}

func makeManifest(
    session: String,
    created: Date = Date(timeIntervalSince1970: 1_800_000_000),
    entries: [ManifestEntry]
) -> SessionManifest {
    SessionManifest(version: 1, session: session, created: created, entries: entries)
}

func makeEntry(
    id: String = "a1b2c3d4e5f6",
    ruleID: String = "test.rule",
    path: String = "/Users/test/cache",
    trash: String = "/Users/test/.Trash/StoraClaim/20261222-000000/Users/test/cache",
    bytes: Int64 = 1024,
    action: String = "delete",
    risk: String = "safe",
    outcome: String = "trashed",
    error: String? = nil
) -> ManifestEntry {
    ManifestEntry(
        id: id,
        ruleID: ruleID,
        path: path,
        trash: trash,
        bytes: bytes,
        action: action,
        risk: risk,
        outcome: outcome,
        error: error
    )
}
