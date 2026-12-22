import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct AppModelTests {
    private let fixedNow = Date(timeIntervalSince1970: 1_800_000_000)
    private let binary = URL(fileURLWithPath: "/bin/sh")

    @MainActor
    private func makeModel(
        report: ScanReport? = nil,
        fetchedAt: Date? = nil,
        preferences: Preferences = Preferences(refreshInterval: .fifteenMinutes),
        runner: MockProcessRunner,
        locator: any BinaryLocating = FixedLocator(url: URL(fileURLWithPath: "/bin/sh")),
        history: [HistorySession] = []
    ) -> (AppModel, InMemoryReportStore, InMemoryPreferences) {
        let store = InMemoryReportStore(
            initial: report.map { StoredReport(report: $0, fetchedAt: fetchedAt ?? fixedNow) }
        )
        let prefs = InMemoryPreferences(preferences)
        let model = AppModel(
            cli: StoraClaimCLI(runner: runner),
            store: store,
            historyProvider: StubHistoryProvider(history: history),
            preferencesStore: prefs,
            locator: locator,
            now: { [fixedNow] in fixedNow }
        )
        return (model, store, prefs)
    }

    @MainActor
    @Test func loadsCachedReportAndSkipsFreshRefresh() async throws {
        let report = try fixtureReport()
        let runner = MockProcessRunner { _ in
            Issue.record("fresh cache should not scan")
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(report: report, fetchedAt: fixedNow, runner: runner)

        #expect(model.report?.targets.count == 7)
        #expect(model.lastFetchedAt == fixedNow)

        await model.refreshIfStale()
        #expect(runner.requests.isEmpty)
        #expect(model.isScanning == false)
        #expect(model.scanError == nil)
    }

    @MainActor
    @Test func scanSuccessUpdatesReportAndCache() async throws {
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, store, _) = makeModel(runner: runner)

        await model.scan()

        #expect(model.report?.targets.count == 7)
        #expect(model.lastFetchedAt == fixedNow)
        #expect(model.scanError == nil)
        #expect(model.isScanning == false)
        #expect(store.load()?.report == model.report)
        #expect(store.load()?.fetchedAt == fixedNow)
        #expect(runner.requests.map(\.arguments) == [["scan", "--json"]])
        #expect(model.resolvedBinaryPath == "/bin/sh")
    }

    @MainActor
    @Test func scanFailureKeepsCachedReportAndShowsError() async throws {
        let report = try fixtureReport()
        let oldStamp = fixedNow.addingTimeInterval(-3600)
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: Data(), stderr: Data("scan: permission denied\n".utf8), exitCode: 1)
        }
        let (model, _, _) = makeModel(report: report, fetchedAt: oldStamp, runner: runner)

        await model.refreshIfStale()

        #expect(runner.requests.count == 1)
        #expect(model.report?.targets.count == 7)
        #expect(model.lastFetchedAt == oldStamp)
        #expect(model.scanError?.contains("permission denied") == true)
        #expect(model.isScanning == false)
    }

    @MainActor
    @Test func staleCacheTriggersRefresh() async throws {
        let report = try fixtureReport()
        let fixture = try fixtureData("scan-v1")
        let oldStamp = fixedNow.addingTimeInterval(-1000)
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(report: report, fetchedAt: oldStamp, runner: runner)

        await model.refreshIfStale()

        #expect(runner.requests.count == 1)
        #expect(model.lastFetchedAt == fixedNow)
        #expect(model.scanError == nil)
    }

    @MainActor
    @Test func manualIntervalDoesNotAutoScan() async {
        let runner = MockProcessRunner { _ in
            Issue.record("manual refresh should not scan")
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(
            preferences: Preferences(refreshInterval: .manual),
            runner: runner
        )

        await model.refreshIfStale()
        #expect(runner.requests.isEmpty)
        #expect(model.report == nil)
    }

    @MainActor
    @Test func missingCLIProducesActionableError() async {
        let runner = MockProcessRunner { _ in
            Issue.record("runner should not be called without a binary")
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(runner: runner, locator: FixedLocator(url: nil))

        await model.scan()

        #expect(model.scanError?.contains("storaclaim CLI not found") == true)
        #expect(model.report == nil)
        #expect(model.resolvedBinaryPath == nil)
        #expect(runner.requests.isEmpty)
    }

    @MainActor
    @Test func explicitBinaryOverrideIsValidatedAndUsed() async throws {
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(runner: runner, locator: FixedLocator(url: nil))

        model.setCLIPathOverride("/definitely/not/here/storaclaim")
        await model.scan()
        #expect(model.scanError?.contains("not executable") == true)
        #expect(runner.requests.isEmpty)

        model.setCLIPathOverride("/bin/sh")
        await model.scan()
        #expect(model.scanError == nil)
        #expect(runner.requests.first?.executableURL.path == "/bin/sh")
        #expect(model.resolvedBinaryPath == "/bin/sh")
    }

    @MainActor
    @Test func claimSafeInvokesCLIThenRescans() async throws {
        let report = try fixtureReport()
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { request in
            if request.arguments.first == "clean" {
                return ProcessResult(
                    stdout: Data("  reclaimed 9.1G · session 20261222-120000\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            return ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, store, _) = makeModel(report: report, runner: runner)

        await model.claimSafe()

        #expect(runner.requests.map(\.arguments) == [
            ["clean", "--safe-only", "--apply", "--yes"],
            ["scan", "--json"],
        ])
        #expect(model.actionState == .succeeded("Reclaimed 9.1G · session 20261222-120000"))
        #expect(model.isBusy == false)
        #expect(model.lastFetchedAt == fixedNow)
        #expect(store.load()?.fetchedAt == fixedNow)
    }

    @MainActor
    @Test func claimTargetRefusesDangerProtectedReportOnlyAndDelegated() async throws {
        let report = try fixtureReport()
        let runner = MockProcessRunner { _ in
            Issue.record("no CLI call should happen for unclaimable targets")
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(report: report, runner: runner)

        let blockedIDs = ["c3d4e5f6a7b8", "d4e5f6a7b8c9", "e5f6a7b8c9d0", "f6a7b8c9d0e1"]
        for id in blockedIDs {
            let target = try #require(model.report?.targets.first { $0.id == id })
            await model.claimTarget(target)
            #expect(model.actionState == .failed("This target can't be claimed from the app."))
            model.resetActionState()
        }
        #expect(runner.requests.isEmpty)
    }

    @MainActor
    @Test func claimTargetRescansAfterSuccess() async throws {
        let report = try fixtureReport()
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { request in
            if request.arguments.first == "clean" {
                return ProcessResult(
                    stdout: Data("  reclaimed 6.1G · session 20261222-120001\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            return ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(report: report, runner: runner)
        let safe = try #require(model.report?.targets.first { $0.id == "a1b2c3d4e5f6" })

        await model.claimTarget(safe)

        #expect(runner.requests.map(\.arguments) == [
            ["clean", "--apply", "--yes", "--id", "a1b2c3d4e5f6"],
            ["scan", "--json"],
        ])
        #expect(model.actionState == .succeeded("Reclaimed 6.1G · session 20261222-120001"))
    }

    @MainActor
    @Test func restoreInvokesCLIAndReloadsHistory() async throws {
        let fixture = try fixtureData("scan-v1")
        let manifest = try SessionManifest.decode(from: try fixtureData("manifest"))
        let historySession = HistorySession(
            session: manifest.session,
            created: manifest.created,
            entries: manifest.entries.map { HistoryEntry(entry: $0, status: .undoable) }
        )
        let runner = MockProcessRunner { request in
            if request.arguments.first == "restore" {
                return ProcessResult(
                    stdout: Data("  restored 2 targets (1.9G), 0 failed\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            return ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let (model, _, _) = makeModel(report: try fixtureReport(), runner: runner, history: [historySession])

        await model.restore(session: "20261221-111949")

        #expect(runner.requests.map(\.arguments) == [
            ["restore", "--session", "20261221-111949"],
            ["scan", "--json"],
        ])
        #expect(model.actionState == .succeeded("Restored 2 targets (1.9G), 0 failed"))
        #expect(model.history.count == 1)
        #expect(model.history.first?.session == "20261221-111949")
    }

    @MainActor
    @Test func actionFailureSurfacesCLIErrorWithoutMutatingReport() async throws {
        let report = try fixtureReport()
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: Data(), stderr: Data("guard rejected target\n".utf8), exitCode: 1)
        }
        let (model, _, _) = makeModel(report: report, runner: runner)

        await model.claimSafe()

        #expect(runner.requests.count == 1)
        #expect(model.actionState == .failed("Claim failed (exit 1): guard rejected target"))
        #expect(model.report == report)
        #expect(model.isBusy == false)
    }

    @MainActor
    @Test func preferencesPersistAndTestBinaryWorks() async {
        let runner = MockProcessRunner { request in
            if request.arguments == ["version"] {
                return ProcessResult(
                    stdout: Data("storaclaim 14f1034 (commit 14f1034)\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let (model, _, prefs) = makeModel(runner: runner)

        model.setCLIPathOverride("/opt/homebrew/bin/storaclaim")
        model.setRefreshInterval(.oneHour)
        model.setShowReclaimableInMenuBar(true)

        #expect(model.preferences.cliPathOverride == "/opt/homebrew/bin/storaclaim")
        #expect(model.preferences.refreshInterval == .oneHour)
        #expect(model.preferences.showReclaimableInMenuBar == true)
        #expect(prefs.load() == model.preferences)

        let success = await model.testBinary("/bin/sh")
        #expect(success == .success(path: "/bin/sh", version: "storaclaim 14f1034 (commit 14f1034)"))

        let missing = await model.testBinary("/definitely/not/here")
        guard case .failure(let message) = missing else {
            Issue.record("expected failure for missing binary")
            return
        }
        #expect(message.contains("Not an executable file"))
    }
}
