import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct ProcessRunnerTests {
    private let runner = ProcessRunner()

    @Test func capturesStdoutAndZeroExit() async throws {
        let result = try await runner.run(
            ProcessRequest(executableURL: URL(fileURLWithPath: "/bin/echo"), arguments: ["hello"])
        )
        #expect(result.exitCode == 0)
        #expect(result.stdoutString == "hello\n")
        #expect(result.stderrString == "")
    }

    @Test func capturesStderrAndNonZeroExit() async throws {
        let result = try await runner.run(
            ProcessRequest(
                executableURL: URL(fileURLWithPath: "/bin/sh"),
                arguments: ["-c", "echo oops >&2; echo out; exit 3"]
            )
        )
        #expect(result.exitCode == 3)
        #expect(result.stderrString == "oops\n")
        #expect(result.stdoutString == "out\n")
    }

    @Test func drainsOutputLargerThanPipeBuffer() async throws {
        let result = try await runner.run(
            ProcessRequest(
                executableURL: URL(fileURLWithPath: "/bin/sh"),
                arguments: ["-c", "head -c 300000 /dev/zero | tr '\\0' 'a'"]
            )
        )
        #expect(result.exitCode == 0)
        #expect(result.stdout.count == 300_000)
        #expect(result.stdout.allSatisfy { $0 == 0x61 })
    }

    @Test func enforcesOutputLimit() async throws {
        let small = ProcessRunner(outputLimit: 100)
        do {
            _ = try await small.run(
                ProcessRequest(
                    executableURL: URL(fileURLWithPath: "/bin/sh"),
                    arguments: ["-c", "head -c 5000 /dev/zero | tr '\\0' 'a'"]
                )
            )
            Issue.record("expected outputTooLarge")
        } catch let error as ProcessRunnerError {
            #expect(error == .outputTooLarge(limit: 100))
        }
    }

    @Test func launchFailureIsReported() async {
        do {
            _ = try await runner.run(
                ProcessRequest(executableURL: URL(fileURLWithPath: "/nonexistent/storaclaim-binary"))
            )
            Issue.record("expected launch failure")
        } catch let error as ProcessRunnerError {
            guard case .launchFailed(let executable, _) = error else {
                Issue.record("unexpected error: \(error)")
                return
            }
            #expect(executable == "/nonexistent/storaclaim-binary")
        } catch {
            Issue.record("unexpected error: \(error)")
        }
    }

    @Test func cancellationTerminatesChildProcess() async throws {
        let clock = ContinuousClock()
        let started = clock.now
        let task = Task {
            try await runner.run(
                ProcessRequest(executableURL: URL(fileURLWithPath: "/bin/sleep"), arguments: ["10"])
            )
        }
        try await Task.sleep(for: .milliseconds(150))
        task.cancel()
        do {
            _ = try await task.value
            Issue.record("expected cancellation")
        } catch is CancellationError {
            // expected
        }
        let elapsed = clock.now - started
        #expect(elapsed < .seconds(3))
    }

    @Test func passesCustomEnvironment() async throws {
        let result = try await runner.run(
            ProcessRequest(
                executableURL: URL(fileURLWithPath: "/bin/sh"),
                arguments: ["-c", "printf %s \"$STORACLAIM_TEST_ENV\""],
                environment: ["STORACLAIM_TEST_ENV": "ok", "PATH": "/usr/bin:/bin"]
            )
        )
        #expect(result.stdoutString == "ok")
    }
}
