import Foundation

/// Shared JSON coding for CLI output and the GUI's local cache.
public enum StoraClaimJSON {
    public static func decoder() -> JSONDecoder {
        let decoder = JSONDecoder()
        decoder.dateDecodingStrategy = .custom { decoder in
            let container = try decoder.singleValueContainer()
            let string = try container.decode(String.self)
            guard let date = parseISO8601(string) else {
                throw DecodingError.dataCorruptedError(
                    in: container,
                    debugDescription: "Invalid ISO8601 date: \(string)"
                )
            }
            return date
        }
        return decoder
    }

    public static func encoder() -> JSONEncoder {
        let encoder = JSONEncoder()
        encoder.dateEncodingStrategy = .iso8601
        return encoder
    }

    /// Go's time.Time emits RFC3339Nano: optional fractional seconds with up
    /// to nanosecond precision. ISO8601DateFormatter expects 3 digits, so
    /// trim longer fractions before retrying.
    public static func parseISO8601(_ string: String) -> Date? {
        let fractional = ISO8601DateFormatter()
        fractional.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let date = fractional.date(from: string) {
            return date
        }

        let plain = ISO8601DateFormatter()
        plain.formatOptions = [.withInternetDateTime]
        if let date = plain.date(from: string) {
            return date
        }

        if let normalized = normalizeFraction(string), let date = fractional.date(from: normalized) {
            return date
        }
        if let normalized = normalizeFraction(string), let date = plain.date(from: normalized) {
            return date
        }
        return nil
    }

    /// Shorten ".476944Z" to ".476Z"; pad ".4Z" to ".400Z".
    private static func normalizeFraction(_ string: String) -> String? {
        guard let dot = string.firstIndex(of: ".") else { return nil }
        let afterDot = string.index(after: dot)
        guard afterDot < string.endIndex, string[afterDot].isNumber else { return nil }
        var end = afterDot
        while end < string.endIndex, string[end].isNumber {
            end = string.index(after: end)
        }
        let digits = string[afterDot..<end]
        guard digits.count != 3 else { return string }
        let three = String(digits.prefix(3)).padding(toLength: 3, withPad: "0", startingAt: 0)
        return String(string[..<dot]) + "." + three + String(string[end...])
    }
}
