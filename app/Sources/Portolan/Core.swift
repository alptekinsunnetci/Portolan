// Copyright (c) 2026 <Alptekin Sünnetci - https://alptekin.sunnetci.net>

import Foundation
import CCore

/// Error codes of core/bridge/api.go.
enum CoreErrorCode: String {
    case error = "error"
    case invalid = "invalid"
    case locked = "locked"
    case wrongPassword = "wrongPassword"
    case auth = "auth"
    case passphraseRequired = "passphraseRequired"
    case hostKeyRejected = "hostKeyRejected"
    case certRejected = "certRejected"
    case canceled = "canceled"
    case notConnected = "notConnected"
    case notFound = "notFound"
    case exists = "exists"
    case binary = "binary"
    case tooLarge = "tooLarge"
    case conflict = "conflict"
    case unencodable = "unencodable"
}

/// An error returned by the Go core. The message is already translated.
struct CoreError: LocalizedError {
    var code: CoreErrorCode
    var message: String
    var line: Int = 0
    var column: Int = 0
    var char: String = ""

    var errorDescription: String? { message }
}

/// The result of methods without a result.
struct Empty: Codable {}

private struct WireError: Decodable {
    var code: String
    var message: String
    var line: Int
    var column: Int
    var char: String

    enum CodingKeys: String, CodingKey {
        case code = "code"
        case message = "message"
        case line = "line"
        case column = "column"
        case char = "char"
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        code = try c.decodeIfPresent(String.self, forKey: .code) ?? "error"
        message = try c.decodeIfPresent(String.self, forKey: .message) ?? ""
        line = try c.decodeIfPresent(Int.self, forKey: .line) ?? 0
        column = try c.decodeIfPresent(Int.self, forKey: .column) ?? 0
        char = try c.decodeIfPresent(String.self, forKey: .char) ?? ""
    }
}

private struct ErrorEnvelope: Decodable {
    var error: WireError?

    enum CodingKeys: String, CodingKey { case error = "error" }
}

private struct ResultEnvelope<R: Decodable>: Decodable {
    var result: R?

    enum CodingKeys: String, CodingKey { case result = "result" }
}

private struct Request<P: Encodable>: Encodable {
    var method: String
    var params: P?

    enum CodingKeys: String, CodingKey {
        case method = "method"
        case params = "params"
    }
}

private struct NoParams: Encodable {}

/// Thin wrapper over the four C functions of libmsccore. Not an actor: every
/// method is safe from any thread. Blocking calls run on a background queue.
final class Core {
    static let shared = Core()

    private let queue = DispatchQueue(label: "net.sunnetci.Portolan.core",
                                      qos: .userInitiated,
                                      attributes: .concurrent)

    private init() {}

    /// ~/Library/Application Support/Portolan, created with mode 0700. The
    /// folder of macSFTPClient, the app's former name, is moved there once.
    static func dataDirectory() -> URL {
        let fm = FileManager.default
        let base = fm.urls(for: .applicationSupportDirectory, in: .userDomainMask).first
            ?? URL(fileURLWithPath: NSHomeDirectory()).appendingPathComponent("Library/Application Support")
        let dir = base.appendingPathComponent("Portolan", isDirectory: true)
        Migration.moveDataFolder(to: dir)
        if !fm.fileExists(atPath: dir.path) {
            try? fm.createDirectory(at: dir, withIntermediateDirectories: true,
                                    attributes: [FileAttributeKey.posixPermissions: NSNumber(value: Int16(0o700))])
        }
        return dir
    }

    /// Calls MSC_Init. Fast and local, so it runs synchronously at startup.
    func initialize(language: String) throws -> InitResult {
        let params = InitParams(dataDir: Core.dataDirectory().path, language: language)
        let json = try Core.encodeString(params)
        let data: Data = json.withCString { cstr -> Data in
            return Core.take(MSC_Init(cstr))
        }
        return try Core.decodeResponse(InitResult.self, from: data)
    }

    // MARK: - Calls

    /// Calls a method with parameters and decodes its result.
    func call<P: Encodable, R: Decodable>(_ method: String, _ params: P) async throws -> R {
        let request = Request<P>(method: method, params: params)
        return try await perform(request, R.self)
    }

    /// Calls a method without parameters and decodes its result.
    func call<R: Decodable>(_ method: String) async throws -> R {
        let request = Request<NoParams>(method: method, params: nil)
        return try await perform(request, R.self)
    }

    /// Calls a method with parameters whose result is Empty.
    func send<P: Encodable>(_ method: String, _ params: P) async throws {
        let request = Request<P>(method: method, params: params)
        _ = try await perform(request, Empty.self)
    }

    /// Calls a method without parameters whose result is Empty.
    func send(_ method: String) async throws {
        let request = Request<NoParams>(method: method, params: nil)
        _ = try await perform(request, Empty.self)
    }

    private func perform<P: Encodable, R: Decodable>(_ request: Request<P>, _ type: R.Type) async throws -> R {
        let json = try Core.encodeString(request)
        return try await withCheckedThrowingContinuation { (cont: CheckedContinuation<R, Error>) in
            queue.async {
                let data: Data = json.withCString { cstr -> Data in
                    return Core.take(MSC_Call(cstr))
                }
                do {
                    let value = try Core.decodeResponse(R.self, from: data)
                    cont.resume(returning: value)
                } catch {
                    cont.resume(throwing: error)
                }
            }
        }
    }

    // MARK: - Events

    /// Starts the event pump: one background thread loops on
    /// MSC_NextEvents and yields every non-empty batch, in order.
    func eventStream() -> AsyncStream<[CoreEvent]> {
        return AsyncStream<[CoreEvent]> { continuation in
            let thread = Thread {
                let decoder = JSONDecoder()
                while true {
                    let data = Core.take(MSC_NextEvents(500))
                    if data.isEmpty {
                        continue
                    }
                    guard let events = try? decoder.decode([CoreEvent].self, from: data),
                          !events.isEmpty else {
                        continue
                    }
                    continuation.yield(events)
                }
            }
            thread.name = "msccore-events"
            thread.qualityOfService = .userInitiated
            thread.start()
        }
    }

    // MARK: - Helpers

    /// Copies a string returned by the library and frees it.
    private static func take(_ ptr: UnsafeMutablePointer<CChar>?) -> Data {
        guard let p = ptr else {
            return Data()
        }
        let length = strlen(p)
        let data = Data(bytes: p, count: length)
        MSC_Free(p)
        return data
    }

    private static func encodeString<T: Encodable>(_ value: T) throws -> String {
        let data = try JSONEncoder().encode(value)
        guard let s = String(data: data, encoding: .utf8) else {
            throw CoreError(code: .invalid, message: L("İstek hazırlanamadı."))
        }
        return s
    }

    private static func decodeResponse<R: Decodable>(_ type: R.Type, from data: Data) throws -> R {
        let decoder = JSONDecoder()
        if data.isEmpty {
            throw CoreError(code: .error, message: L("Çekirdekten yanıt alınamadı."))
        }
        if let env = try? decoder.decode(ErrorEnvelope.self, from: data), let err = env.error {
            let code = CoreErrorCode(rawValue: err.code) ?? .error
            throw CoreError(code: code, message: err.message, line: err.line, column: err.column, char: err.char)
        }
        do {
            let env = try decoder.decode(ResultEnvelope<R>.self, from: data)
            if let result = env.result {
                return result
            }
        } catch {
            throw CoreError(code: .error, message: L("Çekirdeğin yanıtı okunamadı: %@", error.localizedDescription))
        }
        // "result" missing or null: an empty list or an empty object.
        if let value = try? decoder.decode(R.self, from: Data("[]".utf8)) {
            return value
        }
        if let value = try? decoder.decode(R.self, from: Data("{}".utf8)) {
            return value
        }
        throw CoreError(code: .error, message: L("Çekirdekten yanıt alınamadı."))
    }
}
