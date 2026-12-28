import Foundation
// usage: lookup            checks the reading of info boxes, offline
//        lookup live       also asks Wikipedia about real games, slowly
var bad = 0; func check(_ a: String?, _ b: String?, _ s: String) { print(a == b ? "ok   " : "FAIL ", s, a == b ? "" : "got \(a ?? "nil"), want \(b ?? "nil")"); if a != b { bad += 1 } }
    let gba = ["Game Boy Advance"]
    let em = "{{Video game release|JP|September 16, 2004|NA|May 1, 2005|EU|21 October 2005}}"
    check(Lookup.date(em, gba, "US", only: true), "2005-05-01", "US date"); check(Lookup.date(em, gba, "EU", only: true), "2005-10-21", "European date"); check(Lookup.date(em, gba, "JP", only: true), "2004-09-16", "Japanese date")
    let two = "{{collapsible list|title=x|'''[[Nintendo Entertainment System|NES]]'''{{vgrelease|NA=October 1, 1988}}'''GBA'''{{vgrelease|NA=June 11, 2001}}}}"
    check(Lookup.date(two, gba, "US", only: false), "2001-06-11", "date of the right console")
    check(Lookup.date(two, ["Game Boy"], "US", only: false), nil, "no date rather than another console's")
    check(Lookup.date("2004", gba, "US", only: true), nil, "a year alone isn't a date")
    let red = "{{ubl|'''''Pocket Monsters Red'' and ''Green'''''|{{Video game release|JP|February 27, 1996}}|'''''Pokémon Red'' and ''Blue'''''|{{Video game release|NA|September 28, 1998|EU|October 5, 1999}}|'''''Pokémon Yellow'''''|{{Video game release|NA|October 18, 1999}}}}"
    check(Lookup.date(red, ["Game Boy"], "US", only: true, title: "Pokemon - Red Version (USA)"), "1998-09-28", "date of the right game on a shared page"); check(Lookup.date(red, ["Game Boy"], "US", only: true, title: "Pokémon Yellow"), "1999-10-18", "and of the other game")
    check(Lookup.key("Legend of Zelda, The - The Minish Cap (USA)"), Lookup.key("The Legend of Zelda: The Minish Cap"), "same game, other spelling")
    check(Lookup.key("Pokemon Emerald Seaglass Version") == Lookup.key("Pokémon Emerald") ? "same" : "other", "other", "a fan-made game isn't the original")
    func whole(_ s: String) -> String { (try? JSONDecoder().decode(Lookup.Answer.self, from: Data(s.utf8)))?.whole == true ? "whole" : "not whole" }
    check(whole(#"{"batchcomplete":true}"#), "whole", "no results is a real answer"); check(whole(#"{"error":{"code":"cirrussearch-too-busy-error","info":"x"}}"#), "not whole", "a failed search isn't"); check(whole(#"{"continue":{"rvcontinue":"1"},"query":{"pages":[]}}"#), "not whole", "and neither is half an answer")
    let shelf = ["Metroid Fusion (Europe) (En,Fr,De,Es,It).png", "Metroid Fusion (Japan).png", "Metroid Fusion (USA).png", "Metroid Fusion (USA) (Beta).png", "Pokemon - Emerald Version (USA, Europe).png", "Pokemon - Emerald Version (USA, Europe) (Alternate).png", "Pokemon Pinball - Ruby _ Sapphire (USA).png", "Tetris (World) (Rev 1).png", "Tetris (Japan) (En).png"]
    for (t, r, w) in [("Metroid Fusion (Europe)", "EU", "Metroid Fusion (Europe) (En,Fr,De,Es,It).png"), ("Metroid Fusion", "US", "Metroid Fusion (USA).png"), ("Metroid Fusion (Japan)", "JP", "Metroid Fusion (Japan).png"), ("Pokémon Emerald", "US", "Pokemon - Emerald Version (USA, Europe).png"), ("Pokemon Pinball - Ruby & Sapphire (Europe)", "EU", "Pokemon Pinball - Ruby _ Sapphire (USA).png"), ("Tetris (World)", "US", "Tetris (World) (Rev 1).png"), ("Pokemon Emerald Seaglass Version", "US", ""), ("(USA)", "US", "")] { check(Covers.pick(shelf, t, r) ?? "", w, "cover for \(t), \(r)") }
    check(Covers.names("<a href=\"../\">../</a><a href=\"A%20%28B%2C%20C%29.png\">A</a>").joined(separator: "|"), "A (B, C).png", "reading the list of covers"); check(Covers.pointer(Data("A (World).png".utf8)), "A (World).png", "a file that points to another"); check(Covers.pointer(Data([0x89, 0x50, 0x4E, 0x47])), nil, "a real picture doesn't")
    if CommandLine.arguments.contains("live") {
        for (t, p, r) in [("Pokemon - Emerald Version (USA, Europe)", gba, "US"), ("Mario vs. Donkey Kong (Europe)", gba, "EU"), ("Super Mario Land (World) (Rev 1)", ["Game Boy", "Game Boy Color"], "US"), ("Pokemon - Yellow Version - Special Pikachu Edition (USA, Europe)", ["Game Boy Color", "Game Boy"], "US"), ("Pokemon Emerald Seaglass Version", gba, "US")] {
            do { let d = try await Covers.shared.find(t, platforms: p, region: r); check(d.flatMap { try? Pictures.cover(from: $0) } == nil ? "none" : "cover", t.contains("Seaglass") ? "none" : "cover", "cover for \(t), \(d?.count ?? 0) bytes"); if let d, let out = ProcessInfo.processInfo.environment["SHOW"] { try Pictures.cover(from: d).write(to: URL(fileURLWithPath: out + "/" + t + ".png")) } } catch { print("ERR", t, error); bad += 1 }
        }
        let gbc = ["Game Boy Color", "Game Boy"], gb = ["Game Boy", "Game Boy Color"]
        for (t, p, r, w) in [("Pokemon - Emerald Version (USA, Europe)", gba, "US", "2005-05-01"), ("Pokemon - LeafGreen Version (USA, Europe) (Rev 1)", gba, "US", "2004-09-07"), ("Pokemon - Sapphire Version (USA)", gba, "US", "2003-03-19"),
            ("Pokemon Pinball - Ruby & Sapphire (Europe)", gba, "EU", "2003-11-14"), ("Legend of Zelda, The - The Minish Cap (USA)", gba, "US", "2005-01-10"), ("Metroid Fusion (Europe)", gba, "EU", "2002-11-22"),
            ("Pokemon Emerald Seaglass Version", gba, "US", nil), ("Pokemon Heart and Soul (v2.0.4)", gba, "US", nil), ("Pokemon - Crystal Version (USA)", gbc, "US", "2001-07-30"), ("Tetris (World)", gb, "US", "1989-07-31"), ("Super Mario Land (World)", gb, "US", "1989-07-31"), ("Pokemon - Red Version (USA, Europe)", gb, "US", "1998-09-28")] as [(String, [String], String, String?)] {
            do { let f = try await Lookup.find(t, platforms: p, region: r); check(f?.released, w, "\(t) -> \(f?.page ?? "nothing")"); print(Words.wrap(f?.about ?? ""), "\n") } catch { print("ERR", t, error.localizedDescription); bad += 1 }
            try? await Task.sleep(for: .seconds(3))
        }
    }
    print(bad == 0 ? "all good" : "\(bad) failed"); exit(bad == 0 ? 0 : 1)
