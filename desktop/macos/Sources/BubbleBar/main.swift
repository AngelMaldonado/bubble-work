// BubbleBar — a macOS menu-bar app for the Bubble Work MCP.
//
// Lives in the status bar (top-right, like Drive / Tailscale): one icon that
// changes with Bubble Work's activity, and a native dropdown that lists each
// workspace's open bubbles and their threads. Clicking an item opens it in the
// web app.
//
// Data comes straight from the Bubble Work MCP server over HTTP (JSON-RPC,
// stateless). Endpoint and bearer token come from the agents already set up on
// this Mac, or are typed in once (Login.swift).
//
// Build with ../../build.sh (compiles, signs ad-hoc, installs the app).

import AppKit
import Foundation
import ServiceManagement
import UserNotifications

// MARK: - Model

enum Lifecycle: String {
    case hot, dormant, rip, closed, unknown
    init(_ raw: String) { self = Lifecycle(rawValue: raw) ?? .unknown }

    var glyph: String {
        switch self {
        case .hot: return "🔥"
        case .rip: return "🪦"
        case .dormant: return "😴"
        case .closed: return "🏆"
        case .unknown: return "•"
        }
    }
    // Sort order inside a workspace: live work first, graves next, then asleep.
    var rank: Int {
        switch self {
        case .hot: return 0
        case .rip: return 1
        case .dormant: return 2
        default: return 3
        }
    }
}

struct Bubble {
    let id: String
    let name: String
    let lifecycle: Lifecycle
}

struct WorkThread {
    let id: String
    let name: String
    let seq: Int?
    let bubbleId: String?
    let lifecycle: Lifecycle
}

struct WorkspaceBoard {
    let id: String
    let name: String
    let slug: String
    let bubbles: [Bubble]
    let threads: [WorkThread]
}

struct Snapshot {
    var workspaces: [WorkspaceBoard] = []
    var fetchedAt: Date = Date()
    var error: String? = nil
}

// MARK: - MCP client

struct MCPError: LocalizedError {
    let message: String
    init(_ m: String) { message = m }
    var errorDescription: String? { message }
}

final class BubbleClient {
    let config: BubbleConfig
    init(_ config: BubbleConfig) { self.config = config }

    /// Call one MCP tool and hand back the already-double-parsed JSON payload.
    private func call(_ tool: String,
                      _ arguments: [String: Any],
                      timeout: TimeInterval = 20,
                      _ completion: @escaping (Result<Any, Error>) -> Void) {
        var req = URLRequest(url: config.endpoint)
        req.httpMethod = "POST"
        req.timeoutInterval = timeout
        req.setValue("Bearer \(config.token)", forHTTPHeaderField: "Authorization")
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.setValue("application/json, text/event-stream", forHTTPHeaderField: "Accept")
        let body: [String: Any] = [
            "jsonrpc": "2.0", "id": 1, "method": "tools/call",
            "params": ["name": tool, "arguments": arguments],
        ]
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)

        URLSession.shared.dataTask(with: req) { data, resp, err in
            if let err = err { completion(.failure(err)); return }
            if let http = resp as? HTTPURLResponse, http.statusCode == 401 || http.statusCode == 403 {
                completion(.failure(MCPError("token rechazado (\(http.statusCode))"))); return
            }
            guard let data = data, let text = String(data: data, encoding: .utf8) else {
                completion(.failure(MCPError("respuesta vacía"))); return
            }
            // The body is Server-Sent Events: the JSON-RPC message is on data: lines.
            let jsonStr = Self.ssePayload(text) ?? text
            guard let obj = try? JSONSerialization.jsonObject(with: Data(jsonStr.utf8)) as? [String: Any]
            else { completion(.failure(MCPError("JSON-RPC ilegible en \(tool)"))); return }
            if let rpcErr = obj["error"] as? [String: Any],
               let msg = rpcErr["message"] as? String {
                completion(.failure(MCPError(msg))); return
            }
            // result.content[0].text is itself a JSON string → parse again.
            guard let result = obj["result"] as? [String: Any],
                  let content = result["content"] as? [[String: Any]],
                  let inner = content.first?["text"] as? String,
                  let parsed = try? JSONSerialization.jsonObject(with: Data(inner.utf8))
            else { completion(.failure(MCPError("payload inesperado en \(tool)"))); return }
            completion(.success(parsed))
        }.resume()
    }

    /// Join every `data:` line of an SSE body into one string (nil if none).
    private static func ssePayload(_ text: String) -> String? {
        var out = ""
        for raw in text.split(separator: "\n", omittingEmptySubsequences: false) {
            guard raw.hasPrefix("data:") else { continue }
            var value = raw.dropFirst("data:".count)
            if value.first == " " { value = value.dropFirst() }
            out += value
        }
        return out.isEmpty ? nil : out
    }

    /// Does this endpoint answer with this token? nil if it does.
    func verify(_ completion: @escaping (Error?) -> Void) {
        call("project_list", [:], timeout: 8) { r in
            if case .failure(let e) = r { completion(e) } else { completion(nil) }
        }
    }

    /// Fetch every workspace's board and assemble a single snapshot.
    func fetchSnapshot(_ completion: @escaping (Snapshot) -> Void) {
        call("project_list", [:]) { [weak self] result in
            guard let self = self else { return }
            switch result {
            case .failure(let e):
                completion(Snapshot(workspaces: [], fetchedAt: Date(), error: e.localizedDescription))
            case .success(let any):
                guard let list = any as? [[String: Any]] else {
                    completion(Snapshot(workspaces: [], fetchedAt: Date(), error: "project_list inesperado"))
                    return
                }
                let metas: [(id: String, name: String, slug: String)] = list.compactMap {
                    guard let id = $0["id"] as? String,
                          let name = $0["name"] as? String,
                          let slug = $0["slug"] as? String else { return nil }
                    return (id, name, slug)
                }
                let group = DispatchGroup()
                var boards: [String: WorkspaceBoard] = [:]
                var firstError: String?
                let lock = NSLock()
                for meta in metas {
                    group.enter()
                    self.call("project_board", ["project": meta.slug]) { r in
                        defer { group.leave() }
                        lock.lock(); defer { lock.unlock() }
                        switch r {
                        case .success(let b):
                            if let dict = b as? [String: Any] {
                                boards[meta.id] = Self.parseBoard(dict, meta: meta)
                            }
                        case .failure(let e):
                            firstError = firstError ?? e.localizedDescription
                        }
                    }
                }
                group.notify(queue: .main) {
                    let ordered = metas.compactMap { boards[$0.id] }
                    let err = ordered.isEmpty ? (firstError ?? "sin datos") : nil
                    completion(Snapshot(workspaces: ordered, fetchedAt: Date(), error: err))
                }
            }
        }
    }

    private static func parseBoard(_ dict: [String: Any],
                                   meta: (id: String, name: String, slug: String)) -> WorkspaceBoard {
        func life(_ item: [String: Any]) -> Lifecycle {
            Lifecycle((item["heat"] as? [String: Any])?["lifecycle"] as? String ?? "")
        }
        let bubbles: [Bubble] = (dict["bubbles"] as? [[String: Any]] ?? []).compactMap {
            guard let id = $0["id"] as? String, let name = $0["name"] as? String else { return nil }
            return Bubble(id: id, name: name, lifecycle: life($0))
        }
        let threads: [WorkThread] = (dict["threads"] as? [[String: Any]] ?? []).compactMap {
            guard let id = $0["id"] as? String, let name = $0["name"] as? String else { return nil }
            return WorkThread(id: id, name: name, seq: $0["seq"] as? Int,
                              bubbleId: $0["bubble"] as? String, lifecycle: life($0))
        }
        return WorkspaceBoard(id: meta.id, name: meta.name, slug: meta.slug,
                              bubbles: bubbles, threads: threads)
    }
}

// MARK: - Icon state

enum IconState {
    case offline, attention, producing, calm, empty

    /// Highest-priority state wins the single status icon.
    static func from(_ s: Snapshot) -> IconState {
        if s.error != nil { return .offline }
        let open = s.workspaces.flatMap { $0.bubbles }.filter { $0.lifecycle != .closed }
        if open.isEmpty { return .empty }
        if open.contains(where: { $0.lifecycle == .rip }) { return .attention }
        if open.contains(where: { $0.lifecycle == .hot }) { return .producing }
        return .calm
    }

    // Three-stop gradient (sheen side → body → dark edge), echoing the
    // bubble.work brand orb. Traffic-light semantics so states read at a glance:
    // green = all good, orange = working, red = needs you.
    var gradient: [NSColor] {
        switch self {
        case .producing: return [hex(0xFFB36B), hex(0xFF7A1A), hex(0xD4530A)]
        case .attention: return [hex(0xFF8186), hex(0xF02A32), hex(0xB3121A)]
        case .calm:      return [hex(0x7DE9C9), hex(0x18B78F), hex(0x0C8E6E)]
        case .empty:     return [hex(0xD7DCE3), hex(0xAEB6C2), hex(0x878F9C)]
        case .offline:   return [hex(0xB8BEC8), hex(0x9AA3AF), hex(0x6B7280)]
        }
    }
    /// The image in Assets/ (copied to Contents/Resources) for this state.
    var assetName: String {
        switch self {
        case .producing: return "bubble-hot"
        case .attention: return "bubble-rip"
        case .calm:      return "bubble-calm"
        case .empty:     return "bubble-empty"
        case .offline:   return "bubble-offline"
        }
    }

    var badgeColor: NSColor {
        switch self {
        case .producing: return hex(0xFF7A1A)
        case .attention: return hex(0xF02A32)
        default:         return hex(0x9AA3AF)
        }
    }
}

func hex(_ v: Int) -> NSColor {
    NSColor(srgbRed: CGFloat((v >> 16) & 0xff) / 255.0,
            green: CGFloat((v >> 8) & 0xff) / 255.0,
            blue: CGFloat(v & 0xff) / 255.0, alpha: 1)
}

// MARK: - App

final class AppDelegate: NSObject, NSApplicationDelegate, NSMenuDelegate, UNUserNotificationCenterDelegate {
    private var statusItem: NSStatusItem!
    /// Every logged-in instance, all followed at once, in the order they were added.
    private var instances: [Instance] = []
    /// What to say while there are none ("Buscando sesión…", "Sin sesión…").
    private var status = "Sin sesión"
    private var timer: Timer?

    private let timeFmt: DateFormatter = {
        let f = DateFormatter(); f.dateFormat = "HH:mm"; return f
    }()

    private var colorIcon: Bool {
        get { UserDefaults.standard.bool(forKey: "colorIcon") }
        set { UserDefaults.standard.set(newValue, forKey: "colorIcon"); updateIcon() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        UserDefaults.standard.register(defaults: ["colorIcon": true])
        // The single-instance history of earlier builds: each instance keeps its own now.
        UserDefaults.standard.removeObject(forKey: "seenBubbles")
        UserDefaults.standard.removeObject(forKey: "seenThreads")

        let center = UNUserNotificationCenter.current()
        center.delegate = self
        center.requestAuthorization(options: [.alert, .sound]) { _, _ in }

        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        let menu = NSMenu()
        menu.delegate = self
        statusItem.menu = menu

        NSApp.mainMenu = Self.editMenu()
        if let icon = NSImage(named: "AppIcon") { NSApp.applicationIconImage = icon }

        // The saved logins; with none, look for them quietly. The dialogs only
        // ever open from the menu.
        let saved = LoginStore.loadAll()
        // bw's logins too: `bw login` once is enough for both.
        let known = Set(saved.map { $0.endpoint })
        let fromBw = LoginDetector.bwLogins().filter { !known.contains($0.endpoint) }
        if saved.isEmpty && fromBw.isEmpty {
            status = "Buscando sesión…"
            detectLogin(interactive: false)
        }
        saved.forEach { add($0, save: false) }
        fromBw.forEach { add($0) }
        timer = Timer.scheduledTimer(withTimeInterval: 60, repeats: true) { [weak self] _ in
            self?.refresh()
        }
        updateIcon()
    }

    /// An accessory app shows no menu bar, but ⌘V/⌘C/⌘A in the login dialog's
    /// fields still route through the main menu: without an Edit menu, the
    /// token cannot be pasted.
    private static func editMenu() -> NSMenu {
        let main = NSMenu()
        let appItem = NSMenuItem(); appItem.submenu = NSMenu(); main.addItem(appItem)
        let edit = NSMenu(title: "Edit")
        edit.addItem(withTitle: "Cut", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "Copy", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "Paste", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "Select All", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        let editItem = NSMenuItem(); editItem.submenu = edit; main.addItem(editItem)
        return main
    }

    // MARK: Logins

    /// Follow this instance. Logging in again to one already followed replaces
    /// its token and keeps its history.
    private func add(_ config: BubbleConfig, save: Bool = true) {
        instances.removeAll { $0.config.endpoint == config.endpoint }
        let inst = Instance(config)
        instances.append(inst)
        if save { LoginStore.saveAll(instances.map { $0.config }) }
        refreshInstance(inst)
        updateIcon()
    }

    @objc private func logout(_ sender: NSMenuItem) {
        guard let endpoint = sender.representedObject as? URL,
              let inst = instances.first(where: { $0.config.endpoint == endpoint }) else { return }
        inst.forget()
        instances.removeAll { $0 === inst }
        LoginStore.saveAll(instances.map { $0.config })
        if instances.isEmpty { status = "Sin sesión: usa «Detectar sesiones»" }
        updateIcon()
    }

    @objc private func detectLoginFromMenu() { detectLogin(interactive: true) }

    /// Look through the agents' configs and follow every instance not followed
    /// yet that answers. Interactive (from the menu): say what happened, and
    /// offer to type one in when nothing new works.
    private func detectLogin(interactive: Bool) {
        let known = Set(instances.map { $0.config.endpoint })
        DispatchQueue.global(qos: .userInitiated).async {
            let found = LoginDetector.detect()
            let fresh = found.filter { !known.contains($0.endpoint) }
            Self.working(fresh) { ok in
                DispatchQueue.main.async {
                    ok.forEach { self.add($0) }
                    if !interactive {
                        if self.instances.isEmpty { self.status = "Sin sesión: usa «Detectar sesiones»"; self.updateIcon() }
                        return
                    }
                    let list = { (cs: [BubbleConfig]) in cs.map { "• \($0.host) — \($0.source)" }.joined(separator: "\n") }
                    if !ok.isEmpty {
                        LoginPrompt.tell(ok.count == 1 ? "Conectado a \(ok[0].host)" : "\(ok.count) sesiones añadidas", list(ok))
                    } else if found.isEmpty {
                        self.promptLogin(note: "No encontré una sesión de Bubble Work en Claude Code, Codex, Claude Desktop, Antigravity, Gemini CLI, Cursor, VS Code, Windsurf, opencode, pi ni Zed.", url: "")
                    } else if fresh.isEmpty {
                        LoginPrompt.tell("Nada nuevo", "Ya sigues todas las sesiones encontradas:\n" + list(found))
                    } else {
                        self.promptLogin(note: "Encontré \(fresh.count) sesión(es) nuevas de Bubble Work, pero ninguna respondió:\n" + list(fresh),
                                         url: fresh[0].base.absoluteString)
                    }
                }
            }
        }
    }

    /// The candidates that answer, in their order, one per endpoint.
    private static func working(_ list: [BubbleConfig], _ done: @escaping ([BubbleConfig]) -> Void) {
        var ok = [Bool](repeating: false, count: list.count)
        let lock = NSLock(), group = DispatchGroup()
        for (i, c) in list.enumerated() {
            group.enter()
            BubbleClient(c).verify { err in
                lock.lock(); ok[i] = err == nil; lock.unlock()
                group.leave()
            }
        }
        group.notify(queue: .global()) {
            var seen = Set<URL>()
            done(list.indices.filter { ok[$0] && seen.insert(list[$0].endpoint).inserted }.map { list[$0] })
        }
    }

    @objc private func promptLoginFromMenu() {
        promptLogin(note: "Añade una instancia de Bubble Work. Las que ya sigues se quedan.", url: "")
    }

    /// The dialog, again with what was typed and the reason, until it works or
    /// the person cancels.
    private func promptLogin(note: String, url: String, token: String = "") {
        guard let typed = LoginPrompt.ask(note: note, url: url, token: token) else { return }
        guard let endpoint = BubbleConfig.endpoint(fromTyped: typed.url) else {
            promptLogin(note: "La dirección «\(typed.url)» no es válida.", url: typed.url, token: typed.token); return
        }
        guard let tok = BubbleConfig.token(fromAuthorization: typed.token) else {
            promptLogin(note: "El token debe empezar con bw_.", url: typed.url, token: typed.token); return
        }
        let config = BubbleConfig(endpoint: endpoint, token: tok, source: "introducida a mano")
        BubbleClient(config).verify { err in
            DispatchQueue.main.async {
                if let err = err {
                    self.promptLogin(note: "\(endpoint.absoluteString) no aceptó la conexión: \(err.localizedDescription)",
                                     url: typed.url, token: typed.token)
                } else {
                    self.add(config)
                }
            }
        }
    }

    // MARK: Data

    @objc private func refresh() { instances.forEach(refreshInstance) }

    private func refreshInstance(_ inst: Instance) {
        inst.client.fetchSnapshot { [weak self] snap in
            // fetchSnapshot's error paths can fire off the main thread — hop back
            // before touching any AppKit (this was the source of the glitches).
            DispatchQueue.main.async {
                // Logged out while the request was in flight.
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                let fresh = inst.takeFresh(snap)
                inst.snapshot = snap
                self.announce(fresh, from: inst)
                self.updateIcon()
            }
        }
    }

    /// Every instance's workspaces as one snapshot, for the icon. Offline only
    /// when all of them are; one instance down does not hide the others.
    private var combined: Snapshot {
        if instances.isEmpty { return Snapshot(error: status) }
        let up = instances.filter { $0.snapshot.error == nil }
        if up.isEmpty { return Snapshot(error: instances[0].snapshot.error) }
        return Snapshot(workspaces: up.flatMap { $0.snapshot.workspaces },
                        fetchedAt: up.map { $0.snapshot.fetchedAt }.min() ?? Date(), error: nil)
    }

    // MARK: New bubble / thread notifications

    private enum NewKind { case bubble, thread }

    private func announce(_ fresh: (bubbles: [(WorkspaceBoard, Bubble)], threads: [(WorkspaceBoard, WorkThread)]),
                          from inst: Instance) {
        let base = inst.config.base.absoluteString
        // With more than one instance, say which one.
        let place = { (ws: WorkspaceBoard) in self.instances.count > 1 ? "\(ws.name) · \(inst.config.host)" : ws.name }
        for (ws, b) in fresh.bubbles {
            notifyNew(.bubble, name: b.name, workspace: place(ws), url: "\(base)/w/\(ws.slug)")
        }
        for (ws, t) in fresh.threads {
            let seq = t.seq.map { "#\($0) " } ?? ""
            notifyNew(.thread, name: "\(seq)\(t.name)", workspace: place(ws), url: "\(base)/w/\(ws.slug)/t/\(t.id)")
        }
    }

    private func notifyNew(_ kind: NewKind, name: String, workspace: String, url: String) {
        let content = UNMutableNotificationContent()
        content.title = kind == .bubble ? "🫧 Nueva burbuja" : "🧵 Nuevo hilo"
        content.subtitle = workspace
        content.body = name
        content.sound = .default
        content.userInfo = ["url": url]
        if let attachment = Self.orbAttachment() { content.attachments = [attachment] }
        let request = UNNotificationRequest(identifier: UUID().uuidString, content: content, trigger: nil)
        UNUserNotificationCenter.current().add(request)
    }

    // MARK: Icon

    private func updateIcon() {
        guard let button = statusItem.button else { return }
        let snap = combined
        let state = IconState.from(snap)
        let open = snap.workspaces.flatMap { $0.bubbles }.filter { $0.lifecycle != .closed }
        let rip = open.filter { $0.lifecycle == .rip }.count
        let hot = open.filter { $0.lifecycle == .hot }.count
        let count = state == .attention ? rip : (state == .producing ? hot : 0)
        button.image = Self.orbImage(state: state, count: count, colorMode: colorIcon)
        button.contentTintColor = nil   // the image carries its own color / template
        let down = instances.filter { $0.snapshot.error != nil }.count
        button.toolTip = Self.tooltip(state: state, rip: rip, hot: hot, error: snap.error)
            + (snap.error == nil && down > 0 ? " · \(down) sin conexión" : "")
    }

    // MARK: Icon drawing — the brand orb, one variant per state

    /// A 22×18 orb: a sheened sphere coloured by state, with a numbered badge.
    /// In monochrome mode it degrades to a flat template silhouette.
    static func orbImage(state: IconState, count: Int, colorMode: Bool) -> NSImage {
        let size = NSSize(width: 22, height: 18)
        let image = NSImage(size: size, flipped: false) { _ in
            guard let ctx = NSGraphicsContext.current else { return false }
            let orb = NSRect(x: 1, y: 1, width: 16, height: 16)
            let orbPath = NSBezierPath(ovalIn: orb)
            let cols = state.gradient

            if colorMode {
                if let art = NSImage(named: state.assetName) {
                    // The rendered bubble (Assets/), when the bundle carries it.
                    art.draw(in: orb, from: .zero, operation: .sourceOver, fraction: 1)
                } else if state == .offline {
                    // disconnected → a hollow ring, not a filled sphere
                    let ring = NSBezierPath(ovalIn: orb.insetBy(dx: 1, dy: 1))
                    ring.lineWidth = 2
                    cols[1].setStroke()
                    ring.stroke()
                } else {
                    let body = NSGradient(colorsAndLocations: (cols[0], 0), (cols[1], 0.55), (cols[2], 1))
                    body?.draw(in: orbPath, relativeCenterPosition: NSPoint(x: -0.25, y: 0.3))
                    // sheen: soft white highlight, upper-left, clipped to the orb
                    ctx.saveGraphicsState()
                    orbPath.addClip()
                    let sheenRect = NSRect(x: orb.minX + 2, y: orb.midY,
                                           width: orb.width * 0.7, height: orb.height * 0.55)
                    let sheen = NSGradient(starting: NSColor(white: 1, alpha: 0.85),
                                           ending: NSColor(white: 1, alpha: 0))
                    sheen?.draw(in: NSBezierPath(ovalIn: sheenRect),
                                relativeCenterPosition: NSPoint(x: -0.2, y: 0.2))
                    ctx.restoreGraphicsState()
                }
                if count > 0 { drawBadge(count, color: state.badgeColor, in: size) }
            } else {
                // Monochrome template: alpha is the mask, so draw flat shapes.
                let ink = NSColor.black
                switch state {
                case .producing:
                    ink.setFill(); orbPath.fill()
                case .attention:
                    ink.setFill(); orbPath.fill()
                    // detached dot top-right so it reads as "orb + badge"
                    NSBezierPath(ovalIn: NSRect(x: 15, y: 12, width: 5, height: 5)).fill()
                case .calm:
                    let ring = NSBezierPath(ovalIn: orb.insetBy(dx: 1, dy: 1))
                    ring.lineWidth = 2; ink.setStroke(); ring.stroke()
                case .empty, .offline:
                    let ring = NSBezierPath(ovalIn: orb.insetBy(dx: 1, dy: 1))
                    ring.lineWidth = 1.5; ink.withAlphaComponent(0.55).setStroke(); ring.stroke()
                }
            }
            return true
        }
        image.isTemplate = !colorMode
        return image
    }

    private static func drawBadge(_ count: Int, color: NSColor, in size: NSSize) {
        let d: CGFloat = 11
        let rect = NSRect(x: size.width - d - 0.5, y: size.height - d - 0.5, width: d, height: d)
        let path = NSBezierPath(ovalIn: rect)
        color.setFill(); path.fill()
        NSColor.white.setStroke(); path.lineWidth = 1.5; path.stroke()
        let text = count > 9 ? "9+" : String(count)
        let attrs: [NSAttributedString.Key: Any] = [
            .font: NSFont.systemFont(ofSize: count > 9 ? 7 : 8, weight: .bold),
            .foregroundColor: NSColor.white,
        ]
        let s = NSAttributedString(string: text, attributes: attrs)
        let ts = s.size()
        s.draw(at: NSPoint(x: rect.midX - ts.width / 2, y: rect.midY - ts.height / 2 - 0.5))
    }

    private static func tooltip(state: IconState, rip: Int, hot: Int, error: String?) -> String {
        if let error = error { return "Bubble Work — sin conexión (\(error))" }
        switch state {
        case .attention:
            return "Bubble Work — \(rip) sin dueño pide decisión" + (hot > 0 ? " · \(hot) 🔥" : "")
        case .producing: return "Bubble Work — \(hot) produciendo 🔥"
        case .calm:      return "Bubble Work — todo en calma"
        case .empty:     return "Bubble Work — sin burbujas abiertas"
        case .offline:   return "Bubble Work — sin conexión"
        }
    }

    /// A full, square brand orb (no badge) for notification thumbnails.
    static func brandOrb(diameter: CGFloat) -> NSImage {
        let size = NSSize(width: diameter, height: diameter)
        return NSImage(size: size, flipped: false) { rect in
            let pad = diameter * 0.06
            let orb = rect.insetBy(dx: pad, dy: pad)
            let path = NSBezierPath(ovalIn: orb)
            let cols = IconState.producing.gradient   // warm brand orange = fresh
            NSGradient(colorsAndLocations: (cols[0], 0), (cols[1], 0.55), (cols[2], 1))?
                .draw(in: path, relativeCenterPosition: NSPoint(x: -0.25, y: 0.3))
            NSGraphicsContext.current?.saveGraphicsState()
            path.addClip()
            let sheenRect = NSRect(x: orb.minX + orb.width * 0.1, y: orb.midY,
                                   width: orb.width * 0.7, height: orb.height * 0.55)
            NSGradient(starting: NSColor(white: 1, alpha: 0.9), ending: NSColor(white: 1, alpha: 0))?
                .draw(in: NSBezierPath(ovalIn: sheenRect), relativeCenterPosition: NSPoint(x: -0.2, y: 0.2))
            NSGraphicsContext.current?.restoreGraphicsState()
            return true
        }
    }

    private static func orbAttachment() -> UNNotificationAttachment? {
        let image = NSImage(named: "bubble") ?? brandOrb(diameter: 128)
        guard let tiff = image.tiffRepresentation,
              let rep = NSBitmapImageRep(data: tiff),
              let png = rep.representation(using: .png, properties: [:]) else { return nil }
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("bubbleorb-\(UUID().uuidString).png")
        do {
            try png.write(to: url)
            return try UNNotificationAttachment(identifier: "orb", url: url, options: nil)
        } catch { return nil }
    }

    // MARK: Menu

    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()

        // Header: last-updated time, or why there is nothing.
        let snap = combined
        let headerText = instances.isEmpty ? "Bubble Work · \(status)"
            : snap.error == nil ? "Bubble Work · actualizado \(timeFmt.string(from: snap.fetchedAt))"
            : "Bubble Work · sin conexión"
        menu.addItem(disabled(headerText))

        // One section per instance: its header (with its own menu), then its workspaces.
        for inst in instances {
            menu.addItem(.separator())
            menu.addItem(instanceItem(inst))
            if let err = inst.snapshot.error {
                menu.addItem(disabled("  \(err)", indentLevel: 1))
                continue
            }
            for ws in inst.snapshot.workspaces {
                menu.addItem(sectionTitle(ws.name))
                let open = ws.bubbles
                    .filter { $0.lifecycle != .closed }
                    .sorted { $0.lifecycle.rank < $1.lifecycle.rank }
                if open.isEmpty {
                    menu.addItem(disabled("  (sin burbujas abiertas)", indentLevel: 1))
                    continue
                }
                for bubble in open {
                    let item = NSMenuItem(title: "\(bubble.lifecycle.glyph) \(bubble.name)",
                                          action: nil, keyEquivalent: "")
                    item.submenu = bubbleSubmenu(bubble, ws: ws, base: inst.config.base)
                    menu.addItem(item)
                }
            }
        }

        menu.addItem(.separator())
        menu.addItem(check("Icono a color", #selector(toggleColor), on: colorIcon))
        menu.addItem(check("Abrir al iniciar sesión", #selector(toggleLogin), on: loginEnabled()))
        menu.addItem(.separator())
        menu.addItem(action("Actualizar ahora", #selector(refresh), key: "r"))
        menu.addItem(action("Detectar sesiones", #selector(detectLoginFromMenu)))
        menu.addItem(action("Añadir sesión con token…", #selector(promptLoginFromMenu)))
        menu.addItem(.separator())
        menu.addItem(action("Salir", #selector(quit), key: "q"))
    }

    func menuWillOpen(_ menu: NSMenu) { refresh() }

    /// An instance's header: its bubble in its own state, its host in bold, and
    /// a menu with where the login came from, the web and logging out.
    private func instanceItem(_ inst: Instance) -> NSMenuItem {
        let item = NSMenuItem(title: inst.config.host, action: nil, keyEquivalent: "")
        item.attributedTitle = NSAttributedString(string: inst.config.host, attributes: [
            .font: NSFont.systemFont(ofSize: 13, weight: .semibold),
        ])
        if let art = NSImage(named: IconState.from(inst.snapshot).assetName)?.copy() as? NSImage {
            art.size = NSSize(width: 14, height: 14)
            item.image = art
        }
        let sub = NSMenu()
        sub.addItem(disabled("Sesión: \(inst.config.source)"))
        sub.addItem(.separator())
        sub.addItem(link("Abrir en la web", inst.config.base.absoluteString))
        let out = action("Cerrar sesión", #selector(logout(_:)))
        out.representedObject = inst.config.endpoint
        sub.addItem(out)
        item.submenu = sub
        return item
    }

    private func bubbleSubmenu(_ bubble: Bubble, ws: WorkspaceBoard, base: URL) -> NSMenu {
        let sub = NSMenu()
        sub.addItem(link("Abrir en la web", "\(base.absoluteString)/w/\(ws.slug)"))
        let threads = ws.threads
            .filter { $0.bubbleId == bubble.id && $0.lifecycle != .closed }
            .sorted { ($0.seq ?? 0) < ($1.seq ?? 0) }
        if !threads.isEmpty {
            sub.addItem(.separator())
            for t in threads {
                let seqPart = t.seq.map { "#\($0) " } ?? ""
                sub.addItem(link("\(t.lifecycle.glyph) \(seqPart)\(t.name)",
                                 "\(base.absoluteString)/w/\(ws.slug)/t/\(t.id)"))
            }
        }
        return sub
    }

    // MARK: Menu-item builders

    private func disabled(_ title: String, indentLevel: Int = 0) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        item.isEnabled = false
        item.indentationLevel = indentLevel
        return item
    }
    private func sectionTitle(_ name: String) -> NSMenuItem {
        let item = NSMenuItem(title: name, action: nil, keyEquivalent: "")
        item.isEnabled = false
        item.attributedTitle = NSAttributedString(string: name.uppercased(), attributes: [
            .font: NSFont.systemFont(ofSize: 11, weight: .semibold),
            .foregroundColor: NSColor.secondaryLabelColor,
        ])
        return item
    }
    private func action(_ title: String, _ sel: Selector, key: String = "") -> NSMenuItem {
        let item = NSMenuItem(title: title, action: sel, keyEquivalent: key)
        item.target = self
        return item
    }
    private func check(_ title: String, _ sel: Selector, on: Bool) -> NSMenuItem {
        let item = action(title, sel)
        item.state = on ? .on : .off
        return item
    }
    private func link(_ title: String, _ url: String) -> NSMenuItem {
        let item = action(title, #selector(openLink(_:)))
        item.representedObject = url
        return item
    }

    // MARK: Actions

    @objc private func openLink(_ sender: NSMenuItem) {
        if let s = sender.representedObject as? String, let url = URL(string: s) {
            NSWorkspace.shared.open(url)
        }
    }
    @objc private func toggleColor() { colorIcon.toggle() }
    @objc private func quit() { NSApplication.shared.terminate(nil) }

    private func loginEnabled() -> Bool {
        if #available(macOS 13.0, *) { return SMAppService.mainApp.status == .enabled }
        return false
    }
    @objc private func toggleLogin() {
        guard #available(macOS 13.0, *) else { return }
        do {
            if SMAppService.mainApp.status == .enabled {
                try SMAppService.mainApp.unregister()
            } else {
                try SMAppService.mainApp.register()
            }
        } catch {
            NSLog("BubbleBar: no pude cambiar el arranque: \(error)")
        }
    }

    // MARK: Notification delegate

    func userNotificationCenter(_ center: UNUserNotificationCenter,
                                willPresent notification: UNNotification,
                                withCompletionHandler completionHandler: @escaping (UNNotificationPresentationOptions) -> Void) {
        completionHandler([.banner, .sound])   // show even while we're frontmost
    }

    func userNotificationCenter(_ center: UNUserNotificationCenter,
                                didReceive response: UNNotificationResponse,
                                withCompletionHandler completionHandler: @escaping () -> Void) {
        if let s = response.notification.request.content.userInfo["url"] as? String,
           let url = URL(string: s) {
            NSWorkspace.shared.open(url)
        }
        completionHandler()
    }
}

// MARK: - Entry point

// Headless icon export for the build script: `BubbleBar --export-icon out.png`
// renders the brand orb and exits, so the bundle gets a real orb AppIcon without
// any external SVG rasteriser.
if CommandLine.arguments.count >= 3, CommandLine.arguments[1] == "--export-icon" {
    let out = CommandLine.arguments[2]
    let image = AppDelegate.brandOrb(diameter: 1024)
    if let tiff = image.tiffRepresentation,
       let rep = NSBitmapImageRep(data: tiff),
       let png = rep.representation(using: .png, properties: [:]) {
        try? png.write(to: URL(fileURLWithPath: out))
    }
    exit(0)
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()
