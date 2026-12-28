import Foundation

// Finds a game's cover in libretro's public collection. RELIC itself brings no covers.
actor Covers {
    static let shared = Covers()
    private var lists: [String: [String]] = [:] // every picture's name, by console

    func find(_ title: String, platforms: [String], region: String) async throws -> Data? {
        for p in platforms {
            let all = try await list(p)
            if var name = Covers.pick(all, title, region) {
                for _ in 0..<3 {
                    let path = "Nintendo_-_\(p.replacingOccurrences(of: " ", with: "_"))/master/Named_Boxarts/\(Covers.escape(name))"
                    guard let d = try await get("https://raw.githubusercontent.com/libretro-thumbnails/" + path) else { return nil }
                    guard let other = Covers.pointer(d) else { return d }
                    name = other
                }
            }
        }
        return nil
    }

    private func list(_ console: String) async throws -> [String] {
        if let l = lists[console] { return l }
        guard let d = try await get("https://thumbnails.libretro.com/\(Covers.escape("Nintendo - " + console))/Named_Boxarts/") else { throw Problem("no list") }
        let l = Covers.names(String(decoding: d, as: UTF8.self))
        guard !l.isEmpty else { throw Problem("no list") }
        lists[console] = l; return l
    }
    private func get(_ s: String) async throws -> Data? {
        var r = URLRequest(url: URL(string: s)!, timeoutInterval: 20); r.setValue("RELIC/1.1 (https://github.com/yasingunaydiin/relic)", forHTTPHeaderField: "User-Agent")
        let (d, a) = try await URLSession.shared.data(for: r), status = (a as? HTTPURLResponse)?.statusCode ?? 0
        if status == 404 { return nil }
        guard status == 200 else { throw Problem("status \(status)") }
        return d
    }

    static func escape(_ s: String) -> String { s.addingPercentEncoding(withAllowedCharacters: CharacterSet(charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-._~"))! }
    static func names(_ page: String) -> [String] {
        page.components(separatedBy: "<a href=\"").dropFirst().compactMap { $0.components(separatedBy: "\"").first?.replacingOccurrences(of: "&amp;", with: "&").removingPercentEncoding }.filter { $0.hasSuffix(".png") && !$0.contains("/") }
    }
    // Some files in the collection only hold the name of another one.
    static func pointer(_ d: Data) -> String? {
        guard d.count < 400, let s = String(data: d, encoding: .utf8)?.trimmingCharacters(in: .whitespacesAndNewlines), s.hasSuffix(".png"), !s.contains("/") else { return nil }
        return s
    }

    // The same file name, else the same title: first from the game's own region, then the plainest name. A fan-made game never gets the cover of the game it's based on.
    static func pick(_ all: [String], _ title: String, _ region: String) -> String? {
        let file = title.replacingOccurrences(of: "[&*/:`<>?\\\\|\"]", with: "_", options: .regularExpression) + ".png"
        if all.contains(file) { return file }
        let want = key(title); guard !want.isEmpty else { return nil }
        let order = ["US": ["USA", "World", "Europe", "Japan"], "EU": ["Europe", "World", "USA", "Japan"], "JP": ["Japan", "World", "USA", "Europe"]][region]!
        func rank(_ n: String) -> [Int] { [order.firstIndex { n.range(of: "\\([^)]*" + $0, options: .regularExpression) != nil } ?? 4, n.filter { "([".contains($0) }.count, n.unicodeScalars.count] }
        return all.filter { key(String($0.dropLast(4))) == want && $0.range(of: "\\((Demo|Beta|Proto|Sample|Kiosk|Alternate|Pirate|Hack)|\\[", options: .regularExpression) == nil }
            .min { let a = rank($0), b = rank($1); return a == b ? $0 < $1 : a.lexicographicallyPrecedes(b) }
    }
    static func key(_ s: String) -> String { Lookup.parts(s).filter { $0 != "and" }.joined() }
}
