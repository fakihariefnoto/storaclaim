import Foundation

/// Persisted log merged with live trash manifests so history survives purges
/// and restores.
public struct HistoryLog: Codable, Sendable, Equatable {
    public var version: Int
    public var sessions: [HistorySessionRecord]

    public init(version: Int = 1, sessions: [HistorySessionRecord] = []) {
        self.version = version
        self.sessions = sessions
    }
}

public struct HistorySessionRecord: Codable, Sendable, Equatable, Identifiable {
    public var manifest: SessionManifest
    public var restoredAt: Date?
    public var missingSince: Date?

    public var id: String { manifest.session }
    public var session: String { manifest.session }

    public init(
        manifest: SessionManifest,
        restoredAt: Date? = nil,
        missingSince: Date? = nil
    ) {
        self.manifest = manifest
        self.restoredAt = restoredAt
        self.missingSince = missingSince
    }
}

public enum HistoryEntryStatus: String, Codable, Sendable, Equatable {
    /// Still present in StoraClaim trash and restorable.
    case undoable
    /// Moved back to its original path.
    case restored
    /// Permanently removed from trash, or reported deleted by the CLI.
    case deleted
    /// Compacted in place; no trash copy exists.
    case compacted
    /// Clean failed for this entry.
    case failed
    /// Not acted on by the CLI.
    case skipped
}

public struct HistoryEntry: Equatable, Sendable, Identifiable {
    public let entry: ManifestEntry
    public let status: HistoryEntryStatus

    public init(entry: ManifestEntry, status: HistoryEntryStatus) {
        self.entry = entry
        self.status = status
    }

    public var id: String {
        entry.id.isEmpty ? entry.path : entry.id + "|" + entry.path
    }

    public var path: String { entry.path }
    public var bytes: Int64 { entry.bytes }
    public var risk: String { entry.risk }
    public var isUndoable: Bool { status == .undoable }
}

public enum HistorySessionStatus: Equatable, Sendable {
    case undoable(restorable: Int, total: Int)
    case restored
    case deleted
    case compacted
    case failed
    case skipped

    /// Session appears under the "Deleted" filter.
    public var isDeletedBucket: Bool {
        self == .deleted || self == .compacted
    }
}

public struct HistorySession: Equatable, Sendable, Identifiable {
    public let session: String
    public let created: Date
    public let entries: [HistoryEntry]
    public let restoredAt: Date?
    public let missingSince: Date?

    public init(
        session: String,
        created: Date,
        entries: [HistoryEntry],
        restoredAt: Date? = nil,
        missingSince: Date? = nil
    ) {
        self.session = session
        self.created = created
        self.entries = entries
        self.restoredAt = restoredAt
        self.missingSince = missingSince
    }

    public var id: String { session }

    /// True while the session manifest still exists in the trash directory.
    public var isLive: Bool { missingSince == nil }

    public var undoableEntries: [HistoryEntry] {
        entries.filter { $0.status == .undoable }
    }

    public var undoableCount: Int { undoableEntries.count }

    public var undoableBytes: Int64 {
        undoableEntries.reduce(0) { $0 + $1.bytes }
    }

    public var restoredCount: Int { count(where: .restored) }
    public var deletedCount: Int { count(where: .deleted) }
    public var compactedCount: Int { count(where: .compacted) }
    public var failedCount: Int { count(where: .failed) }
    public var skippedCount: Int { count(where: .skipped) }

    /// Bytes the clean session moved or compacted.
    public var reclaimedBytes: Int64 {
        entries
            .filter { ["trashed", "deleted", "compacted"].contains($0.entry.outcome) }
            .reduce(0) { $0 + $1.bytes }
    }

    public var reclaimedCount: Int {
        entries.filter { ["trashed", "deleted", "compacted"].contains($0.entry.outcome) }.count
    }

    /// Highest-priority state for the session badge.
    public var status: HistorySessionStatus {
        if undoableCount > 0 {
            return .undoable(restorable: undoableCount, total: entries.count)
        }
        if deletedCount > 0 {
            return .deleted
        }
        if compactedCount > 0 {
            return .compacted
        }
        if restoredCount > 0 {
            return .restored
        }
        if failedCount > 0 {
            return .failed
        }
        return .skipped
    }

    /// True when the session has permanent deletions/compactions and nothing
    /// left to restore. Used by the "Deleted" history filter.
    public var matchesDeletedFilter: Bool {
        undoableCount == 0 && (deletedCount > 0 || compactedCount > 0)
    }

    /// Number of distinct entry statuses present, used to decide whether to
    /// show a breakdown line.
    public var distinctStatusCount: Int {
        let statuses = Set(entries.map(\.status))
        return statuses.count
    }

    private func count(where status: HistoryEntryStatus) -> Int {
        entries.filter { $0.status == status }.count
    }
}
