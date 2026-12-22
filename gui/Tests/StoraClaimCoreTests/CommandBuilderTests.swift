import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct CommandBuilderTests {
    private let binary = URL(fileURLWithPath: "/usr/local/bin/storaclaim")

    @Test func scanUsesJSONAndDecodesFixture() async throws {
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let cli = StoraClaimCLI(runner: runner)

        let report = try await cli.scan(binary: binary)

        #expect(report.targets.count == 7)
        let request = try #require(runner.requests.first)
        #expect(request.executableURL == binary)
        #expect(request.arguments == ["scan", "--json"])
        #expect(request.environment?["NO_COLOR"] == "1")
        let path = try #require(request.environment?["PATH"])
        #expect(path.contains("/opt/homebrew/bin"))
        #expect(path.contains("/usr/local/bin"))
        #expect(path.contains("/usr/bin"))
    }

    @Test func buildMutatingCommandArgv() async throws {
        let fixture = try fixtureData("scan-v1")
        let runner = MockProcessRunner { request in
            if request.arguments.first == "clean" {
                return ProcessResult(
                    stdout: Data("  reclaimed 9.1G · session 20261222-120000\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            if request.arguments.first == "restore" {
                return ProcessResult(
                    stdout: Data("  restored 2 targets (1.9G), 0 failed\n".utf8),
                    stderr: Data(),
                    exitCode: 0
                )
            }
            return ProcessResult(stdout: fixture, stderr: Data(), exitCode: 0)
        }
        let cli = StoraClaimCLI(runner: runner)

        let safe = try await cli.cleanSafe(binary: binary)
        #expect(safe.summaryLine == "reclaimed 9.1G · session 20261222-120000")

        let single = try await cli.clean(binary: binary, targetID: "a1b2c3d4e5f6")
        _ = single

        let restored = try await cli.restore(binary: binary, session: "20261221-111949")
        #expect(restored.summaryLine == "restored 2 targets (1.9G), 0 failed")

        let requests = runner.requests
        #expect(requests.count == 3)
        #expect(requests[0].arguments == ["clean", "--safe-only", "--apply", "--yes"])
        #expect(requests[1].arguments == ["clean", "--apply", "--yes", "--id", "a1b2c3d4e5f6"])
        #expect(requests[2].arguments == ["restore", "--session", "20261221-111949"])

        for request in requests {
            #expect(!request.arguments.contains("--ignore-lock"))
        }
    }

    @Test func rejectsInvalidIDsAndSessionsWithoutLaunching() async {
        let runner = MockProcessRunner { _ in
            Issue.record("runner should not be called")
            return ProcessResult(stdout: Data(), stderr: Data(), exitCode: 0)
        }
        let cli = StoraClaimCLI(runner: runner)

        await #expect(throws: StoraClaimCLIError.invalidTargetID) {
            try await cli.clean(binary: binary, targetID: "--ignore-lock")
        }
        await #expect(throws: StoraClaimCLIError.invalidTargetID) {
            try await cli.clean(binary: binary, targetID: "")
        }
        await #expect(throws: StoraClaimCLIError.invalidSession("latest; rm -rf ~")) {
            try await cli.restore(binary: binary, session: "latest; rm -rf ~")
        }
        #expect(runner.requests.isEmpty)
    }

    @Test func surfacesCLIFailureMessage() async {
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: Data(), stderr: Data("scan: permission denied\n".utf8), exitCode: 1)
        }
        let cli = StoraClaimCLI(runner: runner)

        do {
            _ = try await cli.scan(binary: binary)
            Issue.record("expected scan to throw")
        } catch let error as StoraClaimCLIError {
            #expect(error == .commandFailed(action: "Scan", exitCode: 1, message: "scan: permission denied"))
            #expect(error.errorDescription?.contains("scan: permission denied") == true)
        } catch {
            Issue.record("unexpected error: \(error)")
        }
    }

    @Test func mapsProcessLaunchFailure() async {
        let runner = MockProcessRunner { _ in
            throw ProcessRunnerError.launchFailed(executable: "/usr/local/bin/storaclaim", message: "no such file")
        }
        let cli = StoraClaimCLI(runner: runner)

        await #expect(throws: StoraClaimCLIError.launchFailed("Could not launch /usr/local/bin/storaclaim: no such file")) {
            try await cli.version(binary: binary)
        }
    }

    @Test func versionReturnsTrimmedOutput() async throws {
        let runner = MockProcessRunner { _ in
            ProcessResult(stdout: Data("storaclaim 14f1034 (commit 14f1034)\n".utf8), stderr: Data(), exitCode: 0)
        }
        let cli = StoraClaimCLI(runner: runner)
        let version = try await cli.version(binary: binary)
        #expect(version == "storaclaim 14f1034 (commit 14f1034)")
        #expect(runner.requests.first?.arguments == ["version"])
    }
}
