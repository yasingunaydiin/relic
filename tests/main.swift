import AppKit
// usage: tests sample FOLDER                    makes a made-up SD card
//        tests gba|gb FOLDER [HOST:PORT]        tests with that card, or with an FTP server that serves it. See test.sh.
if CommandLine.arguments[1] == "sample" { try makeSample(at: URL(fileURLWithPath: CommandLine.arguments[2])); exit(0) }
var bad = 0
func check(_ ok: Bool, _ s: String) { print(ok ? "ok   " : "FAIL ", s); if !ok { bad += 1 } }
let root = URL(fileURLWithPath: CommandLine.arguments[2]), fm = FileManager.default
let tmp = fm.temporaryDirectory.appendingPathComponent("relictest-" + UUID().uuidString); try fm.createDirectory(at: tmp, withIntermediateDirectories: true)
let t: Transport = CommandLine.arguments.count > 3 ? FTP(host: CommandLine.arguments[3]) : Card(root: root)
let gba = CommandLine.arguments[1] == "gba", console = gba ? Console.gba : .gb, type = gba ? "gba" : "gbc"
var rom = Data(count: 1 << 20); for i in 0..<rom.count { rom[i] = UInt8(truncatingIfNeeded: i &* 7) }; rom[0xB2] = 0x96; rom.replaceSubrange(0xAC..<0xB0, with: Data("TEST".utf8))
if !gba { rom.replaceSubrange(0x13F..<0x144, with: Data("TEST".utf8) + [0x80]); rom[0x14D] = rom[0x134...0x14C].reduce(UInt8(0)) { $0 &- $1 &- 1 } }
let romURL = tmp.appendingPathComponent("Pokemon - Test Version (USA, Europe).\(type)"); try rom.write(to: romURL)

var l = try Library.load(console, from: t)
check(l.original.count == (gba ? 6 : 5), "finds the added games (\(l.original.count))")
check(l.unlisted == (gba ? ["A-0000_e"] : []), "notices the folder that isn't in the list")
check(l.builtIn == 3, "counts Nintendo's own games (\(l.builtIn))")
check(l.list.text == String(decoding: l.listData, as: UTF8.self), "game list survives reading and writing byte for byte")
for (k, v) in l.texts { check(v.text == String(decoding: l.textData[k]!, as: UTF8.self), "texts survive byte for byte") }
check(l.plan().isEmpty, "no edits means nothing to send")
var g = try l.newGame(from: romURL)
check(!l.files.keys.contains(g.code) && g.code.hasPrefix(gba ? "A-" : "C-") && g.title == "Pokémon Test Version", "taken code gets another one (\(g.code)), title is cleaned")
let same = l.original.filter { $0.code.hasPrefix(g.code.prefix(2)) && $0.details == g.details }.count
check(same > 1, "starts with the console's usual details picture (\(same) games have it)")
var bare = l; bare.original = []; check(try bare.newGame(from: romURL).details.flatMap(NSImage.init(data:)) != nil, "without other games it gets a plain one")
g.about = "A first paragraph that is long enough to need more than a single line on the Switch, so it gets wrapped.\n\nSecond \"part\"."
l.games.append(g); l.games[0].title = "Changed title"
let p = l.plan()
check(p.uploads.map { ($0.path as NSString).pathExtension }.suffix(2) == ["lng", "titlesdb"], "texts and list are sent last")
check(p.uploads.count == 5 && p.deletes.isEmpty, "sends 3 game files, texts and list (\(p.uploads.count))")
check(p.uploads.filter(\.replaces).count == 2, "replaces only texts and list")
do { try Data("nope".utf8).write(to: tmp.appendingPathComponent("x.\(type)")); _ = try l.newGame(from: tmp.appendingPathComponent("x.\(type)")); check(false, "refuses other files") } catch { check(true, "refuses files that aren't games for this console") }
let backups = tmp.appendingPathComponent("backup")
try l.send(p, to: t, backups: backups)
check(try Data(contentsOf: backups.appendingPathComponent(Library.listPath)) == l.listData, "old list is backed up")
var m = try Library.load(console, from: t)
check(m.original.count == l.original.count + 1, "the new game is there")
final class Counting: Transport { let t: Transport; var seen: [String] = []; init(_ t: Transport) { self.t = t }
    func list(_ p: String) throws -> [Entry] { seen.append(p); return try t.list(p) }; func get(_ p: String) throws -> Data { seen.append(p); return try t.get(p) }; func delete(_ p: String) throws { try t.delete(p) }; func put(_ f: URL, to p: String) throws { try t.put(f, to: p) } }
let few = Counting(t), quick = try Library.load(console, from: few, reusing: l, sent: p)
check(quick.original == m.original && quick.files.mapValues { $0.sorted() } == m.files.mapValues { $0.sorted() } && quick.unlisted == m.unlisted, "the short reading after a send finds the same as a full one")
check(few.seen.filter { $0.contains("/titles/A-") || $0.contains("/titles/C-") || $0.contains("/titles/D-") }.allSatisfy { $0.contains(g.code) }, "and looks only into the new game's folder (\(few.seen.count) reads)")
let n = m.original.first { $0.code == g.code }!
check(n.title == g.title && n.about == g.about && n.cover == g.cover && n.details == g.details, "its details come back the same")
check(try t.get("\(console.base)/\(g.folder)/\(g.code).\(type)") == rom, "the game file is identical")
check(m.original.contains { $0.title == "Changed title" }, "the changed title is there")
let kin = l.original.first { $0.code.hasPrefix(String(g.code.prefix(2))) }!
check(Set(m.list["titles"]![g.code]!.keys) == Set(l.list["titles"]![kin.code]!.keys), "the new entry has the same fields as a game that already works")
let before = l.list["titles"]!, after = m.list["titles"]!
check(before.keys.filter { $0 != l.games[0].code }.allSatisfy { before[$0] == after[$0] }, "all other games in the list are untouched")
do { try l.send(l.plan(), to: t, backups: backups); check(false, "stops") } catch { check(error.localizedDescription.contains("changed since"), "refuses to overwrite a list that changed meanwhile") }
m.games.removeAll { $0.code == g.code }
check(m.plan().deletes.isEmpty, "removing keeps the files unless asked")
let q = m.plan(deleteFiles: true); check(q.deletes.count == 3, "or deletes just that game's 3 files")
let i = m.games.firstIndex { $0.title == "Changed title" }!; m.games[i].title = l.original[0].title
try m.send(m.plan(deleteFiles: true), to: t, backups: tmp.appendingPathComponent("b2"))
let z = try Library.load(console, from: t)
check(z.listData == l.listData && z.textData == l.textData, "undoing everything gives back the exact original files")
check(Words.wrap(g.about).components(separatedBy: "\n").allSatisfy { $0.count < 75 }, "long texts are wrapped")
struct Broken: Transport { let t: Transport
    func list(_ p: String) throws -> [Entry] { try t.list(p) }; func get(_ p: String) throws -> Data { try t.get(p) }; func delete(_ p: String) throws { try t.delete(p) }
    func put(_ f: URL, to p: String) throws { if p.hasSuffix("." + type) { throw Problem("connection lost") }; try t.put(f, to: p) } }
do { try l.send(p, to: Broken(t: t), backups: backups); check(false, "stops") } catch { check(try t.get(console.base + "/" + Library.listPath) == l.listData, "a lost connection leaves the game list alone") }
// A card with only the app's own two files: the first game anyone adds
let first = tmp.appendingPathComponent("first"), own = Library.listPath, text = "romfs/bootapp/resources/strings/en/strings.lng"
for (p, d) in [(own, l.listData), (text, l.textData[text]!)] { try Card(root: first).put(d, to: console.base + "/" + p) }
var f = try Library.load(console, from: Card(root: first)); check(f.original.isEmpty, "a card with only the app's own list opens")
f.games.append(try f.newGame(from: romURL)); try f.send(f.plan(), to: Card(root: first), backups: backups)
check(try Library.load(console, from: Card(root: first)).original.count == 1, "and takes a first game")
try? fm.removeItem(at: tmp)
print(bad == 0 ? "all good" : "\(bad) failed"); exit(bad == 0 ? 0 : 1)
