import Foundation

struct Entry { var name: String; var size: Int; var isFolder: Bool }

// Where the SD card is: over FTP, or connected to the Mac.
protocol Transport {
    func list(_ path: String) throws -> [Entry]
    func get(_ path: String) throws -> Data
    func put(_ file: URL, to path: String) throws
    func delete(_ path: String) throws
}
extension Transport {
    func put(_ data: Data, to path: String) throws {
        let f = FileManager.default.temporaryDirectory.appendingPathComponent("relic-" + UUID().uuidString)
        try data.write(to: f); defer { try? FileManager.default.removeItem(at: f) }
        try put(f, to: path)
    }
}

struct Card: Transport {
    let root: URL
    private func at(_ p: String) -> URL { root.appendingPathComponent(p) }
    func list(_ path: String) throws -> [Entry] {
        try FileManager.default.contentsOfDirectory(at: at(path), includingPropertiesForKeys: [.isDirectoryKey, .fileSizeKey]).filter { !$0.lastPathComponent.hasPrefix(".") }.map {
            let v = try $0.resourceValues(forKeys: [.isDirectoryKey, .fileSizeKey]); return Entry(name: $0.lastPathComponent, size: v.fileSize ?? 0, isFolder: v.isDirectory ?? false) }
    }
    func get(_ path: String) throws -> Data { try Data(contentsOf: at(path)) }
    func put(_ file: URL, to path: String) throws {
        let to = at(path); try FileManager.default.createDirectory(at: to.deletingLastPathComponent(), withIntermediateDirectories: true)
        try Data(contentsOf: file, options: .mappedIfSafe).write(to: to) // plain bytes, no Mac extras
    }
    func delete(_ path: String) throws { try FileManager.default.removeItem(at: at(path)) }
}

struct FTP: Transport {
    let host: String // address:port
    private func url(_ p: String, folder: Bool = false) -> String {
        var ok = CharacterSet.alphanumerics; ok.insert(charactersIn: "-_./")
        return "ftp://\(host)/" + p.addingPercentEncoding(withAllowedCharacters: ok)! + (folder ? "/" : "")
    }
    // The FTP app on the Switch crashes when it gets too much at once: one transfer at a time, with a short rest after each.
    private static let turn = NSLock()
    private func curl(_ args: [String]) throws -> Data {
        FTP.turn.lock(); defer { Thread.sleep(forTimeInterval: 0.25); FTP.turn.unlock() }
        let p = Process(), out = Pipe(), err = Pipe()
        p.executableURL = URL(fileURLWithPath: "/usr/bin/curl")
        // -q: ignore the user's own curl settings. Gives up when a transfer stands still for 20 seconds.
        p.arguments = ["-q", "-sS", "--connect-timeout", "8", "--speed-limit", "1", "--speed-time", "20"] + args
        p.standardOutput = out; p.standardError = err; try p.run()
        let d = out.fileHandleForReading.readDataToEndOfFile(), e = err.fileHandleForReading.readDataToEndOfFile(); p.waitUntilExit()
        guard p.terminationStatus == 0 else {
            if [6, 7, 28].contains(p.terminationStatus) { throw Problem("Can't reach the Switch at \(host). Is the FTP app open on it, and is the address right?") }
            throw Problem(String(decoding: e, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines))
        }
        return d
    }
    func list(_ path: String) throws -> [Entry] {
        String(decoding: try curl([url(path, folder: true)]), as: UTF8.self).split(whereSeparator: \.isNewline).compactMap {
            let f = $0.split(separator: " ", maxSplits: 8, omittingEmptySubsequences: true)
            guard f.count == 9, !f[8].hasPrefix(".") else { return nil }
            return Entry(name: String(f[8]), size: Int(f[4]) ?? 0, isFolder: f[0].hasPrefix("d"))
        }
    }
    func get(_ path: String) throws -> Data { try curl([url(path)]) }
    func put(_ file: URL, to path: String) throws { _ = try curl(["--ftp-create-dirs", "-T", file.path, url(path)]) }
    func delete(_ path: String) throws { _ = try curl(["-Q", "DELE /" + path, "ftp://\(host)/", "-o", "/dev/null"]) }
}
