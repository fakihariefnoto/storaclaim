import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct HistoryTests {
    private let t0 = Date(timeIntervalSince1970: 1_800_000_000)

    @Test func liveTrashEntryIsUndoableThenRestored() {
        let entry = makeEntry(path: "/orig/a", trash: "/trash/a", bytes: 2048)
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: [entry])])
        let logStore = InMemoryHistoryLogStore()
        let files = PathExistence(["/trash/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: logStore,
            fileExists: { files.contains($0) }
        )

        var history = store.loadHistory(now: t0)

        #expect(history.count == 1)
        #expect(history[0].entries.first?.status == .undoable)
        #expect(history[0].undoableCount == 1)
        #expect(history[0].undoableBytes == 2048)
        #expect(history[0].status == .undoable(restorable: 1, total: 1))
        #expect(history[0].matchesDeletedFilter == false)
        #expect(history[0].missingSince == nil)
        #expect(logStore.load().sessions.count == 1)

        // Restored through the GUI: trash payload is gone, original is back.
        files.remove("/trash/a")
        files.add("/orig/a")
        let t1 = t0.addingTimeInterval(60)
        store.markRestored(session: "s1", at: t1)
        history = store.loadHistory(now: t1)

        #expect(history[0].entries.first?.status == .restored)
        #expect(history[0].status == .restored)
        #expect(history[0].restoredAt == t1)
        #expect(history[0].undoableCount == 0)
        #expect(history[0].undoableBytes == 0)
        #expect(history[0].matchesDeletedFilter == false)
        #expect(logStore.load().sessions.first?.restoredAt == t1)
    }

    @Test func restoreOutsideGUIIsDetectedFromFilesystem() {
        let entry = makeEntry(path: "/orig/a", trash: "/trash/a")
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: [entry])])
        let files = PathExistence(["/orig/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: InMemoryHistoryLogStore(),
            fileExists: { files.contains($0) }
        )

        let history = store.loadHistory(now: t0)

        #expect(history[0].entries.first?.status == .restored)
        #expect(history[0].status == .restored)
        #expect(history[0].restoredAt == nil)
    }

    @Test func purgedSessionIsPreservedAsPermanentlyDeleted() {
        let entry = makeEntry(path: "/orig/a", trash: "/trash/a", bytes: 4096)
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: [entry])])
        let logStore = InMemoryHistoryLogStore()
        let files = PathExistence(["/trash/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: logStore,
            fileExists: { files.contains($0) }
        )

        var history = store.loadHistory(now: t0)
        #expect(history[0].undoableCount == 1)

        // Trash folder purged: manifest gone, payload gone, original not restored.
        loader.set([])
        files.remove("/trash/a")
        let t1 = t0.addingTimeInterval(3600)
        history = store.loadHistory(now: t1)

        #expect(history.count == 1)
        #expect(history[0].session == "s1")
        #expect(history[0].missingSince == t1)
        #expect(history[0].isLive == false)
        #expect(history[0].entries.first?.status == .deleted)
        #expect(history[0].status == .deleted)
        #expect(history[0].matchesDeletedFilter)
        #expect(history[0].undoableCount == 0)
        #expect(history[0].deletedCount == 1)
        #expect(history[0].reclaimedBytes == 4096)
        #expect(history[0].reclaimedCount == 1)
        #expect(logStore.load().sessions.first?.missingSince == t1)
    }

    @Test func restoredSessionSurvivesLaterTrashPurgeAsRestored() {
        let entry = makeEntry(path: "/orig/a", trash: "/trash/a")
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: [entry])])
        let logStore = InMemoryHistoryLogStore()
        let files = PathExistence(["/trash/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: logStore,
            fileExists: { files.contains($0) }
        )
        _ = store.loadHistory(now: t0)

        files.remove("/trash/a")
        files.add("/orig/a")
        let t1 = t0.addingTimeInterval(30)
        store.markRestored(session: "s1", at: t1)

        // Session manifest later disappears; restored state stays restored.
        loader.set([])
        files.remove("/orig/a")
        let history = store.loadHistory(now: t0.addingTimeInterval(600))

        #expect(history[0].entries.first?.status == .restored)
        #expect(history[0].status == .restored)
        #expect(history[0].isLive == false)
        #expect(history[0].matchesDeletedFilter == false)
    }

    @Test func missingTrashPayloadWithLiveManifestIsDeleted() {
        let entry = makeEntry(path: "/orig/a", trash: "/trash/a")
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: [entry])])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: InMemoryHistoryLogStore(),
            fileExists: { _ in false }
        )

        let history = store.loadHistory(now: t0)

        #expect(history[0].entries.first?.status == .deleted)
        #expect(history[0].status == .deleted)
        #expect(history[0].missingSince == nil)
        #expect(history[0].matchesDeletedFilter)
    }

    @Test func mixedSessionShowsUndoableAndDeletedCounts() {
        let a = makeEntry(id: "aaaaaaaaaaaa", path: "/orig/a", trash: "/trash/a", bytes: 1000)
        let b = makeEntry(id: "bbbbbbbbbbbb", path: "/orig/b", trash: "/trash/b", bytes: 500)
        let manifest = makeManifest(session: "s1", entries: [a, b])
        let loader = MutableSessionLoader(manifests: [manifest])
        let files = PathExistence(["/trash/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: InMemoryHistoryLogStore(),
            fileExists: { files.contains($0) }
        )

        let history = store.loadHistory(now: t0)

        #expect(history[0].undoableCount == 1)
        #expect(history[0].undoableBytes == 1000)
        #expect(history[0].deletedCount == 1)
        #expect(history[0].distinctStatusCount == 2)
        #expect(history[0].status == .undoable(restorable: 1, total: 2))
        #expect(history[0].matchesDeletedFilter == false)
        #expect(history[0].reclaimedBytes == 1500)
    }

    @Test func classifiesCompactedFailedSkippedAndDeletedOutcomes() {
        let entries = [
            makeEntry(id: "aaaaaaaaaaaa", path: "/orig/a", trash: "/trash/a", outcome: "trashed"),
            makeEntry(id: "bbbbbbbbbbbb", path: "/orig/b", trash: "", outcome: "compacted"),
            makeEntry(id: "cccccccccccc", path: "/orig/c", trash: "", outcome: "failed", error: "permission denied"),
            makeEntry(id: "dddddddddddd", path: "/orig/d", trash: "", outcome: "deleted"),
            makeEntry(id: "eeeeeeeeeeee", path: "/orig/e", trash: "", outcome: "skipped"),
        ]
        let loader = MutableSessionLoader(manifests: [makeManifest(session: "s1", entries: entries)])
        let files = PathExistence(["/trash/a"])
        let store = ActionHistoryStore(
            sessionLoader: loader,
            logStore: InMemoryHistoryLogStore(),
            fileExists: { files.contains($0) }
        )

        let history = store.loadHistory(now: t0)
        let statuses = history[0].entries.map(\.status)

        #expect(statuses == [.undoable, .compacted, .failed, .deleted, .skipped])
        #expect(history[0].compactedCount == 1)
        #expect(history[0].failedCount == 1)
        #expect(history[0].deletedCount == 1)
        #expect(history[0].skippedCount == 1)
        #expect(history[0].entries[2].entry.error == "permission denied")
        #expect(history[0].reclaimedBytes == 1024 + 1024 + 1024)

        // Remove the only undoable payload so compaction/deletion are dominant.
        files.remove("/trash/a")
        let after = store.loadHistory(now: t0.addingTimeInterval(10))
        #expect(after[0].undoableCount == 0)
        #expect(after[0].status == .deleted)
        #expect(after[0].matchesDeletedFilter)
    }

    @Test func compactedOnlyAndFailedOnlyStatuses() {
        let compacted = makeEntry(path: "/orig/a", trash: "", outcome: "compacted")
        let failed = makeEntry(path: "/orig/b", trash: "", outcome: "failed", error: "boom")

        let compactedStore = ActionHistoryStore(
            sessionLoader: MutableSessionLoader(manifests: [makeManifest(session: "c1", entries: [compacted])]),
            logStore: InMemoryHistoryLogStore(),
            fileExists: { _ in false }
        )
        let compactedHistory = compactedStore.loadHistory(now: t0)
        #expect(compactedHistory[0].status == .compacted)
        #expect(compactedHistory[0].matchesDeletedFilter)

        let failedStore = ActionHistoryStore(
            sessionLoader: MutableSessionLoader(manifests: [makeManifest(session: "f1", entries: [failed])]),
            logStore: InMemoryHistoryLogStore(),
            fileExists: { _ in false }
        )
        let failedHistory = failedStore.loadHistory(now: t0)
        #expect(failedHistory[0].status == .failed)
        #expect(failedHistory[0].matchesDeletedFilter == false)
    }

    @Test func historySessionsSortNewestFirst() {
        let older = makeManifest(
            session: "20261220-100000",
            created: Date(timeIntervalSince1970: 1_799_000_000),
            entries: [makeEntry(path: "/orig/a", trash: "/trash/a")]
        )
        let newer = makeManifest(
            session: "20261221-111949",
            created: Date(timeIntervalSince1970: 1_799_100_000),
            entries: [makeEntry(path: "/orig/b", trash: "/trash/b")]
        )
        let store = ActionHistoryStore(
            sessionLoader: MutableSessionLoader(manifests: [older, newer]),
            logStore: InMemoryHistoryLogStore(),
            fileExists: { _ in true }
        )

        let history = store.loadHistory(now: t0)

        #expect(history.map(\.session) == ["20261221-111949", "20261220-100000"])
    }

    @Test func fileHistoryStoreRoundTrips() throws {
        let directory = FileManager.default.temporaryDirectory
            .appendingPathComponent("storaclaim-history-\(UUID().uuidString)", isDirectory: true)
        defer { try? FileManager.default.removeItem(at: directory) }

        let manifest = makeManifest(
            session: "20261221-111949",
            created: Date(timeIntervalSince1970: 1_799_000_000),
            entries: [makeEntry(path: "/orig/a", trash: "/trash/a")]
        )
        let log = HistoryLog(sessions: [
            HistorySessionRecord(
                manifest: manifest,
                restoredAt: Date(timeIntervalSince1970: 1_799_000_100),
                missingSince: nil
            ),
        ])
        let store = FileHistoryStore(directory: directory)
        try store.save(log)

        let loaded = store.load()
        #expect(loaded == log)
        #expect(store.fileURL.lastPathComponent == "history.json")
    }

    @Test func markingUnknownSessionIsIgnored() {
        let logStore = InMemoryHistoryLogStore()
        let store = ActionHistoryStore(
            sessionLoader: MutableSessionLoader(),
            logStore: logStore,
            fileExists: { _ in false }
        )
        store.markRestored(session: "missing", at: t0)
        #expect(logStore.load().sessions.isEmpty)
    }
}
