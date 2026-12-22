import Foundation

public struct StoredReport: Sendable, Equatable {
    public let report: ScanReport
    public let fetchedAt: Date

    public init(report: ScanReport, fetchedAt: Date) {
        self.report = report
        self.fetchedAt = fetchedAt
    }
}

public protocol ReportStoring: Sendable {
    func load() -> StoredReport?
    func save(_ report: ScanReport, fetchedAt: Date) throws
}

/// Caches the last successful scan report for instant popover display. The
/// cache is display-only and never used to authorize a claim.
public struct ReportStore: ReportStoring {
    public let cacheURL: URL

    public static var defaultDirectory: URL {
        let base = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? URL(fileURLWithPath: NSHomeDirectory()).appendingPathComponent("Library/Application Support")
        return base.appendingPathComponent("StoraClaim", isDirectory: true)
    }

    public init(directory: URL = ReportStore.defaultDirectory) {
        self.cacheURL = directory.appendingPathComponent("report-cache.json")
    }

    public func load() -> StoredReport? {
        guard let data = try? Data(contentsOf: cacheURL) else { return nil }
        guard let file = try? StoraClaimJSON.decoder().decode(CacheFile.self, from: data),
              file.version == CacheFile.currentVersion
        else { return nil }
        return StoredReport(report: file.report, fetchedAt: file.fetchedAt)
    }

    public func save(_ report: ScanReport, fetchedAt: Date) throws {
        let directory = cacheURL.deletingLastPathComponent()
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let file = CacheFile(version: CacheFile.currentVersion, fetchedAt: fetchedAt, report: report)
        let data = try StoraClaimJSON.encoder().encode(file)
        try data.write(to: cacheURL, options: .atomic)
    }
}

private struct CacheFile: Codable {
    static let currentVersion = 1

    let version: Int
    let fetchedAt: Date
    let report: ScanReport
}
