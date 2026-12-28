import Foundation

// Finds a game's description and release date on Wikipedia. Only the game's title and the console's name are sent.
struct Found { var page = "", about = "", released: String? 
    var link: URL { URL(string: "https://en.wikipedia.org/wiki/" + page.replacingOccurrences(of: " ", with: "_").addingPercentEncoding(withAllowedCharacters: .urlPathAllowed)!)! } }

enum Lookup {
    static func find(_ title: String, platforms: [String], region: String) async throws -> Found? {
        var u = URLComponents(string: "https://en.wikipedia.org/w/api.php")!
        u.queryItems = ["action": "query", "format": "json", "formatversion": "2", "generator": "search", "gsrsearch": Words.title(title) + " " + platforms[0], "gsrlimit": "5",
            "prop": "extracts|revisions|redirects", "exintro": "1", "explaintext": "1", "exlimit": "5", "rvprop": "content", "rvslots": "main", "rvsection": "0", "rdprop": "title", "rdlimit": "500"].map { URLQueryItem(name: $0.key, value: $0.value) }
        u.percentEncodedQuery = u.percentEncodedQuery?.replacingOccurrences(of: "+", with: "%2B")
        var r = URLRequest(url: u.url!, timeoutInterval: 20); r.setValue("RELIC/1.0 (https://github.com/yasingunaydiin/relic)", forHTTPHeaderField: "User-Agent")
        for again in [true, false] {
            let (d, a) = try await URLSession.shared.data(for: r), status = (a as? HTTPURLResponse)?.statusCode ?? 0
            if status == 429 { throw Problem("Wikipedia is getting too many requests. Try again in a few minutes.") }
            guard status == 200 else { throw Problem("Wikipedia didn't answer (\(status)). Try again later.") }
            let answer = try JSONDecoder().decode(Answer.self, from: d)
            if answer.whole { return pick(answer, title, platforms, region) }
            if again { try await Task.sleep(for: .seconds(3)) }
        }
        throw Problem("Wikipedia is busy and gave no complete answer. Try again in a moment.")
    }

    // Wikipedia also says "200 OK" when the search failed or only a part fitted in the answer.
    struct Answer: Decodable { var query: Query?, batchcomplete: Bool?, error: Failure?
        var whole: Bool { error == nil && batchcomplete == true }
        struct Failure: Decodable { var code: String? }
        struct Query: Decodable { var pages: [Page] }
        struct Page: Decodable { var title: String, index: Int?, extract: String?, redirects: [Redirect]?, revisions: [Revision]? }
        struct Redirect: Decodable { var title: String }
        struct Revision: Decodable { var slots: [String: Slot] }
        struct Slot: Decodable { var content: String? } }

    // Only a page with exactly this name counts, so a fan-made game never gets the text of the game it's based on.
    static func pick(_ a: Answer, _ title: String, _ platforms: [String], _ region: String) -> Found? {
        let want = key(title)
        let hits = (a.query?.pages ?? []).sorted { ($0.index ?? 99) < ($1.index ?? 99) }.compactMap { p -> (Int, Found)? in
            guard key(p.title) == want || (p.redirects ?? []).contains(where: { key($0.title) == want }), let w = p.revisions?.first?.slots["main"]?.content else { return nil }
            let box = clean(w), on = names(field("platforms", box) ?? field("platform", box) ?? "")
            guard platforms.contains(where: on.contains) else { return nil }
            let own = p.title.contains("(") && platforms.contains { p.title.contains($0) }
            return (own ? 0 : 1, Found(page: p.title, about: about(p.extract ?? ""), released: field("released", box).flatMap { date($0, platforms, region, only: on.count == 1, title: title) }))
        }
        return hits.min { $0.0 < $1.0 }?.1
    }

    // "Legend of Zelda, The - The Minish Cap (USA)" and "The Legend of Zelda: The Minish Cap" are the same
    static func key(_ s: String) -> String { parts(s).joined() }
    private static func words(_ s: String) -> Set<String> { Set(parts(s)) }
    private static func parts(_ s: String) -> [String] {
        let t = s.replacingOccurrences(of: "\\s*[\\(\\[][^\\)\\]]*[\\)\\]]", with: "", options: .regularExpression).replacingOccurrences(of: "&", with: " and ")
            .folding(options: [.diacriticInsensitive, .caseInsensitive], locale: Locale(identifier: "en_US"))
        return t.components(separatedBy: CharacterSet.alphanumerics.inverted).filter { !["", "the", "version"].contains($0) }
    }

    static func clean(_ w: String) -> String {
        var s = w
        for p in ["<!--[\\s\\S]*?-->", "<ref[^>]*/>", "<ref[\\s\\S]*?</ref>"] { s = s.replacingOccurrences(of: p, with: "", options: .regularExpression) }
        return s.replacingOccurrences(of: "&nbsp;", with: " ")
    }
    // One field of the info box, up to the next "|" that isn't inside a link or a template.
    static func field(_ name: String, _ w: String) -> String? {
        guard let r = w.range(of: "\\|\\s*\(name)\\s*=", options: [.regularExpression, .caseInsensitive]) else { return nil }
        var depth = 0, out = ""
        for c in w[r.upperBound...] {
            if c == "{" || c == "[" { depth += 1 } else if c == "}" || c == "]" { depth -= 1 }
            if depth < 0 || (depth == 0 && c == "|") { break }
            out.append(c)
        }
        return out.trimmingCharacters(in: .whitespacesAndNewlines)
    }
    // The console names in a field: what links show, or plain text between list marks.
    static func names(_ s: String) -> Set<String> {
        let t = s.replacingOccurrences(of: "\\[\\[(?:[^\\]|]*\\|)?([^\\]]*)\\]\\]", with: "$1", options: .regularExpression)
        let full = ["GBA": "Game Boy Advance", "GBC": "Game Boy Color", "GB": "Game Boy"]
        let parts = t.replacingOccurrences(of: "<[^>]*>", with: "|", options: .regularExpression).components(separatedBy: CharacterSet(charactersIn: "|{}*,\n'/"))
        return Set(parts.map { $0.trimmingCharacters(in: .whitespaces) }.filter { !$0.isEmpty && !$0.contains("=") && !["ubl", "plainlist", "unbulleted list", "hlist", "flatlist", "collapsible list"].contains($0.lowercased()) }.map { full[$0] ?? $0 })
    }

    static func date(_ s: String, _ platforms: [String], _ region: String, only: Bool, title: String = "") -> String? {
        var part = s
        // A bold name before each group of dates: consoles, or games if the page is about more than one.
        let labels = matches("'''+(.+?)'''+", s)
        if !labels.isEmpty {
            func at(_ p: String) -> Int? { labels.firstIndex { names(String(s[$0[1]])).contains(p) } }
            let mine = words(title), game = mine.isEmpty ? nil : labels.firstIndex { mine.isSubset(of: words(String(s[$0[1]]))) }
            guard let i = platforms.lazy.compactMap(at).first ?? game else { return nil }
            part = String(s[labels[i][0].upperBound..<(i + 1 < labels.count ? labels[i + 1][0].lowerBound : s.endIndex)])
        } else if !only { // no telling which console a date belongs to, unless they all came out together
            if s.range(of: "\\(.*(Game Boy|GBA|GBC|NES|DS|Wii|Switch|PC)", options: .regularExpression) != nil { return nil }
        }
        let day = "([A-Z][a-z]+ \\d{1,2}, \\d{4}|\\d{1,2} [A-Z][a-z]+ \\d{4}|\\{\\{[Ss]tart date[^}]*\\}\\}|\\d{4}-\\d{2}-\\d{2})"
        var by: [String: String] = [:]
        for m in matches("\\b([A-Z]{2,4}(?:/[A-Z]{2,4})*)\\s*[|=:]\\s*" + day, part) { for k in part[m[1]].split(separator: "/") where by[String(k)] == nil { by[String(k)] = iso(String(part[m[2]])) } }
        if by.isEmpty { return matches(day, part).first.flatMap { iso(String(part[$0[1]])) } }
        let us = ["NA", "US", "USA"], eu = ["EU", "PAL", "EUR", "UK"], jp = ["JP", "JPN", "JA"], all = ["WW", "INT"]
        let order = region == "EU" ? eu + all + us + jp : region == "JP" ? jp + all + us + eu : us + all + eu + jp
        return order.lazy.compactMap { by[$0] }.first
    }
    static func iso(_ s: String) -> String? {
        if s.hasPrefix("{{") { let n = s.components(separatedBy: CharacterSet.decimalDigits.inverted).compactMap(Int.init); return n.count >= 3 ? String(format: "%04d-%02d-%02d", n[0], n[1], n[2]) : nil }
        let f = DateFormatter(); f.locale = Locale(identifier: "en_US_POSIX"); f.timeZone = TimeZone(identifier: "UTC"); f.isLenient = false
        for p in ["MMMM d, yyyy", "MMM d, yyyy", "d MMMM yyyy", "d MMM yyyy", "yyyy-MM-dd"] { f.dateFormat = p; if let d = f.date(from: s) { f.dateFormat = "yyyy-MM-dd"; return f.string(from: d) } }
        return nil
    }
    private static func matches(_ p: String, _ s: String) -> [[Range<String.Index>]] {
        try! NSRegularExpression(pattern: p).matches(in: s, range: NSRange(s.startIndex..., in: s)).map { m in (0..<m.numberOfRanges).compactMap { Range(m.range(at: $0), in: s) } }
    }

    // Whole sentences from the start of the article, about one page on the Switch.
    static func about(_ s: String) -> String {
        var out = ""
        for par in s.components(separatedBy: "\n") {
            var t = par.replacingOccurrences(of: "\\s*\\([^()]*[^\\x00-\\x{24F}\\x{2010}-\\x{2122}][^()]*\\)", with: "", options: .regularExpression) // names in Japanese
            t = t.replacingOccurrences(of: "\\s*\\(\\s*[;,]?\\s*\\)|\\[[a-z0-9]+\\]", with: "", options: .regularExpression).trimmingCharacters(in: .whitespaces)
            var first = true, full = false
            t.enumerateSubstrings(in: t.startIndex..., options: .bySentences) { x, _, _, stop in
                let x = (x ?? "").trimmingCharacters(in: .whitespaces); if x.isEmpty { return }
                let next = out + (out.isEmpty ? "" : first ? "\n\n" : " ") + x
                if !out.isEmpty && Words.wrap(next).components(separatedBy: "\n").count > 10 { full = true; stop = true } else { out = next; first = false }
            }
            if full { break }
        }
        return out
    }
}
