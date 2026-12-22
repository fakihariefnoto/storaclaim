import SwiftUI
import StoraClaimCore

enum HistoryFilter: String, CaseIterable, Identifiable {
    case all = "All"
    case undoable = "Undoable"
    case deleted = "Deleted"

    var id: String { rawValue }
}

struct HistoryPanel: View {
    let model: AppModel
    let onRestore: (HistorySession) -> Void
    @State private var filter: HistoryFilter = .all
    @State private var expandedIDs: Set<String> = []

    private var filteredSessions: [HistorySession] {
        switch filter {
        case .all:
            return model.history
        case .undoable:
            return model.history.filter { $0.undoableCount > 0 }
        case .deleted:
            return model.history.filter(\.matchesDeletedFilter)
        }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                HStack(alignment: .center, spacing: 8) {
                    SectionLabel(
                        title: "Action history",
                        detail: "\(filteredSessions.count)"
                    )
                    Spacer()
                    HistoryFilterTabs(selection: $filter)
                }
                .padding(.horizontal, 4)

                if model.history.isEmpty {
                    emptyHistory
                } else if filteredSessions.isEmpty {
                    emptyFilter
                } else {
                    VStack(spacing: 0) {
                        ForEach(filteredSessions) { session in
                            HistorySessionRow(
                                session: session,
                                isExpanded: expandedIDs.contains(session.id),
                                busy: model.isBusy,
                                onToggle: { toggle(session.id) },
                                onRestore: { onRestore(session) }
                            )
                            if session.id != filteredSessions.last?.id {
                                Hairline()
                                    .padding(.horizontal, 4)
                            }
                        }
                    }

                    Text("Undoable items live in \(model.trashDirectoryPath) and can be restored. Permanently deleted items were removed from trash and can't be undone.")
                        .font(.system(size: 10.5))
                        .foregroundStyle(Palette.secondaryText)
                        .lineSpacing(2)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.horizontal, 4)
                        .padding(.top, 2)
                }
            }
            .padding(.horizontal, 14)
            .padding(.top, 12)
            .padding(.bottom, 16)
        }
    }

    private var emptyHistory: some View {
        VStack(spacing: 10) {
            ZStack {
                Circle()
                    .fill(Palette.fill)
                    .frame(width: 46, height: 46)
                Image(systemName: "clock.arrow.circlepath")
                    .font(.system(size: 17, weight: .medium))
                    .foregroundStyle(Palette.secondaryText)
            }
            Text("No action history")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Palette.ink)
            Text("Clean runs appear here with whether their targets can still be restored or were permanently deleted.")
                .font(.system(size: 11.5))
                .foregroundStyle(Palette.secondaryText)
                .multilineTextAlignment(.center)
                .lineSpacing(2)
                .frame(maxWidth: 270)
        }
        .frame(maxWidth: .infinity)
        .padding(.top, 60)
    }

    private var emptyFilter: some View {
        VStack(spacing: 6) {
            Text(emptyFilterTitle)
                .font(.system(size: 12.5, weight: .medium))
                .foregroundStyle(Palette.ink)
            Text(emptyFilterSubtitle)
                .font(.system(size: 11))
                .foregroundStyle(Palette.secondaryText)
                .multilineTextAlignment(.center)
                .lineSpacing(2)
                .frame(maxWidth: 260)
        }
        .frame(maxWidth: .infinity)
        .padding(.top, 40)
    }

    private var emptyFilterTitle: String {
        switch filter {
        case .undoable: return "Nothing to restore"
        case .deleted: return "No permanently deleted items"
        case .all: return "No action history"
        }
    }

    private var emptyFilterSubtitle: String {
        switch filter {
        case .undoable: return "Every trashed session has already been restored or removed."
        case .deleted: return "Nothing has been purged or permanently deleted yet."
        case .all: return ""
        }
    }

    private func toggle(_ id: String) {
        withAnimation(.easeInOut(duration: 0.16)) {
            if expandedIDs.contains(id) {
                expandedIDs.remove(id)
            } else {
                expandedIDs.insert(id)
            }
        }
    }
}

// MARK: - Session row

private struct HistorySessionRow: View {
    let session: HistorySession
    let isExpanded: Bool
    let busy: Bool
    let onToggle: () -> Void
    let onRestore: () -> Void
    @State private var isHovering = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 8) {
                Button(action: onToggle) {
                    HStack(alignment: .center, spacing: 6) {
                        VStack(alignment: .leading, spacing: 3) {
                            HStack(spacing: 6) {
                                Text(titleDate)
                                    .font(.system(size: 12.5, weight: .semibold))
                                    .foregroundStyle(Palette.ink)
                                HistoryStatusBadge(status: session.status)
                            }
                            Text(summaryLine)
                                .font(.system(size: 11).monospacedDigit())
                                .foregroundStyle(Palette.secondaryText)
                            if session.distinctStatusCount > 1 {
                                breakdownLine
                            }
                        }
                        Spacer(minLength: 4)
                        Image(systemName: "chevron.right")
                            .font(.system(size: 8, weight: .semibold))
                            .foregroundStyle(Palette.tertiaryText)
                            .rotationEffect(.degrees(isExpanded ? 90 : 0))
                            .frame(width: 8)
                    }
                    .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityLabel("\(titleDate), \(summaryLine)")
                .accessibilityHint(isExpanded ? "Collapses entries" : "Shows entries")

                if session.undoableCount > 0 {
                    Button("Restore") {
                        onRestore()
                    }
                    .buttonStyle(SoftButtonStyle(compact: true))
                    .disabled(busy)
                }
            }
            .padding(.vertical, 10)
            .padding(.horizontal, 4)
            .background(
                RoundedRectangle(cornerRadius: 8, style: .continuous)
                    .fill(isHovering ? Palette.hover : Color.clear)
            )
            .onHover { isHovering = $0 }

            if isExpanded {
                expandedEntries
                    .padding(.horizontal, 4)
                    .padding(.bottom, 10)
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
    }

    private var titleDate: String {
        let calendar = Calendar.current
        let sameYear = calendar.component(.year, from: session.created) == calendar.component(.year, from: Date())
        if sameYear {
            return session.created.formatted(.dateTime.month(.abbreviated).day().hour().minute())
        }
        return session.created.formatted(.dateTime.year().month(.abbreviated).day().hour().minute())
    }

    private var summaryLine: String {
        let entries = session.entries.count
        let noun = entries == 1 ? "entry" : "entries"
        return "\(ByteFormat.string(session.reclaimedBytes)) reclaimed · \(entries) \(noun) · \(RelativeTime.string(since: session.created))"
    }

    private var breakdownLine: some View {
        let parts = breakdownParts
        return HStack(spacing: 9) {
            ForEach(Array(parts.enumerated()), id: \.offset) { _, part in
                HStack(spacing: 4) {
                    Circle()
                        .fill(part.color)
                        .frame(width: 4.5, height: 4.5)
                    Text(part.text)
                        .font(.system(size: 9.5, weight: .medium))
                        .foregroundStyle(Palette.secondaryText)
                        .lineLimit(1)
                }
            }
        }
    }

    private var breakdownParts: [(text: String, color: Color)] {
        var parts: [(text: String, color: Color)] = []
        if session.undoableCount > 0 {
            parts.append(("\(session.undoableCount) undoable", Palette.safe))
        }
        if session.restoredCount > 0 {
            parts.append(("\(session.restoredCount) restored", Palette.delegated))
        }
        if session.deletedCount > 0 {
            parts.append(("\(session.deletedCount) permanently deleted", Palette.danger))
        }
        if session.compactedCount > 0 {
            parts.append(("\(session.compactedCount) compacted", Palette.review))
        }
        if session.failedCount > 0 {
            parts.append(("\(session.failedCount) failed", Palette.danger))
        }
        if session.skippedCount > 0 {
            parts.append(("\(session.skippedCount) skipped", Palette.secondaryText))
        }
        return parts
    }

    private var expandedEntries: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text("Session \(session.session)")
                    .font(.system(size: 9.5, design: .monospaced))
                    .foregroundStyle(Palette.tertiaryText)
                Spacer()
                if let restoredAt = session.restoredAt {
                    Text("Restored \(RelativeTime.string(since: restoredAt))")
                        .font(.system(size: 9.5))
                        .foregroundStyle(Palette.secondaryText)
                } else if let missingSince = session.missingSince {
                    Text("Removed from trash \(RelativeTime.string(since: missingSince))")
                        .font(.system(size: 9.5))
                        .foregroundStyle(Palette.secondaryText)
                }
            }
            .padding(.horizontal, 10)
            .padding(.top, 9)
            .padding(.bottom, 4)

            ForEach(Array(session.entries.enumerated()), id: \.element.id) { index, entry in
                HistoryEntryRow(entry: entry)
                if index < session.entries.count - 1 {
                    Hairline()
                        .padding(.horizontal, 10)
                        .opacity(0.7)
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
    }
}

// MARK: - Entry row

private struct HistoryEntryRow: View {
    let entry: HistoryEntry

    var body: some View {
        HStack(alignment: .top, spacing: 8) {
            Circle()
                .fill(statusColor)
                .frame(width: 6, height: 6)
                .padding(.top, 4)
            VStack(alignment: .leading, spacing: 2) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(displayName)
                        .font(.system(size: 11.5, weight: .medium))
                        .foregroundStyle(Palette.ink)
                        .lineLimit(1)
                    Spacer(minLength: 6)
                    Text(ByteFormat.string(entry.bytes))
                        .font(.system(size: 11, weight: .semibold).monospacedDigit())
                        .foregroundStyle(Palette.ink)
                }
                Text(PathFormat.abbreviated(entry.entry.path))
                    .font(.system(size: 10))
                    .foregroundStyle(Palette.secondaryText)
                    .lineLimit(1)
                    .truncationMode(.middle)
                HStack(spacing: 5) {
                    Text(statusText)
                        .font(.system(size: 9.5, weight: .medium))
                        .foregroundStyle(statusColor)
                    if !entry.entry.risk.isEmpty {
                        Text("·")
                            .foregroundStyle(Palette.tertiaryText)
                        Text(entry.entry.risk.uppercased())
                            .font(.system(size: 8.5, weight: .semibold))
                            .tracking(0.5)
                            .foregroundStyle(Palette.secondaryText)
                    }
                }
                if let error = entry.entry.error, !error.isEmpty {
                    Text(error)
                        .font(.system(size: 10))
                        .foregroundStyle(Palette.danger)
                        .lineLimit(2)
                        .fixedSize(horizontal: false, vertical: true)
                        .padding(.top, 1)
                }
            }
        }
        .padding(.horizontal, 10)
        .padding(.vertical, 8)
        .help(PathFormat.abbreviated(entry.entry.path))
    }

    private var displayName: String {
        let name = URL(fileURLWithPath: entry.entry.path).lastPathComponent
        return name.isEmpty ? entry.entry.path : name
    }

    private var statusColor: Color {
        switch entry.status {
        case .undoable: return Palette.safe
        case .restored: return Palette.delegated
        case .deleted: return Palette.danger
        case .compacted: return Palette.review
        case .failed: return Palette.danger
        case .skipped: return Palette.secondaryText
        }
    }

    private var statusText: String {
        switch entry.status {
        case .undoable: return "In trash · restorable"
        case .restored: return "Restored to original path"
        case .deleted: return "Permanently deleted · no longer in trash"
        case .compacted: return "Compacted in place · not restorable"
        case .failed: return "Failed"
        case .skipped: return "Skipped"
        }
    }
}

// MARK: - Badges & filter tabs

private struct HistoryStatusBadge: View {
    let status: HistorySessionStatus

    var body: some View {
        HStack(spacing: 4) {
            Circle()
                .fill(color)
                .frame(width: 5, height: 5)
            Text(text.uppercased())
                .font(.system(size: 8, weight: .semibold))
                .tracking(0.55)
        }
        .foregroundStyle(color)
        .padding(.horizontal, 6)
        .padding(.vertical, 2.5)
        .background(
            Capsule()
                .fill(color.opacity(0.10))
        )
        .overlay(
            Capsule()
                .stroke(color.opacity(0.20), lineWidth: 1)
        )
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(text)
    }

    private var text: String {
        switch status {
        case .undoable: return "Undoable"
        case .restored: return "Restored"
        case .deleted: return "Permanently deleted"
        case .compacted: return "Compacted"
        case .failed: return "Failed"
        case .skipped: return "Skipped"
        }
    }

    private var color: Color {
        switch status {
        case .undoable: return Palette.safe
        case .restored: return Palette.delegated
        case .deleted: return Palette.danger
        case .compacted: return Palette.review
        case .failed: return Palette.danger
        case .skipped: return Palette.secondaryText
        }
    }
}

private struct HistoryFilterTabs: View {
    @Binding var selection: HistoryFilter

    var body: some View {
        HStack(spacing: 2) {
            ForEach(HistoryFilter.allCases) { option in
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
                .accessibilityLabel("\(option.rawValue) history")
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
