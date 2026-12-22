import Foundation

public protocol HistoryStoring: Sendable {
    func load() -> HistoryLog
    func save(_ log: HistoryLog) throws
}

/// Persists the local history log at
/// `~/Library/Application Support/StoraClaim/history.json`.
public struct FileHistoryStore: HistoryStoring {
    public let fileURL: URL

    public init(directory: URL = ReportStore.defaultDirectory) {
        self.fileURL = directory.appendingPathComponent("history.json")
    }

    public init(fileURL: URL) {
        self.fileURL = fileURL
    }

    public func load() -> HistoryLog {
        guard let data = try? Data(contentsOf: fileURL) else { return HistoryLog() }
        guard let log = try? StoraClaimJSON.decoder().decode(HistoryLog.self, from: data),
              log.version == 1
        else {
            return HistoryLog()
        }
        return log
    }

    public func save(_ log: HistoryLog) throws {
        let directory = fileURL.deletingLastPathComponent()
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let data = try StoraClaimJSON.encoder().encode(log)
        try data.write(to: fileURL, options: .atomic)
    }
}

public protocol HistoryProviding: Sendable {
    var trashDirectory: URL { get }
    func loadHistory(now: Date) -> [HistorySession]
    func markRestored(session: String, at date: Date)
}

/// Merges manifests currently in the trash directory with a persistent local
/// log. Manifests carry the truth for undoable entries; the log preserves
/// sessions after their trash folder is restored or permanently purged.
public struct ActionHistoryStore: HistoryProviding {
    public let trashDirectory: URL
    private let sessionLoader: any SessionLoading
    private let logStore: any HistoryStoring
    private let fileExists: @Sendable (String) -> Bool

    public init(
        sessionLoader: any SessionLoading = SessionStore(),
        logStore: any HistoryStoring = FileHistoryStore(),
        fileExists: @escaping @Sendable (String) -> Bool = { FileManager.default.fileExists(atPath: $0) }
    ) {
        self.sessionLoader = sessionLoader
        self.logStore = logStore
        self.fileExists = fileExists
        self.trashDirectory = sessionLoader.trashDirectory
    }

    public func loadHistory(now: Date) -> [HistorySession] {
        var log = logStore.load()
        let original = log
        let manifests = sessionLoader.loadSessions()
        let liveIDs = Set(manifests.map(\.session))

        for manifest in manifests {
            if let index = log.sessions.firstIndex(where: { $0.session == manifest.session }) {
                if log.sessions[index].manifest != manifest {
                    log.sessions[index].manifest = manifest
                }
                if log.sessions[index].missingSince != nil {
                    log.sessions[index].missingSince = nil
                }
            } else {
                log.sessions.append(HistorySessionRecord(manifest: manifest))
            }
        }

        for index in log.sessions.indices where !liveIDs.contains(log.sessions[index].session) {
            if log.sessions[index].missingSince == nil {
                log.sessions[index].missingSince = now
            }
        }

        if log != original {
            try? logStore.save(log)
        }

        return deriveSessions(from: log, liveIDs: liveIDs)
    }

    public func markRestored(session: String, at date: Date) {
        var log = logStore.load()
        guard let index = log.sessions.firstIndex(where: { $0.session == session }) else { return }
        log.sessions[index].restoredAt = date
        try? logStore.save(log)
    }

    private func deriveSessions(from log: HistoryLog, liveIDs: Set<String>) -> [HistorySession] {
        log.sessions
            .map { record -> HistorySession in
                let isLive = liveIDs.contains(record.manifest.session)
                let entries = record.manifest.entries.map { entry in
                    HistoryEntry(
                        entry: entry,
                        status: classify(entry, isLive: isLive, restoredAt: record.restoredAt)
                    )
                }
                return HistorySession(
                    session: record.manifest.session,
                    created: record.manifest.created,
                    entries: entries,
                    restoredAt: record.restoredAt,
                    missingSince: record.missingSince
                )
            }
            .sorted { lhs, rhs in
                if lhs.created != rhs.created { return lhs.created > rhs.created }
                return lhs.session > rhs.session
            }
    }

    private func classify(
        _ entry: ManifestEntry,
        isLive: Bool,
        restoredAt: Date?
    ) -> HistoryEntryStatus {
        switch entry.outcome {
        case "trashed":
            if isLive, !entry.trash.isEmpty, fileExists(entry.trash) {
                return .undoable
            }
            if restoredAt != nil {
                return .restored
            }
            if fileExists(entry.path) {
                return .restored
            }
            return .deleted
        case "deleted":
            return .deleted
        case "compacted":
            return .compacted
        case "failed":
            return .failed
        case "skipped":
            return .skipped
        default:
            return .skipped
        }
    }
}
