import SwiftUI
import UniformTypeIdentifiers

@main struct RelicApp: App {
    @NSApplicationDelegateAdaptor(Delegate.self) var delegate
    var body: some Scene {
        Window("RELIC", id: "library") { Root().environmentObject(Model.shared).frame(minWidth: 860, minHeight: 640) }
            .defaultSize(width: 1080, height: 840)
            .commands { CommandGroup(replacing: .newItem) { Button("Add Games…") { Model.shared.pickGames() }.keyboardShortcut("n").disabled(Model.shared.library == nil) } }
    }
}

final class Delegate: NSObject, NSApplicationDelegate {
    func applicationDidFinishLaunching(_ n: Notification) {
        // For tests: --display NAME, --folder CARD, --add GAME, --show review, --shot FILE
        let a = CommandLine.arguments; func arg(_ k: String) -> String? { a.firstIndex(of: k).flatMap { $0 + 1 < a.count ? a[$0 + 1] : nil } }
        if let d = arg("--display"), let s = NSScreen.screens.first(where: { $0.localizedName.contains(d) }) {
            DispatchQueue.main.async { if let w = NSApp.windows.first { w.setFrameOrigin(NSPoint(x: s.visibleFrame.minX + 60, y: max(s.visibleFrame.minY, s.visibleFrame.maxY - w.frame.height - 30))) } }
        }
        if let h = arg("--height").flatMap(Double.init) { DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) { if let w = NSApp.windows.first { w.setFrame(NSRect(x: w.frame.minX, y: w.frame.maxY - h, width: w.frame.width, height: h), display: true) } } }
        guard let shot = arg("--shot") else { return }
        Task { @MainActor in
            let m = Model.shared
            if let c = Console.all.first(where: { $0.id == arg("--console") }) { m.console = c }
            if let f = arg("--folder") { m.connect(Card(root: URL(fileURLWithPath: f)), name: "SD card"); while m.busy != nil { try? await Task.sleep(for: .milliseconds(100)) } }
            if let g = arg("--add") { m.add([URL(fileURLWithPath: g)]) }
            if arg("--show") == "review" { m.reviewing = true }
            for _ in 0..<150 where !m.looking.isEmpty { try? await Task.sleep(for: .milliseconds(100)) }
            try? await Task.sleep(for: .seconds(2))
            let w = NSApp.windows.first { $0.isVisible && $0.sheetParent != nil } ?? NSApp.windows.first { $0.isVisible }!
            let v = w.contentView!.superview!, r = v.bitmapImageRepForCachingDisplay(in: v.bounds)!; v.cacheDisplay(in: v.bounds, to: r)
            try? r.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: shot)); exit(0)
        }
    }
    func applicationShouldTerminateAfterLastWindowClosed(_ s: NSApplication) -> Bool { true }
    func applicationShouldTerminate(_ s: NSApplication) -> NSApplication.TerminateReply {
        let m = Model.shared, a = NSAlert()
        if m.sending { a.messageText = "RELIC is still sending"; a.informativeText = "Wait until it's done, or a file may arrive incomplete."; a.runModal(); return .terminateCancel }
        guard m.allChanges > 0 else { return .terminateNow }
        a.messageText = "Quit without sending your changes?"; a.informativeText = "They'll be lost. Nothing on your Switch has changed."
        a.addButton(withTitle: "Keep Editing"); a.addButton(withTitle: "Quit")
        return a.runModal() == .alertFirstButtonReturn ? .terminateCancel : .terminateNow
    }
}

@MainActor final class Model: ObservableObject {
    static let shared = Model()
    @Published var libraries: [String: Library] = [:]
    @Published var console = Console.gba
    var library: Library? { get { libraries[console.id] } set { libraries[console.id] = newValue } }
    @Published var selected: String?
    @Published var busy: String?
    @Published var part: Double?
    @Published var problem: String?
    @Published var message: String?
    @Published var reviewing = false
    @Published var sending = false
    @Published var place = ""
    @Published var looking: Set<String> = []        // games being looked up on Wikipedia
    @Published var lookedUp: [String: String] = [:] // what came of it
    private var lastLookup: Task<Void, Never>?
    var transport: Transport?
    nonisolated static let support = FileManager.default.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0].appendingPathComponent("RELIC")

    var changes: Int { library.map(count) ?? 0 }
    var allChanges: Int { libraries.values.reduce(0) { $0 + count($1) } }
    private func count(_ l: Library) -> Int {
        l.games.filter { g in l.original.first { $0.code == g.code } != g }.count + l.original.filter { o in !l.games.contains { $0.code == o.code } }.count }

    func connect(_ t: Transport, name: String, to c: Console? = nil) {
        let c = c ?? console
        busy = "Connecting…"; part = nil
        Task.detached {
            do {
                let l = try Library.load(c, from: t) { s in Task { @MainActor in if Model.shared.busy != nil { Model.shared.busy = s } } }
                await MainActor.run { self.transport = t; self.place = name; self.console = c; self.library = l; self.selected = l.games.first?.code; self.busy = nil }
            } catch { await MainActor.run { self.busy = nil; self.problem = error.localizedDescription } }
        }
    }
    // Each console is read when it's first opened. Unsent changes of the others are kept.
    func open(_ c: Console) {
        guard c != console, busy == nil else { return }
        if let l = libraries[c.id] { console = c; selected = l.games.first?.code } else if let t = transport { connect(t, name: place, to: c) }
    }
    func pickCard() {
        let p = NSOpenPanel(); p.canChooseDirectories = true; p.canChooseFiles = false; p.directoryURL = URL(fileURLWithPath: "/Volumes"); p.message = "Choose your Switch's SD card"
        guard p.runModal() == .OK, let u = p.url else { return }
        connect(Card(root: u), name: u.lastPathComponent)
    }
    func pickGames() {
        let p = NSOpenPanel(); p.allowsMultipleSelection = true; p.allowedContentTypes = console.extensions.map { UTType(filenameExtension: $0) ?? .data }
        if p.runModal() == .OK { add(p.urls) }
    }
    func add(_ urls: [URL]) {
        var bad: [String] = []
        for u in urls {
            do { let g = try library!.newGame(from: u); library!.games.append(g); selected = g.code; lookUp(g) } catch { bad.append(error.localizedDescription) }
        }
        if !bad.isEmpty { problem = bad.joined(separator: "\n\n") }
    }
    // One game at a time, because Wikipedia limits requests. Never replaces something typed or chosen by hand.
    func lookUp(_ g: Game) {
        guard !looking.contains(g.code) else { return }
        let c = console, before = lastLookup, name = g.rom?.deletingPathExtension().lastPathComponent ?? g.title
        let region = c.region(name, g.rom.flatMap { try? Data(contentsOf: $0, options: .mappedIfSafe) })
        let blank = g.cover != nil && [g.title, Words.title(name)].contains { Pictures.emptyCover($0) == g.cover } // still RELIC's own coloured cover
        looking.insert(g.code); lookedUp[g.code] = nil
        lastLookup = Task {
            await before?.value
            var note = "", cover = ""
            if blank {
                do {
                    var d = try await Covers.shared.find(name, platforms: c.platforms(g.code), region: region)
                    if let now = libraries[c.id]?.games.first(where: { $0.code == g.code }), d == nil, now.title != Words.title(name), now.title != name { d = try await Covers.shared.find(now.title, platforms: c.platforms(g.code), region: region) }
                    if let d {
                        let made = try Pictures.cover(from: d)
                        if let i = libraries[c.id]?.games.firstIndex(where: { $0.code == g.code }), libraries[c.id]!.games[i].cover == g.cover { libraries[c.id]!.games[i].cover = made; cover = " Cover from libretro." }
                    } else { cover = " No cover found: click the picture to choose one." }
                } catch { cover = " Couldn't look for a cover. Try again later." }
            }
            do {
                var f = try await Lookup.find(name, platforms: c.platforms(g.code), region: region)
                if let now = libraries[c.id]?.games.first(where: { $0.code == g.code }), f == nil, now.title != Words.title(name), now.title != name { f = try await Lookup.find(now.title, platforms: c.platforms(g.code), region: region) }
                if let f, let i = libraries[c.id]?.games.firstIndex(where: { $0.code == g.code }) {
                    let text = libraries[c.id]!.games[i].about.isEmpty && !f.about.isEmpty, day = f.released != nil && libraries[c.id]!.games[i].released == g.released
                    if text { libraries[c.id]!.games[i].about = f.about }
                    if day { libraries[c.id]!.games[i].released = f.released! }
                    let what = text && day ? "Description and release date" : text ? "Description" : day ? "Release date" : ""
                    note = (what.isEmpty ? "Nothing changed. Found on" : what + " from") + " [Wikipedia](\(f.link.absoluteString))." + (f.released == nil ? " Check the release date yourself." : "")
                } else { note = "Not found on Wikipedia. Fan-made games usually aren't, so fill in the description and date yourself." }
            } catch { note = (error as? Problem)?.localizedDescription ?? "Couldn't reach Wikipedia. Check your internet connection." }
            looking.remove(g.code); lookedUp[g.code] = note + cover
            try? await Task.sleep(for: .seconds(1))
        }
    }
    func picture(_ title: String, _ use: (Data) throws -> Void) {
        let p = NSOpenPanel(); p.allowedContentTypes = [.image]; p.message = title
        if p.runModal() == .OK, let u = p.url { usePicture(u, use) }
    }
    func usePicture(_ u: URL, _ use: (Data) throws -> Void) { do { try use(try Data(contentsOf: u)) } catch { problem = error.localizedDescription } }

    func send(_ plan: Plan) {
        guard let l = library, let t = transport else { return }
        let f = DateFormatter(); f.dateFormat = "yyyy-MM-dd HH.mm.ss"
        let backups = Model.support.appendingPathComponent("Backups/" + f.string(from: Date()))
        reviewing = false; sending = true; busy = "Sending…"; part = 0
        Task.detached {
            do {
                try l.send(plan, to: t, backups: backups) { s, p in Task { @MainActor in if Model.shared.sending { Model.shared.busy = s; Model.shared.part = p } } }
                await MainActor.run { self.busy = "Reading the new list…"; self.part = nil }
                guard let n = try? Library.load(l.console, from: t, reusing: l, sent: plan) else {
                    await MainActor.run { self.library = nil; self.message = "Everything was sent, but RELIC couldn't read the list again. Connect once more to go on."; self.sending = false; self.busy = nil; self.part = nil }
                    return
                }
                await MainActor.run { self.library = n; if !n.games.contains(where: { $0.code == self.selected }) { self.selected = n.games.first?.code }
                    self.message = "Everything arrived. Open the \(l.console.name) app on your Switch to see it.\n\nThe old lists are saved in RELIC's Backups folder." }
            } catch { await MainActor.run { self.problem = error.localizedDescription } }
            await MainActor.run { self.sending = false; self.busy = nil; self.part = nil }
        }
    }
}

struct Root: View {
    @EnvironmentObject var m: Model
    var body: some View {
        ZStack {
            if m.library == nil { Connect() } else { Shelves() }
            if let b = m.busy {
                Rectangle().fill(.black.opacity(0.25)).ignoresSafeArea()
                VStack(spacing: 14) { if let p = m.part { ProgressView(value: p).frame(width: 260) } else { ProgressView() }; Text(b).lineLimit(1) }
                    .padding(28).background(.regularMaterial, in: RoundedRectangle(cornerRadius: 14))
            }
        }
        .alert("Something went wrong", isPresented: .init(get: { m.problem != nil }, set: { if !$0 { m.problem = nil } })) {} message: { Text(m.problem ?? "") }
        .alert("Done", isPresented: .init(get: { m.message != nil }, set: { if !$0 { m.message = nil } })) {
            Button("OK") {}; Button("Show Backups") { NSWorkspace.shared.open(Model.support.appendingPathComponent("Backups")) } } message: { Text(m.message ?? "") }
    }
}

struct Connect: View {
    @EnvironmentObject var m: Model
    @AppStorage("address") var address = ""
    private func go() { let a = address.trimmingCharacters(in: .whitespaces).replacingOccurrences(of: "ftp://", with: "").trimmingCharacters(in: ["/"]); if !a.isEmpty { m.connect(FTP(host: a.contains(":") ? a : a + ":5000"), name: a) } }
    var body: some View {
        VStack(spacing: 18) {
            Canvas { c, _ in c.withCGContext { Logo.draw(in: $0) } }.frame(width: Logo.size.width, height: Logo.size.height).accessibilityHidden(true)
            VStack(spacing: 3) { Text("RELIC").font(.largeTitle.bold()); Text("Retro Library Customizer").foregroundStyle(.secondary) }
            Text("Add your own games to the classic console apps on your Switch.").foregroundStyle(.secondary)
            HStack { TextField("Address of the Switch, like 192.168.1.20:5000", text: $address).textFieldStyle(.roundedBorder).frame(width: 320).onSubmit(go)
                Button("Connect", action: go).keyboardShortcut(.defaultAction).disabled(address.isEmpty) }
            Text("Open the FTP app on your Switch first. It shows this address.").font(.callout).foregroundStyle(.secondary)
            Button("Use an SD Card Instead…") { m.pickCard() }.buttonStyle(.link)
        }.padding(40).frame(maxWidth: .infinity, maxHeight: .infinity)
    }
}

struct Shelves: View {
    @EnvironmentObject var m: Model
    @State private var over = false
    var body: some View {
        let l = m.library!
        HStack(spacing: 0) {
            ScrollView {
                LazyVGrid(columns: [GridItem(.adaptive(minimum: 140), spacing: 20)], spacing: 22) { ForEach(l.games) { Tile(game: $0) } }.padding(22)
                VStack(spacing: 6) {
                    Text("Drop \(l.console.extensions.map { "." + $0 }.joined(separator: " or ")) files here to add them. The app's own \(l.builtIn) entries aren't shown and stay as they are.")
                    if !l.unlisted.isEmpty { Text("On the card but not in the list: \(l.unlisted.joined(separator: ", ")). RELIC leaves this alone.") }
                }.font(.callout).foregroundStyle(.secondary).multilineTextAlignment(.center).padding([.horizontal, .bottom], 22)
            }
            .scrollIndicators(.never)
            .frame(maxWidth: .infinity)
            .overlay { if over { RoundedRectangle(cornerRadius: 12).stroke(.tint, lineWidth: 3).padding(6) } }
            .dropDestination(for: URL.self) { u, _ in m.add(u); return true } isTargeted: { over = $0 }
            Divider()
            Group { if let i = l.games.firstIndex(where: { $0.code == m.selected }) { Editor(code: l.games[i].code).id(l.games[i].code) } else { Text("Select a game").foregroundStyle(.secondary) } }
                .frame(width: 370).frame(maxHeight: .infinity)
        }
        .navigationTitle(l.console.name).navigationSubtitle(m.place)
        .toolbar {
            ToolbarItem(placement: .principal) { Picker("Console", selection: Binding(get: { m.console.id }, set: { id in m.open(Console.all.first { $0.id == id }!) })) { ForEach(Console.all) { Text($0.name).tag($0.id) } }.pickerStyle(.menu).frame(width: 190) }
            ToolbarItemGroup {
            Button { m.pickGames() } label: { Label("Add Games", systemImage: "plus") }.help("Add games")
            Menu { Button("Discard All Changes") { m.library!.games = l.original; m.selected = l.original.first?.code }.disabled(m.changes == 0)
                Button("Disconnect") { m.libraries = [:] }.disabled(m.allChanges > 0) } label: { Label("More", systemImage: "ellipsis.circle") }
            if m.changes > 0 { Button("Review \(m.changes) Change\(m.changes == 1 ? "" : "s")…") { m.reviewing = true }.buttonStyle(.borderedProminent) }
            }
        }
        .sheet(isPresented: $m.reviewing) { Review() }
    }
}

struct Tile: View {
    @EnvironmentObject var m: Model
    let game: Game
    var body: some View {
        let old = m.library?.original.first { $0.code == game.code }
        VStack(spacing: 7) {
            Image(nsImage: game.cover.flatMap(NSImage.init(data:)) ?? NSImage()).resizable().aspectRatio(1, contentMode: .fit).background(.quaternary).clipShape(RoundedRectangle(cornerRadius: 6))
                .overlay { RoundedRectangle(cornerRadius: 8).stroke(m.selected == game.code ? AnyShapeStyle(.tint) : AnyShapeStyle(.clear), lineWidth: 3).padding(-3) }
                .overlay(alignment: .topTrailing) { if old != game { Text(old == nil ? "New" : "Changed").font(.caption.bold()).padding(.horizontal, 7).padding(.vertical, 3).background(.tint, in: Capsule()).foregroundStyle(.white).padding(7) } }
            Text(game.title).font(.callout).lineLimit(2).multilineTextAlignment(.center).frame(height: 34, alignment: .top).help(game.title)
        }.contentShape(Rectangle()).onTapGesture { m.selected = game.code }
    }
}

struct Editor: View {
    @EnvironmentObject var m: Model
    let code: String
    private var game: Binding<Game> { Binding(get: { m.library?.games.first { $0.code == code } ?? Game(code: code) }, set: { g in if let i = m.library?.games.firstIndex(where: { $0.code == code }) { m.library!.games[i] = g } }) }
    private static let days: DateFormatter = { let f = DateFormatter(); f.locale = Locale(identifier: "en_US_POSIX"); f.dateFormat = "yyyy-MM-dd"; return f }()
    private var date: Binding<Date> { Binding(get: { Self.days.date(from: game.wrappedValue.released) ?? Date() }, set: { game.wrappedValue.released = Self.days.string(from: $0) }) }
    private func picture(_ d: Data?, _ w: CGFloat, _ h: CGFloat, _ label: String, _ use: @escaping (Data) throws -> Void) -> some View {
        VStack(spacing: 5) {
            Button { m.picture("Choose a picture", use) } label: { Image(nsImage: d.flatMap(NSImage.init(data:)) ?? NSImage()).resizable().frame(width: w, height: h).background(.quaternary).clipShape(RoundedRectangle(cornerRadius: 6)) }
                .buttonStyle(.plain).dropDestination(for: URL.self) { u, _ in if let f = u.first { m.usePicture(f, use) }; return true }
            Text(label).font(.caption).foregroundStyle(.secondary)
        }.help("Click to choose another picture, or drop one here")
        .onHover { $0 ? NSCursor.pointingHand.push() : NSCursor.pop()
        }
    }
    var body: some View {
        let g = game, old = m.library?.original.first { $0.code == code }, pages = Words.pages(g.wrappedValue.about)
            VStack(alignment: .leading, spacing: 12) {
                HStack(alignment: .bottom, spacing: 14) {
                    picture(g.wrappedValue.cover, 118, 118, "Cover") { g.wrappedValue.cover = try Pictures.cover(from: $0) }
                    picture(g.wrappedValue.details, 157, 118, "Details picture") { g.wrappedValue.details = try Pictures.details(picture: $0) }
                }
                Grid(alignment: .leadingFirstTextBaseline, horizontalSpacing: 10, verticalSpacing: 9) {
                    GridRow { Text("Title"); TextField("Title", text: g.title) }
                    GridRow { Text("Publisher"); TextField("Publisher", text: g.publisher) }
                    GridRow { Text("Copyright"); TextField("Copyright", text: g.copyright) }
                    GridRow { Text("Released"); DatePicker("", selection: date, displayedComponents: .date).labelsHidden() }
                    GridRow { Text("Players"); Picker("", selection: g.players) { ForEach(1...4, id: \.self) { Text("\($0)") } }.labelsHidden().frame(width: 70) }
                }.textFieldStyle(.roundedBorder)
                HStack { Text("Description"); Spacer()
                    if m.looking.contains(code) { ProgressView().controlSize(.small); Text("Searching…").font(.caption).foregroundStyle(.secondary) }
                    else { Button("Find Cover and Description") { m.lookUp(g.wrappedValue) }.controlSize(.small).help("Looks up the title online, also for the release date. A cover or description you already have stays.") }
                }
                if let s = m.lookedUp[code] { Text(.init(s)).font(.caption).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true) }
                TextEditor(text: g.about).font(.body).frame(minHeight: 50, maxHeight: .infinity).scrollIndicators(.never).scrollContentBackground(.hidden).padding(6).background(.background, in: RoundedRectangle(cornerRadius: 6)).overlay(RoundedRectangle(cornerRadius: 6).stroke(.separator))
                Text("RELIC breaks the lines for you. This is \(pages) page\(pages == 1 ? "" : "s") on the Switch.").font(.caption).foregroundStyle(.secondary)
                HStack {
                    if let old, old != g.wrappedValue { Button("Undo Changes") { g.wrappedValue = old } }
                    Spacer()
                    Button("Remove from List", role: .destructive) { m.library!.games.removeAll { $0.code == code }; m.selected = m.library!.games.first?.code }
                }
            }.padding(18)
    }
}

struct Review: View {
    @EnvironmentObject var m: Model
    @State private var deleteFiles = false
    private func size(_ n: Int) -> String { ByteCountFormatter.string(fromByteCount: Int64(n), countStyle: .file) }
    var body: some View {
        let l = m.library!, p = l.plan(deleteFiles: deleteFiles), removed = l.original.contains { o in !l.games.contains { $0.code == o.code } }
        VStack(alignment: .leading, spacing: 14) {
            Text("Send these changes?").font(.title2.bold())
            VStack(alignment: .leading, spacing: 4) { ForEach(p.notes, id: \.self) { Label($0, systemImage: "gamecontroller") } }
            if removed { Toggle("Also delete the files of removed games from the card", isOn: $deleteFiles) }
            Text("What happens on the Switch").font(.headline)
            ScrollView {
                Grid(alignment: .leading, horizontalSpacing: 14, verticalSpacing: 5) {
                    ForEach(p.uploads) { u in GridRow { Text(u.replaces ? "Replace" : "Add").foregroundStyle(u.replaces ? .orange : .green); Text((u.path as NSString).lastPathComponent); Text(size(u.size)).foregroundStyle(.secondary) } }
                    ForEach(p.deletes, id: \.self) { d in GridRow { Text("Delete").foregroundStyle(.red); Text((d as NSString).lastPathComponent); Text("") } }
                }.frame(maxWidth: .infinity, alignment: .leading).padding(10)
            }.frame(height: 170).background(.quaternary.opacity(0.4), in: RoundedRectangle(cornerRadius: 8))
            Text("Close the \(l.console.name) app on your Switch first. RELIC backs up every file it replaces. Files are sent one at a time.").font(.callout).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
            HStack { Spacer(); Button("Cancel") { m.reviewing = false }.keyboardShortcut(.cancelAction); Button("Send to Switch") { m.send(p) }.keyboardShortcut(.defaultAction) }
        }.padding(24).frame(width: 520)
    }
}
