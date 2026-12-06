// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "Av",
    platforms: [.macOS(.v13)],
    products: [.library(name: "Av", type: .dynamic, targets: ["Av"])],
    dependencies: [],
    targets: [
        .target(name: "Av"),
    ],
    swiftLanguageModes: [.v5]
)
