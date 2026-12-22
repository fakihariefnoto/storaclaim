import Foundation

/// One moved target inside a clean session. Mirrors `model.ManifestEntry`.
public struct ManifestEntry: Codable, Sendable, Equatable {
    public let id: String
    public let ruleID: String
    public let path: String
    public let trash: String
    public let bytes: Int64
    public let action: String
    public let risk: String
    public let kept: String?
    public let outcome: String
    public let error: String?

    enum CodingKeys: String, CodingKey {
        case id, path, trash, bytes, action, risk, kept, outcome, error
        case ruleID = "rule_id"
    }

    public init(
        id: String,
        ruleID: String,
        path: String,
        trash: String,
        bytes: Int64,
        action: String,
        risk: String,
        kept: String? = nil,
        outcome: String,
        error: String? = nil
    ) {
        self.id = id
        self.ruleID = ruleID
        self.path = path
        self.trash = trash
        self.bytes = bytes
        self.action = action
        self.risk = risk
        self.kept = kept
        self.outcome = outcome
        self.error = error
    }
}

/// Manifest written to `<trash.dir>/<session>/manifest.json` by the CLI.
public struct SessionManifest: Codable, Sendable, Equatable, Identifiable {
    public let version: Int
    public let session: String
    public let created: Date
    public let entries: [ManifestEntry]

    public var id: String { session }

    public init(version: Int = 1, session: String, created: Date, entries: [ManifestEntry]) {
        self.version = version
        self.session = session
        self.created = created
        self.entries = entries
    }

    /// Bytes actually moved into trash by this session.
    public var freed: Int64 {
        entries
            .filter { $0.outcome == "trashed" || $0.outcome == "deleted" }
            .reduce(0) { $0 + $1.bytes }
    }

    public var trashedCount: Int {
        entries.filter { $0.outcome == "trashed" || $0.outcome == "deleted" }.count
    }

    public var failedCount: Int {
        entries.filter { $0.outcome == "failed" }.count
    }

    public static func decode(from data: Data) throws -> SessionManifest {
        try StoraClaimJSON.decoder().decode(SessionManifest.self, from: data)
    }
}
