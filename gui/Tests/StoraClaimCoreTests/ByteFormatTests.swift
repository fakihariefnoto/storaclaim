import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct ByteFormatTests {
    @Test func matchesCLIByteUnits() {
        #expect(ByteFormat.string(-5) == "0 B")
        #expect(ByteFormat.string(0) == "0 B")
        #expect(ByteFormat.string(1) == "1 B")
        #expect(ByteFormat.string(1023) == "1023 B")
        #expect(ByteFormat.string(1024) == "1.0K")
        #expect(ByteFormat.string(1536) == "1.5K")
        #expect(ByteFormat.string(1_048_576) == "1.0M")
        #expect(ByteFormat.string(1_073_741_824) == "1.0G")
        #expect(ByteFormat.string(19_219_939_328) == "17.9G")
        #expect(ByteFormat.string(1_099_511_627_776) == "1.0T")
        #expect(ByteFormat.string(1_125_899_906_842_624) == "1.0P")
        #expect(ByteFormat.string(1_152_921_504_606_846_976) == "1.0E")
    }

    @Test func percentTruncatesLikeGo() {
        #expect(ByteFormat.percent(used: 460, total: 500) == 92)
        #expect(ByteFormat.percent(used: 1, total: 0) == 0)
        #expect(ByteFormat.percent(used: 500, total: 500) == 100)
        #expect(ByteFormat.percent(used: 0, total: 500) == 0)
    }

    @Test func formatsDurations() {
        #expect(DurationFormat.string(milliseconds: 0) == "0ms")
        #expect(DurationFormat.string(milliseconds: 850) == "850ms")
        #expect(DurationFormat.string(milliseconds: 4123) == "4.1s")
        #expect(DurationFormat.string(milliseconds: 62_000) == "1m 2s")
    }

    @Test func formatsRelativeAges() {
        let now = Date(timeIntervalSince1970: 1_800_000_000)
        #expect(RelativeTime.string(since: now.addingTimeInterval(-30), now: now) == "just now")
        #expect(RelativeTime.string(since: now.addingTimeInterval(-120), now: now) == "2m ago")
        #expect(RelativeTime.string(since: now.addingTimeInterval(-7200), now: now) == "2h ago")
        #expect(RelativeTime.string(since: now.addingTimeInterval(-172_800), now: now) == "2d ago")
    }

    @Test func abbreviatesHomePrefix() {
        #expect(PathFormat.abbreviated("/Users/test", home: "/Users/test") == "~")
        #expect(PathFormat.abbreviated("/Users/test/Projects/x", home: "/Users/test") == "~/Projects/x")
        #expect(PathFormat.abbreviated("/Users/tester/x", home: "/Users/test") == "/Users/tester/x")
        #expect(PathFormat.abbreviated("/opt/homebrew/bin", home: "/Users/test") == "/opt/homebrew/bin")
    }
}
