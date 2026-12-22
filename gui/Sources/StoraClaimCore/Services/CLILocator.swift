import Foundation

public protocol BinaryLocating: Sendable {
    func locate(runner: any ProcessRunning) async -> URL?
}

/// Finds the installed storaclaim CLI without assuming the GUI inherited the
/// user's login-shell PATH.
public struct CLILocator: BinaryLocating {
    public init() {}

    public static func candidatePaths(home: String = NSHomeDirectory()) -> [String] {
        [
            "/opt/homebrew/bin/storaclaim",
            "/usr/local/bin/storaclaim",
            "/opt/local/bin/storaclaim",
            "\(home)/.local/bin/storaclaim",
            "\(home)/go/bin/storaclaim",
        ]
    }

    public static func firstExisting(
        in paths: [String],
        isExecutable: (String) -> Bool = { FileManager.default.isExecutableFile(atPath: $0) }
    ) -> URL? {
        for path in paths where isExecutable(path) {
            return URL(fileURLWithPath: path)
        }
        return nil
    }

    public func locate(runner: any ProcessRunning) async -> URL? {
        if let found = Self.firstExisting(in: Self.candidatePaths()) {
            return found
        }
        return await Self.locateViaLoginShell(runner: runner)
    }

    public static func locateViaLoginShell(runner: any ProcessRunning) async -> URL? {
        let shell = ProcessInfo.processInfo.environment["SHELL"] ?? "/bin/zsh"
        let request = ProcessRequest(
            executableURL: URL(fileURLWithPath: shell),
            arguments: ["-lc", "command -v storaclaim"],
            environment: CLIEnvironment.loginShellEnvironment()
        )
        guard let result = try? await runner.run(request), result.exitCode == 0 else {
            return nil
        }
        for line in result.stdoutString.split(whereSeparator: \.isNewline) {
            let path = line.trimmingCharacters(in: .whitespacesAndNewlines)
            guard path.hasPrefix("/") else { continue }
            if FileManager.default.isExecutableFile(atPath: path) {
                return URL(fileURLWithPath: path)
            }
        }
        return nil
    }
}

public enum CLIEnvironment {
    /// Environment for invoking the CLI: keeps HOME/USER, adds standard
    /// install locations to PATH, disables color/interactive prompts.
    public static func standard(
        base: [String: String] = ProcessInfo.processInfo.environment,
        home: String = NSHomeDirectory()
    ) -> [String: String] {
        var env = base
        let known = [
            "/opt/homebrew/bin",
            "/usr/local/bin",
            "\(home)/.local/bin",
            "\(home)/go/bin",
            "/usr/bin",
            "/bin",
            "/usr/sbin",
            "/sbin",
        ]
        let existing = (base["PATH"] ?? "")
            .split(separator: ":")
            .map(String.init)
        var seen = Set<String>()
        let merged = (known + existing).filter { !$0.isEmpty && seen.insert($0).inserted }
        env["PATH"] = merged.joined(separator: ":")
        env["NO_COLOR"] = "1"
        env["TERM"] = "dumb"
        return env
    }

    /// Environment for the login-shell lookup. Preserves the user's PATH so
    /// version-manager shims remain reachable.
    public static func loginShellEnvironment(
        base: [String: String] = ProcessInfo.processInfo.environment
    ) -> [String: String] {
        var env = base
        let fallback = ["/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
            .joined(separator: ":")
        if env["PATH"]?.isEmpty ?? true {
            env["PATH"] = fallback
        }
        env["NO_COLOR"] = "1"
        return env
    }
}
