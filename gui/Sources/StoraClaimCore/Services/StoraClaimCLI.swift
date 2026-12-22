import Foundation

public enum StoraClaimCLIError: Error, LocalizedError, Equatable, Sendable {
    case binaryNotFound(String)
    case launchFailed(String)
    case commandFailed(action: String, exitCode: Int32, message: String)
    case invalidReport(String)
    case unsupportedSchema(Int)
    case invalidTargetID
    case invalidSession(String)

    public var errorDescription: String? {
        switch self {
        case .binaryNotFound(let message):
            return message
        case .launchFailed(let message):
            return "Could not launch storaclaim: \(message)"
        case .commandFailed(let action, let exitCode, let message):
            if message.isEmpty {
                return "\(action) failed (exit \(exitCode))."
            }
            return "\(action) failed (exit \(exitCode)): \(message)"
        case .invalidReport(let detail):
            return "Could not read the scan report: \(detail)."
        case .unsupportedSchema(let schema):
            return "Unsupported scan schema v\(schema). Update the app or the storaclaim CLI."
        case .invalidTargetID:
            return "That target ID is not valid."
        case .invalidSession(let session):
            return "Session name '\(session)' is not valid."
        }
    }
}

public struct CommandOutput: Sendable, Equatable {
    public let stdout: String
    public let stderr: String
    public let exitCode: Int32

    public init(stdout: String, stderr: String, exitCode: Int32) {
        self.stdout = stdout
        self.stderr = stderr
        self.exitCode = exitCode
    }

    /// Last non-empty line, used for the CLI's human summary lines.
    public var summaryLine: String? {
        stdout
            .split(whereSeparator: \.isNewline)
            .map { $0.trimmingCharacters(in: .whitespaces) }
            .last(where: { !$0.isEmpty })
    }
}

/// Typed wrapper around the storaclaim CLI. Commands are passed as argument
/// arrays, never through a shell.
public struct StoraClaimCLI: Sendable {
    public let runner: any ProcessRunning

    public init(runner: any ProcessRunning = ProcessRunner()) {
        self.runner = runner
    }

    public func scan(binary: URL) async throws -> ScanReport {
        let output = try await runChecked(
            binary: binary,
            arguments: ["scan", "--json"],
            action: "Scan"
        )
        return try ScanReport.decode(from: output.stdoutData)
    }

    public func cleanSafe(binary: URL) async throws -> CommandOutput {
        try await runCheckedOutput(
            binary: binary,
            arguments: ["clean", "--safe-only", "--apply", "--yes"],
            action: "Claim"
        )
    }

    public func clean(binary: URL, targetID: String) async throws -> CommandOutput {
        let id = targetID.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !id.isEmpty, id.allSatisfy({ $0.isHexDigit }) else {
            throw StoraClaimCLIError.invalidTargetID
        }
        return try await runCheckedOutput(
            binary: binary,
            arguments: ["clean", "--apply", "--yes", "--id", id],
            action: "Claim"
        )
    }

    public func restore(binary: URL, session: String) async throws -> CommandOutput {
        let id = session.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !id.isEmpty, id.allSatisfy({ $0.isLetter || $0.isNumber || $0 == "-" || $0 == "_" }) else {
            throw StoraClaimCLIError.invalidSession(session)
        }
        return try await runCheckedOutput(
            binary: binary,
            arguments: ["restore", "--session", id],
            action: "Restore"
        )
    }

    public func version(binary: URL) async throws -> String {
        let output = try await runCheckedOutput(
            binary: binary,
            arguments: ["version"],
            action: "Version check"
        )
        let text = output.stdout.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty else {
            throw StoraClaimCLIError.commandFailed(
                action: "Version check",
                exitCode: output.exitCode,
                message: "empty output"
            )
        }
        return text
    }

    // MARK: - Process plumbing

    private struct RawCommandOutput {
        let stdoutData: Data
        let stdout: String
        let stderr: String
        let exitCode: Int32
    }

    private func runCheckedOutput(
        binary: URL,
        arguments: [String],
        action: String
    ) async throws -> CommandOutput {
        let raw = try await runChecked(binary: binary, arguments: arguments, action: action)
        return CommandOutput(stdout: raw.stdout, stderr: raw.stderr, exitCode: raw.exitCode)
    }

    private func runChecked(
        binary: URL,
        arguments: [String],
        action: String
    ) async throws -> RawCommandOutput {
        let request = ProcessRequest(
            executableURL: binary,
            arguments: arguments,
            environment: CLIEnvironment.standard(),
            currentDirectoryURL: URL(fileURLWithPath: NSHomeDirectory(), isDirectory: true)
        )
        let result: ProcessResult
        do {
            result = try await runner.run(request)
        } catch let error as ProcessRunnerError {
            throw StoraClaimCLIError.launchFailed(error.localizedDescription)
        }
        let stdout = String(decoding: result.stdout, as: UTF8.self)
        let stderr = String(decoding: result.stderr, as: UTF8.self)
        guard result.exitCode == 0 else {
            let trimmedError = stderr.trimmingCharacters(in: .whitespacesAndNewlines)
            let trimmedOut = stdout.trimmingCharacters(in: .whitespacesAndNewlines)
            let message = !trimmedError.isEmpty ? trimmedError : trimmedOut
            throw StoraClaimCLIError.commandFailed(
                action: action,
                exitCode: result.exitCode,
                message: message
            )
        }
        return RawCommandOutput(
            stdoutData: result.stdout,
            stdout: stdout,
            stderr: stderr,
            exitCode: result.exitCode
        )
    }
}
