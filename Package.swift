// swift-tools-version: 6.0
// The Swift libraries of swift/. This file must stay in the repository root: Swift
// Package Manager does not find it elsewhere.

import PackageDescription

let package = Package(
    name: "classapp-lib",
    platforms: [.macOS(.v13), .iOS(.v16)],
    products: [
        .library(name: "ClassApp", targets: ["ClassApp"]),
        .library(name: "ClassAppTriage", targets: ["ClassAppTriage"]),
    ],
    targets: [
        .target(name: "ClassApp", path: "swift/Sources/ClassApp"),
        .target(name: "ClassAppTriage", dependencies: ["ClassApp"], path: "swift/Sources/ClassAppTriage"),
        .testTarget(name: "ClassAppTests", dependencies: ["ClassApp"], path: "swift/Tests/ClassAppTests"),
        .testTarget(
            name: "ClassAppTriageTests", dependencies: ["ClassAppTriage"], path: "swift/Tests/ClassAppTriageTests"),
    ]
)
