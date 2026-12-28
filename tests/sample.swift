import Foundation

// A made-up SD card in the shape the apps use, so the tests need no real games or lists.
func makeSample(at root: URL) throws {
    func write(_ d: Data, _ p: String) throws { let u = root.appendingPathComponent(p); try FileManager.default.createDirectory(at: u.deletingLastPathComponent(), withIntermediateDirectories: true); try d.write(to: u) }
    func entry(_ code: String, _ title: String, _ type: String, _ extra: String) -> String {
        "\"\(code)\":{\"code\":\"\(code)\",\"copyright\":\"©Sample\",\"cover\":\"/titles/\(code)/\(code).png\",\"details_screen\":\"/titles/\(code)/\(code)-details.png\",\"lcla6_release_date\":\"2001-02-03\",\"players_count\":1,\"publisher\":\"Sample\",\"release_date\":\"2001-02-03\",\"rewind_interval\":1.5,\"rom\":\"/titles/\(code)/\(code).\(type)\",\"save_count\":1,\"simultaneous\":false,\"sort_publisher\":\"sample\",\"sort_title\":\"\(title.lowercased())\",\"title\":\"\(title)\",\"title_ko\":\"\(title)\",\"volume\":100,\(extra)}"
    }
    for c in Console.all {
        let gba = c.id == "gba", base = c.base + "/romfs/"
        let names = gba ? ["Comet Courier", "Garden of Gears", "Lantern Lake", "Paper Knights", "Sky Bakery", "Tiny Harbor"] : ["Bubble Miner", "Clockwork Cat", "Moss & Moon", "Robot Recess", "Snail Express"]
        let codes = gba ? ["TEST", "1001", "1002", "1003", "1004", "1005"] : ["TEST", "2001", "2002", "3001", "3002"]
        var titles: [String] = [], texts: [String] = []
        for i in 1...3 { titles.append(entry("\(gba ? "A" : "D")-900\(i)_e", "Built-in Game \(i)™", gba ? "gba" : "gb", "\"own\":[\(i),0.90000000000000002]")) } // the app's own games have no folder here
        for (code, name) in zip(codes, names) {
            let type = gba ? "gba" : code.hasPrefix("3") ? "gb" : "gbc", id = "\(c.prefix[type]!)-\(code)_e"
            let extra = gba ? "\"fadein\":[3,0],\"title_zhHans\":\"ー\",\"title_zhHant\":\"ー\"" : "\"DMG_MGB-Default\":\"None\",\"DMG_MGB-Nostalgic\":\"None\",\"CGB-Default\":\"None\",\"CGB-Nostalgic\":\"None\",\"platform\":\"\(type == "gb" ? "DMG" : "CGB")\""
            titles.append(entry(id, name, type, extra))
            texts.append("\"META_TITLE_COMMENT_\(id.replacingOccurrences(of: "-", with: "_"))\":\"\(name) is a made-up game that shows how RELIC looks.\\n\\nIt has a second part, with \\\"quotes\\\" in it.\"")
            let f = base + "titles/\(id)/\(id)"
            try write(Data(repeating: 7, count: 4096), f + "." + type); try write(Pictures.emptyCover(name), f + ".png"); try write(Pictures.emptyDetails(type == "gba" ? "Game Boy Advance" : type == "gbc" ? "Game Boy Color" : "Game Boy"), f + "-details.png")
        }
        if gba { try write(Data(repeating: 7, count: 4096), base + "titles/A-0000_e/A-0000_e.gba") } // a folder that isn't in the list
        try write(Data("{\"titles\":{\(titles.joined(separator: ","))}}".utf8), base + "titles/lclassics.titlesdb")
        try write(Data("{\"exploded_strings\":{\"A\":[{\"type\":\"TEXT\",\"value\":\"Tab\\tand \\\\ slash\"}]},\"strings\":{\"OTHER\":\"Stays\",\(texts.joined(separator: ","))}}".utf8), base + "bootapp/resources/strings/en/strings.lng")
    }
}
