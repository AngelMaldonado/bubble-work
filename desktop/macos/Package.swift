// swift-tools-version:5.9
// BubbleBar: the Bubble Work menu-bar app. Built into a signed .app by build.sh.
import PackageDescription

let package = Package(
    name: "BubbleBar",
    platforms: [.macOS(.v13)],
    targets: [
        .executableTarget(name: "BubbleBar", path: "Sources/BubbleBar"),
    ]
)
