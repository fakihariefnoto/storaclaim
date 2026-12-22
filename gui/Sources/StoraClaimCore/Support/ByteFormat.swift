import Foundation

/// Byte and duration formatting matching the CLI's human output.
public enum ByteFormat {
    /// Mirrors `internal/render/humanize.go` Bytes. Binary units, one decimal,
    /// no space for K/M/G/T/P/E, space for B.
    public static func string(_ bytes: Int64) -> String {
        guard bytes >= 0 else { return "0 B" }
        let unit: Int64 = 1024
        if bytes < unit { return "\(bytes) B" }
        var div = unit
        var exp = 0
        var x = bytes / unit
        while x >= unit && exp < 5 {
            div *= unit
            exp += 1
            x /= unit
        }
        let suffixes: [Character] = ["K", "M", "G", "T", "P", "E"]
        let value = Double(bytes) / Double(div)
        return String(format: "%.1f", value) + String(suffixes[exp])
    }

    /// Integer percentage of used over total, truncated like Go's Percent.
    public static func percent(used: Int64, total: Int64) -> Int {
        guard total > 0 else { return 0 }
        return Int(Double(used) / Double(total) * 100)
    }
}

/// Compact duration for the scan footer, e.g. "850ms", "4.1s".
public enum DurationFormat {
    public static func string(milliseconds: Int64) -> String {
        if milliseconds < 0 { return "0ms" }
        if milliseconds < 1000 { return "\(milliseconds)ms" }
        let seconds = Double(milliseconds) / 1000
        if seconds < 60 { return String(format: "%.1fs", seconds) }
        let minutes = Int(seconds) / 60
        let remainder = Int(seconds) % 60
        return "\(minutes)m \(remainder)s"
    }
}

/// Relative ages matching `render.Age`.
public enum RelativeTime {
    public static func string(since date: Date, now: Date = Date()) -> String {
        let seconds = now.timeIntervalSince(date)
        if seconds < 60 { return "just now" }
        if seconds < 3600 { return "\(Int(seconds / 60))m ago" }
        if seconds < 86400 { return "\(Int(seconds / 3600))h ago" }
        return "\(Int(seconds / 86400))d ago"
    }
}

/// Shorten home-prefixed paths to `~` like the CLI.
public enum PathFormat {
    public static func abbreviated(_ path: String, home: String = NSHomeDirectory()) -> String {
        guard !home.isEmpty else { return path }
        if path == home { return "~" }
        if path.hasPrefix(home + "/") {
            return "~" + String(path.dropFirst(home.count))
        }
        return path
    }
}
