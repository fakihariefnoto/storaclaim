import AppKit
import SwiftUI
import StoraClaimCore

/// Warm monochrome palette with muted semantic accents. All colors adapt to
/// light and dark appearance through NSColor dynamic providers.
enum Palette {
    static let ink = adaptive(light: NSColor(hex: 0x1C1B19), dark: NSColor(hex: 0xF3F1EC))
    static let onInk = adaptive(light: NSColor(hex: 0xFBFAF7), dark: NSColor(hex: 0x1A1917))
    static let secondaryText = adaptive(light: NSColor(hex: 0x6F6B64), dark: NSColor(hex: 0xA6A29A))
    static let tertiaryText = adaptive(light: NSColor(hex: 0x9B968F), dark: NSColor(hex: 0x77736C))

    static let safe = adaptive(light: NSColor(hex: 0x3D7A56), dark: NSColor(hex: 0x77B98E))
    static let review = adaptive(light: NSColor(hex: 0xA56D1E), dark: NSColor(hex: 0xDCB06A))
    static let danger = adaptive(light: NSColor(hex: 0xB2473F), dark: NSColor(hex: 0xE08981))
    static let delegated = adaptive(light: NSColor(hex: 0x666A83), dark: NSColor(hex: 0xA4A8C2))

    static let surface = adaptive(
        light: NSColor(hex: 0xFFFFFF, alpha: 0.78),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.06)
    )
    static let inset = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.035),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.045)
    )
    static let hover = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.04),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.055)
    )
    static let track = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.07),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.10)
    )
    static let hairline = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.075),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.09)
    )
    static let fill = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.055),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.075)
    )
    static let fillStrong = adaptive(
        light: NSColor(hex: 0x000000, alpha: 0.09),
        dark: NSColor(hex: 0xFFFFFF, alpha: 0.11)
    )

    static func risk(_ risk: Risk) -> Color {
        switch risk {
        case .safe: return safe
        case .review: return review
        case .danger: return danger
        }
    }

    static func riskSymbol(_ risk: Risk) -> String {
        switch risk {
        case .safe: return "checkmark.circle.fill"
        case .review: return "exclamationmark.circle.fill"
        case .danger: return "xmark.octagon.fill"
        }
    }

    private static func adaptive(light: NSColor, dark: NSColor) -> Color {
        Color(nsColor: NSColor(name: nil) { appearance in
            let isDark = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            return isDark ? dark : light
        })
    }
}

extension NSColor {
    convenience init(hex: UInt32, alpha: CGFloat = 1) {
        self.init(
            srgbRed: CGFloat((hex >> 16) & 0xFF) / 255,
            green: CGFloat((hex >> 8) & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255,
            alpha: alpha
        )
    }
}

enum CategoryPresentation {
    static func glyph(for category: String) -> String {
        switch category {
        case "apple": return "⌬"
        case "flutter": return "◆"
        case "go": return "◇"
        case "node": return "⬢"
        case "rust": return "⚙"
        case "editor": return "▤"
        case "ai": return "✻"
        case "reactnative": return "⬡"
        case "container": return "◈"
        case "android": return "▣"
        case "python": return "⏣"
        default: return "•"
        }
    }

    static func name(for category: String) -> String {
        switch category {
        case "reactnative": return "react native"
        default: return category
        }
    }
}
