// swift-tools-version:5.9
// Built by scripts/build.sh, which first compiles the Go core into
// build/core/libmsccore.a and afterwards wraps the binary into
// build/macSFTPClient.app.
//
// SwiftTerm (MIT license, https://github.com/migueldeicaza/SwiftTerm) draws
// the terminal. Its 1.21 line still builds with Xcode 16; its notice is
// copied into the app bundle (resources/Acknowledgements.txt).

import PackageDescription

let coreLibDir = Context.packageDirectory + "/../build/core"

let package = Package(
    name: "macSFTPClient",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "macSFTPClient", targets: ["macSFTPClient"]),
    ],
    dependencies: [
        .package(url: "https://github.com/migueldeicaza/SwiftTerm", exact: "1.21.0"),
    ],
    targets: [
        // C declarations of the Go core (core/cbridge).
        .systemLibrary(name: "CCore", path: "Sources/CCore"),
        .executableTarget(
            name: "macSFTPClient",
            dependencies: [
                "CCore",
                .product(name: "SwiftTerm", package: "SwiftTerm"),
            ],
            path: "Sources/macSFTPClient",
            linkerSettings: [
                .unsafeFlags(["-L\(coreLibDir)"]),
                // Needed by the Go runtime and crypto/x509 on macOS.
                .linkedFramework("CoreFoundation"),
                .linkedFramework("Security"),
                .linkedLibrary("resolv"),
            ]
        ),
    ]
)
