import SwiftUI
import StoraClaimCore

struct CategoryBreakdownView: View {
    let categories: [ScanReport.CategoryTotal]

    private let columns = [
        GridItem(.flexible(minimum: 140), spacing: 16, alignment: .leading),
        GridItem(.flexible(minimum: 140), spacing: 16, alignment: .leading),
    ]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionLabel(
                title: "Ecosystems",
                detail: categories.isEmpty ? nil : "\(categories.count)"
            )
            if categories.isEmpty {
                Text("No categories in this report.")
                    .font(.system(size: 11.5))
                    .foregroundStyle(Palette.secondaryText)
            } else {
                LazyVGrid(columns: columns, alignment: .leading, spacing: 11) {
                    ForEach(categories, id: \.category) { category in
                        CategoryCell(category: category)
                    }
                }
            }
        }
    }
}

private struct CategoryCell: View {
    let category: ScanReport.CategoryTotal

    var body: some View {
        VStack(alignment: .leading, spacing: 5) {
            HStack(spacing: 5) {
                Text(CategoryPresentation.glyph(for: category.category))
                    .font(.system(size: 11.5))
                    .foregroundStyle(Palette.secondaryText)
                    .frame(width: 14, alignment: .center)
                Text(CategoryPresentation.name(for: category.category))
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Palette.ink)
                    .lineLimit(1)
                Spacer(minLength: 4)
                Text(ByteFormat.string(category.size))
                    .font(.system(size: 12, weight: .semibold).monospacedDigit())
                    .foregroundStyle(Palette.ink)
                    .lineLimit(1)
            }
            RiskDistributionBar(
                safe: category.safe,
                review: category.review,
                danger: category.danger
            )
        }
        .help(helpText)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(accessibilityText)
    }

    private var helpText: String {
        var parts = [
            CategoryPresentation.name(for: category.category),
            "\(category.safeCount) safe",
            "\(category.reviewCount) review",
            "\(category.dangerCount) danger",
        ]
        if category.protected > 0 {
            parts.append("\(ByteFormat.string(category.protected)) protected")
        }
        return parts.joined(separator: " · ")
    }

    private var accessibilityText: String {
        "\(CategoryPresentation.name(for: category.category)), \(ByteFormat.string(category.size)). \(helpText)"
    }
}

/// Thin stacked bar showing the safe/review/danger proportion of a category.
private struct RiskDistributionBar: View {
    let safe: Int64
    let review: Int64
    let danger: Int64

    var body: some View {
        GeometryReader { geometry in
            let segments = makeSegments()
            let spacing: CGFloat = segments.count > 1 ? 2 : 0
            let usable = max(0, geometry.size.width - spacing * CGFloat(max(0, segments.count - 1)))
            let total = max(Double(safe + review + danger), 1)

            HStack(spacing: spacing) {
                ForEach(Array(segments.enumerated()), id: \.offset) { _, segment in
                    RoundedRectangle(cornerRadius: 2, style: .continuous)
                        .fill(segment.color.opacity(0.9))
                        .frame(width: max(2, usable * CGFloat(segment.value / total)))
                }
            }
            .frame(maxHeight: .infinity, alignment: .center)
        }
        .frame(height: 3.5)
        .background(
            Capsule()
                .fill(segmentsEmpty ? Palette.track : Color.clear)
                .frame(height: 2.5)
        )
    }

    private var segmentsEmpty: Bool {
        safe + review + danger == 0
    }

    private func makeSegments() -> [(color: Color, value: Double)] {
        var result: [(color: Color, value: Double)] = []
        if safe > 0 { result.append((Palette.safe, Double(safe))) }
        if review > 0 { result.append((Palette.review, Double(review))) }
        if danger > 0 { result.append((Palette.danger, Double(danger))) }
        return result
    }
}
