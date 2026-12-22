import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct CLILocatorTests {
    @Test func candidatePathsCoverHomebrewAndUserBins() {
        let paths = CLILocator.candidatePaths(home: "/Users/test")
        #expect(paths.contains("/opt/homebrew/bin/storaclaim"))
        #expect(paths.contains("/usr/local/bin/storaclaim"))
        #expect(paths.contains("/Users/test/.local/bin/storaclaim"))
        #expect(paths.contains("/Users/test/go/bin/storaclaim"))
    }

    @Test func firstExistingReturnsFirstExecutableCandidate() {
        let candidates = ["/a/storaclaim", "/b/storaclaim", "/c/storaclaim"]
        let found = CLILocator.firstExisting(in: candidates) { $0 == "/b/storaclaim" || $0 == "/c/storaclaim" }
        #expect(found?.path == "/b/storaclaim")
        #expect(CLILocator.firstExisting(in: candidates) { _ in false } == nil)
    }

    @Test func locateViaLoginShellParsesPath() async {
        let runner = MockProcessRunner { request in
            #expect(request.arguments == ["-lc", "command -v storaclaim"])
            return ProcessResult(stdout: Data("/bin/sh\n".utf8), stderr: Data(), exitCode: 0)
        }
        let url = await CLILocator.locateViaLoginShell(runner: runner)
        #expect(url?.path == "/bin/sh")
    }

    @Test func locateViaLoginShellRejectsNonExecutableAndFailedShell() async {
        let nonExecutable = MockProcessRunner { _ in
            ProcessResult(stdout: Data("/not/a/real/path\n".utf8), stderr: Data(), exitCode: 0)
        }
        #expect(await CLILocator.locateViaLoginShell(runner: nonExecutable) == nil)

        let failing = MockProcessRunner { _ in
            ProcessResult(stdout: Data(), stderr: Data(), exitCode: 1)
        }
        #expect(await CLILocator.locateViaLoginShell(runner: failing) == nil)
    }

    @Test func environmentMergesKnownPathsAndPreservesBase() {
        let env = CLIEnvironment.standard(
            base: ["HOME": "/Users/test", "PATH": "/custom/bin:/usr/bin", "LANG": "en_US.UTF-8"],
            home: "/Users/test"
        )
        #expect(env["HOME"] == "/Users/test")
        #expect(env["LANG"] == "en_US.UTF-8")
        #expect(env["NO_COLOR"] == "1")
        let path = env["PATH"] ?? ""
        #expect(path.contains("/opt/homebrew/bin"))
        #expect(path.contains("/Users/test/.local/bin"))
        #expect(path.contains("/custom/bin"))
        // No duplicate entries.
        let components = path.split(separator: ":").map(String.init)
        #expect(components.count == Set(components).count)
    }
}
