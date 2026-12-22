import SwiftUI
import StoraClaimCore

// MARK: - Primitives

struct Hairline: View {
    var body: some View {
        Rectangle()
            .fill(Palette.hairline)
            .frame(height: 1)
    }
}

struct SectionLabel: View {
    let title: String
    var detail: String?

    var body: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            Text(title.uppercased())
                .font(.system(size: 9.5, weight: .semibold))
                .tracking(0.85)
                .foregroundStyle(Palette.secondaryText)
            if let detail {
                Text(detail)
                    .font(.system(size: 10, weight: .medium).monospacedDigit())
                    .foregroundStyle(Palette.tertiaryText)
            }
        }
    }
}

struct TagLabel: View {
    let text: String

    var body: some View {
        Text(text.uppercased())
            .font(.system(size: 8, weight: .semibold))
            .tracking(0.6)
            .foregroundStyle(Palette.secondaryText)
            .padding(.horizontal, 5)
            .padding(.vertical, 2)
            .background(
                RoundedRectangle(cornerRadius: 4, style: .continuous)
                    .fill(Palette.fill)
            )
    }
}

struct RiskTag: View {
    let risk: Risk

    var body: some View {
        HStack(spacing: 4) {
            Circle()
                .fill(Palette.risk(risk))
                .frame(width: 5, height: 5)
            Text(risk.rawValue.uppercased())
                .font(.system(size: 8.5, weight: .semibold))
                .tracking(0.55)
                .foregroundStyle(Palette.secondaryText)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(risk.rawValue) risk")
    }
}

private struct SurfaceCardModifier: ViewModifier {
    let radius: CGFloat

    func body(content: Content) -> some View {
        content
            .background(
                RoundedRectangle(cornerRadius: radius, style: .continuous)
                    .fill(Palette.surface)
            )
            .overlay(
                RoundedRectangle(cornerRadius: radius, style: .continuous)
                    .stroke(Palette.hairline, lineWidth: 1)
            )
    }
}

extension View {
    func surfaceCard(radius: CGFloat = 14) -> some View {
        modifier(SurfaceCardModifier(radius: radius))
    }
}

// MARK: - Buttons

/// Primary ink button, adaptive light/dark. Used for the one primary action
/// on a screen.
struct InkButtonStyle: ButtonStyle {
    var compact = false
    var fill = true

    func makeBody(configuration: Configuration) -> some View {
        InkButtonBody(configuration: configuration, compact: compact, fill: fill)
    }

    private struct InkButtonBody: View {
        let configuration: Configuration
        let compact: Bool
        let fill: Bool
        @Environment(\.isEnabled) private var isEnabled

        var body: some View {
            configuration.label
                .font(.system(size: compact ? 11 : 12.5, weight: .semibold))
                .foregroundStyle(Palette.onInk)
                .padding(.horizontal, compact ? 10 : 14)
                .frame(height: compact ? 26 : 34)
                .frame(maxWidth: fill ? .infinity : nil)
                .background(
                    RoundedRectangle(cornerRadius: compact ? 7 : 9, style: .continuous)
                        .fill(Palette.ink.opacity(isEnabled ? (configuration.isPressed ? 0.78 : 1) : 0.32))
                )
                .contentShape(RoundedRectangle(cornerRadius: compact ? 7 : 9, style: .continuous))
                .animation(.easeOut(duration: 0.12), value: configuration.isPressed)
        }
    }
}

/// Quiet secondary button with hairline border and subtle fill.
struct SoftButtonStyle: ButtonStyle {
    var compact = false
    var fullWidth = false

    func makeBody(configuration: Configuration) -> some View {
        SoftButtonBody(configuration: configuration, compact: compact, fullWidth: fullWidth)
    }

    private struct SoftButtonBody: View {
        let configuration: Configuration
        let compact: Bool
        let fullWidth: Bool
        @Environment(\.isEnabled) private var isEnabled

        var body: some View {
            configuration.label
                .font(.system(size: compact ? 11 : 12, weight: .medium))
                .foregroundStyle(Palette.ink)
                .padding(.horizontal, compact ? 10 : 12)
                .frame(height: compact ? 26 : 34)
                .frame(maxWidth: fullWidth ? .infinity : nil)
                .background(
                    RoundedRectangle(cornerRadius: compact ? 7 : 9, style: .continuous)
                        .fill(configuration.isPressed ? Palette.fillStrong : Palette.fill)
                )
                .overlay(
                    RoundedRectangle(cornerRadius: compact ? 7 : 9, style: .continuous)
                        .stroke(Palette.hairline, lineWidth: 1)
                )
                .contentShape(RoundedRectangle(cornerRadius: compact ? 7 : 9, style: .continuous))
                .opacity(isEnabled ? 1 : 0.4)
                .animation(.easeOut(duration: 0.12), value: configuration.isPressed)
        }
    }
}

/// Icon-only header button with hover highlight.
struct IconButton: View {
    let systemName: String
    let help: String
    var isActive = false
    let action: () -> Void
    @State private var isHovering = false
    @Environment(\.isEnabled) private var isEnabled

    var body: some View {
        Button(action: action) {
            Image(systemName: systemName)
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundStyle(isActive ? Palette.ink : Palette.secondaryText)
                .frame(width: 28, height: 28)
                .background(
                    RoundedRectangle(cornerRadius: 7, style: .continuous)
                        .fill(isActive || (isHovering && isEnabled) ? Palette.hover : Color.clear)
                )
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { isHovering = $0 }
        .opacity(isEnabled ? 1 : 0.35)
        .help(help)
        .accessibilityLabel(help)
    }
}

// MARK: - Target filter

struct FilterTabs: View {
    @Binding var selection: TargetFilter

    var body: some View {
        HStack(spacing: 2) {
            ForEach(TargetFilter.allCases) { option in
                let selected = selection == option
                Button {
                    selection = option
                } label: {
                    Text(option.rawValue)
                        .font(.system(size: 10, weight: selected ? .semibold : .medium))
                        .foregroundStyle(selected ? Palette.onInk : Palette.secondaryText)
                        .padding(.horizontal, 8)
                        .frame(height: 20)
                        .background(
                            RoundedRectangle(cornerRadius: 5, style: .continuous)
                                .fill(selected ? Palette.ink : Color.clear)
                        )
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("\(option.rawValue) targets")
                .accessibilityAddTraits(selected ? .isSelected : [])
            }
        }
        .padding(2)
        .background(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .fill(Palette.inset)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 7, style: .continuous)
                .stroke(Palette.hairline, lineWidth: 1)
        )
    }
}

// MARK: - Banners

struct BannerView: View {
    enum Style {
        case error
        case success
        case progress

        var color: Color {
            switch self {
            case .error: return Palette.danger
            case .success: return Palette.safe
            case .progress: return Palette.ink
            }
        }

        var icon: String {
            switch self {
            case .error: return "exclamationmark.triangle.fill"
            case .success: return "checkmark.circle.fill"
            case .progress: return "arrow.triangle.2.circlepath"
            }
        }
    }

    let style: Style
    let text: String
    var onDismiss: (() -> Void)?

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            if style == .progress {
                ProgressView()
                    .controlSize(.mini)
                    .scaleEffect(0.85)
                    .frame(width: 12, height: 12)
            } else {
                Image(systemName: style.icon)
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundStyle(style.color)
                    .frame(width: 12, height: 12)
                    .padding(.top, 1)
            }
            Text(text)
                .font(.system(size: 11.5))
                .foregroundStyle(Palette.ink)
                .lineSpacing(1.5)
                .textSelection(.enabled)
                .fixedSize(horizontal: false, vertical: true)
            Spacer(minLength: 4)
            if let onDismiss {
                Button(action: onDismiss) {
                    Image(systemName: "xmark")
                        .font(.system(size: 8.5, weight: .bold))
                        .foregroundStyle(Palette.secondaryText)
                        .frame(width: 18, height: 18)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .help("Dismiss")
                .accessibilityLabel("Dismiss")
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .background(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .fill(style.color.opacity(style == .progress ? 0.055 : 0.085))
        )
        .overlay(
            RoundedRectangle(cornerRadius: 9, style: .continuous)
                .stroke(style.color.opacity(style == .progress ? 0.12 : 0.18), lineWidth: 1)
        )
    }
}
