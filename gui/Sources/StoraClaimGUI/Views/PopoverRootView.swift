import SwiftUI
import StoraClaimCore

struct PopoverRootView: View {
    private enum Panel {
        case stats
        case history
    }

    let model: AppModel
    let onOpenSettings: () -> Void
    @State private var pending: PendingConfirmation?
    @State private var panel: Panel = .stats
    @State private var filter: TargetFilter = .all

    var body: some View {
        VStack(spacing: 0) {
            header
            Hairline()
            if pending == nil && hasBanners {
                VStack(spacing: 8) {
                    banners
                }
                .padding(.horizontal, 14)
                .padding(.top, 12)
            }
            content
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
        }
        .frame(width: 400, height: 620)
        .onAppear {
            model.reloadHistory()
            Task { await model.refreshIfStale() }
        }
    }

    // MARK: - Header

    @ViewBuilder
    private var header: some View {
        if pending != nil {
            HStack(spacing: 8) {
                brandMark
                VStack(alignment: .leading, spacing: 1) {
                    Text("Confirm")
                        .font(.system(size: 13.5, weight: .semibold))
                        .tracking(-0.1)
                        .foregroundStyle(Palette.ink)
                    Text("Review before continuing")
                        .font(.system(size: 10.5))
                        .foregroundStyle(Palette.secondaryText)
                }
                Spacer(minLength: 6)
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 9)
        } else if panel == .history {
            HStack(spacing: 8) {
                IconButton(systemName: "chevron.left", help: "Back to stats") {
                    panel = .stats
                }
                VStack(alignment: .leading, spacing: 1) {
                    Text("History")
                        .font(.system(size: 13.5, weight: .semibold))
                        .tracking(-0.1)
                        .foregroundStyle(Palette.ink)
                    Text(historySubtitle)
                        .font(.system(size: 10.5).monospacedDigit())
                        .foregroundStyle(Palette.secondaryText)
                        .lineLimit(1)
                }
                Spacer(minLength: 6)
                IconButton(systemName: "arrow.clockwise", help: "Reload history") {
                    model.reloadHistory()
                }
                moreMenu
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 9)
        } else {
            HStack(spacing: 8) {
                brandMark
                VStack(alignment: .leading, spacing: 1) {
                    Text("StoraClaim")
                        .font(.system(size: 13.5, weight: .semibold))
                        .tracking(-0.1)
                        .foregroundStyle(Palette.ink)
                    statusLine
                }
                Spacer(minLength: 6)
                IconButton(systemName: "clock.arrow.circlepath", help: "Action history") {
                    panel = .history
                    model.reloadHistory()
                }
                IconButton(systemName: "arrow.clockwise", help: "Scan now") {
                    Task { await model.scan() }
                }
                .disabled(model.isBusy)
                moreMenu
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 9)
        }
    }

    private var brandMark: some View {
        RoundedRectangle(cornerRadius: 6, style: .continuous)
            .fill(Palette.ink)
            .frame(width: 22, height: 22)
            .overlay(
                Image(systemName: "internaldrive")
                    .font(.system(size: 10.5, weight: .semibold))
                    .foregroundStyle(Palette.onInk)
            )
            .accessibilityHidden(true)
    }

    @ViewBuilder
    private var statusLine: some View {
        if model.isScanning {
            HStack(spacing: 4) {
                ProgressView()
                    .controlSize(.mini)
                    .scaleEffect(0.8)
                Text("Scanning…")
            }
            .font(.system(size: 10.5))
            .foregroundStyle(Palette.secondaryText)
        } else if let fetchedAt = model.lastFetchedAt {
            Text(statusText(fetchedAt: fetchedAt))
                .font(.system(size: 10.5).monospacedDigit())
                .foregroundStyle(Palette.secondaryText)
        } else {
            Text("Not scanned yet")
                .font(.system(size: 10.5))
                .foregroundStyle(Palette.secondaryText)
        }
    }

    private func statusText(fetchedAt: Date) -> String {
        let updated = "Updated \(RelativeTime.string(since: fetchedAt))"
        guard let report = model.report else { return updated }
        return "\(updated) · \(DurationFormat.string(milliseconds: report.durationMs))"
    }

    private var historySubtitle: String {
        guard !model.history.isEmpty else { return "No action history yet" }
        let undoable = model.history.reduce(0) { $0 + $1.undoableCount }
        let deleted = model.history.reduce(0) { $0 + $1.deletedCount }
        let compacted = model.history.reduce(0) { $0 + $1.compactedCount }
        let restored = model.history.reduce(0) { $0 + $1.restoredCount }
        var parts: [String] = []
        if undoable > 0 { parts.append("\(undoable) undoable") }
        if deleted + compacted > 0 { parts.append("\(deleted + compacted) permanently deleted") }
        if restored > 0 { parts.append("\(restored) restored") }
        if parts.isEmpty {
            let total = model.history.reduce(0) { $0 + $1.entries.count }
            return "\(total) recorded"
        }
        return parts.joined(separator: " · ")
    }

    private var moreMenu: some View {
        Menu {
            Button("Settings…") {
                onOpenSettings()
            }
            Button("Open Config File…") {
                AppActions.openConfig()
            }
            Divider()
            Button("Quit StoraClaim") {
                AppActions.quit()
            }
        } label: {
            Image(systemName: "ellipsis")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Palette.secondaryText)
                .frame(width: 28, height: 28)
                .contentShape(Rectangle())
        }
        .menuStyle(.borderlessButton)
        .menuIndicator(.hidden)
        .fixedSize()
        .help("More")
        .accessibilityLabel("More")
    }

    // MARK: - Banners

    private var hasBanners: Bool {
        model.scanError != nil || model.actionState != .idle
    }

    @ViewBuilder
    private var banners: some View {
        if let error = model.scanError {
            BannerView(style: .error, text: error, onDismiss: { model.clearScanError() })
        }
        switch model.actionState {
        case .running(let label):
            BannerView(style: .progress, text: label)
        case .failed(let message):
            BannerView(style: .error, text: message, onDismiss: { model.resetActionState() })
        case .succeeded(let message):
            BannerView(style: .success, text: message, onDismiss: { model.resetActionState() })
        case .idle:
            EmptyView()
        }
    }

    // MARK: - Content

    @ViewBuilder
    private var content: some View {
        if let pending {
            ClaimConfirmView(
                confirmation: pending,
                trashPath: model.trashDirectoryPath,
                onCancel: { self.pending = nil },
                onConfirm: { confirm(pending) }
            )
        } else if panel == .history {
            HistoryPanel(
                model: model,
                onRestore: { session in
                    pending = .restore(
                        session: session.session,
                        entries: session.undoableCount,
                        freed: session.undoableBytes
                    )
                }
            )
        } else {
            statsContent
        }
    }

    @ViewBuilder
    private var statsContent: some View {
        if let report = model.report {
            ScrollView {
                VStack(alignment: .leading, spacing: 16) {
                    ReclaimSummaryView(
                        report: report,
                        disabled: model.isBusy,
                        onClaimSafe: {
                            pending = .claimSafe(
                                count: report.safeActionableTargets.count,
                                bytes: report.totals.safe
                            )
                        }
                    )

                    CategoryBreakdownView(categories: report.categories)

                    TargetListView(
                        report: report,
                        busy: model.isBusy,
                        onClaim: { target in
                            pending = .claimTarget(
                                id: target.id,
                                title: target.title,
                                bytes: target.effectiveBytes,
                                risk: target.risk
                            )
                        },
                        filter: $filter
                    )
                }
                .padding(.horizontal, 14)
                .padding(.top, 12)
                .padding(.bottom, 16)
            }
        } else if model.isScanning {
            scanningState
        } else {
            emptyState
        }
    }

    private var scanningState: some View {
        VStack(spacing: 12) {
            ProgressView()
                .controlSize(.regular)
            Text("Scanning your projects")
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Palette.ink)
            Text("First scans can take a while. Later launches open instantly from cache.")
                .font(.system(size: 11.5))
                .foregroundStyle(Palette.secondaryText)
                .multilineTextAlignment(.center)
                .lineSpacing(2)
                .frame(maxWidth: 250)
            Button("Cancel scan") {
                model.cancelScan()
            }
            .buttonStyle(SoftButtonStyle(compact: true))
            .padding(.top, 4)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    private var emptyState: some View {
        VStack(spacing: 10) {
            ZStack {
                Circle()
                    .fill(Palette.fill)
                    .frame(width: 46, height: 46)
                Image(systemName: "internaldrive")
                    .font(.system(size: 18, weight: .medium))
                    .foregroundStyle(Palette.secondaryText)
            }
            Text(model.scanError == nil ? "No scan yet" : "Scan didn't finish")
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Palette.ink)
            Text("Scan your configured roots to see what can be reclaimed.")
                .font(.system(size: 11.5))
                .foregroundStyle(Palette.secondaryText)
                .multilineTextAlignment(.center)
                .lineSpacing(2)
                .frame(maxWidth: 250)
            HStack(spacing: 8) {
                Button("Scan now") {
                    Task { await model.scan() }
                }
                .buttonStyle(InkButtonStyle(compact: true, fill: false))
                Button("Settings…") {
                    onOpenSettings()
                }
                .buttonStyle(SoftButtonStyle(compact: true))
            }
            .padding(.top, 4)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }

    // MARK: - Actions

    private func confirm(_ confirmation: PendingConfirmation) {
        pending = nil
        switch confirmation {
        case .claimSafe:
            Task { await model.claimSafe() }
        case .claimTarget(let id, _, _, _):
            guard let target = model.report?.targets.first(where: { $0.id == id }) else { return }
            Task { await model.claimTarget(target) }
        case .restore(let session, _, _):
            panel = .stats
            Task { await model.restore(session: session) }
        }
    }
}
