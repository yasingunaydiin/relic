// Makes the app icon. From the main folder: swiftc icon/main.swift src/Logo.swift -o /tmp/relic-icon && /tmp/relic-icon icon/RELIC.icns
import AppKit
func png(_ n: Int) -> Data {
    let r = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: n, pixelsHigh: n, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    let g = NSGraphicsContext(bitmapImageRep: r)!, c = g.cgContext; NSGraphicsContext.saveGraphicsState(); NSGraphicsContext.current = g
    c.translateBy(x: 0, y: CGFloat(n)); c.scaleBy(x: CGFloat(n) / 1024, y: -CGFloat(n) / 1024)
    NSGradient(starting: .white, ending: NSColor(srgbRed: 0.90, green: 0.92, blue: 0.95, alpha: 1))!.draw(in: NSBezierPath(roundedRect: NSRect(x: 100, y: 100, width: 824, height: 824), xRadius: 186, yRadius: 186), angle: 90)
    let k: CGFloat = 8; c.translateBy(x: 512 - Logo.size.width * k / 2, y: 512 - Logo.size.height * k / 2); c.scaleBy(x: k, y: k); Logo.draw(in: c)
    NSGraphicsContext.restoreGraphicsState(); return r.representation(using: .png, properties: [:])!
}
let out = URL(fileURLWithPath: CommandLine.arguments[1]), set = FileManager.default.temporaryDirectory.appendingPathComponent("relic-\(UUID().uuidString).iconset")
try FileManager.default.createDirectory(at: set, withIntermediateDirectories: true)
for s in [16, 32, 128, 256, 512] { try png(s).write(to: set.appendingPathComponent("icon_\(s)x\(s).png")); try png(s * 2).write(to: set.appendingPathComponent("icon_\(s)x\(s)@2x.png")) }
let t = Process(); t.executableURL = URL(fileURLWithPath: "/usr/bin/iconutil"); t.arguments = ["-c", "icns", set.path, "-o", out.path]; try t.run(); t.waitUntilExit()
exit(t.terminationStatus)
