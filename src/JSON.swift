import Foundation

// JSON that keeps the order of keys and the exact spelling of numbers, so files we save differ only where a game changed.
indirect enum JSON: Equatable {
    case object([(String, JSON)]), array([JSON]), string(String), raw(String) // raw: numbers, true, false, null

    static func == (a: JSON, b: JSON) -> Bool { a.text == b.text }

    subscript(key: String) -> JSON? {
        get { if case .object(let o) = self { return o.first { $0.0 == key }?.1 }; return nil }
        set {
            guard case .object(var o) = self else { return }
            if let i = o.firstIndex(where: { $0.0 == key }) {
                if let v = newValue { o[i].1 = v } else { o.remove(at: i) }
            } else if let v = newValue { o.append((key, v)) }
            self = .object(o)
        }
    }
    var string: String? { if case .string(let s) = self { return s }; return nil }
    var int: Int? { if case .raw(let s) = self { return Int(s) }; return nil }
    var keys: [String] { if case .object(let o) = self { return o.map { $0.0 } }; return [] }

    var text: String { var s = ""; write(&s); return s }
    private func write(_ s: inout String) {
        switch self {
        case .raw(let r): s += r
        case .string(let v): JSON.quote(v, &s)
        case .array(let a):
            s += "["; for (i, v) in a.enumerated() { if i > 0 { s += "," }; v.write(&s) }; s += "]"
        case .object(let o):
            s += "{"; for (i, v) in o.enumerated() { if i > 0 { s += "," }; JSON.quote(v.0, &s); s += ":"; v.1.write(&s) }; s += "}"
        }
    }
    private static func quote(_ v: String, _ s: inout String) {
        s += "\""
        for u in v.unicodeScalars {
            switch u {
            case "\"": s += "\\\""
            case "\\": s += "\\\\"
            case "\n": s += "\\n"
            case "\r": s += "\\r"
            case "\t": s += "\\t"
            default: if u.value < 32 { s += String(format: "\\u%04x", u.value) } else { s.unicodeScalars.append(u) }
            }
        }
        s += "\""
    }

    static func parse(_ d: Data) throws -> JSON {
        var p = Parser(b: [UInt8](d))
        if p.b.starts(with: [0xEF, 0xBB, 0xBF]) { p.i = 3 }
        let v = try p.value(); p.space()
        guard p.i == p.b.count else { throw Problem("The game list has unexpected text at the end.") }
        return v
    }
    private struct Parser {
        var b: [UInt8]; var i = 0
        func fail() -> Problem { Problem("The game list is damaged (position \(i)).") }
        mutating func space() { while i < b.count, [32, 9, 10, 13].contains(b[i]) { i += 1 } }
        mutating func take(_ c: Character) throws { space(); guard i < b.count, b[i] == c.asciiValue! else { throw fail() }; i += 1 }
        func peek() -> UInt8 { i < b.count ? b[i] : 0 }
        mutating func value() throws -> JSON {
            space()
            switch peek() {
            case UInt8(ascii: "{"):
                i += 1; var o: [(String, JSON)] = []; space()
                if peek() == UInt8(ascii: "}") { i += 1; return .object(o) }
                while true {
                    space(); let k = try str(); try take(":"); o.append((k, try value())); space()
                    if peek() == UInt8(ascii: ",") { i += 1; continue }
                    try take("}"); return .object(o)
                }
            case UInt8(ascii: "["):
                i += 1; var a: [JSON] = []; space()
                if peek() == UInt8(ascii: "]") { i += 1; return .array(a) }
                while true {
                    a.append(try value()); space()
                    if peek() == UInt8(ascii: ",") { i += 1; continue }
                    try take("]"); return .array(a)
                }
            case UInt8(ascii: "\""): return .string(try str())
            default:
                let s = i
                while i < b.count, !([32, 9, 10, 13] + Array(",]}".utf8)).contains(b[i]) { i += 1 }
                let r = String(decoding: b[s..<i], as: UTF8.self)
                guard ["true", "false", "null"].contains(r) || Double(r) != nil else { throw fail() }
                return .raw(r)
            }
        }
        mutating func str() throws -> String {
            guard peek() == UInt8(ascii: "\"") else { throw fail() }
            let s = i; i += 1; var escaped = false
            while i < b.count, b[i] != UInt8(ascii: "\"") { if b[i] == UInt8(ascii: "\\") { escaped = true; i += 1 }; i += 1 }
            guard i < b.count else { throw fail() }
            i += 1
            if !escaped { return String(decoding: b[(s + 1)..<(i - 1)], as: UTF8.self) }
            guard let v = try? JSONSerialization.jsonObject(with: Data(b[s..<i]), options: .fragmentsAllowed) as? String else { throw fail() }
            return v
        }
    }
}

struct Problem: LocalizedError { let errorDescription: String?; init(_ s: String) { errorDescription = s } }
