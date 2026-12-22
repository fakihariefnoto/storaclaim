import Foundation

/// Risk says what is lost if a target is reclaimed. Mirrors `model.Risk`.
public enum Risk: String, Codable, Sendable, CaseIterable {
    case safe
    case review
    case danger

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        let raw = try container.decode(String.self)
        // Unknown risk levels are treated as danger so the UI never offers them.
        self = Risk(rawValue: raw) ?? .danger
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(rawValue)
    }
}

/// Action says how bytes are reclaimed. Mirrors `model.Action`.
public enum Action: String, Codable, Sendable {
    case delete
    case compact
    case prune
    case delegate

    public init(from decoder: Decoder) throws {
        let container = try decoder.singleValueContainer()
        let raw = try container.decode(String.self)
        self = Action(rawValue: raw) ?? .delete
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(rawValue)
    }
}

/// Result of `storaclaim scan --json`, schema v1.
public struct ScanReport: Codable, Sendable, Equatable {
    public let schema: Int
    public let generatedAt: Date
    public let roots: [String]
    public let disk: Disk
    public let totals: Totals
    public let categories: [CategoryTotal]
    public let targets: [Target]
    public let durationMs: Int64

    enum CodingKeys: String, CodingKey {
        case schema
        case generatedAt = "generated_at"
        case roots
        case disk
        case totals
        case categories
        case targets
        case durationMs = "duration_ms"
    }

    public static func decode(from data: Data) throws -> ScanReport {
        let report: ScanReport
        do {
            report = try StoraClaimJSON.decoder().decode(ScanReport.self, from: data)
        } catch {
            throw StoraClaimCLIError.invalidReport(Self.describe(decodingError: error))
        }
        guard report.schema == 1 else {
            throw StoraClaimCLIError.unsupportedSchema(report.schema)
        }
        return report
    }

    public var actionableTargets: [Target] {
        targets.filter(\.isClaimable)
    }

    /// Targets `clean --safe-only` will actually select.
    public var safeActionableTargets: [Target] {
        targets.filter { $0.isClaimable && $0.risk == .safe }
    }

    private static func describe(decodingError error: Error) -> String {
        guard let decodingError = error as? DecodingError else {
            return error.localizedDescription
        }
        switch decodingError {
        case .keyNotFound(let key, let context):
            return "missing field '\(key.stringValue)' at \(path(context.codingPath))"
        case .typeMismatch(let type, let context):
            return "wrong type for \(path(context.codingPath)) (expected \(type))"
        case .valueNotFound(let type, let context):
            return "null value at \(path(context.codingPath)) (expected \(type))"
        case .dataCorrupted(let context):
            return "\(context.debugDescription) at \(path(context.codingPath))"
        @unknown default:
            return decodingError.localizedDescription
        }
    }

    private static func path(_ codingPath: [CodingKey]) -> String {
        let joined = codingPath.map(\.stringValue).joined(separator: ".")
        return joined.isEmpty ? "<root>" : joined
    }
}

public extension ScanReport {
    struct Disk: Codable, Sendable, Equatable {
        public let total: Int64
        public let used: Int64
        public let free: Int64

        public init(total: Int64, used: Int64, free: Int64) {
            self.total = total
            self.used = used
            self.free = free
        }

        public var usedFraction: Double {
            guard total > 0 else { return 0 }
            return min(1, max(0, Double(used) / Double(total)))
        }

        public var percentUsed: Int {
            ByteFormat.percent(used: used, total: total)
        }
    }

    struct Totals: Codable, Sendable, Equatable {
        public let reclaimable: Int64
        public let safe: Int64
        public let review: Int64
        public let danger: Int64
        public let delegated: Int64

        public init(reclaimable: Int64, safe: Int64, review: Int64, danger: Int64, delegated: Int64) {
            self.reclaimable = reclaimable
            self.safe = safe
            self.review = review
            self.danger = danger
            self.delegated = delegated
        }
    }

    struct CategoryTotal: Codable, Sendable, Equatable {
        public let category: String
        public let size: Int64
        public let safe: Int64
        public let review: Int64
        public let danger: Int64
        public let protected: Int64
        public let targets: Int
        public let safeCount: Int
        public let reviewCount: Int
        public let dangerCount: Int

        enum CodingKeys: String, CodingKey {
            case category, size, safe, review, danger, targets, protected
            case safeCount = "safe_count"
            case reviewCount = "review_count"
            case dangerCount = "danger_count"
        }

        public init(
            category: String,
            size: Int64,
            safe: Int64,
            review: Int64,
            danger: Int64,
            protected: Int64,
            targets: Int,
            safeCount: Int,
            reviewCount: Int,
            dangerCount: Int
        ) {
            self.category = category
            self.size = size
            self.safe = safe
            self.review = review
            self.danger = danger
            self.protected = protected
            self.targets = targets
            self.safeCount = safeCount
            self.reviewCount = reviewCount
            self.dangerCount = dangerCount
        }
    }

    struct Target: Codable, Sendable, Equatable, Identifiable {
        public let id: String
        public let rule: String
        public let category: String
        public let platform: String?
        public let risk: Risk
        public let action: Action
        public let path: String
        public let bytes: Int64
        public let reclaimableBytes: Int64?
        public let files: Int64
        public let modified: Date?
        public let title: String
        public let hint: String
        public let restore: String?
        public let isProtected: Bool
        public let protectReason: String?
        public let isReportOnly: Bool
        public let delegatedTo: String?
        public let scanError: String?

        enum CodingKeys: String, CodingKey {
            case id, rule, category, platform, risk, action, path, bytes, files, modified, title, hint, restore
            case reclaimableBytes = "reclaimable_bytes"
            case isProtected = "protected"
            case protectReason = "protect_reason"
            case isReportOnly = "report_only"
            case delegatedTo = "delegated_to"
            case scanError = "scan_error"
        }

        public init(from decoder: Decoder) throws {
            let container = try decoder.container(keyedBy: CodingKeys.self)
            id = try container.decode(String.self, forKey: .id)
            rule = try container.decode(String.self, forKey: .rule)
            category = try container.decode(String.self, forKey: .category)
            platform = try container.decodeIfPresent(String.self, forKey: .platform)
            risk = try container.decode(Risk.self, forKey: .risk)
            action = try container.decode(Action.self, forKey: .action)
            path = try container.decode(String.self, forKey: .path)
            bytes = try container.decode(Int64.self, forKey: .bytes)
            reclaimableBytes = try container.decodeIfPresent(Int64.self, forKey: .reclaimableBytes)
            files = try container.decodeIfPresent(Int64.self, forKey: .files) ?? 0
            modified = try container.decodeIfPresent(Date.self, forKey: .modified)
            title = try container.decode(String.self, forKey: .title)
            hint = try container.decodeIfPresent(String.self, forKey: .hint) ?? ""
            restore = try container.decodeIfPresent(String.self, forKey: .restore)
            isProtected = try container.decodeIfPresent(Bool.self, forKey: .isProtected) ?? false
            protectReason = try container.decodeIfPresent(String.self, forKey: .protectReason)
            isReportOnly = try container.decodeIfPresent(Bool.self, forKey: .isReportOnly) ?? false
            delegatedTo = try container.decodeIfPresent(String.self, forKey: .delegatedTo)
            scanError = try container.decodeIfPresent(String.self, forKey: .scanError)
        }

        /// Size to display. Delegated targets carry their owned tool's reclaimable bytes.
        public var effectiveBytes: Int64 {
            action == .delegate ? (reclaimableBytes ?? bytes) : bytes
        }

        public var isDelegated: Bool {
            action == .delegate || delegatedTo != nil
        }

        /// Targets the GUI is allowed to offer for reclaiming.
        public var isClaimable: Bool {
            guard !isProtected, !isReportOnly, !isDelegated else { return false }
            return (risk == .safe || risk == .review) && bytes > 0
        }
    }
}
