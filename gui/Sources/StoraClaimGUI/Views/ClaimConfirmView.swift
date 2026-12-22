import SwiftUI
import StoraClaimCore

enum PendingConfirmation: Equatable {
    case claimSafe(count: Int, bytes: Int64)
    case claimTarget(id: String, title: String, bytes: Int64, risk: Risk)
    case restore(session: String, entries: Int, freed: Int64)

    var title: String {
        switch self {
        case .claimSafe: return "Claim safe storage"
        case .claimTarget: return "Claim this target"
        case .restore: return "Restore session"
        }
    }

    var subtitle: String {
        switch self {
        case .claimSafe(let count, let bytes):
            let noun = count == 1 ? "target" : "targets"
            return "\(count) \(noun) · \(ByteFormat.string(bytes))"
        case .claimTarget(_, _, let bytes, let risk):
            return "\(risk.rawValue.capitalized) risk · \(ByteFormat.string(bytes))"
        case .restore(_, let entries, let freed):
            let noun = entries == 1 ? "entry" : "entries"
            return "\(entries) \(noun) · \(ByteFormat.string(freed))"
        }
    }

    var message: String {
        switch self {
        case .claimSafe:
            return "Move these safe targets into the restorable StoraClaim trash."
        case .claimTarget(_, let title, _, _):
            return "Move \"\(title)\" into the restorable StoraClaim trash."
        case .restore(_, let entries, _):
            let noun = entries == 1 ? "entry" : "entries"
            return "Move \(entries) trashed \(noun) back to their original paths."
        }
    }

    var note: String {
        switch self {
        case .claimSafe:
            return "Safe items regenerate from source; nothing is permanently deleted. Undo anytime from History."
        case .claimTarget(_, _, _, let risk):
            switch risk {
            case .safe:
                return "Safe items regenerate from source with no user data lost."
            case .review:
                return "Review-risk items may need to be re-downloaded or rebuilt."
            case .danger:
                return "Danger-risk items are not claimable from the app."
            }
        case .restore:
            return "If a file already exists at its original path, that entry may be skipped."
        }
    }

    var confirmLabel: String {
        switch self {
        case .claimSafe(_, let bytes):
            return "Claim \(ByteFormat.string(bytes))"
        case .claimTarget(_, _, let bytes, _):
            return "Claim \(ByteFormat.string(bytes))"
        case .restore:
            return "Restore"
        }
    }

    var badgeIcon: String {
        switch self {
        case .claimSafe: return "checkmark.shield.fill"
        case .claimTarget(_, _, _, let risk): return Palette.riskSymbol(risk)
        case .restore: return "arrow.uturn.backward.circle.fill"
        }
    }

    var badgeTint: Color {
        switch self {
        case .claimSafe: return Palette.safe
        case .claimTarget(_, _, _, let risk): return Palette.risk(risk)
        case .restore: return Palette.ink
        }
    }

    func rows(trashPath: String) -> [(label: String, value: String)] {
        switch self {
        case .claimSafe(let count, let bytes):
            return [
                ("Targets", "\(count)"),
                ("Reclaim", ByteFormat.string(bytes)),
                ("Trash", trashPath),
            ]
        case .claimTarget(_, let title, let bytes, _):
            return [
                ("Target", title),
                ("Reclaim", ByteFormat.string(bytes)),
                ("Trash", trashPath),
            ]
        case .restore(let session, let entries, let freed):
            return [
                ("Session", session),
                ("Entries", "\(entries)"),
                ("Restore", ByteFormat.string(freed)),
                ("To", "Original paths"),
            ]
        }
    }
}

struct ClaimConfirmView: View {
    let confirmation: PendingConfirmation
    let trashPath: String
    let onCancel: () -> Void
    let onConfirm: () -> Void

    private var rows: [(label: String, value: String)] {
        confirmation.rows(trashPath: trashPath)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 11) {
                ZStack {
                    RoundedRectangle(cornerRadius: 10, style: .continuous)
                        .fill(confirmation.badgeTint.opacity(0.12))
                        .frame(width: 38, height: 38)
                    Image(systemName: confirmation.badgeIcon)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(confirmation.badgeTint)
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(confirmation.title)
                        .font(.system(size: 16, weight: .semibold))
                        .tracking(-0.2)
                        .foregroundStyle(Palette.ink)
                    Text(confirmation.subtitle)
                        .font(.system(size: 11).monospacedDigit())
                        .foregroundStyle(Palette.secondaryText)
                }
            }

            Text(confirmation.message)
                .font(.system(size: 12))
                .foregroundStyle(Palette.secondaryText)
                .lineSpacing(2)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 14)

            VStack(spacing: 0) {
                ForEach(Array(rows.enumerated()), id: \.offset) { index, row in
                    HStack(alignment: .firstTextBaseline, spacing: 10) {
                        Text(row.label.uppercased())
                            .font(.system(size: 8.5, weight: .semibold))
                            .tracking(0.6)
                            .foregroundStyle(Palette.secondaryText)
                            .frame(width: 56, alignment: .leading)
                        Text(row.value)
                            .font(.system(size: 11, design: .monospaced))
                            .foregroundStyle(Palette.ink)
                            .lineLimit(2)
                            .truncationMode(.middle)
                            .textSelection(.enabled)
                        Spacer(minLength: 0)
                    }
                    .padding(.horizontal, 11)
                    .padding(.vertical, 8)
                    if index < rows.count - 1 {
                        Hairline()
                    }
                }
            }
            .background(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(Palette.inset)
            )
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Palette.hairline, lineWidth: 1)
            )
            .padding(.top, 14)

            Text(confirmation.note)
                .font(.system(size: 11))
                .foregroundStyle(Palette.secondaryText)
                .lineSpacing(2)
                .fixedSize(horizontal: false, vertical: true)
                .padding(.top, 12)

            Spacer(minLength: 12)

            HStack(spacing: 8) {
                Button("Cancel", action: onCancel)
                    .buttonStyle(SoftButtonStyle(fullWidth: true))
                    .keyboardShortcut(.cancelAction)
                Button(confirmation.confirmLabel, action: onConfirm)
                    .buttonStyle(InkButtonStyle())
            }
        }
        .padding(18)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }
}
