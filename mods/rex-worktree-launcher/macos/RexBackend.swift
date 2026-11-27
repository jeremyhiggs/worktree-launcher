import Foundation

struct RexContext: Codable, Sendable {
    let projectRoot: String?
    let worktreeRoot: String?
    let path: String?
    let current: String?
    let rex: String?
    let instanceId: String
    let sessionId: String
    let clientId: String?
    let palette: [String: String]?

    static func read(arguments: [String]) throws -> Self {
        guard arguments.count == 4, arguments[1] == "rex-panel", arguments[2] == "--request" else {
            throw BackendError(message: "Open Worktree Launcher from Rex’s command palette.")
        }
        return try RexBackend.decoder().decode(Self.self, from: Data(arguments[3].utf8))
    }
}

struct RexProject: Codable, Hashable, Sendable {
    let id: String
    let path: String
    let root: String
    let label: String
    let basename: String
    let explicit: Bool?
}

struct RexBranch: Decodable, Sendable {
    let ref: String
    let name: String
    let label: String
    let checkout: String?
}

struct RexSelection: Decodable, Hashable, Sendable {
    let project: RexProject
    let ref: String
}

struct RexRemote: Decodable, Sendable {
    let name: String
}

struct RexProgram: Decodable, Sendable {
    let key: String
    let name: String
    let installed: Bool
}

struct RexDestination: Codable, Sendable {
    let path: String
}

struct RexOpened: Decodable, Sendable {
    let name: String
    let focused: Bool
}

struct RexRequest: Encodable, Sendable {
    struct Config: Encodable, Sendable {
        let projectRoot: String?
        let worktreeRoot: String?
    }

    struct Launch: Encodable, Sendable {
        let key: String
        let prompt: String?
    }

    let operation: String
    var config: Config?
    var path: String?
    var project: RexProject?
    var action: String?
    var ref: String?
    var name: String?
    var remote: String?
    var request: RexDestination?
    var launch: Launch?
    var explicit: Bool?
    var panel: RexContext?
}

struct BackendError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

struct RexBackend: Sendable {
    let context: RexContext
    let helper: URL

    static func decoder() -> JSONDecoder {
        let decoder = JSONDecoder()
        decoder.keyDecodingStrategy = .convertFromSnakeCase
        return decoder
    }

    func call<Value: Decodable & Sendable>(_ request: RexRequest, as type: Value.Type) async throws -> Value {
        var request = request
        request.config = .init(projectRoot: context.projectRoot, worktreeRoot: context.worktreeRoot)
        var environment = ProcessInfo.processInfo.environment
        if let path = context.path, request.panel == nil {
            environment["PATH"] = [path, environment["PATH"]].compactMap { $0 }.joined(separator: ":")
        }
        let encoder = JSONEncoder()
        encoder.keyEncodingStrategy = .convertToSnakeCase
        let input = try encoder.encode(request)
        let invocation = HelperInvocation()
        let processEnvironment = environment
        return try await withTaskCancellationHandler {
            try await Task.detached {
                let output = try invocation.run(helper: helper, input: input, environment: processEnvironment)
                return try Self.decoder().decode(type, from: output)
            }.value
        } onCancel: {
            invocation.cancel()
        }
    }

    func selection(path: String, explicit: Bool = false) async throws -> RexSelection {
        do {
            return try await call(.init(operation: "selection", path: path, explicit: explicit), as: RexSelection.self)
        } catch is BackendError where !explicit && context.projectRoot != nil {
            return try await call(.init(operation: "selection", path: path, explicit: true), as: RexSelection.self)
        }
    }
}

private final class HelperInvocation: @unchecked Sendable {
    private let lock = NSLock()
    private var process: Process?
    private var cancelled = false

    func run(helper: URL, input: Data, environment: [String: String]) throws -> Data {
        let child = Process()
        let stdin = Pipe()
        let stdout = Pipe()
        child.executableURL = helper
        child.arguments = ["rex-api", "--request", "-"]
        child.environment = environment
        child.standardInput = stdin
        child.standardOutput = stdout
        child.standardError = FileHandle.nullDevice
        try lock.withLock {
            if cancelled { throw CancellationError() }
            try child.run()
            process = child
        }
        defer { lock.withLock { process = nil } }
        let request = stdin.fileHandleForWriting
        do {
            try request.write(contentsOf: input)
            try request.close()
        } catch {
            try? request.close()
            cancel()
            child.waitUntilExit()
            throw error
        }
        let output = stdout.fileHandleForReading.readDataToEndOfFile()
        child.waitUntilExit()
        if lock.withLock({ cancelled }) { throw CancellationError() }
        guard child.terminationStatus == 0 else {
            struct Failure: Decodable {
                struct Detail: Decodable { let message: String }
                let error: Detail
            }
            let failure = try? RexBackend.decoder().decode(Failure.self, from: output)
            throw BackendError(message: failure?.error.message ?? "The Worktree Launcher helper did not respond.")
        }
        return output
    }

    func cancel() {
        lock.withLock {
            cancelled = true
            if let process, process.isRunning { process.terminate() }
        }
    }
}
