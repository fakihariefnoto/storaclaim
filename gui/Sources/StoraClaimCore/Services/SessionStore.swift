import Foundation

public protocol SessionLoading: Sendable {
    var trashDirectory: URL { get }
    func loadSessions() -> [SessionManifest]
}

/// Reads clean session manifests written by the CLI into the trash directory.
public struct SessionStore: SessionLoading {
    public let trashDirectory: URL

    public init(trashDirectory: URL? = nil) {
        self.trashDirectory = trashDirectory ?? SessionStore.resolveTrashDirectory()
    }

    public static func resolveTrashDirectory(
        home: URL = URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true)
    ) -> URL {
        let configURL = home.appendingPathComponent(".config/storaclaim/config.yaml")
        if let text = try? String(contentsOf: configURL, encoding: .utf8),
           let dir = parseTrashDir(from: text) {
            return URL(fileURLWithPath: expand(dir, home: home.path), isDirectory: true)
        }
        return home.appendingPathComponent(".Trash/StoraClaim", isDirectory: true)
    }

    /// Minimal YAML reader for the `trash.dir` key. Everything else in
    /// config.yaml is owned by the CLI.
    public static func parseTrashDir(from yaml: String) -> String? {
        var inTrash = false
        for rawLine in yaml.components(separatedBy: .newlines) {
            let trimmed = rawLine.trimmingCharacters(in: .whitespaces)
            if trimmed.isEmpty || trimmed.hasPrefix("#") { continue }
            let indented = rawLine.hasPrefix(" ") || rawLine.hasPrefix("\t")
            if !indented {
                inTrash = (trimmed == "trash:")
                continue
            }
            guard inTrash, trimmed.hasPrefix("dir:") else { continue }
            var value = String(trimmed.dropFirst("dir:".count)).trimmingCharacters(in: .whitespaces)
            if let commentRange = value.range(of: " #") {
                value = String(value[..<commentRange.lowerBound]).trimmingCharacters(in: .whitespaces)
            }
            if value.count >= 2,
               (value.hasPrefix("\"") && value.hasSuffix("\"")) || (value.hasPrefix("'") && value.hasSuffix("'")) {
                value = String(value.dropFirst().dropLast())
            }
            return value.isEmpty ? nil : value
        }
        return nil
    }

    private static func expand(_ path: String, home: String) -> String {
        if path == "~" { return home }
        if path.hasPrefix("~/") { return home + "/" + String(path.dropFirst(2)) }
        return (path as NSString).expandingTildeInPath
    }

    public func loadSessions() -> [SessionManifest] {
        let fileManager = FileManager.default
        guard let entries = try? fileManager.contentsOfDirectory(
            at: trashDirectory,
            includingPropertiesForKeys: [.isDirectoryKey],
            options: [.skipsHiddenFiles]
        ) else {
            return []
        }
        var sessions: [SessionManifest] = []
        for entry in entries {
            let manifestURL = entry.appendingPathComponent("manifest.json")
            guard let data = try? Data(contentsOf: manifestURL),
                  let manifest = try? SessionManifest.decode(from: data)
            else { continue }
            sessions.append(manifest)
        }
        return sessions.sorted { $0.created > $1.created }
    }
}
