import AppKit
import CryptoKit

struct Game: Identifiable, Equatable {
    var code: String
    var title = "", publisher = "Nintendo", released = "2001-01-01", copyright = "©Nintendo"
    var players = 1, saves = 1
    var about = ""
    var cover: Data?, details: Data?
    var rom: URL?          // only for games that aren't on the Switch yet
    var id: String { code }
    var folder: String { "romfs/titles/\(code)" }
    var aboutKey: String { "META_TITLE_COMMENT_" + code.replacingOccurrences(of: "-", with: "_") }
}

// One file to send. `old` is what it replaces.
struct Upload: Identifiable { var path: String; var data: Data?; var file: URL?; var replaces: Bool; var old: Data?; var id: String { path }
    var size: Int { data?.count ?? ((try? file?.resourceValues(forKeys: [.fileSizeKey]).fileSize) ?? 0) } }
struct Plan { var uploads: [Upload] = []; var deletes: [String] = []; var notes: [String] = []; var isEmpty: Bool { uploads.isEmpty && deletes.isEmpty }
    func touches(_ folder: String) -> Bool { uploads.contains { $0.path.hasPrefix(folder + "/") } || deletes.contains { $0.hasPrefix(folder + "/") } } }

struct Library {
    let console: Console
    var base: String { console.base }
    static let listPath = "romfs/titles/lclassics.titlesdb"
    static let placeholder = "Add a description of the game here."

    var listData = Data(), list = JSON.object([])
    var textData: [String: Data] = [:], texts: [String: JSON] = [:] // by path
    var original: [Game] = [], games: [Game] = []
    var files: [String: [String]] = [:]   // what each game's folder on the Switch holds
    var unlisted: [String] = []           // folders that no game in the list uses
    var builtIn = 0

    // Reads everything except the games themselves. After a send, only the folders that were sent to are looked at again.
    static func load(_ console: Console, from t: Transport, reusing last: Library? = nil, sent: Plan? = nil, progress: (String) -> Void = { _ in }) throws -> Library {
        var l = Library(console: console); let base = console.base
        progress("Reading the game list…")
        do { l.listData = try t.get(base + "/" + listPath) }
        catch { throw Problem("Couldn't read the \(console.name) game list. RELIC needs the app's own game list on the card. The README explains how to get it there.\n\n\(error.localizedDescription)") }
        l.list = try JSON.parse(l.listData)
        guard let titles = l.list["titles"] else { throw Problem("The game list has a format RELIC doesn't know.") }
        for lang in try t.list(base + "/romfs/bootapp/resources/strings") where lang.isFolder {
            let p = "romfs/bootapp/resources/strings/\(lang.name)/strings.lng"
            let d = try t.get(base + "/" + p)
            l.textData[p] = d; l.texts[p] = try JSON.parse(d)
        }
        let folders = try t.list(base + "/romfs/titles").filter(\.isFolder).map(\.name)
        for (n, code) in folders.enumerated() {
            var same: Library? = nil
            if let last, let sent, last.files[code] != nil, !sent.touches("romfs/titles/" + code) { same = last }
            let inside = same == nil ? try t.list(base + "/romfs/titles/" + code).filter { !$0.isFolder } : []
            l.files[code] = same?.files[code] ?? inside.map(\.name)
            guard let e = titles[code] else { if !l.files[code]!.isEmpty { l.unlisted.append(code) }; continue }
            progress("Reading game \(n + 1) of \(folders.count)…")
            var g = Game(code: code)
            g.title = e["title"]?.string ?? code; g.publisher = e["publisher"]?.string ?? ""
            g.released = e["release_date"]?.string ?? ""; g.copyright = e["copyright"]?.string ?? ""
            g.players = e["players_count"]?.int ?? 1; g.saves = e["save_count"]?.int ?? 1
            for (_, t) in l.texts.sorted(by: { $0.key < $1.key }) {
                if let s = t["strings"]?[g.aboutKey]?.string, !s.hasPrefix(placeholder) { g.about = Words.unwrap(s); break }
            }
            let known = last?.games.first { $0.code == code } // pictures we just sent don't have to be fetched again
            func picture(_ name: String, _ have: Data?) throws -> Data? {
                guard let f = inside.first(where: { $0.name == name }) else { return nil }
                if let have, have.count == f.size { return have }
                return try t.get("\(base)/\(g.folder)/\(name)")
            }
            if same != nil, let known { g.cover = known.cover; g.details = known.details; l.original.append(g); continue }
            g.cover = try picture(code + ".png", known?.cover); g.details = try picture(code + "-details.png", known?.details)
            l.original.append(g)
        }
        l.original.sort { $0.title.localizedCaseInsensitiveCompare($1.title) == .orderedAscending }
        l.games = l.original; l.builtIn = titles.keys.count - l.original.count
        return l
    }

    // Makes a game from a game file, with a code nobody uses yet.
    func newGame(from url: URL) throws -> Game {
        let d = try Data(contentsOf: url, options: .mappedIfSafe)
        let type = url.pathExtension.lowercased()
        guard console.extensions.contains(type), d.count <= console.maxSize, console.isGame(d) else { throw Problem("“\(url.lastPathComponent)” isn't a \(console.name) game. Zip files have to be unpacked first.") }
        let letter = console.prefix[type]!
        var taken = Set((list["titles"]?.keys ?? []) + games.map(\.code) + files.keys)
        taken = Set(taken.map { String($0.prefix(6)) }) // the same game may not exist twice, whatever its region letter
        var tries = [console.code(d)].compactMap { $0 }, hash = Insecure.SHA1.hash(data: d).map { String(format: "%02X", $0) }.joined()
        while hash.count >= 4 { tries.append(String(hash.prefix(4))); hash.removeFirst() }
        guard let c = tries.first(where: { $0.range(of: "^[A-Z0-9]{4}$", options: .regularExpression) != nil && !taken.contains(letter + "-" + $0) }) else { throw Problem("Couldn't find a free code for this game.") }
        var g = Game(code: "\(letter)-\(c)_e"); g.rom = url
        g.title = Words.title(url.deletingPathExtension().lastPathComponent)
        g.cover = Pictures.emptyCover(g.title); g.details = usualDetails(letter) ?? Pictures.emptyDetails(console.name)
        return g
    }

    // The details picture that most added games of this kind on the card share: the console's standard one. RELIC can't bring that picture itself, it's Nintendo's.
    func usualDetails(_ letter: String) -> Data? {
        let all = Dictionary(grouping: original.filter { $0.code.hasPrefix(letter + "-") }.compactMap(\.details), by: { $0 })
        return all.values.max { $0.count < $1.count }.flatMap { $0.count > 1 ? $0[0] : nil }
    }

    // Everything that has to happen on the Switch to go from the original list to the edited one.
    func plan(deleteFiles: Bool = false) -> Plan {
        var p = Plan(), list = list, texts = texts
        var titles = list["titles"]!
        for g in games {
            let old = original.first { $0.code == g.code }
            if g == old { continue }
            p.notes.append((old == nil ? "Add " : "Change ") + g.title)
            var e = titles[g.code] ?? template(g.code, g.rom!.pathExtension.lowercased())
            func set(_ k: String, _ v: JSON) { if e[k] != v { e[k] = v } }
            if g.title != old?.title {
                set("title", .string(g.title)); set("title_ko", .string(g.title)); set("sort_title", .string(g.title.lowercased()))
            }
            if g.publisher != old?.publisher { set("publisher", .string(g.publisher)); set("sort_publisher", .string(g.publisher.lowercased())) }
            if g.released != old?.released { set("release_date", .string(g.released)); if old == nil { set("lcla6_release_date", .string(g.released)) } }
            if g.copyright != old?.copyright { set("copyright", .string(g.copyright)) }
            if g.players != old?.players { set("players_count", .raw(String(g.players))) }
            if g.saves != old?.saves { set("save_count", .raw(String(g.saves))) }
            titles[g.code] = e
            if g.about != old?.about ?? "" {
                for k in texts.keys { var s = texts[k]!["strings"] ?? .object([]); s[g.aboutKey] = g.about.isEmpty ? nil : .string(Words.wrap(g.about)); texts[k]!["strings"] = s }
            }
            let have = files[g.code] ?? []
            func file(_ name: String, _ data: Data?, _ was: Data?) { if let data, data != was { p.uploads.append(Upload(path: "\(g.folder)/\(name)", data: data, replaces: have.contains(name), old: was)) } }
            if let rom = g.rom { p.uploads.append(Upload(path: "\(g.folder)/\(g.code).\(rom.pathExtension.lowercased())", file: rom, replaces: false)) }
            file(g.code + ".png", g.cover, old?.cover); file(g.code + "-details.png", g.details, old?.details)
        }
        for old in original where !games.contains(where: { $0.code == old.code }) {
            p.notes.append("Remove \(old.title) from the list" + (deleteFiles ? " and delete its files" : " (its files stay on the card)"))
            titles[old.code] = nil
            for k in texts.keys { if var s = texts[k]!["strings"] { s[old.aboutKey] = nil; texts[k]!["strings"] = s } }
            if deleteFiles { p.deletes += (files[old.code] ?? []).map { "\(old.folder)/\($0)" } }
        }
        list["titles"] = titles
        // The texts and then the list go last: until then the app on the Switch never sees a half-sent game.
        for k in texts.keys.sorted() where texts[k]! != self.texts[k]! { p.uploads.append(Upload(path: k, data: Data(texts[k]!.text.utf8), replaces: true, old: textData[k])) }
        if list != self.list { p.uploads.append(Upload(path: Library.listPath, data: Data(list.text.utf8), replaces: true, old: listData)) }
        return p
    }

    func template(_ c: String, _ type: String) -> JSON {
        let f = "/titles/\(c)/\(c)"
        return .object([("code", .string(c)), ("copyright", .string("")), ("cover", .string(f + ".png")), ("details_screen", .string(f + "-details.png")),
            ("lcla6_release_date", .string("")), ("players_count", .raw("1")), ("publisher", .string("")),
            ("release_date", .string("")), ("rewind_interval", .raw("1.5")), ("rom", .string(f + "." + type)), ("save_count", .raw("1")), ("simultaneous", .raw("false")),
            ("sort_publisher", .string("")), ("sort_title", .string("")), ("title", .string("")), ("title_ko", .string("")), ("volume", .raw("100"))] + console.extra[type]!)
    }

    // Sends a plan. Keeps a copy of everything it replaces, and checks what arrived.
    func send(_ p: Plan, to t: Transport, backups: URL, progress: (String, Double) -> Void = { _, _ in }) throws {
        progress("Checking that nothing changed on the Switch…", 0)
        guard try t.get(base + "/" + Library.listPath) == listData else { throw Problem("The game list on the Switch changed since you loaded it. Nothing was sent. Load it again first.") }
        for (k, d) in textData where try t.get(base + "/" + k) != d { throw Problem("The texts on the Switch changed since you loaded them. Nothing was sent. Load again first.") }
        for u in p.uploads {
            guard let old = u.old else { if u.replaces { throw Problem("There's no backup of \(u.path). Nothing was sent.") }; continue }
            let f = backups.appendingPathComponent(u.path)
            try FileManager.default.createDirectory(at: f.deletingLastPathComponent(), withIntermediateDirectories: true); try old.write(to: f)
        }
        let total = max(1, p.uploads.reduce(0) { $0 + $1.size }); var done = 0
        for u in p.uploads {
            progress("Sending \((u.path as NSString).lastPathComponent)…", Double(done) / Double(total))
            let to = base + "/" + u.path
            do {
                if let f = u.file { try t.put(f, to: to) } else { try t.put(u.data!, to: to) }
                if let d = u.data, !u.path.hasSuffix(".png") { guard try t.get(to) == d else { throw Problem("\(u.path) didn't arrive correctly.") } }
                else {
                    let dir = (to as NSString).deletingLastPathComponent, name = (to as NSString).lastPathComponent
                    guard try t.list(dir).first(where: { $0.name == name })?.size == u.size else { throw Problem("\(u.path) didn't arrive completely.") }
                }
            } catch {
                var end = "The game list wasn't changed, so your other games still work."
                if let old = u.old {
                    end = (try? t.put(old, to: to)) != nil && (try? t.get(to)) == old ? "The old version of this file was put back." : "This file may be damaged on the Switch. The old version is in \(backups.path)."
                }
                throw Problem("\(error.localizedDescription)\n\n\(end)")
            }
            done += u.size
        }
        for d in p.deletes { progress("Deleting \((d as NSString).lastPathComponent)…", 1); try t.delete(base + "/" + d) }
    }
}

enum Words {
    // "Pokemon - Emerald Version (USA, Europe)" -> "Pokemon Emerald Version"
    static func title(_ s: String) -> String {
        var t = s.replacingOccurrences(of: "\\s*[\\(\\[][^\\)\\]]*[\\)\\]]", with: "", options: .regularExpression)
        t = t.replacingOccurrences(of: "_", with: " ").replacingOccurrences(of: "Pokemon - ", with: "Pokémon ").replacingOccurrences(of: "Pokemon", with: "Pokémon")
        t = t.trimmingCharacters(in: .whitespaces); return t.isEmpty ? s : t
    }
    // The app on the Switch doesn't wrap lines itself: a line may be about as wide as 50 digits.
    static func wrap(_ s: String) -> String {
        let font: [NSAttributedString.Key: Any] = [.font: NSFont.systemFont(ofSize: 20)]
        let limit = (String(repeating: "0", count: 50) as NSString).size(withAttributes: font).width
        return s.components(separatedBy: "\n").map { par -> String in
            var lines: [String] = [], line = ""
            for w in par.split(separator: " ") {
                let next = line.isEmpty ? String(w) : line + " " + w
                if !line.isEmpty, (next as NSString).size(withAttributes: font).width > limit { lines.append(line); line = String(w) } else { line = next }
            }
            return (lines + [line]).joined(separator: "\n")
        }.joined(separator: "\n")
    }
    static func unwrap(_ s: String) -> String {
        s.components(separatedBy: "\n\n").map { $0.replacingOccurrences(of: "\n", with: " ") }.joined(separator: "\n\n")
    }
    static func pages(_ s: String) -> Int { max(1, (wrap(s).components(separatedBy: "\n").count + 9) / 10) }
}

enum Pictures {
    static func draw(_ w: Int, _ h: Int, _ body: (NSRect) -> Void) -> Data {
        let r = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: w, pixelsHigh: h, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        NSGraphicsContext.saveGraphicsState(); let c = NSGraphicsContext(bitmapImageRep: r)!; NSGraphicsContext.current = c; c.imageInterpolation = .high
        body(NSRect(x: 0, y: 0, width: w, height: h)); NSGraphicsContext.restoreGraphicsState()
        return r.representation(using: .png, properties: [:])!
    }
    static func place(_ i: NSImage, in r: NSRect, fill: Bool, alpha: CGFloat = 1) {
        let px = i.representations.first.map { NSSize(width: $0.pixelsWide, height: $0.pixelsHigh) } ?? i.size, s = px.width > 0 && px.height > 0 ? px : i.size
        let k = fill ? max(r.width / s.width, r.height / s.height) : min(r.width / s.width, r.height / s.height)
        i.draw(in: NSRect(x: r.midX - s.width * k / 2, y: r.midY - s.height * k / 2, width: s.width * k, height: s.height * k), from: .zero, operation: .sourceOver, fraction: alpha)
    }
    // Nearly square pictures fill the cover, others keep their edges.
    static func cover(from d: Data) throws -> Data {
        guard let i = NSImage(data: d), let r = i.representations.first, r.pixelsWide > 0, r.pixelsHigh > 0 else { throw Problem("This isn't a picture RELIC can read.") }
        let ratio = Double(r.pixelsWide) / Double(r.pixelsHigh)
        return draw(512, 512) { NSColor.black.setFill(); $0.fill(); place(i, in: $0, fill: ratio > 0.87 && ratio < 1.15) }
    }
    static func details(picture d: Data) throws -> Data {
        guard let i = NSImage(data: d), i.size.width > 0 else { throw Problem("This isn't a picture RELIC can read.") }
        return draw(400, 300) { NSColor.black.setFill(); $0.fill(); place(i, in: $0, fill: false) }
    }
    static func emptyDetails(_ console: String) -> Data {
        draw(400, 300) { r in
            NSColor(srgbRed: 0.90, green: 0, blue: 0.07, alpha: 1).setFill(); r.fill()
            let t = NSAttributedString(string: console, attributes: [.font: NSFont.boldSystemFont(ofSize: 34), .foregroundColor: NSColor.white]), z = t.size()
            t.draw(at: NSPoint(x: 200 - z.width / 2, y: 150 - z.height / 2))
        }
    }
    static func emptyCover(_ title: String) -> Data {
        let hue = CGFloat(title.unicodeScalars.reduce(7) { ($0 &* 31 &+ Int($1.value)) & 0xFFFF } % 360) / 360
        return draw(512, 512) { r in
            NSColor(hue: hue, saturation: 0.55, brightness: 0.55, alpha: 1).setFill(); r.fill()
            let p = NSMutableParagraphStyle(); p.alignment = .center
            let t = NSAttributedString(string: title, attributes: [.font: NSFont.boldSystemFont(ofSize: 52), .foregroundColor: NSColor.white, .paragraphStyle: p])
            let h = min(440, t.boundingRect(with: NSSize(width: 440, height: 440), options: .usesLineFragmentOrigin).height)
            t.draw(with: NSRect(x: 36, y: 256 - h / 2, width: 440, height: h), options: .usesLineFragmentOrigin)
        }
    }
}
