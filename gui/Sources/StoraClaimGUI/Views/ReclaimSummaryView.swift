import SwiftUI
import StoraClaimCore

struct ReclaimSummaryView: View {
    let report: ScanReport
    let disabled: Bool
    let onClaimSafe: () -> Void

    private var actionableCount: Int {
        report.actionableTargets.count
    }

    private var riskColumns: [GridItem] {
        let count = report.totals.delegated > 0 ? 4 : 3
        return Array(
            repeating: GridItem(.flexible(minimum: 54), spacing: 8, alignment: .leading),
            count: count
        )
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 12) {
                VStack(alignment: .leading, spacing: 5) {
                    SectionLabel(
                        title: "Reclaimable",
                        detail: "\(actionableCount) target\(actionableCount == 1 ? "" : "s")"
                    )
                    Text(ByteFormat.string(report.totals.reclaimable))
                        .font(.system(size: 31, weight: .semibold))
                        .tracking(-0.7)
                        .monospacedDigit()
                        .foregroundStyle(Palette.ink)
                        .lineLimit(1)
                        .minimumScaleFactor(0.8)
                    Text("\(ByteFormat.string(report.disk.used)) used of \(ByteFormat.string(report.disk.total)) · \(ByteFormat.string(report.disk.free)) free")
                        .font(.system(size: 10.5).monospacedDigit())
                        .foregroundStyle(Palette.secondaryText)
                        .lineLimit(1)
                        .minimumScaleFactor(0.85)
                }
                Spacer(minLength: 0)
                UsageRing(
                    fraction: report.disk.usedFraction,
                    percent: report.disk.percentUsed,
                    detail: "\(ByteFormat.string(report.disk.used)) of \(ByteFormat.string(report.disk.total)) used · \(ByteFormat.string(report.disk.free)) free"
                )
                .padding(.top, 1)
            }

            Hairline()

            LazyVGrid(columns: riskColumns, alignment: .leading, spacing: 10) {
                RiskStat(risk: .safe, bytes: report.totals.safe)
                RiskStat(risk: .review, bytes: report.totals.review)
                RiskStat(risk: .danger, bytes: report.totals.danger)
                if report.totals.delegated > 0 {
                    RiskStat(title: "Delegated", color: Palette.delegated, bytes: report.totals.delegated)
                }
            }

            Button(action: onClaimSafe) {
                HStack(spacing: 8) {
                    Image(systemName: "checkmark")
                        .font(.system(size: 10.5, weight: .bold))
                    Text(report.totals.safe > 0 ? "Claim safe storage" : "Nothing safe to claim")
                    Spacer(minLength: 6)
                    if report.totals.safe > 0 {
                        Text(ByteFormat.string(report.totals.safe))
                            .monospacedDigit()
                    }
                }
            }
            .buttonStyle(InkButtonStyle())
            .disabled(disabled || report.totals.safe <= 0)
            .help("Move safe-risk targets into the restorable StoraClaim trash")
        }
        .padding(15)
        .surfaceCard()
    }
}

private struct UsageRing: View {
    let fraction: Double
    let percent: Int
    let detail: String

    var body: some View {
        VStack(spacing: 5) {
            ZStack {
                Circle()
                    .stroke(Palette.track, lineWidth: 5)
                Circle()
                    .trim(from: 0, to: max(0.004, min(1, fraction)))
                    .stroke(Palette.ink, style: StrokeStyle(lineWidth: 5, lineCap: .round))
                    .rotationEffect(.degrees(-90))
                Text("\(percent)%")
                    .font(.system(size: 11, weight: .semibold).monospacedDigit())
                    .foregroundStyle(Palette.ink)
            }
            .frame(width: 50, height: 50)
            .accessibilityElement(children: .ignore)
            .accessibilityLabel("Disk used")
            .accessibilityValue("\(percent) percent")

            Text("disk used")
                .font(.system(size: 9.5, weight: .medium))
                .foregroundStyle(Palette.tertiaryText)
                .lineLimit(1)
        }
        .frame(width: 64)
        .help(detail)
    }
}

private struct RiskStat: View {
    let title: String
    let color: Color
    let bytes: Int64

    init(risk: Risk, bytes: Int64) {
        self.title = risk.rawValue.uppercased()
        self.color = Palette.risk(risk)
        self.bytes = bytes
    }

    init(title: String, color: Color, bytes: Int64) {
        self.title = title.uppercased()
        self.color = color
        self.bytes = bytes
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 3) {
            HStack(spacing: 5) {
                Circle()
                    .fill(color)
                    .frame(width: 5.5, height: 5.5)
                Text(title)
                    .font(.system(size: 9, weight: .semibold))
                    .tracking(0.65)
                    .foregroundStyle(Palette.secondaryText)
                    .lineLimit(1)
                    .minimumScaleFactor(0.85)
            }
            Text(ByteFormat.string(bytes))
                .font(.system(size: 13.5, weight: .semibold).monospacedDigit())
                .foregroundStyle(Palette.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.85)
        }
        .accessibilityElement(children: .ignore)
        .accessibilityLabel("\(title.capitalized) reclaimable")
        .accessibilityValue(ByteFormat.string(bytes))
    }
}
