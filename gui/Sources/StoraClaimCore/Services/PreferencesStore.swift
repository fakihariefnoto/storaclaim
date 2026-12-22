import Foundation

public enum RefreshInterval: Double, Codable, CaseIterable, Sendable, Identifiable {
    case manual = 0
    case fiveMinutes = 300
    case fifteenMinutes = 900
    case oneHour = 3600

    public var id: Double { rawValue }

    public var label: String {
        switch self {
        case .manual: return "Manually"
        case .fiveMinutes: return "Every 5 minutes"
        case .fifteenMinutes: return "Every 15 minutes"
        case .oneHour: return "Every hour"
        }
    }
}

public struct Preferences: Codable, Equatable, Sendable {
    public var cliPathOverride: String
    public var refreshInterval: RefreshInterval
    public var showReclaimableInMenuBar: Bool

    public init(
        cliPathOverride: String = "",
        refreshInterval: RefreshInterval = .fifteenMinutes,
        showReclaimableInMenuBar: Bool = false
    ) {
        self.cliPathOverride = cliPathOverride
        self.refreshInterval = refreshInterval
        self.showReclaimableInMenuBar = showReclaimableInMenuBar
    }
}

public protocol PreferencesStoring: Sendable {
    func load() -> Preferences
    func save(_ preferences: Preferences)
}

public final class UserDefaultsPreferences: PreferencesStoring, @unchecked Sendable {
    private let defaults: UserDefaults
    private let key = "net.fakih.storaclaim.preferences.v1"

    public init(defaults: UserDefaults = .standard) {
        self.defaults = defaults
    }

    public func load() -> Preferences {
        guard let data = defaults.data(forKey: key),
              let preferences = try? JSONDecoder().decode(Preferences.self, from: data)
        else {
            return Preferences()
        }
        return preferences
    }

    public func save(_ preferences: Preferences) {
        guard let data = try? JSONEncoder().encode(preferences) else { return }
        defaults.set(data, forKey: key)
    }
}
