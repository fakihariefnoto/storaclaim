// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "StoraClaimGUI",
    platforms: [.macOS(.v14)],
    products: [
        .executable(name: "StoraClaimGUI", targets: ["StoraClaimGUI"]),
    ],
    targets: [
        .target(
            name: "StoraClaimCore",
            path: "Sources/StoraClaimCore"
        ),
        .executableTarget(
            name: "StoraClaimGUI",
            dependencies: ["StoraClaimCore"],
            path: "Sources/StoraClaimGUI"
        ),
        .testTarget(
            name: "StoraClaimCoreTests",
            dependencies: ["StoraClaimCore"],
            path: "Tests/StoraClaimCoreTests",
            resources: [.copy("Fixtures")]
        ),
    ]
)
