// Login: where BubbleBar gets its endpoint and token.
//
// 1. The saved logins (login.json): every instance BubbleBar follows at once.
//    `bw`'s logins (~/.bubble/login.json, same shape) are followed too, at
//    launch: logging in once with `bw login` is enough for both.
// 2. Detection: the MCP configuration of the agents on this Mac, read in a fixed
//    order (`LoginDetector.sources`). Files are only READ: a token that a config
//    obtains by running a command (Claude Code's `headersHelper`, pi's `!cmd`)
//    is not found, by design — the app never executes other tools' snippets.
// 3. The person pastes the instance URL and a token.
//
// A server is Bubble Work when its Authorization header carries a `bw_` token,
// whatever the client named it (`bubble-work`, `bubble_work`, `dev-bubble`…).
// ChatGPT's desktop app keeps its connectors in the account, not on disk, so
// there is nothing of it to read.

import AppKit
import Foundation

struct BubbleConfig {
    let endpoint: URL   // …/mcp
    let token: String   // the bw_… value, without the "Bearer " prefix
    let source: String  // where it came from, shown in the menu
    /// Who it acts as, when the login says so (bw's does).
    var who: String = ""

    /// scheme://host[:port], for building web deep-links.
    var base: URL {
        var c = URLComponents()
        c.scheme = endpoint.scheme; c.host = endpoint.host; c.port = endpoint.port
        return c.url ?? endpoint
    }
    var host: String {
        (endpoint.host ?? endpoint.absoluteString) + (endpoint.port.map { ":\($0)" } ?? "")
    }

    /// The bw_ token out of an Authorization value, or nil if it is not one.
    static func token(fromAuthorization value: String) -> String? {
        var v = value.trimmingCharacters(in: .whitespacesAndNewlines)
        if v.lowercased().hasPrefix("bearer ") { v = String(v.dropFirst(7)).trimmingCharacters(in: .whitespaces) }
        return v.hasPrefix("bw_") ? v : nil
    }

    /// What a person types: `bubble.example.com`, `https://…`, or the full `…/mcp`.
    static func endpoint(fromTyped typed: String) -> URL? {
        var s = typed.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !s.isEmpty else { return nil }
        if !s.contains("://") { s = "https://" + s }
        guard var c = URLComponents(string: s), let scheme = c.scheme?.lowercased(),
              scheme == "https" || scheme == "http", c.host?.isEmpty == false else { return nil }
        if c.path.isEmpty || c.path == "/" { c.path = "/mcp" }
        return c.url
    }
}

// MARK: - Saved login

enum LoginStore {
    /// Shared by the release and the dev build. A plain file with mode 0600, as
    /// every agent config it is detected from: the ad-hoc signature changes on
    /// every build, so the Keychain would ask for permission after each one.
    static var file: URL {
        LoginDetector.home.appendingPathComponent("Library/Application Support/BubbleBar/login.json")
    }

    /// Every saved login, in the order they were added. Also reads the
    /// single-login file of earlier builds.
    static func loadAll() -> [BubbleConfig] {
        guard let data = try? Data(contentsOf: file),
              let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { return [] }
        let list = obj["logins"] as? [[String: Any]] ?? [obj]
        return list.compactMap { o in
            guard let s = o["endpoint"] as? String, let endpoint = URL(string: s),
                  let token = o["token"] as? String, token.hasPrefix("bw_") else { return nil }
            return BubbleConfig(endpoint: endpoint, token: token, source: o["source"] as? String ?? L("saved"))
        }
    }

    static func saveAll(_ logins: [BubbleConfig]) {
        let fm = FileManager.default
        let dir = file.deletingLastPathComponent()
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let obj: [String: Any] = ["logins": logins.map {
            ["endpoint": $0.endpoint.absoluteString, "token": $0.token, "source": $0.source]
        }]
        guard let data = try? JSONSerialization.data(withJSONObject: obj, options: [.prettyPrinted, .sortedKeys]) else { return }
        // Created 0600 before the tokens are written, never chmod'ed after.
        if !fm.fileExists(atPath: file.path) {
            fm.createFile(atPath: file.path, contents: nil, attributes: [.posixPermissions: 0o600])
        }
        try? fm.setAttributes([.posixPermissions: 0o600], ofItemAtPath: file.path)
        try? data.write(to: file)
    }
}

// MARK: - Detection

enum LoginDetector {
    /// $HOME when set (launchd sets it for apps; tests point it elsewhere).
    static let home = ProcessInfo.processInfo.environment["HOME"].map { URL(fileURLWithPath: $0) }
        ?? FileManager.default.homeDirectoryForCurrentUser

    private enum Format { case jsonServers(keys: [String]), claudeCode, codexToml, bwLogins }
    private struct Source { let name: String; let path: String; let format: Format }

    /// In priority order: the first candidate that answers wins.
    private static let sources: [Source] = [
        Source(name: "bw", path: bwLoginsPath, format: .bwLogins),
        Source(name: "Claude Code", path: ".claude.json", format: .claudeCode),
        Source(name: "Codex", path: ".codex/config.toml", format: .codexToml),
        Source(name: "Claude Desktop", path: "Library/Application Support/Claude/claude_desktop_config.json",
               format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "Antigravity", path: ".gemini/config/mcp_config.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "Antigravity", path: ".gemini/antigravity/mcp_config.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "Gemini CLI", path: ".gemini/settings.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "Cursor", path: ".cursor/mcp.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "VS Code", path: "Library/Application Support/Code/User/mcp.json", format: .jsonServers(keys: ["servers"])),
        Source(name: "Windsurf", path: ".codeium/windsurf/mcp_config.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "opencode", path: ".config/opencode/opencode.json", format: .jsonServers(keys: ["mcp"])),
        Source(name: "pi", path: ".pi/agent/mcp.json", format: .jsonServers(keys: ["mcpServers"])),
        Source(name: "Zed", path: ".config/zed/settings.json", format: .jsonServers(keys: ["context_servers"])),
    ]

    /// Every Bubble Work server configured on this Mac, in priority order, one
    /// per endpoint+token.
    static func detect() -> [BubbleConfig] {
        var out: [BubbleConfig] = []
        var seen = Set<String>()
        for src in sources {
            let url = home.appendingPathComponent(src.path)
            guard let data = try? Data(contentsOf: url), let text = String(data: data, encoding: .utf8) else { continue }
            let label = "\(src.name) · ~/\(src.path)"
            var found: [(URL, String)] = []
            switch src.format {
            case .codexToml:
                found = codexServers(text)
            case .claudeCode:
                guard let root = parseJSON(text) else { continue }
                found = servers(in: root, keys: ["mcpServers"])
                for (_, p) in sortedPairs(root["projects"] as? [String: Any] ?? [:]) {
                    if let p = p as? [String: Any] { found += servers(in: p, keys: ["mcpServers"]) }
                }
            case .jsonServers(let keys):
                guard let root = parseJSON(text) else { continue }
                found = servers(in: root, keys: keys)
            case .bwLogins:
                found = bwPairs(text)
            }
            for (endpoint, token) in found where seen.insert(endpoint.absoluteString + token).inserted {
                out.append(BubbleConfig(endpoint: endpoint, token: token, source: label))
            }
        }
        return out
    }

    // MARK: bw

    /// Where `bw login` keeps its logins, relative to $HOME.
    static let bwLoginsPath = ".bubble/login.json"

    /// bw's logins: `{"logins": [{"endpoint": "…/mcp", "token": "bw_…"}]}`.
    private static func bwPairs(_ text: String) -> [(URL, String)] {
        guard let root = parseJSON(text), let list = root["logins"] as? [[String: Any]] else { return [] }
        return list.compactMap { o in
            guard let s = o["endpoint"] as? String, let url = URL(string: s),
                  let tok = o["token"] as? String, tok.hasPrefix("bw_") else { return nil }
            return (url, tok)
        }
    }

    /// bw's logins as configs, for following them at launch.
    static func bwLogins() -> [BubbleConfig] {
        let url = home.appendingPathComponent(bwLoginsPath)
        guard let data = try? Data(contentsOf: url), let text = String(data: data, encoding: .utf8) else { return [] }
        guard let root = parseJSON(text), let list = root["logins"] as? [[String: Any]] else { return [] }
        let who = Dictionary(list.compactMap { o -> (String, String)? in
            guard let e = o["endpoint"] as? String, let w = o["who"] as? String else { return nil }
            return (e, w)
        }, uniquingKeysWith: { a, _ in a })
        return bwPairs(text).map {
            var c = BubbleConfig(endpoint: $0.0, token: $0.1, source: "bw · ~/\(bwLoginsPath)")
            c.who = who[$0.0.absoluteString] ?? ""
            return c
        }
    }

    // MARK: JSON configs

    private static func servers(in root: [String: Any], keys: [String]) -> [(URL, String)] {
        keys.flatMap { key in
            sortedPairs(root[key] as? [String: Any] ?? [:]).compactMap { _, v in
                (v as? [String: Any]).flatMap(server)
            }
        }
    }

    /// One server entry, in any of the shapes the clients use:
    /// `url` / `serverUrl` / `httpUrl` with `headers`, or Claude Desktop's
    /// `npx mcp-remote <url> --header "Authorization: Bearer …"` (with `${VAR}`
    /// from its `env`).
    private static func server(_ s: [String: Any]) -> (URL, String)? {
        let env = s["env"] as? [String: String] ?? [:]
        var urlString = (s["url"] ?? s["serverUrl"] ?? s["httpUrl"]) as? String
        var headers = (s["headers"] ?? s["http_headers"]) as? [String: Any] ?? [:]
        if urlString == nil, let args = s["args"] as? [String] {
            urlString = args.first { $0.hasPrefix("https://") || $0.hasPrefix("http://") }
            for (i, a) in args.enumerated() where a == "--header" && i + 1 < args.count {
                let parts = args[i + 1].split(separator: ":", maxSplits: 1)
                if parts.count == 2 { headers[String(parts[0])] = expand(String(parts[1]), env) }
            }
        }
        guard let u = urlString, let endpoint = URL(string: u), endpoint.host != nil else { return nil }
        for (k, v) in headers where k.lowercased() == "authorization" {
            if let v = v as? String, let t = BubbleConfig.token(fromAuthorization: v) { return (endpoint, t) }
        }
        return nil
    }

    private static func expand(_ s: String, _ env: [String: String]) -> String {
        var out = s
        for (k, v) in env { out = out.replacingOccurrences(of: "${\(k)}", with: v) }
        return out
    }

    private static func sortedPairs(_ d: [String: Any]) -> [(String, Any)] {
        d.keys.sorted().map { ($0, d[$0]!) }
    }

    /// JSON, or JSONC (VS Code, Zed): comments and trailing commas removed first.
    private static func parseJSON(_ text: String) -> [String: Any]? {
        if let o = try? JSONSerialization.jsonObject(with: Data(text.utf8)) as? [String: Any] { return o }
        return try? JSONSerialization.jsonObject(with: Data(stripJSONC(text).utf8)) as? [String: Any]
    }

    static func stripJSONC(_ text: String) -> String {
        let chars = Array(text)
        var out: [Character] = []
        var i = 0, inString = false
        while i < chars.count {
            let c = chars[i], next: Character? = i + 1 < chars.count ? chars[i + 1] : nil
            if inString {
                out.append(c)
                if c == "\\", let n = next { out.append(n); i += 2; continue }
                if c == "\"" { inString = false }
                i += 1
            } else if c == "\"" {
                inString = true; out.append(c); i += 1
            } else if c == "/" && next == "/" {
                while i < chars.count && chars[i] != "\n" { i += 1 }
            } else if c == "/" && next == "*" {
                i += 2
                while i + 1 < chars.count && !(chars[i] == "*" && chars[i + 1] == "/") { i += 1 }
                i += 2
            } else if c == "," {
                // A trailing comma: the next non-space is } or ].
                var j = i + 1
                while j < chars.count && chars[j].isWhitespace { j += 1 }
                if j < chars.count && (chars[j] == "}" || chars[j] == "]") { i += 1; continue }
                out.append(c); i += 1
            } else {
                out.append(c); i += 1
            }
        }
        return String(out)
    }

    // MARK: Codex (config.toml)

    /// `[mcp_servers.<name>]` tables: `url`, and the token from `http_headers`
    /// (inline or as a `[mcp_servers.<name>.http_headers]` table),
    /// `bearer_token`, or `bearer_token_env_var`. Only the TOML these use is
    /// understood; anything else is skipped.
    private static func codexServers(_ text: String) -> [(URL, String)] {
        var tables: [String: [String: Any]] = [:]
        var order: [String] = []
        var current: (name: String, sub: String?)?
        for raw in text.split(separator: "\n", omittingEmptySubsequences: false) {
            let line = raw.trimmingCharacters(in: .whitespaces)
            if line.isEmpty || line.hasPrefix("#") { continue }
            if line.hasPrefix("[") {
                current = nil
                guard !line.hasPrefix("[["), let close = line.lastIndex(of: "]") else { continue }
                let parts = TOML.dottedKey(String(line[line.index(after: line.startIndex)..<close]))
                if parts.first == "mcp_servers", parts.count >= 2 {
                    current = (parts[1], parts.count == 3 ? parts[2] : nil)
                    if tables[parts[1]] == nil { tables[parts[1]] = [:]; order.append(parts[1]) }
                }
                continue
            }
            guard let cur = current, let (key, value) = TOML.keyValue(line) else { continue }
            if let sub = cur.sub {
                var t = tables[cur.name]?[sub] as? [String: Any] ?? [:]
                t[key] = value
                tables[cur.name]?[sub] = t
            } else {
                tables[cur.name]?[key] = value
            }
        }
        var env: [String: String]?
        return order.compactMap { name in
            let t = tables[name] ?? [:]
            guard let u = t["url"] as? String, let endpoint = URL(string: u), endpoint.host != nil else { return nil }
            for (k, v) in t["http_headers"] as? [String: Any] ?? [:] where k.lowercased() == "authorization" {
                if let v = v as? String, let tok = BubbleConfig.token(fromAuthorization: v) { return (endpoint, tok) }
            }
            if let v = t["bearer_token"] as? String, let tok = BubbleConfig.token(fromAuthorization: v) { return (endpoint, tok) }
            if let name = t["bearer_token_env_var"] as? String {
                env = env ?? shellExports()
                if let v = env?[name], let tok = BubbleConfig.token(fromAuthorization: v) { return (endpoint, tok) }
            }
            return nil
        }
    }

    /// A Mac app does not inherit the shell's environment, and Bubble Work's
    /// connect screen tells Codex users to `export BUBBLE_WORK_TOKEN=…` in their
    /// rc file. So: our own environment, then `export NAME=value` lines READ (not
    /// sourced) from the usual rc files. Later files win, as a login shell would.
    private static func shellExports() -> [String: String] {
        var out: [String: String] = [:]
        for f in [".profile", ".bash_profile", ".bashrc", ".zshenv", ".zprofile", ".zshrc"] {
            guard let text = try? String(contentsOf: home.appendingPathComponent(f), encoding: .utf8) else { continue }
            for raw in text.split(separator: "\n") {
                var line = raw.trimmingCharacters(in: .whitespaces)
                guard line.hasPrefix("export ") else { continue }
                line = String(line.dropFirst(7)).trimmingCharacters(in: .whitespaces)
                guard let eq = line.firstIndex(of: "=") else { continue }
                let name = String(line[..<eq])
                let rest = line[line.index(after: eq)...]
                if let (v, _) = TOML.string(rest) { out[name] = v }
                else if let v = rest.split(whereSeparator: { $0 == " " || $0 == "#" }).first { out[name] = String(v) }
            }
        }
        for (k, v) in ProcessInfo.processInfo.environment { out[k] = v }
        return out
    }
}

/// The slice of TOML that MCP tables use: dotted keys, strings, inline tables.
enum TOML {
    static func dottedKey(_ s: String) -> [String] {
        var parts: [String] = [], rest = Substring(s)
        while true {
            rest = rest.drop { $0 == " " }
            if let (v, r) = string(rest) { parts.append(v); rest = r }
            else {
                let end = rest.firstIndex { $0 == "." || $0 == " " } ?? rest.endIndex
                parts.append(String(rest[..<end])); rest = rest[end...]
            }
            rest = rest.drop { $0 == " " }
            guard rest.first == "." else { return parts }
            rest = rest.dropFirst()
        }
    }

    static func keyValue(_ line: String) -> (String, Any)? {
        var rest = Substring(line)
        let key: String
        if let (k, r) = string(rest) { key = k; rest = r }
        else {
            guard let end = rest.firstIndex(where: { $0 == "=" || $0 == " " }) else { return nil }
            key = String(rest[..<end]); rest = rest[end...]
        }
        rest = rest.drop { $0 == " " }
        guard rest.first == "=" else { return nil }
        rest = rest.dropFirst().drop { $0 == " " }
        if let (v, _) = string(rest) { return (key, v) }
        if rest.first == "{" { return (key, inlineTable(rest.dropFirst())) }
        return nil
    }

    private static func inlineTable(_ s: Substring) -> [String: Any] {
        var out: [String: Any] = [:], rest = s
        while true {
            rest = rest.drop { $0 == " " || $0 == "," }
            if rest.isEmpty || rest.first == "}" { return out }
            let key: String
            if let (k, r) = string(rest) { key = k; rest = r }
            else {
                guard let end = rest.firstIndex(where: { $0 == "=" || $0 == " " }) else { return out }
                key = String(rest[..<end]); rest = rest[end...]
            }
            rest = rest.drop { $0 == " " }
            guard rest.first == "=" else { return out }
            rest = rest.dropFirst().drop { $0 == " " }
            guard let (v, r) = string(rest) else { return out }
            out[key] = v; rest = r
        }
    }

    /// A "basic" (escapes) or 'literal' string at the start of `s`, and what follows it.
    static func string(_ s: Substring) -> (String, Substring)? {
        guard let q = s.first, q == "\"" || q == "'" else { return nil }
        var out = "", i = s.index(after: s.startIndex)
        while i < s.endIndex {
            let c = s[i]
            if c == q { return (out, s[s.index(after: i)...]) }
            if q == "\"" && c == "\\" {
                i = s.index(after: i)
                guard i < s.endIndex else { return nil }
                switch s[i] {
                case "n": out.append("\n")
                case "t": out.append("\t")
                default: out.append(s[i])
                }
            } else {
                out.append(c)
            }
            i = s.index(after: i)
        }
        return nil
    }
}

// MARK: - Typing it in

enum LoginPrompt {
    /// Set on each alert: on recent macOS, NSAlert ignores applicationIconImage.
    private static var appIcon: NSImage? { NSImage(named: "AppIcon") }

    /// The URL + token dialog. Returns what was typed, or nil on Cancel.
    static func ask(note: String, url: String, token: String = "") -> (url: String, token: String)? {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.icon = appIcon
        alert.messageText = L("Sign in to Bubble Work")
        alert.informativeText = note + L("\n\nPaste your instance's address and one of your tokens (it starts with bw_; you create it in Settings → Agent).")
        alert.addButton(withTitle: L("Connect"))
        alert.addButton(withTitle: L("Cancel"))

        let urlField = NSTextField(frame: NSRect(x: 0, y: 30, width: 320, height: 24))
        urlField.placeholderString = L("https://bubble.example.com")
        urlField.stringValue = url
        let tokenField = NSSecureTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        tokenField.placeholderString = "bw_…"
        tokenField.stringValue = token
        urlField.nextKeyView = tokenField
        tokenField.nextKeyView = urlField
        let box = NSView(frame: NSRect(x: 0, y: 0, width: 320, height: 54))
        box.addSubview(urlField); box.addSubview(tokenField)
        alert.accessoryView = box
        alert.window.initialFirstResponder = url.isEmpty ? urlField : tokenField

        guard alert.runModal() == .alertFirstButtonReturn else { return nil }
        return (urlField.stringValue, tokenField.stringValue.trimmingCharacters(in: .whitespacesAndNewlines))
    }

    static func tell(_ title: String, _ text: String) {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.icon = appIcon
        alert.messageText = title
        alert.informativeText = text
        alert.runModal()
    }
}
