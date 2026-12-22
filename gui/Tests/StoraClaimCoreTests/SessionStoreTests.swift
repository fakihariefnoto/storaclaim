import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct SessionStoreTests {
    @Test func parsesTrashDirFromConfig() {
        let yaml = """
        roots:
          - ~/Projects
        trash:
          dir: ~/.Trash/StoraClaim
          retention_days: 14
        ui:
          theme: charcoal
        """
        #expect(SessionStore.parseTrashDir(from: yaml) == "~/.Trash/StoraClaim")
    }

    @Test func parsesQuotedTrashDirWithInlineComment() {
        let yaml = """
        trash:
          dir: "/Volumes/External/StoraClaim Trash" # custom
        """
        #expect(SessionStore.parseTrashDir(from: yaml) == "/Volumes/External/StoraClaim Trash")
    }

    @Test func fallsBackToDefaultTrash() {
        let yaml = """
        roots:
          - ~/Projects
        ui:
          theme: charcoal
        """
        #expect(SessionStore.parseTrashDir(from: yaml) == nil)
    }

    @Test func resolvesTrashDirectoryFromConfig() throws {
        let fm = FileManager.default
        let home = fm.temporaryDirectory.appendingPathComponent("storaclaim-home-\(UUID().uuidString)", isDirectory: true)
        try fm.createDirectory(at: home.appendingPathComponent(".config/storaclaim"), withIntermediateDirectories: true)
        defer { try? fm.removeItem(at: home) }

        // No config yet: default.
        #expect(SessionStore.resolveTrashDirectory(home: home).path == home.appendingPathComponent(".Trash/StoraClaim").path)

        // Config with ~ path expands against the supplied home.
        let config = """
        trash:
          dir: ~/custom-trash
        """
        try config.write(to: home.appendingPathComponent(".config/storaclaim/config.yaml"), atomically: true, encoding: .utf8)
        let resolved = SessionStore.resolveTrashDirectory(home: home)
        #expect(resolved.path == home.appendingPathComponent("custom-trash").path)
    }

    @Test func loadsSessionsSortedNewestFirstAndIgnoresBroken() throws {
        let fm = FileManager.default
        let root = fm.temporaryDirectory.appendingPathComponent("storaclaim-trash-\(UUID().uuidString)", isDirectory: true)
        defer { try? fm.removeItem(at: root) }

        let older = root.appendingPathComponent("20261220-100000", isDirectory: true)
        let newer = root.appendingPathComponent("20261221-111949", isDirectory: true)
        let broken = root.appendingPathComponent("broken", isDirectory: true)
        try fm.createDirectory(at: older, withIntermediateDirectories: true)
        try fm.createDirectory(at: newer, withIntermediateDirectories: true)
        try fm.createDirectory(at: broken, withIntermediateDirectories: true)

        let manifestData = try fixtureData("manifest")
        try manifestData.write(to: newer.appendingPathComponent("manifest.json"))

        let olderData = try fixtureData("manifest")
            .replacing(data: manifestData, session: "20261220-100000", created: "2026-12-20T10:00:00Z")
        try olderData.write(to: older.appendingPathComponent("manifest.json"))
        try Data("not json".utf8).write(to: broken.appendingPathComponent("manifest.json"))

        let store = SessionStore(trashDirectory: root)
        let sessions = store.loadSessions()
        #expect(sessions.map(\.session) == ["20261221-111949", "20261220-100000"])
        let newest = try #require(sessions.first)
        #expect(newest.freed == 2_115_334_144 + 1000)
    }
}

private extension Data {
    func replacing(data: Data, session: String, created: String) throws -> Data {
        var object = try #require(JSONSerialization.jsonObject(with: data) as? [String: Any])
        object["session"] = session
        object["created"] = created
        return try JSONSerialization.data(withJSONObject: object)
    }
}
