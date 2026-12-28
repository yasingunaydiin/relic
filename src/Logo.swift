import CoreGraphics

// RELIC's own drawing of four books, one of them Switch red. The start screen and the app icon (icon/main.swift) both use it.
enum Logo {
    static let size = CGSize(width: 67, height: 60)
    static func draw(in c: CGContext) { // y goes down
        let blue = CGColor(srgbRed: 0.12, green: 0.43, blue: 1, alpha: 1), red = CGColor(srgbRed: 0.90, green: 0, blue: 0.07, alpha: 1)
        func box(_ x: CGFloat, _ y: CGFloat, _ w: CGFloat, _ h: CGFloat, _ r: CGFloat) -> CGPath { CGPath(roundedRect: CGRect(x: x, y: y, width: w, height: h), cornerWidth: r, cornerHeight: r, transform: nil) }
        c.setFillColor(blue); c.addPath(box(0, 8, 11.5, 52, 2.5)); c.fillPath()
        c.addPath(box(35, 0, 13, 60, 2.5)); c.fillPath()
        c.saveGState(); c.translateBy(x: 61, y: 60); c.rotate(by: -0.11); c.addPath(box(-5.5, -51.5, 11, 51, 2.5)); c.fillPath(); c.restoreGState()
        c.setFillColor(red); c.addPath(box(14.5, 17, 17.5, 43, 2.5)); c.addPath(box(19, 23, 8.5, 3.6, 1.8)); c.addPath(box(19, 50.4, 8.5, 3.6, 1.8)); c.fillPath(using: .evenOdd)
    }
}
