import Foundation

// What differs between the NSO apps. A new console needs an entry here, and its own list format checked against real files.
struct Console: Identifiable, Equatable {
    let id: String, name: String, titleID: String, extensions: [String], maxSize: Int
    let extra: [String: [(String, JSON)]]          // list fields only this console has, by file type
    let prefix: [String: String]                   // first letter of a game's code, by file type
    let isGame: (Data) -> Bool, code: (Data) -> String?
    static func == (a: Console, b: Console) -> Bool { a.id == b.id }
    // The names Wikipedia uses for the consoles of a game, the likeliest first
    func platforms(_ code: String) -> [String] { id == "gb" ? (code.hasPrefix("C") ? ["Game Boy Color", "Game Boy"] : ["Game Boy", "Game Boy Color"]) : [name] }
    // Where a game was sold, for its release date: from its file name, else from the game itself
    func region(_ file: String, _ d: Data?) -> String {
        for (k, r) in [("USA", "US"), ("World", "US"), ("Europe", "EU"), ("Japan", "JP")] where file.range(of: "\\([^)]*" + k, options: .regularExpression) != nil { return r }
        guard id == "gba", let d, d.count > 0xB0 else { return "US" }
        return d[0xAF] == UInt8(ascii: "J") ? "JP" : "PDFISXY".utf8.contains(d[0xAF]) ? "EU" : "US"
    }
    var base: String { "atmosphere/contents/" + titleID }

    static let gba = Console(id: "gba", name: "Game Boy Advance", titleID: "010012F017576000", extensions: ["gba"], maxSize: 32 << 20,
        extra: ["gba": [("fadein", .array([.raw("3"), .raw("0")])), ("title_zhHans", .string("ー")), ("title_zhHant", .string("ー"))]], prefix: ["gba": "A"],
        isGame: { $0.count > 0xC0 && $0[0xB2] == 0x96 }, code: { String(decoding: $0[0xAC..<0xB0], as: UTF8.self) })

    private static func palette(_ platform: String) -> [(String, JSON)] {
        ["DMG_MGB-Default", "DMG_MGB-Nostalgic", "CGB-Default", "CGB-Nostalgic"].map { ($0, .string("None")) } + [("platform", .string(platform))]
    }
    static let gb = Console(id: "gb", name: "Game Boy / Color", titleID: "0100C62011050000", extensions: ["gb", "gbc"], maxSize: 8 << 20,
        extra: ["gb": palette("DMG"), "gbc": palette("CGB")], prefix: ["gb": "D", "gbc": "C"],
        isGame: { d in // the header has its own checksum
            guard d.count >= 0x8000 else { return false }
            return d[0x134...0x14C].reduce(UInt8(0)) { $0 &- $1 &- 1 } == d[0x14D] },
        code: { $0[0x143] & 0x80 != 0 ? String(decoding: $0[0x13F..<0x143], as: UTF8.self) : nil })

    static let all = [gba, gb]
}
