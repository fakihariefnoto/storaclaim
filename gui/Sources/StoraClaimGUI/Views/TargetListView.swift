import SwiftUI
import StoraClaimCore

enum TargetFilter: String, CaseIterable, Identifiable {
    case all = "All"
    case safe = "Safe"
    case review = "Review"

    var id: String { rawValue }
}

struct TargetListView: View {
    let report: ScanReport
    let busy: Bool
    let onClaim: (ScanReport.Target) -> Void
    @Binding var filter: TargetFilter
    @State private var expandedIDs: Set<String> = []

    private var filteredTargets: [ScanReport.Target] {
        switch filter {
        case .all:
            return report.targets
        case .safe:
            return report.targets.filter { $0.risk == .safe }
        case .review:
            return report.targets.filter { $0.risk == .review }
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(alignment: .center, spacing: 8) {
                SectionLabel(
                    title: "Targets",
                    detail: "\(filteredTargets.count)"
                )
                Spacer()
                FilterTabs(selection: $filter)
            }
            .padding(.horizontal, 4)
            .padding(.bottom, 4)

            if filteredTargets.isEmpty {
                Text("No targets match this filter.")
                    .font(.system(size: 11.5))
                    .foregroundStyle(Palette.secondaryText)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 12)
            } else {
                VStack(spacing: 0) {
                    ForEach(filteredTargets, id: \.id) { target in
                        TargetRow(
                            target: target,
                            isExpanded: expandedIDs.contains(target.id),
                            busy: busy,
                            onToggle: { toggle(target.id) },
                            onClaim: { onClaim(target) }
                        )
                        if target.id != filteredTargets.last?.id {
                            Hairline()
                                .padding(.horizontal, 4)
                        }
                    }
                }
            }
        }
        .animation(.easeInOut(duration: 0.16), value: filter)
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

private struct TargetRow: View {
    let target: ScanReport.Target
    let isExpanded: Bool
    let busy: Bool
    let onToggle: () -> Void
    let onClaim: () -> Void
    @State private var isHovering = false

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            Button(action: onToggle) {
                VStack(alignment: .leading, spacing: 4) {
                    HStack(alignment: .firstTextBaseline, spacing: 5) {
                        Text(target.title)
                            .font(.system(size: 12.5, weight: .medium))
                            .foregroundStyle(Palette.ink)
                            .lineLimit(1)
                        if target.isProtected {
                            Image(systemName: "lock.fill")
                                .font(.system(size: 7.5))
                                .foregroundStyle(Palette.tertiaryText)
                                .help("Protected: \(target.protectReason ?? "in use")")
                        }
                        if target.isReportOnly {
                            Image(systemName: "eye")
                                .font(.system(size: 8.5))
                                .foregroundStyle(Palette.tertiaryText)
                                .help("Report-only: never modified by storaclaim")
                        }
                        if target.isDelegated {
                            Image(systemName: "arrow.triangle.branch")
                                .font(.system(size: 8.5))
                                .foregroundStyle(Palette.tertiaryText)
                                .help("Delegated to \(target.delegatedTo ?? "another tool")")
                        }
                        Spacer(minLength: 8)
                        Text(ByteFormat.string(target.effectiveBytes))
                            .font(.system(size: 12.5, weight: .semibold).monospacedDigit())
                            .foregroundStyle(Palette.ink)
                        Image(systemName: "chevron.right")
                            .font(.system(size: 8, weight: .semibold))
                            .foregroundStyle(Palette.tertiaryText)
                            .rotationEffect(.degrees(isExpanded ? 90 : 0))
                            .frame(width: 8)
                    }

                    HStack(spacing: 6) {
                        RiskTag(risk: target.risk)
                        Text(PathFormat.abbreviated(target.path))
                            .font(.system(size: 10.5))
                            .foregroundStyle(Palette.secondaryText)
                            .lineLimit(1)
                            .truncationMode(.middle)
                        Spacer(minLength: 0)
                    }
                }
                .padding(.vertical, 9)
                .padding(.horizontal, 8)
                .background(
                    RoundedRectangle(cornerRadius: 8, style: .continuous)
                        .fill(isHovering ? Palette.hover : Color.clear)
                )
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .onHover { isHovering = $0 }
            .accessibilityLabel("\(target.title), \(target.risk.rawValue) risk, \(ByteFormat.string(target.effectiveBytes))")
            .accessibilityHint(isExpanded ? "Collapses details" : "Shows details")

            if isExpanded {
                details
                    .padding(.horizontal, 4)
                    .padding(.top, 2)
                    .padding(.bottom, 10)
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
    }

    private var details: some View {
        VStack(alignment: .leading, spacing: 9) {
            if !target.hint.isEmpty {
                Text(target.hint)
                    .font(.system(size: 11.5))
                    .foregroundStyle(Palette.secondaryText)
                    .lineSpacing(2)
                    .fixedSize(horizontal: false, vertical: true)
            }

            VStack(alignment: .leading, spacing: 5) {
                detailRow("Path", PathFormat.abbreviated(target.path), monospaced: true, wrap: true)
                if target.files > 0 {
                    detailRow("Files", target.files.formatted())
                }
                if let modified = target.modified {
                    detailRow("Modified", RelativeTime.string(since: modified))
                }
                detailRow("Action", target.action.rawValue)
                if let platform = target.platform, !platform.isEmpty {
                    detailRow("Platform", platform)
                }
                detailRow("Rule", target.rule, monospaced: true)
                if target.isProtected {
                    detailRow("Protected", target.protectReason ?? "device in use", muted: false)
                }
                if target.isReportOnly {
                    detailRow("Ownership", "Report-only, never modified")
                }
                if let delegated = target.delegatedTo {
                    detailRow("Delegated", "Managed by \(delegated)")
                }
                if let restore = target.restore, !restore.isEmpty {
                    detailRow("Restore", restore, monospaced: true, wrap: true)
                }
            }

            if let scanError = target.scanError, !scanError.isEmpty {
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 9, weight: .semibold))
                        .foregroundStyle(Palette.danger)
                    Text("Scan error: \(scanError)")
                        .font(.system(size: 10.5))
                        .foregroundStyle(Palette.danger)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }

            HStack(alignment: .center, spacing: 8) {
                if target.risk == .danger {
                    Text("Danger-risk items can't be claimed from the app yet.")
                        .font(.system(size: 10))
                        .foregroundStyle(Palette.secondaryText)
                } else if !target.isClaimable {
                    Text("Not claimable from the app.")
                        .font(.system(size: 10))
                        .foregroundStyle(Palette.secondaryText)
                }
                Spacer(minLength: 0)
                if target.isClaimable {
                    Button {
                        onClaim()
                    } label: {
                        HStack(spacing: 5) {
                            Text("Claim")
                            Text(ByteFormat.string(target.effectiveBytes))
                                .monospacedDigit()
                        }
                    }
                    .buttonStyle(InkButtonStyle(compact: true, fill: false))
                    .disabled(busy)
                }
            }
        }
        .padding(11)
        .background(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .fill(Palette.inset)
        )
        .overlay(
            RoundedRectangle(cornerRadius: 10, style: .continuous)
                .stroke(Palette.hairline, lineWidth: 1)
        )
    }

    @ViewBuilder
    private func detailRow(
        _ key: String,
        _ value: String,
        monospaced: Bool = false,
        wrap: Bool = false,
        muted: Bool = false
    ) -> some View {
        HStack(alignment: .firstTextBaseline, spacing: 8) {
            Text(key.uppercased())
                .font(.system(size: 8.5, weight: .semibold))
                .tracking(0.55)
                .foregroundStyle(Palette.secondaryText)
                .frame(width: 58, alignment: .leading)
            Text(value)
                .font(.system(size: 10.5, design: monospaced ? .monospaced : .default))
                .foregroundStyle(muted ? Palette.secondaryText : Palette.ink)
                .textSelection(.enabled)
                .lineLimit(wrap ? nil : 2)
                .fixedSize(horizontal: false, vertical: wrap)
                .truncationMode(.middle)
            Spacer(minLength: 0)
        }
    }
}
