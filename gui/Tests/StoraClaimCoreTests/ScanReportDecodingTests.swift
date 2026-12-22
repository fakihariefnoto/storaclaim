import Foundation
import Testing
@testable import StoraClaimCore

@Suite struct ScanReportDecodingTests {
    @Test func decodesSchemaV1Fixture() throws {
        let report = try fixtureReport()

        #expect(report.schema == 1)
        #expect(report.generatedAt.timeIntervalSince1970 > 0)
        #expect(report.roots == ["/Users/test/Projects", "/Users/test/go"])
        #expect(report.durationMs == 4123)
        #expect(report.disk.total == 494_927_872_000)
        #expect(report.disk.used == 460_000_000_000)
        #expect(report.disk.free == 34_927_872_000)
        #expect(report.disk.percentUsed == 92)
        #expect(report.totals.reclaimable == 11_890_159_616)
        #expect(report.totals.safe == 9_774_825_472)
        #expect(report.totals.review == 2_115_334_144)
        #expect(report.totals.danger == 1_288_490_188)
        #expect(report.totals.delegated == 536_870_912)
        #expect(report.categories.count == 2)
        #expect(report.categories.first?.category == "apple")
        #expect(report.categories.first?.safeCount == 1)
        #expect(report.categories.first?.protected == 2_254_857_830)
        #expect(report.targets.count == 7)

        let derived = try #require(report.targets.first { $0.id == "a1b2c3d4e5f6" })
        #expect(derived.risk == .safe)
        #expect(derived.action == .delete)
        #expect(derived.platform == "ios")
        #expect(derived.files == 18_342)
        #expect(derived.isProtected == false)
        #expect(derived.isReportOnly == false)
        #expect(derived.isDelegated == false)
        #expect(derived.isClaimable)
        #expect(derived.effectiveBytes == 6_553_600_000)
        #expect(derived.modified != nil)
        #expect(derived.restore == "storaclaim restore --session latest")

        let protected = try #require(report.targets.first { $0.id == "c3d4e5f6a7b8" })
        #expect(protected.isProtected)
        #expect(protected.protectReason == "most recently used simulator")
        #expect(!protected.isClaimable)

        let delegated = try #require(report.targets.first { $0.id == "d4e5f6a7b8c9" })
        #expect(delegated.action == .delegate)
        #expect(delegated.isDelegated)
        #expect(delegated.isReportOnly)
        #expect(delegated.delegatedTo == "ocsa")
        #expect(delegated.effectiveBytes == 536_870_912)
        #expect(!delegated.isClaimable)

        let danger = try #require(report.targets.first { $0.id == "e5f6a7b8c9d0" })
        #expect(danger.risk == .danger)
        #expect(!danger.isClaimable)

        let scanFailed = try #require(report.targets.first { $0.id == "f6a7b8c9d0e1" })
        #expect(scanFailed.scanError == "permission denied")
        #expect(!scanFailed.isClaimable)

        let flutter = try #require(report.targets.first { $0.id == "b2c3d4e5f6a7" })
        #expect(flutter.modified == nil)
        #expect(flutter.isClaimable)

        #expect(
            report.actionableTargets.map(\.id).sorted()
                == ["161f4b09a554", "a1b2c3d4e5f6", "b2c3d4e5f6a7"]
        )
        #expect(report.safeActionableTargets.map(\.id).sorted() == ["a1b2c3d4e5f6", "b2c3d4e5f6a7"])
        #expect(report.safeActionableTargets.reduce(0) { $0 + $1.bytes } == report.totals.safe)
    }

    @Test func missingOptionalFlagsDefaultToFalse() throws {
        let json = """
        {
          "schema": 1,
          "generated_at": "2026-12-21T04:19:52Z",
          "roots": [],
          "disk": {"total": 1, "used": 1, "free": 0},
          "totals": {"reclaimable": 10, "safe": 10, "review": 0, "danger": 0, "delegated": 0},
          "categories": [],
          "targets": [{
            "id": "0123456789ab",
            "rule": "misc.test",
            "category": "misc",
            "risk": "safe",
            "action": "delete",
            "path": "/tmp/x",
            "bytes": 10,
            "files": 1,
            "title": "Test",
            "hint": ""
          }],
          "duration_ms": 1
        }
        """
        let report = try ScanReport.decode(from: Data(json.utf8))
        let target = try #require(report.targets.first)
        #expect(target.isProtected == false)
        #expect(target.isReportOnly == false)
        #expect(target.isDelegated == false)
        #expect(target.isClaimable)
        #expect(target.platform == nil)
        #expect(target.modified == nil)
        #expect(target.restore == nil)
        #expect(target.delegatedTo == nil)
    }

    @Test func rejectsUnsupportedSchema() {
        let json = """
        {
          "schema": 2,
          "generated_at": "2026-12-21T04:19:52Z",
          "roots": [],
          "disk": {"total": 1, "used": 1, "free": 0},
          "totals": {"reclaimable": 0, "safe": 0, "review": 0, "danger": 0, "delegated": 0},
          "categories": [],
          "targets": [],
          "duration_ms": 1
        }
        """
        #expect(throws: StoraClaimCLIError.unsupportedSchema(2)) {
            try ScanReport.decode(from: Data(json.utf8))
        }
    }

    @Test func rejectsInvalidJSON() {
        #expect(throws: StoraClaimCLIError.self) {
            try ScanReport.decode(from: Data(#"{"schema":1}"#.utf8))
        }
        #expect(throws: StoraClaimCLIError.self) {
            try ScanReport.decode(from: Data("not json".utf8))
        }
    }

    @Test func parsesGoTimestamps() {
        #expect(StoraClaimJSON.parseISO8601("2026-12-21T04:19:52.476944Z") != nil)
        #expect(StoraClaimJSON.parseISO8601("2026-12-21T04:19:52Z") != nil)
        #expect(StoraClaimJSON.parseISO8601("2026-12-19T10:00:00.4+07:00") != nil)
        #expect(StoraClaimJSON.parseISO8601("2026-12-21T11:17:25.295918424+07:00") != nil)
        #expect(StoraClaimJSON.parseISO8601("2026-12-19T10:00:00+07:00") != nil)
        #expect(StoraClaimJSON.parseISO8601("not a date") == nil)
    }

    @Test func decodesAndSummarizesManifest() throws {
        let manifest = try SessionManifest.decode(from: try fixtureData("manifest"))
        #expect(manifest.version == 1)
        #expect(manifest.session == "20261221-111949")
        #expect(manifest.entries.count == 3)
        #expect(manifest.freed == 2_115_334_144 + 1000)
        #expect(manifest.trashedCount == 2)
        #expect(manifest.failedCount == 1)
        #expect(manifest.entries.last?.error == "permission denied")
        #expect(manifest.entries.first?.ruleID == "android.gradle")
    }
}
