import Foundation

public struct ProcessRequest: Sendable, Equatable {
    public var executableURL: URL
    public var arguments: [String]
    public var environment: [String: String]?
    public var currentDirectoryURL: URL?

    public init(
        executableURL: URL,
        arguments: [String] = [],
        environment: [String: String]? = nil,
        currentDirectoryURL: URL? = nil
    ) {
        self.executableURL = executableURL
        self.arguments = arguments
        self.environment = environment
        self.currentDirectoryURL = currentDirectoryURL
    }
}

public struct ProcessResult: Sendable, Equatable {
    public var stdout: Data
    public var stderr: Data
    public var exitCode: Int32

    public init(stdout: Data, stderr: Data, exitCode: Int32) {
        self.stdout = stdout
        self.stderr = stderr
        self.exitCode = exitCode
    }

    public var stdoutString: String { String(decoding: stdout, as: UTF8.self) }
    public var stderrString: String { String(decoding: stderr, as: UTF8.self) }
}

public enum ProcessRunnerError: Error, LocalizedError, Equatable, Sendable {
    case launchFailed(executable: String, message: String)
    case outputTooLarge(limit: Int)
    case readFailed(String)

    public var errorDescription: String? {
        switch self {
        case .launchFailed(let executable, let message):
            return "Could not launch \(executable): \(message)"
        case .outputTooLarge(let limit):
            return "Command output exceeded \(limit) bytes"
        case .readFailed(let message):
            return "Could not read command output: \(message)"
        }
    }
}

public protocol ProcessRunning: Sendable {
    func run(_ request: ProcessRequest) async throws -> ProcessResult
}

/// Runs a child process with separate, concurrently drained stdout/stderr
/// pipes and cooperative cancellation.
public struct ProcessRunner: ProcessRunning {
    public let outputLimit: Int

    public init(outputLimit: Int = 32 * 1024 * 1024) {
        self.outputLimit = outputLimit
    }

    public func run(_ request: ProcessRequest) async throws -> ProcessResult {
        let state = ProcessRunState()
        let limit = outputLimit
        return try await withTaskCancellationHandler {
            try await withCheckedThrowingContinuation { (continuation: CheckedContinuation<ProcessResult, Error>) in
                let process = Process()
                process.executableURL = request.executableURL
                process.arguments = request.arguments
                if let environment = request.environment {
                    process.environment = environment
                }
                if let directory = request.currentDirectoryURL {
                    process.currentDirectoryURL = directory
                }
                process.standardInput = FileHandle.nullDevice

                let stdoutPipe = Pipe()
                let stderrPipe = Pipe()
                process.standardOutput = stdoutPipe
                process.standardError = stderrPipe

                let stdoutReader = PipeReader(handle: stdoutPipe.fileHandleForReading, limit: limit)
                let stderrReader = PipeReader(handle: stderrPipe.fileHandleForReading, limit: limit)
                stdoutReader.start()
                stderrReader.start()

                process.terminationHandler = { finished in
                    // Pipes hit EOF once the child exits; drain before resuming.
                    stdoutReader.waitUntilFinished()
                    stderrReader.waitUntilFinished()

                    if state.isCancelled {
                        state.finish(continuation, throwing: CancellationError())
                        return
                    }
                    if let error = stdoutReader.error ?? stderrReader.error {
                        state.finish(
                            continuation,
                            throwing: ProcessRunnerError.readFailed(error.localizedDescription)
                        )
                        return
                    }
                    if stdoutReader.overflowed || stderrReader.overflowed {
                        state.finish(
                            continuation,
                            throwing: ProcessRunnerError.outputTooLarge(limit: limit)
                        )
                        return
                    }
                    let result = ProcessResult(
                        stdout: stdoutReader.data,
                        stderr: stderrReader.data,
                        exitCode: finished.terminationStatus
                    )
                    state.finish(continuation, returning: result)
                }

                do {
                    try process.run()
                    state.set(process: process)
                } catch {
                    // Process never started, so close the parent's write ends
                    // to let the reader threads reach EOF.
                    stdoutPipe.fileHandleForWriting.closeFile()
                    stderrPipe.fileHandleForWriting.closeFile()
                    stdoutReader.waitUntilFinished()
                    stderrReader.waitUntilFinished()
                    state.finish(
                        continuation,
                        throwing: ProcessRunnerError.launchFailed(
                            executable: request.executableURL.path,
                            message: error.localizedDescription
                        )
                    )
                }
            }
        } onCancel: {
            state.cancel()
        }
    }
}

private final class ProcessRunState: @unchecked Sendable {
    private let lock = NSLock()
    private var process: Process?
    private var cancelled = false
    private var finished = false

    func set(process: Process) {
        let shouldTerminate: Bool = lock.withLock {
            self.process = process
            return cancelled
        }
        if shouldTerminate {
            process.terminate()
        }
    }

    func cancel() {
        let running: Process? = lock.withLock {
            cancelled = true
            return process
        }
        running?.terminate()
    }

    var isCancelled: Bool {
        lock.withLock { cancelled }
    }

    private func claimFinish() -> Bool {
        lock.withLock {
            if finished { return false }
            finished = true
            return true
        }
    }

    func finish<T: Sendable>(_ continuation: CheckedContinuation<T, Error>, returning value: T) {
        guard claimFinish() else { return }
        continuation.resume(returning: value)
    }

    func finish<T>(_ continuation: CheckedContinuation<T, Error>, throwing error: any Error) {
        guard claimFinish() else { return }
        continuation.resume(throwing: error)
    }
}

private final class PipeReader: @unchecked Sendable {
    private let handle: FileHandle
    private let limit: Int
    private let queue = DispatchQueue(label: "net.fakih.storaclaim.pipe-reader", qos: .userInitiated)
    private let group = DispatchGroup()
    private let lock = NSLock()
    private var buffer = Data()
    private var didOverflow = false
    private var readError: Error?

    init(handle: FileHandle, limit: Int) {
        self.handle = handle
        self.limit = limit
    }

    func start() {
        group.enter()
        queue.async { [self] in
            defer { group.leave() }
            while true {
                let chunk: Data?
                do {
                    chunk = try handle.read(upToCount: 64 * 1024)
                } catch {
                    lock.withLock { readError = error }
                    return
                }
                guard let chunk, !chunk.isEmpty else { return }
                lock.withLock {
                    if didOverflow { return }
                    if buffer.count + chunk.count > limit {
                        didOverflow = true
                        buffer.removeAll(keepingCapacity: false)
                    } else {
                        buffer.append(chunk)
                    }
                }
            }
        }
    }

    func waitUntilFinished() {
        group.wait()
    }

    var data: Data {
        lock.withLock { buffer }
    }

    var overflowed: Bool {
        lock.withLock { didOverflow }
    }

    var error: Error? {
        lock.withLock { readError }
    }
}
