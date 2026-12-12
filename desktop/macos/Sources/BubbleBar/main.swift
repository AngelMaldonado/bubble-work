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
import CryptoKit
import Foundation
import ServiceManagement
import SwiftUI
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
    /// Its 3D image in Assets (the web's band icons, tint), for the menu's rows.
    var image: String? {
        switch self {
        case .hot: return "i3d-fire"
        case .rip: return "i3d-tombstone"
        case .dormant: return "i3d-dormant"
        case .closed: return "i3d-trophy"
        case .unknown: return nil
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
    /// The freshest thing that happened to it (the board's `at`).
    var at: Date? = nil
}

struct WorkThread {
    let id: String
    let name: String
    let seq: Int?
    let bubbleId: String?
    let lifecycle: Lifecycle
    /// The freshest thing that happened to it (the board's `at`).
    var at: Date? = nil
}

struct WorkspaceBoard {
    let id: String
    let name: String
    let slug: String
    /// Its team's id (project_list), empty on an older server.
    let team: String
    /// Its mascot, an image path per band ("hot" → /api/files/…); empty
    /// while it has none.
    var mascot: [String: String] = [:]
    let bubbles: [Bubble]
    let threads: [WorkThread]

    /// The project's band: its hottest bubble's, as the web's sidebar says it.
    var band: Lifecycle {
        let lives = Set(bubbles.map(\.lifecycle))
        return [.hot, .dormant, .rip, .closed].first(where: lives.contains) ?? .dormant
    }
}

struct Snapshot {
    var workspaces: [WorkspaceBoard] = []
    var fetchedAt: Date = Date()
    var error: String? = nil
}

/// One of the person's devices (the ESP collector), as `device_list` says it.
struct DeviceInfo: Identifiable {
    let id: String
    let name: String
    let online: Bool
    let lastSeen: Date?
    let firmware: String

    init?(_ d: [String: Any]) {
        guard let id = d["id"] as? String else { return nil }
        self.id = id
        name = d["name"] as? String ?? "?"
        online = d["online"] as? Bool ?? false
        firmware = d["firmware"] as? String ?? ""
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd HH:mm:ss.SSS'Z'"
        f.timeZone = TimeZone(identifier: "UTC")
        lastSeen = (d["last_seen_at"] as? String).flatMap { f.date(from: $0) }
    }

    var detail: String {
        var s = online ? L("connected") : (lastSeen.map { String(format: L("seen %@"), RelativeDateTimeFormatter().localizedString(for: $0, relativeTo: Date())) } ?? L("never connected"))
        if !firmware.isEmpty { s += " · \(firmware)" }
        return s
    }
}

/// How a Report question is answered: one of its choices, or the person's own words.
enum Answer {
    case choice(String)
    case own(String)
}

/// A person's Report, as BubbleBar shows and answers it (internal/report).
struct WaitingReport {
    struct Choice { let id: String; let label: String; let effect: String }
    struct Question { let id: String; let text: String; let why: String; let choices: [Choice]; let recommendation: String; let required: Bool }
    let id: String
    let day: String
    let status: String
    let summary: String
    let expiresAt: Date?
    let questions: [Question]
    let answers: [String: String]
    let own: [String: String]
    let missingRequired: [String]

    init?(_ d: [String: Any]) {
        guard let id = d["id"] as? String, !id.isEmpty else { return nil }
        self.id = id
        day = d["day"] as? String ?? ""
        status = d["status"] as? String ?? ""
        summary = d["summary"] as? String ?? ""
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd HH:mm:ss.SSS'Z'"
        f.timeZone = TimeZone(identifier: "UTC")
        expiresAt = (d["expires_at"] as? String).flatMap { f.date(from: $0) }
        answers = d["answers"] as? [String: String] ?? [:]
        own = d["own_answers"] as? [String: String] ?? [:]
        missingRequired = d["missing_required"] as? [String] ?? []
        questions = (d["questions"] as? [[String: Any]] ?? []).compactMap { q in
            guard let qid = q["id"] as? String else { return nil }
            let choices = (q["choices"] as? [[String: Any]] ?? []).compactMap { c -> Choice? in
                guard let cid = c["id"] as? String else { return nil }
                return Choice(id: cid, label: c["label"] as? String ?? cid, effect: c["effect"] as? String ?? "")
            }
            return Question(id: qid, text: q["text"] as? String ?? "", why: q["why"] as? String ?? "", choices: choices,
                            recommendation: q["recommendation"] as? String ?? "", required: q["required"] as? Bool ?? false)
        }
    }

    var waiting: Bool { status != "published" }
    /// Questions not answered yet, the required first.
    var open: [Question] {
        questions.filter { answers[$0.id] == nil && own[$0.id] == nil }.sorted { $0.required && !$1.required }
    }
}

/// Something waiting on the person's answers (`for_you`): a grill addressed
/// to them or their own, or a Grill Me round.
struct ForYouItem {
    let kind: String
    let id: String
    let title: String
    let url: String
    /// Who addressed it (their agent did), when it is someone else's.
    let fromName: String?
    let fromAvatarURL: String?
    let unanswered: Int
    let total: Int
    /// An agent is blocked waiting for these answers right now.
    let watched: Bool
    let at: Date?

    /// What a notification is sent once for.
    var key: String { "\(kind):\(id)" }

    init?(_ d: [String: Any]) {
        guard let kind = d["kind"] as? String, let id = d["id"] as? String, !id.isEmpty else { return nil }
        self.kind = kind
        self.id = id
        title = d["title"] as? String ?? ""
        url = d["url"] as? String ?? ""
        let from = d["from"] as? [String: Any]
        fromName = (from?["name"] as? String).flatMap { $0.isEmpty ? nil : $0 }
        fromAvatarURL = from?["avatar_url"] as? String
        unanswered = d["unanswered"] as? Int ?? 0
        total = d["total"] as? Int ?? 0
        watched = d["watched"] as? Bool ?? false
        let iso = ISO8601DateFormatter()
        let frac = ISO8601DateFormatter()
        frac.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        at = (d["at"] as? String).flatMap { iso.date(from: $0) ?? frac.date(from: $0) }
    }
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
    func call(_ tool: String,
              _ arguments: [String: Any],
              timeout: TimeInterval = 20,
              _ completion: @escaping (Result<Any, Error>) -> Void) {
        callText(tool, arguments, timeout: timeout) { r in
            switch r {
            case .failure(let e): completion(.failure(e))
            case .success(let inner):
                guard let parsed = try? JSONSerialization.jsonObject(with: Data(inner.utf8))
                else { completion(.failure(MCPError(String(format: L("unexpected payload from %@"), tool)))); return }
                completion(.success(parsed))
            }
        }
    }

    /// Call one MCP tool and hand back the text it answers; a tool's own error
    /// (isError) is a failure with its message.
    func callText(_ tool: String,
                  _ arguments: [String: Any],
                  timeout: TimeInterval = 20,
                  _ completion: @escaping (Result<String, Error>) -> Void) {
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
                completion(.failure(MCPError(String(format: L("token rejected (%ld)"), http.statusCode)))); return
            }
            guard let data = data, let text = String(data: data, encoding: .utf8) else {
                completion(.failure(MCPError(L("empty response")))); return
            }
            // The body is Server-Sent Events: the JSON-RPC message is on data: lines.
            let jsonStr = Self.ssePayload(text) ?? text
            guard let obj = try? JSONSerialization.jsonObject(with: Data(jsonStr.utf8)) as? [String: Any]
            else { completion(.failure(MCPError(String(format: L("unreadable JSON-RPC from %@"), tool)))); return }
            if let rpcErr = obj["error"] as? [String: Any],
               let msg = rpcErr["message"] as? String {
                completion(.failure(MCPError(msg))); return
            }
            // result.content[0].text: JSON for most tools (call parses it).
            guard let result = obj["result"] as? [String: Any],
                  let content = result["content"] as? [[String: Any]],
                  let inner = content.first?["text"] as? String
            else { completion(.failure(MCPError(String(format: L("unexpected payload from %@"), tool)))); return }
            if result["isError"] as? Bool == true { completion(.failure(MCPError(inner))); return }
            completion(.success(inner))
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

    // MARK: Devices and who

    /// The person's devices; empty when the token cannot list them.
    func devices(_ completion: @escaping ([DeviceInfo]) -> Void) {
        call("device_list", [:]) { r in
            guard case .success(let any) = r, let list = any as? [[String: Any]] else { completion([]); return }
            completion(list.compactMap(DeviceInfo.init))
        }
    }

    /// The person's own name (people_list marks them `me`).
    func me(_ completion: @escaping (String?) -> Void) {
        call("people_list", [:]) { r in
            guard case .success(let any) = r, let list = any as? [[String: Any]],
                  let me = list.first(where: { $0["me"] as? Bool == true }),
                  let name = me["name"] as? String, name != "(no name)", name != "(sin nombre)" else { completion(nil); return }
            completion(name)
        }
    }

    // MARK: Reports

    /// Whether this token reads Reports: a lean one does not list the tool.
    /// No Report yet is still a yes.
    func readsReports(_ completion: @escaping (Bool) -> Void) {
        call("report_get", [:]) { r in
            if case .failure(let e) = r, e.localizedDescription.lowercased().contains("unknown tool") {
                completion(false)
            } else {
                completion(true)
            }
        }
    }

    /// The person's newest Report (report_get), or nil when there is none or
    /// the token does not list the Report tools (a lean one).
    func report(_ completion: @escaping (WaitingReport?) -> Void) {
        call("report_get", [:]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any] else { completion(nil); return }
            completion(WaitingReport(d))
        }
    }

    // MARK: Waiting for you

    /// What waits on the person's answers, newest first (`for_you`); nil when
    /// the call fails, as on a server older than the tool.
    func forYou(_ completion: @escaping ([ForYouItem]?) -> Void) {
        call("for_you", [:]) { r in
            guard case .success(let any) = r, let list = any as? [[String: Any]] else { completion(nil); return }
            completion(list.compactMap(ForYouItem.init))
        }
    }

    /// Answers one question; the Report as it is now.
    func answer(_ report: String, question: String, _ a: Answer, _ completion: @escaping (Result<WaitingReport?, Error>) -> Void) {
        var args: [String: Any] = ["report": report, "question": question]
        switch a {
        case .choice(let id): args["choice"] = id
        case .own(let text): args["text"] = text
        }
        call("report_answer", args) { r in
            completion(r.map { WaitingReport($0 as? [String: Any] ?? [:]) })
        }
    }

    /// Publishes it (its required questions answered).
    func publish(_ report: String, _ completion: @escaping (Result<WaitingReport?, Error>) -> Void) {
        call("report_publish", ["report": report]) { r in
            completion(r.map { WaitingReport($0 as? [String: Any] ?? [:]) })
        }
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
                    completion(Snapshot(workspaces: [], fetchedAt: Date(), error: L("unexpected project_list")))
                    return
                }
                let metas: [(id: String, name: String, slug: String, team: String)] = list.compactMap {
                    guard let id = $0["id"] as? String,
                          let name = $0["name"] as? String,
                          let slug = $0["slug"] as? String else { return nil }
                    return (id, name, slug, ($0["team"] as? [String: Any])?["id"] as? String ?? "")
                }
                var mascots: [String: [String: String]] = [:]
                for p in list {
                    if let id = p["id"] as? String, let m = p["mascot"] as? [String: String] { mascots[id] = m }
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
                                var board = Self.parseBoard(dict, meta: meta)
                                board.mascot = mascots[meta.id] ?? [:]
                                boards[meta.id] = board
                            }
                        case .failure(let e):
                            firstError = firstError ?? e.localizedDescription
                        }
                    }
                }
                group.notify(queue: .main) {
                    let ordered = metas.compactMap { boards[$0.id] }
                    let err = ordered.isEmpty ? (firstError ?? L("no data")) : nil
                    completion(Snapshot(workspaces: ordered, fetchedAt: Date(), error: err))
                }
            }
        }
    }

    private static func parseBoard(_ dict: [String: Any],
                                   meta: (id: String, name: String, slug: String, team: String)) -> WorkspaceBoard {
        func life(_ item: [String: Any]) -> Lifecycle {
            Lifecycle((item["heat"] as? [String: Any])?["lifecycle"] as? String ?? "")
        }
        let iso = ISO8601DateFormatter()
        func when(_ v: Any?) -> Date? { (v as? String).flatMap { iso.date(from: $0) } }
        let bubbles: [Bubble] = (dict["bubbles"] as? [[String: Any]] ?? []).compactMap {
            guard let id = $0["id"] as? String, let name = $0["name"] as? String else { return nil }
            return Bubble(id: id, name: name, lifecycle: life($0), at: when($0["at"]))
        }
        let threads: [WorkThread] = (dict["threads"] as? [[String: Any]] ?? []).compactMap {
            guard let id = $0["id"] as? String, let name = $0["name"] as? String else { return nil }
            return WorkThread(id: id, name: name, seq: $0["seq"] as? Int,
                              bubbleId: $0["bubble"] as? String, lifecycle: life($0), at: when($0["at"]))
        }
        return WorkspaceBoard(id: meta.id, name: meta.name, slug: meta.slug, team: meta.team,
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
    /// What to say while there are none ("Looking for a session…", "Not signed in…").
    private var status = L("Not signed in")
    private var timer: Timer?
    private var timerSeconds = 0
    /// A later BubbleBar from a followed instance (Updater.swift).
    private let updater = Updater()

    #if DEBUG
    /// Testing the whole update without a person: a DEBUG build started with
    /// BUBBLEBAR_TEST_AUTOUPDATE=1 installs what it finds without asking and
    /// says each step on stderr. Release builds have no such path.
    private static let autoUpdate = ProcessInfo.processInfo.environment["BUBBLEBAR_TEST_AUTOUPDATE"] == "1"
    #else
    private static let autoUpdate = false
    #endif

    /// Refresh every `refreshSeconds` (Settings).
    private func schedule() {
        timer?.invalidate()
        timerSeconds = Prefs.refreshSeconds
        let t = Timer(timeInterval: TimeInterval(timerSeconds), repeats: true) { [weak self] _ in
            self?.refresh()
        }
        // `.common`: an open menu runs the event-tracking mode, and a timer in
        // the default mode would not poll (nor move the icon's count) meanwhile.
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    private let timeFmt: DateFormatter = {
        let f = DateFormatter(); f.dateFormat = "HH:mm"; return f
    }()

    private var colorIcon: Bool {
        get { UserDefaults.standard.bool(forKey: "colorIcon") }
        set { UserDefaults.standard.set(newValue, forKey: "colorIcon"); updateIcon() }
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        Prefs.register()
        // The single-instance history of earlier builds: each instance keeps its own now.
        UserDefaults.standard.removeObject(forKey: "seenBubbles")
        UserDefaults.standard.removeObject(forKey: "seenThreads")

        let center = UNUserNotificationCenter.current()
        center.delegate = self
        _ = Self.installedSounds // places them in ~/Library/Sounds before the first notification
        if !Self.autoUpdate { center.requestAuthorization(options: [.alert, .sound]) { _, _ in } }

        statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
        let menu = NSMenu()
        menu.delegate = self
        statusItem.menu = menu
        #if DEBUG
        // The dev build's menu on demand, where a screenshot can see it (the
        // icon may sit hidden behind the notch):
        // a distributed notification `mx.cuby.bubblebar.dev.menu` (scripts/desktop.sh menu).
        DistributedNotificationCenter.default().addObserver(forName: .init("mx.cuby.bubblebar.dev.menu"), object: nil, queue: .main) { [weak self] _ in
            self?.popMenu()
        }
        #endif

        NSApp.mainMenu = Self.editMenu()
        if let icon = NSImage(named: "AppIcon") { NSApp.applicationIconImage = icon }

        // The saved logins; with none, look for them quietly. The dialogs only
        // ever open from the menu.
        let saved = LoginStore.loadAll()
        // bw's logins too: `bw login` once is enough for both.
        let known = Set(saved.map { $0.endpoint })
        let fromBw = LoginDetector.bwLogins().filter { !known.contains($0.endpoint) }
        if saved.isEmpty && fromBw.isEmpty {
            status = L("Looking for a session…")
            detectLogin(interactive: false)
        }
        saved.forEach { add($0, save: false) }
        fromBw.forEach { add($0) }
        schedule()
        watchCollect()
        checkUpdates()
        // Settings change the icon and the interval: follow them.
        NotificationCenter.default.addObserver(forName: UserDefaults.didChangeNotification, object: nil, queue: .main) { [weak self] _ in
            guard let self = self else { return }
            if self.timerSeconds != Prefs.refreshSeconds { self.schedule() }
            self.updateIcon()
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
        // A new instance may already run a later release.
        checkUpdates(force: true)
    }

    @objc private func logout(_ sender: NSMenuItem) {
        guard let endpoint = sender.representedObject as? URL,
              let inst = instances.first(where: { $0.config.endpoint == endpoint }) else { return }
        inst.forget()
        instances.removeAll { $0 === inst }
        LoginStore.saveAll(instances.map { $0.config })
        if instances.isEmpty { status = L("Not signed in: use “Detect sessions”") }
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
                        if self.instances.isEmpty { self.status = L("Not signed in: use “Detect sessions”"); self.updateIcon() }
                        return
                    }
                    let list = { (cs: [BubbleConfig]) in cs.map { "• \($0.host) — \($0.source)" }.joined(separator: "\n") }
                    if !ok.isEmpty {
                        LoginPrompt.tell(ok.count == 1 ? String(format: L("Connected to %@"), ok[0].host) : String(format: L("%ld sessions added"), ok.count), list(ok))
                    } else if found.isEmpty {
                        self.promptLogin(note: L("I found no Bubble Work session in Claude Code, Codex, Claude Desktop, Antigravity, Gemini CLI, Cursor, VS Code, Windsurf, opencode, pi or Zed."), url: "")
                    } else if fresh.isEmpty {
                        LoginPrompt.tell(L("Nothing new"), L("You already follow every session found:\n") + list(found))
                    } else {
                        self.promptLogin(note: String(format: L("Found %ld new Bubble Work session(s), but none answered:\n"), fresh.count) + list(fresh),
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
        promptLogin(note: L("Add a Bubble Work instance. The ones you already follow stay."), url: "")
    }

    /// The dialog, again with what was typed and the reason, until it works or
    /// the person cancels.
    private func promptLogin(note: String, url: String, token: String = "") {
        guard let typed = LoginPrompt.ask(note: note, url: url, token: token) else { return }
        guard let endpoint = BubbleConfig.endpoint(fromTyped: typed.url) else {
            promptLogin(note: String(format: L("The address “%@” is not valid."), typed.url), url: typed.url, token: typed.token); return
        }
        guard let tok = BubbleConfig.token(fromAuthorization: typed.token) else {
            promptLogin(note: L("The token must start with bw_."), url: typed.url, token: typed.token); return
        }
        let config = BubbleConfig(endpoint: endpoint, token: tok, source: L("typed in by hand"))
        BubbleClient(config).verify { err in
            DispatchQueue.main.async {
                if let err = err {
                    self.promptLogin(note: String(format: L("%@ did not accept the connection: %@"), endpoint.absoluteString, err.localizedDescription),
                                     url: typed.url, token: typed.token)
                } else {
                    self.add(config)
                }
            }
        }
    }

    // MARK: Data

    @objc private func refresh() {
        instances.forEach(refreshInstance)
        checkUpdates()
    }

    // MARK: Updates

    /// Throttled inside the updater (every few hours); `force` for a new instance.
    private func checkUpdates(force: Bool = false) {
        updater.checkBW(force: force) {}
        updater.check(instances.map { $0.config.base }, force: force) { [weak self] in
            guard let self = self, let up = self.updater.available else {
                if Self.autoUpdate { Self.say("update: none offered") }
                return
            }
            if Self.autoUpdate { self.autoInstall(up); return }
            self.announceUpdate(up)
        }
    }

    /// The test path (DEBUG only): install without asking, report, relaunch or exit 1.
    private func autoInstall(_ up: AvailableUpdate) {
        Self.say("update: \(AppVersion.current) → \(up.version) from \(up.host)")
        updater.install(up) { err in
            if let err = err {
                Self.say("update: failed: \(err.localizedDescription)")
                exit(1)
            }
            Self.say("update: installed, relaunching")
            Updater.relaunch()
        }
    }

    private static func say(_ line: String) {
        FileHandle.standardError.write(Data((line + "\n").utf8))
    }

    /// Once per version: a notification that leads to the menu's button.
    private func announceUpdate(_ up: AvailableUpdate) {
        let d = UserDefaults.standard
        guard d.string(forKey: "announcedUpdate") != up.version else { return }
        d.set(up.version, forKey: "announcedUpdate")
        guard !Prefs.paused else { return }
        notifyUpdate(version: up.version, host: up.host, id: "update-\(up.version)")
    }

    private func notifyUpdate(version: String, host: String, id: String) {
        let content = UNMutableNotificationContent()
        content.title = String(format: L("BubbleBar %@ is available"), version)
        content.body = String(format: L("%@ runs it. Click to update; BubbleBar restarts."), host)
        let notice: NoticeKind = .update
        content.sound = Self.sound(notice)
        content.userInfo = ["action": "update"]
        deliver(content, kind: notice, id: id)
    }

    /// The menu's update button: BubbleBar and bw together, or bw alone
    /// when only bw's instance serves another one. bw goes first, so a
    /// failed app update still leaves bw current.
    @objc private func installUpdate() {
        #if DEBUG
        if updater.available == nil, previewStep == nil, let v = offeredUpdate { previewInstall(v); return }
        #endif
        let bwFrom = updater.bwFrom
        guard updater.available != nil || bwFrom != nil, !updater.installing, !updatingBW else { return }
        NSApp.activate(ignoringOtherApps: true)
        let ask = NSAlert()
        ask.icon = NSImage(named: "AppIcon")
        if let up = updater.available {
            ask.messageText = String(format: bwFrom == nil ? L("Update BubbleBar to %@?") : L("Update BubbleBar to %@ and bw?"), up.version)
            ask.informativeText = String(format: L("It downloads from %@, checks it against the instance's checksums and its signature, and restarts BubbleBar."), up.host)
                + (bwFrom.map { "\n\n" + String(format: L("bw comes from %@, the instance it is logged into, checked against its checksums."), $0) } ?? "")
        } else if let from = bwFrom {
            ask.messageText = L("Update bw?")
            ask.informativeText = String(format: L("%@, the instance bw is logged into, serves another bw. It downloads it and checks it against the instance's checksums (bw update)."), from)
        }
        ask.addButton(withTitle: L("Update"))
        ask.addButton(withTitle: L("Later"))
        guard ask.runModal() == .alertFirstButtonReturn else { return }

        let app = { [weak self] in
            guard let self = self, let up = self.updater.available else { return }
            self.updater.install(up) { [weak self] err in
                guard let err = err else { Updater.relaunch(); return }
                self?.updateFailed(err, up)
            }
        }
        guard bwFrom != nil else { app(); return }
        updatingBW = true
        updater.updateBW { [weak self] err in
            guard let self = self else { return }
            self.updatingBW = false
            if let err = err {
                NSApp.activate(ignoringOtherApps: true)
                LoginPrompt.tell(L("bw could not update"), err)
            } else {
                self.settings.collectError = ""
            }
            if self.updater.available != nil { app() } else { self.refresh() }
        }
    }

    /// Nothing was replaced. The manual way: the same package, by hand.
    private func updateFailed(_ err: Error, _ up: AvailableUpdate) {
        NSApp.activate(ignoringOtherApps: true)
        let alert = NSAlert()
        alert.icon = NSImage(named: "AppIcon")
        alert.messageText = L("BubbleBar could not update")
        alert.informativeText = err.localizedDescription + "\n\n" + L("You can download it, quit BubbleBar and put the new one in its place.")
        alert.addButton(withTitle: L("Download it"))
        alert.addButton(withTitle: L("Close"))
        if alert.runModal() == .alertFirstButtonReturn {
            NSWorkspace.shared.open(up.base.appendingPathComponent("bw/BubbleBar.zip"))
        }
    }

    private func refreshInstance(_ inst: Instance) {
        inst.client.fetchSnapshot { [weak self] snap in
            // fetchSnapshot's error paths can fire off the main thread — hop back
            // before touching any AppKit (this was the source of the glitches).
            DispatchQueue.main.async {
                // Logged out while the request was in flight.
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                let fresh = inst.takeFresh(snap)
                inst.snapshot = snap
                if Prefs.listTodos { self.readTodos(inst) }
                #if DEBUG
                // The dev build's pane (`just dev`, window `desktop`) says what each account answered.
                Self.say("\(inst.config.base.host ?? "?"): " + (snap.error.map { "error: \($0)" }
                    ?? "\(snap.workspaces.count) projects, \(snap.workspaces.flatMap { $0.bubbles }.count) bubbles"))
                #endif
                self.announce(fresh, from: inst)
                self.updateIcon()
            }
        }
        inst.client.devices { [weak self] list in
            DispatchQueue.main.async {
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                inst.devices = list
                if self.settingsWindow?.isVisible == true { self.syncSettings() }
            }
        }
        if inst.name == nil {
            inst.client.me { name in DispatchQueue.main.async { inst.name = name } }
        }
        inst.client.report { [weak self] rep in
            DispatchQueue.main.async {
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                inst.report = rep
                // Seen even while paused: resuming does not replay a backlog.
                if let rep = rep, rep.waiting, inst.takeNewReport(rep.id), !Prefs.paused, Prefs.notifyReports {
                    self.notifyReport(rep, from: inst)
                }
            }
        }
        inst.client.checkout { [weak self] c in
            DispatchQueue.main.async {
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                inst.checkout = c
                #if DEBUG
                Self.say("\(inst.config.base.host ?? "?"): checkout " + (c.map { "\($0.time.isEmpty ? "none" : $0.time) next \($0.nextAt.map { "\($0)" } ?? "-") due \($0.due)" } ?? "unavailable"))
                #endif
                self.warnCheckout(inst)
                if self.settingsWindow?.isVisible == true { self.syncSettings() }
            }
        }
        inst.client.teams { [weak self] teams in
            DispatchQueue.main.async {
                guard let self = self, let teams = teams, self.instances.contains(where: { $0 === inst }) else { return }
                inst.teams = teams
                self.checkCycles(inst)
                self.readWork(inst)
            }
        }
        inst.client.forYou { [weak self] items in
            DispatchQueue.main.async {
                guard let self = self, self.instances.contains(where: { $0 === inst }) else { return }
                inst.forYou = items ?? []
                // Only a real answer moves what was notified: a failed poll is
                // not "nothing waits", or the next one would notify it all again.
                // Seen even while paused, as Reports.
                if let items = items {
                    let fresh = inst.takeNewForYou(items)
                    if !Prefs.paused, Prefs.notifyGrills { fresh.forEach { self.notifyForYou($0, from: inst) } }
                }
                self.updateIcon()
            }
        }
    }

    // MARK: Cycles

    /// Teams in their last days or their cooldown, now: the person's own (not
    /// the ones a global lead only oversees), or, for the menu with a team
    /// picked, that one whatever its moment.
    private func cycleMoments(_ inst: Instance, menu: Bool = false) -> [(TeamCycle, CycleMoment)] {
        let now = Date()
        if menu, let t = inst.shownTeam {
            return CycleMoment(t, now: now).map { [(t, $0)] } ?? []
        }
        return inst.teams.filter { !$0.implicit }.compactMap { t in
            guard let m = CycleMoment(t, now: now), m.phase != .building else { return nil }
            return (t, m)
        }
    }

    /// Once per team and cycle each: its last days begin; Super Cut closed it
    /// (asked a few minutes into the cooldown, once the cut has run). Seen
    /// even while paused, as Reports.
    private func checkCycles(_ inst: Instance) {
        for (t, m) in cycleMoments(inst) {
            switch m.phase {
            case .ending:
                if inst.takeCycleNotice("ending:\(t.id):\(m.number)"), !Prefs.paused, Prefs.notifyCycles {
                    notifyCycleEnding(team: t.name, cycle: m.number, daysLeft: m.daysLeft, from: inst)
                }
            case .cooldown:
                let key = "cut:\(t.id):\(m.number)"
                guard m.elapsed >= 10 * 60, !inst.cycleNoticed(key) else { continue }
                // A failed call is asked again on the next refresh.
                inst.client.cycleCut(team: t.id, cycle: m.number) { [weak self] cut in
                    DispatchQueue.main.async {
                        guard let self = self, let cut = cut, self.instances.contains(where: { $0 === inst }),
                              inst.takeCycleNotice(key), !Prefs.paused, Prefs.notifyCycles else { return }
                        self.notifyCycleCut(team: t.name, cycle: m.number, cut, from: inst)
                    }
                }
            case .building:
                break
            }
        }
    }

    private func notifyCycleEnding(team: String, cycle: Int, daysLeft: Int, from inst: Instance) {
        let content = UNMutableNotificationContent()
        content.title = String(format: L("⏳ %@ · cycle %ld ends in %@"), team, cycle, days(daysLeft))
        content.body = L("Bets still open at its end are closed by Super Cut.")
        if instances.count > 1 { content.subtitle = inst.config.host }
        let notice: NoticeKind = .cycleEnding
        content.sound = Self.sound(notice)
        content.userInfo = ["url": inst.config.base.appendingPathComponent("flow").absoluteString]
        deliver(content, kind: notice, id: "cycle-ending-\(team)-\(cycle)-\(UUID().uuidString)")
    }

    private func notifyCycleCut(team: String, cycle: Int, _ cut: CycleCut, from inst: Instance) {
        let content = UNMutableNotificationContent()
        content.title = String(format: L("❄️ %@ · cycle %ld ended"), team, cycle)
        content.body = cut.line
        if instances.count > 1 { content.subtitle = inst.config.host }
        let notice: NoticeKind = .cycleCut
        content.sound = Self.sound(notice)
        content.userInfo = ["url": inst.config.base.appendingPathComponent("flow").absoluteString]
        deliver(content, kind: notice, id: "cycle-cut-\(team)-\(cycle)-\(UUID().uuidString)")
    }

    /// The person's own work in the cycle of each team whose tile the menu
    /// shows.
    private func readWork(_ inst: Instance) {
        for (t, _) in cycleMoments(inst, menu: true) {
            inst.client.cycleSummary(team: t.id) { work in
                DispatchQueue.main.async { if let work = work { inst.work[t.id] = work } }
            }
        }
    }

    /// The menu's cards: the person's work in the cycle of the team picked,
    /// whatever its moment; with all of them, of each own team about to end
    /// or in its cooldown.
    private func cycleItems(_ inst: Instance) -> [NSMenuItem] {
        let base = inst.config.base
        // Where each card leads: the bets one owns, every bubble, the
        // sequence of threads, the Brain with the grills.
        let pages: [WorkCard.Kind: String] = [.bets: "inbox", .bubbles: "everything", .threads: "sequence", .grills: "space"]
        let go: (URL) -> Void = { [weak self] url in
            self?.statusItem.menu?.cancelTracking()
            NSWorkspace.shared.open(url)
        }
        return cycleMoments(inst, menu: true).compactMap { t, m in
            guard let found = m.cards(t, work: inst.work[t.id]) else { return nil }
            let model = WorkCardsModel(title: found.title, cards: found.cards.map { c in
                var c = c
                if c.kind == .grills { c.waiting = inst.forYou.count }
                return c
            })
            return viewItem(CycleRowView(model: model, openCard: { go(base.appendingPathComponent(pages[$0] ?? "")) }),
                            height: 140)
        }
    }

    // MARK: Waiting for you

    private func questionsText(_ n: Int) -> String {
        String(format: L("%ld question(s) waiting"), n)
    }

    /// Once per item while it waits: a grill or a Grill Me round needs answers.
    private func notifyForYou(_ item: ForYouItem, from inst: Instance) {
        let content = UNMutableNotificationContent()
        var body = [item.title, questionsText(item.unanswered)].filter { !$0.isEmpty }.joined(separator: "\n")
        if let name = item.fromName {
            content.title = String(format: L("🔥 %@ is grilling you"), name)
            if item.watched { body += " · " + String(format: L("%@'s agent is waiting"), name) }
        } else {
            content.title = L("🔥 A grill waits for your answers")
            if item.watched { body += " · " + L("Your agent is waiting") }
        }
        content.body = body
        if instances.count > 1 { content.subtitle = inst.config.host }
        let notice: NoticeKind = item.fromName == nil ? .grillOwn : .grillFrom
        content.sound = Self.sound(notice)
        content.userInfo = ["url": item.url.isEmpty ? inst.config.base.absoluteString : item.url]
        deliver(content, kind: notice, id: "foryou-\(item.kind)-\(item.id)")
    }

    // MARK: Reports

    private func expiryText(_ r: WaitingReport) -> String {
        guard let at = r.expiresAt else { return "" }
        return String(format: L(" · publishes on its own at %@"), timeFmt.string(from: at))
    }

    /// Once per Report: it waits for answers.
    private func notifyReport(_ r: WaitingReport, from inst: Instance) {
        let content = UNMutableNotificationContent()
        content.title = String(format: L("📝 Your Report for %@ is waiting"), r.day)
        if instances.count > 1 { content.subtitle = inst.config.host }
        let open = r.open.count
        content.body = (open == 0 ? L("Ready to publish") : String(format: L("%ld question(s), %ld required"), open, r.missingRequired.count)) + expiryText(r)
        let notice: NoticeKind = .report
        content.sound = Self.sound(notice)
        // A click answers it in the wizard; the web when it no longer waits.
        content.userInfo = ["url": "\(inst.config.base.absoluteString)/report/\(r.id)", "action": "report",
                            "endpoint": inst.config.endpoint.absoluteString, "report": r.id]
        deliver(content, kind: notice, id: "report-\(r.id)")
    }

    /// The menu's tile for a waiting Report: a click, on its button or
    /// anywhere on it, answers it in the wizard.
    private func reportItem(_ r: WaitingReport, inst: Instance) -> NSMenuItem {
        let open = r.open.count
        let bottom = (open == 0 ? L("Ready to publish") : String(format: L("%ld question(s)"), open)) + expiryText(r)
        let tile = TileView(image: NSImage(named: open == 0 ? "i3d-check" : "i3d-question"),
                            top: String(format: L("Your Report for %@"), r.day), bottom: bottom,
                            button: .init(title: open == 0 ? L("Publish") : L("Answer")) { [weak self] in
                                self?.openWizard(r, inst: inst)
                            },
                            open: { [weak self] in self?.openWizard(r, inst: inst) })
        tile.toolTip = r.summary.isEmpty ? nil : r.summary
        let item = NSMenuItem()
        item.view = tile
        return item
    }

    // MARK: Checkout

    /// Ten minutes before the checkout, once per checkout, when this Mac
    /// collects at it: there is time to say "not today".
    private func warnCheckout(_ inst: Instance) {
        guard MacFacts.collectAuto, let c = inst.checkout, let at = c.nextAt else { return }
        let left = at.timeIntervalSinceNow
        guard left > 0, left <= 10 * 60, inst.takeCheckoutWarning(at), !Prefs.paused, Prefs.notifyReports else { return }
        let content = UNMutableNotificationContent()
        content.title = String(format: L("🕕 Your Report is collected at %@"), timeFmt.string(from: at))
        if instances.count > 1 { content.subtitle = inst.config.host }
        content.body = L("bw drafts it from this Mac's day. Not today? Say so in the menu.")
        let notice: NoticeKind = .report
        content.sound = Self.sound(notice)
        content.userInfo = ["url": "\(inst.config.base.absoluteString)/settings/me"]
        deliver(content, kind: notice, id: "checkout-\(Int(at.timeIntervalSince1970))")
    }

    /// The menu's checkout tile: the alarm clock, when the next collect is (or
    /// that one runs, the clock ringing), and a submenu to collect now, skip
    /// today, and turn collecting here on or off.
    private func checkoutItem(_ inst: Instance) -> NSMenuItem? {
        let auto = MacFacts.collectAuto
        let running = runningCollect
        guard let c = inst.checkout, !c.time.isEmpty || auto || running != nil else { return nil }
        let item = NSMenuItem(title: L("Checkout"), action: nil, keyEquivalent: "")
        let (top, bottom) = CheckoutTile.lines(c, auto: auto, running: running)
        item.view = TileView(image: CheckoutTile.image(size: 28, ringing: running != nil, at: Date().timeIntervalSinceReferenceDate),
                             top: top, bottom: bottom, chevron: true)
        let sub = NSMenu()
        let now = action(running != nil ? L("Collecting…") : L("Collect now"), #selector(collectNow(_:)))
        now.isEnabled = running == nil && BW.installed
        now.representedObject = inst.config.endpoint
        sub.addItem(now)
        if !c.time.isEmpty {
            let skip = check(L("Not today"), #selector(toggleNotToday(_:)), on: c.notToday)
            skip.representedObject = inst.config.endpoint
            sub.addItem(skip)
        }
        sub.addItem(.separator())
        let here = check(L("Collect at checkout on this Mac"), #selector(toggleCollectAuto(_:)), on: auto)
        here.isEnabled = BW.installed
        sub.addItem(here)
        sub.addItem(link(L("My checkout on the web"), "\(inst.config.base.absoluteString)/settings/me"))
        item.submenu = sub
        checkoutMenuItem = item
        return item
    }

    /// The tile's image and lines, as they stand now.
    private func paintCheckout(_ item: NSMenuItem, _ c: CheckoutInfo, running: RunningCollect?) {
        let now = Date()
        let (top, bottom) = CheckoutTile.lines(c, auto: MacFacts.collectAuto, running: running, now: now)
        (item.view as? TileView)?.update(image: CheckoutTile.image(size: 28, ringing: running != nil, at: now.timeIntervalSinceReferenceDate),
                                         top: top, bottom: bottom)
    }

    /// The collect under way on this Mac: the one BubbleBar started, or the
    /// one bw says runs (launchd, the terminal).
    private var runningCollect: RunningCollect? {
        if let r = RunningCollect.read() { return r }
        if let at = collectStarted { return RunningCollect(day: "", started: at) }
        return nil
    }

    /// Every 2 s: whether a collect runs. While one does, the tile rings
    /// (20 frames a second, also while the menu is open); when it ends, the
    /// instance is read again, so its Report shows.
    private func watchCollect() {
        let t = Timer(timeInterval: 2, repeats: true) { [weak self] _ in
            guard let self = self else { return }
            let running = self.runningCollect != nil
            if running && self.ringTimer == nil {
                let ring = Timer(timeInterval: 0.05, repeats: true) { [weak self] _ in self?.ringFrame() }
                RunLoop.main.add(ring, forMode: .common)
                self.ringTimer = ring
            } else if !running, let ring = self.ringTimer {
                ring.invalidate()
                self.ringTimer = nil
                self.ringFrame()
                self.refresh()
            }
        }
        RunLoop.main.add(t, forMode: .common)
    }

    private func ringFrame() {
        guard let item = checkoutMenuItem, item.menu != nil, let c = shown?.checkout else { return }
        paintCheckout(item, c, running: runningCollect)
    }

    /// `bw collect now`, in the background: a collect takes minutes. Its
    /// Report goes to the instance whose tile was used (else the one the menu
    /// shows), not to bw's default login, and comes back as any other,
    /// waiting for answers.
    @objc private func collectNow(_ sender: NSMenuItem) {
        guard runningCollect == nil else { return }
        let endpoint = sender.representedObject as? URL
        guard let inst = instances.first(where: { $0.config.endpoint == endpoint }) ?? shown else { return }
        collectStarted = Date()
        BW.run(["collect", "now"], env: BW.env(for: inst.config), timeout: 20 * 60) { [weak self] status, out in
            guard let self = self else { return }
            self.collectStarted = nil
            if status != 0 {
                NSApp.activate(ignoringOtherApps: true)
                LoginPrompt.tell(L("The collect failed"), String(out.split(separator: "\n").suffix(8).joined(separator: "\n")))
            }
            self.refresh()
        }
    }

    @objc private func toggleNotToday(_ sender: NSMenuItem) {
        guard let endpoint = sender.representedObject as? URL,
              let inst = instances.first(where: { $0.config.endpoint == endpoint }), let c = inst.checkout else { return }
        inst.client.setNotToday(!c.notToday) { [weak self] ok in
            DispatchQueue.main.async { if ok { self?.refresh() } }
        }
    }

    @objc private func toggleCollectAuto(_ sender: NSMenuItem) { setCollectAuto(!MacFacts.collectAuto) }

    /// Installs or removes bw's agent that collects at the checkout.
    private func setCollectAuto(_ on: Bool) {
        guard !settings.collectBusy else { return }
        settings.collectBusy = true
        settings.collectError = ""
        BW.run(on ? ["collect", "schedule", "auto"] : ["collect", "unschedule"]) { [weak self] status, out in
            guard let self = self else { return }
            self.settings.collectBusy = false
            self.settings.collectAuto = MacFacts.collectAuto
            if status != 0 {
                // A bw from before the checkout knows only a fixed time.
                let old = out.contains("the time is HH:MM") && !out.contains("auto")
                if old { self.updater.checkBW(force: true) {} }
                self.settings.collectError = old ? L("This bw is older than the checkout. Update it (Update bw at the top of the menu, or bw update), then try again.")
                    : out.isEmpty ? String(format: L("bw ended with %ld"), Int(status))
                    // The shell's own noise about the terminal is not bw's answer.
                    : String(out.split(separator: "\n").filter { !$0.contains("tcgets") && !$0.contains("tty pgrp") }.joined(separator: "\n").suffix(300))
                if self.settingsWindow?.isVisible != true {
                    NSApp.activate(ignoringOtherApps: true)
                    LoginPrompt.tell(L("bw could not change the collect"), self.settings.collectError)
                }
            }
            self.refresh()
        }
    }

    /// The Report's questions in the wizard, answered and published through
    /// the instance.
    private func openWizard(_ rep: WaitingReport, inst: Instance) {
        let model = WizardModel(rep)
        model.send = { q, a, done in
            inst.client.answer(rep.id, question: q.id, a) { r in
                switch r {
                case .success(let now): onMain { if let now = now { inst.report = now } }; done(now, nil)
                case .failure(let e): done(nil, e.localizedDescription)
                }
            }
        }
        model.publishNow = { [weak self] done in
            inst.client.publish(rep.id) { r in
                switch r {
                case .success(let now): onMain { inst.report = now; self?.updateIcon() }; done(nil)
                case .failure(let e): done(e.localizedDescription)
                }
            }
        }
        model.close = { [weak self] in self?.refresh() }
        WizardWindow.show(model)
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
        guard !Prefs.paused, Prefs.notifyNew else { return }
        let base = inst.config.base.absoluteString
        // With more than one instance, say which one.
        let place = { (ws: WorkspaceBoard) in self.instances.count > 1 ? "\(ws.name) · \(inst.config.host)" : ws.name }
        // The project's mascot, in the mood of its band, when it has one.
        let mascot = { (ws: WorkspaceBoard) in
            ws.mascot[ws.band.rawValue].flatMap { URL(string: base + $0) }
        }
        for (ws, b) in fresh.bubbles {
            notifyNew(.bubble, name: b.name, workspace: place(ws), url: "\(base)/w/\(ws.slug)", image: mascot(ws))
        }
        for (ws, t) in fresh.threads {
            let seq = t.seq.map { "#\($0) " } ?? ""
            notifyNew(.thread, name: "\(seq)\(t.name)", workspace: place(ws), url: "\(base)/w/\(ws.slug)/t/\(t.id)",
                      image: mascot(ws))
        }
    }

    private func notifyNew(_ kind: NewKind, name: String, workspace: String, url: String, image: URL? = nil) {
        let content = UNMutableNotificationContent()
        content.title = kind == .bubble ? L("🫧 New bubble") : L("🧵 New thread")
        content.subtitle = workspace
        content.body = name
        let notice: NoticeKind = kind == .bubble ? .bubble : .thread
        content.sound = Self.sound(notice)
        content.userInfo = ["url": url]
        let id = UUID().uuidString
        guard let image = image, Prefs.image(notice) != "none" else {
            deliver(content, kind: notice, id: id)
            return
        }
        Self.mascotImage(image) { [weak self] img in self?.deliver(content, kind: notice, id: id, image: img) }
    }

    /// A project's mascot, fetched once per address (its files are readable
    /// without a session); nil when it does not load, and the kind's image
    /// is used.
    private static var mascots: [URL: NSImage] = [:]
    private static func mascotImage(_ url: URL, _ done: @escaping (NSImage?) -> Void) {
        if let img = mascots[url] { done(img); return }
        var req = URLRequest(url: url)
        req.timeoutInterval = 8
        URLSession.shared.dataTask(with: req) { data, res, _ in
            let ok = (res as? HTTPURLResponse).map { $0.statusCode == 200 } ?? false
            let img = ok ? data.flatMap(NSImage.init(data:)) : nil
            DispatchQueue.main.async {
                if let img = img { mascots[url] = img }
                done(img)
            }
        }.resume()
    }

    // MARK: Icon

    private func updateIcon() {
        guard let button = statusItem.button else { return }
        // The icon and its count tell about the account the menu shows, so
        // they follow a switch of account. The others still notify, and the
        // tooltip says when one is offline.
        let snap = shown?.view ?? combined
        let state = IconState.from(snap)
        let open = snap.workspaces.flatMap { $0.bubbles }.filter { $0.lifecycle != .closed }
        let rip = open.filter { $0.lifecycle == .rip }.count
        let hot = open.filter { $0.lifecycle == .hot }.count
        // The number counts what the menu lists ("Currently doing" in
        // Settings), in that rule's colour.
        let doing = Doing.current
        let items = doing.items(snap)
        let listed = Prefs.listTodos ? (shown?.openTodos ?? 0) : items.threads.count + items.bubbles.count
        let count = state == .offline ? 0 : listed
        button.image = Self.orbImage(state: state, count: count, badgeColor: doing.badgeColor, colorMode: colorIcon)
        button.contentTintColor = nil   // the image carries its own color / template
        let down = instances.filter { $0 !== shown && $0.snapshot.error != nil }.count
        button.toolTip = Self.tooltip(state: state, rip: rip, hot: hot, error: snap.error)
            + (snap.error == nil && down > 0 ? String(format: L(" · %ld offline"), down) : "")
            + ((shown?.forYou.count ?? 0) > 0 ? String(format: L(" · %ld grill(s) waiting"), shown?.forYou.count ?? 0) : "")
    }

    // MARK: Icon drawing — the brand orb, one variant per state

    /// An 18-high orb: a sheened sphere coloured by state, with a numbered badge
    /// that widens the image for two digits. In monochrome mode it degrades to a
    /// flat template silhouette, the count knocked out of its badge.
    static func orbImage(state: IconState, count: Int, badgeColor: NSColor, colorMode: Bool) -> NSImage {
        let badge = count > 0 ? Badge(count, top: 18) : nil
        let size = NSSize(width: max(22, ceil((badge?.rect.maxX ?? 0) + 1)), height: 18)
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
                badge?.draw(color: badgeColor, knockout: false)
            } else {
                // Monochrome template: alpha is the mask, so draw flat shapes.
                let ink = NSColor.black
                switch state {
                case .producing:
                    ink.setFill(); orbPath.fill()
                case .attention:
                    ink.setFill(); orbPath.fill()
                    // detached dot top-right so it reads as "orb + badge"
                    if badge == nil { NSBezierPath(ovalIn: NSRect(x: 15, y: 12, width: 5, height: 5)).fill() }
                case .calm:
                    let ring = NSBezierPath(ovalIn: orb.insetBy(dx: 1, dy: 1))
                    ring.lineWidth = 2; ink.setStroke(); ring.stroke()
                case .empty, .offline:
                    let ring = NSBezierPath(ovalIn: orb.insetBy(dx: 1, dy: 1))
                    ring.lineWidth = 1.5; ink.withAlphaComponent(0.55).setStroke(); ring.stroke()
                }
                badge?.draw(color: ink, knockout: true)
            }
            return true
        }
        image.isTemplate = !colorMode
        return image
    }

    /// The count on the orb, as a notification badge: a bold pill sized to its
    /// digits, top-right over the orb, with a clear gap cut around it so it
    /// reads on any menu bar.
    struct Badge {
        let text: String
        let rect: NSRect
        private static let font = NSFont.monospacedDigitSystemFont(ofSize: 10, weight: .bold)

        init(_ count: Int, top: CGFloat) {
            text = count > 99 ? "99+" : String(count)
            let w = (text as NSString).size(withAttributes: [.font: Self.font]).width
            let h: CGFloat = 12
            rect = NSRect(x: 9, y: top - h, width: max(h, ceil(w) + 6), height: h)
        }

        /// Knockout: the digits are cut out of the pill (template images, where
        /// only alpha counts); otherwise they are white on `color`.
        func draw(color: NSColor, knockout: Bool) {
            guard let cg = NSGraphicsContext.current?.cgContext else { return }
            let r = rect.height / 2
            cg.saveGState()
            cg.setBlendMode(.clear)
            NSBezierPath(roundedRect: rect.insetBy(dx: -1.5, dy: -1.5), xRadius: r + 1.5, yRadius: r + 1.5).fill()
            cg.setBlendMode(.normal)
            color.setFill()
            NSBezierPath(roundedRect: rect, xRadius: r, yRadius: r).fill()
            if knockout { cg.setBlendMode(.destinationOut) }
            let s = NSAttributedString(string: text, attributes: [
                .font: Self.font, .foregroundColor: knockout ? NSColor.black : NSColor.white,
            ])
            let ts = s.size()
            s.draw(at: NSPoint(x: rect.midX - ts.width / 2, y: rect.midY - ts.height / 2))
            cg.restoreGState()
        }
    }

    private static func tooltip(state: IconState, rip: Int, hot: Int, error: String?) -> String {
        if let error = error { return String(format: L("Bubble Work — offline (%@)"), error) }
        switch state {
        case .attention:
            return String(format: L("Bubble Work — %ld without an owner, needs a decision"), rip) + (hot > 0 ? " · \(hot) 🔥" : "")
        case .producing: return String(format: L("Bubble Work — %ld producing 🔥"), hot)
        case .calm:      return L("Bubble Work — all calm")
        case .empty:     return L("Bubble Work — no open bubbles")
        case .offline:   return L("Bubble Work — offline")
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

    /// Every notification goes out here: as BubbleBar's banner (Banner.swift,
    /// the default style), with the kind's sound played by BubbleBar, or as
    /// macOS's own. The macOS one is still sent, silent, when
    /// BubbleBar's alert style there is None: it lands in Notification Center
    /// without a second banner.
    /// `image` stands in for the kind's own (a project's mascot).
    private func deliver(_ content: UNMutableNotificationContent, kind: NoticeKind, id: String, image: NSImage? = nil) {
        let picture = image ?? Self.noticeImage(kind)
        if let attachment = picture.flatMap({ Self.attachment($0) }) { content.attachments = [attachment] }
        guard Prefs.bannerStyle else {
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: id, content: content, trigger: nil))
            return
        }
        let info = content.userInfo
        banners.show(Banner(kind: kind, title: content.title, subtitle: content.subtitle, body: content.body,
                            image: picture)) { [weak self] in self?.handleNotice(info) }
        playSound(Prefs.sound(kind))
        content.sound = nil
        UNUserNotificationCenter.current().getNotificationSettings { s in
            guard s.alertStyle == .none else { return }
            UNUserNotificationCenter.current().add(UNNotificationRequest(identifier: id, content: content, trigger: nil))
        }
    }

    private let banners = BannerCenter()

    /// What clicking a notification does, macOS's or BubbleBar's: update, or
    /// open its page.
    private func handleNotice(_ info: [AnyHashable: Any]) {
        if info["action"] as? String == "update" {
            installUpdate()
        } else if info["action"] as? String == "report", let e = info["endpoint"] as? String,
                  let inst = instances.first(where: { $0.config.endpoint.absoluteString == e }) {
            // Read it again: the notification may be older than an answer
            // given on the web. Still waiting: the wizard; else its page.
            let page = (info["url"] as? String).flatMap(URL.init(string:))
            inst.client.report { [weak self] rep in
                onMain {
                    if let rep = rep { inst.report = rep }
                    if let rep = rep, rep.waiting, rep.id == info["report"] as? String {
                        self?.openWizard(rep, inst: inst)
                    } else if let page = page {
                        NSWorkspace.shared.open(page)
                    }
                }
            }
        } else if let s = info["url"] as? String, let url = URL(string: s) {
            NSWorkspace.shared.open(url)
        }
    }

    /// The orb on the right of a notification. A still PNG: macOS does not
    /// animate a GIF there (it showed one frame, and another on hover).
    private static func orbAttachment() -> UNNotificationAttachment? {
        attachment(NSImage(named: "bubble") ?? brandOrb(diameter: 128))
    }

    /// A kind of notification's image, as chosen in Settings: its own (the orb
    /// while the bundle has none), the orb, or none.
    /// The image itself: for the attachment, or BubbleBar's own banner.
    static func noticeImage(_ kind: NoticeKind) -> NSImage? {
        let orb = NSImage(named: "bubble") ?? brandOrb(diameter: 128)
        switch Prefs.image(kind) {
        case "none": return nil
        case "classic": return orb
        default: return NSImage(named: kind.imageName) ?? orb
        }
    }

    private static func attachment(_ image: NSImage) -> UNNotificationAttachment? {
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

    /// The instance the menu shows: the one picked in the account submenu, or
    /// the first. All of them are followed (notifications) either way.
    private var shown: Instance? {
        let picked = UserDefaults.standard.string(forKey: "shownEndpoint")
        return instances.first(where: { $0.config.endpoint.absoluteString == picked }) ?? instances.first
    }

    /// The update the menu offers: the real one or, in a debug build, a preview
    /// set with `defaults write mx.cuby.bubblebar.dev previewUpdate v9.9.9` to
    /// see the button (pressing it installs nothing).
    private var offeredUpdate: String? {
        if let up = updater.available { return up.version }
        #if DEBUG
        return UserDefaults.standard.string(forKey: "previewUpdate")
        #else
        return nil
        #endif
    }

    /// The update banner as it stands; nil when there is nothing to offer.
    private func updateBanner() -> NSMenuItem? {
        var version = offeredUpdate, bwFrom = updater.bwFrom
        var installing = updater.installing || updatingBW
        #if DEBUG
        switch previewStep {
        case .bw: version = nil; bwFrom = bwFrom ?? previewHost; installing = true
        case .app: bwFrom = nil; installing = true
        case .done: return nil
        case .none: break
        }
        #endif
        guard version != nil || bwFrom != nil else { return nil }
        return viewItem(UpdateBannerView(version: version, current: AppVersion.display, bwFrom: bwFrom,
                                         installing: installing) { [weak self] in
            // Close the menu first: the confirmation is a modal alert.
            self?.statusItem.menu?.cancelTracking()
            DispatchQueue.main.async { self?.installUpdate() }
        }, height: 58)
    }

    /// Puts the banner as it stands in place of the one shown, while the
    /// menu is open.
    private func refreshBanner() {
        guard let old = bannerItem, let menu = old.menu else { return }
        let i = menu.index(of: old)
        guard i >= 0 else { return }
        menu.removeItem(at: i)
        if let fresh = updateBanner() {
            menu.insertItem(fresh, at: i)
            bannerItem = fresh
        }
    }

    #if DEBUG
    /// Opens the menu where a screenshot sees it (the dev hook and the update
    /// preview). Returns when the menu closes.
    private func popMenu() {
        guard let menu = statusItem.menu, let screen = NSScreen.main else { return }
        menu.popUp(positioning: nil, at: NSPoint(x: screen.frame.maxX - 420, y: screen.frame.maxY - 40), in: nil)
    }

    /// The update preview's steps (dev build): what a person sees, with
    /// nothing installed.
    private enum PreviewStep { case bw, app, done }
    private var previewStep: PreviewStep?
    private var previewHost: String { updater.bwFrom ?? shown?.config.host ?? "bubble.example" }

    /// The update as a person lives it: the same question, the banner while
    /// bw and then BubbleBar download (the menu reopens to show it), and the
    /// restart: the icon leaves and comes back, with no banner.
    private func previewInstall(_ version: String) {
        NSApp.activate(ignoringOtherApps: true)
        let ask = NSAlert()
        ask.icon = NSImage(named: "AppIcon")
        ask.messageText = String(format: L("Update BubbleBar to %@ and bw?"), version)
        ask.informativeText = String(format: L("It downloads from %@, checks it against the instance's checksums and its signature, and restarts BubbleBar."), previewHost)
            + "\n\n" + String(format: L("bw comes from %@, the instance it is logged into, checked against its checksums."), previewHost)
            + "\n\nPreview: nothing is installed."
        ask.addButton(withTitle: L("Update"))
        ask.addButton(withTitle: L("Later"))
        guard ask.runModal() == .alertFirstButtonReturn else { return }

        // Timers in common modes: they fire while the menu is open.
        func after(_ seconds: TimeInterval, _ block: @escaping () -> Void) {
            RunLoop.main.add(Timer(timeInterval: seconds, repeats: false) { _ in block() }, forMode: .common)
        }
        previewStep = .bw
        after(0.3) { [weak self] in self?.popMenu() }
        after(2.8) { [weak self] in self?.previewStep = .app; self?.refreshBanner() }
        after(5.8) { [weak self] in
            guard let self = self else { return }
            // The restart: the menu closes, the icon leaves and comes back.
            self.statusItem.menu?.cancelTracking()
            self.previewStep = .done
            self.statusItem.isVisible = false
            after(1.5) { [weak self] in self?.statusItem.isVisible = true }
        }
    }
    #endif

    func menuNeedsUpdate(_ menu: NSMenu) {
        MenuTip.shared.hideAll()
        menu.removeAllItems()
        menu.minimumWidth = MenuMetrics.width

        // A later BubbleBar or bw, at the very top: above whatever else the menu shows.
        if let banner = updateBanner() {
            menu.addItem(banner)
            bannerItem = banner
        }

        // The header: which BubbleBar this is, and a light for how it is
        // going; what the light means, on hover. Pausing is in Settings.
        let snap = combined
        let led: HeaderView.Light = instances.isEmpty ? .off : snap.error != nil ? .offline : Prefs.paused ? .paused : .connected
        let subtitle = instances.isEmpty ? status
            : snap.error != nil ? L("Offline")
            : Prefs.paused ? String(format: L("Notifications paused · updated %@"), timeFmt.string(from: snap.fetchedAt))
            : String(format: L("Connected · updated %@"), timeFmt.string(from: snap.fetchedAt))
        // Its buttons close the menu first, as its items did.
        let run: (@escaping (AppDelegate) -> Void) -> () -> Void = { act in { [weak self, weak menu] in
            menu?.cancelTracking()
            DispatchQueue.main.async { if let self = self { act(self) } }
        } }
        menu.addItem(viewItem(HeaderView(title: "Bubble Work", version: AppVersion.display, light: led, status: subtitle,
                                         settings: run { $0.openSettings() }, refresh: run { $0.refresh() },
                                         quit: run { $0.quit() }), height: 40))
        menu.addItem(.separator())

        guard let inst = shown else {
            menu.addItem(action(L("Detect sessions"), #selector(detectLoginFromMenu)))
            menu.addItem(action(L("Add session with token…"), #selector(promptLoginFromMenu)))
            footer(menu)
            return
        }

        // The account, as Tailscale shows it: avatar, who, where; its menu
        // switches between the instances followed.
        menu.addItem(accountItem(inst))
        if inst.teams.count > 1 { menu.addItem(teamItem(inst)) }
        cycleItems(inst).forEach(menu.addItem)
        if let rep = inst.report, rep.waiting { menu.addItem(reportItem(rep, inst: inst)) }
        if let co = checkoutItem(inst) { menu.addItem(co) }
        menu.addItem(.separator())

        // The work, in a list with a maximum height: it scrolls instead of
        // making the menu as tall as the screen.
        if let err = inst.snapshot.error {
            menu.addItem(disabled(err))
        } else {
            // The work, in a list with a maximum height: it scrolls instead of
            // making the menu as tall as the screen. Above it, its mode.
            let mode = NSMenuItem()
            mode.view = modeView(inst)
            menu.addItem(mode)
            let item = NSMenuItem()
            item.view = listView(inst)
            menu.addItem(item)
            modeItem = mode
            listItem = item
        }
        footer(menu)
    }

    /// Settings, refresh and quit are the header's buttons; their shortcuts
    /// stay, on hidden items.
    private func footer(_ menu: NSMenu) {
        for (title, sel, key) in [(L("Settings…"), #selector(openSettings), ","), (L("Refresh now"), #selector(refresh), "r"),
                                  (L("Quit"), #selector(quit), "q")] {
            let item = action(title, sel, key: key)
            item.isHidden = true
            item.allowsKeyEquivalentWhenHidden = true
            menu.addItem(item)
        }
        roomy(menu)
    }

    /// The account row and its submenu: every followed instance (a check on
    /// the one shown), the web's settings, log out, add.
    private func accountItem(_ inst: Instance) -> NSMenuItem {
        let item = NSMenuItem(title: inst.who, action: nil, keyEquivalent: "")
        item.view = TileView(image: avatar(inst.who, size: 30), top: inst.who, bottom: inst.config.host, chevron: true)
        let sub = NSMenu()
        for other in instances {
            let row = action("", #selector(showInstance(_:)))
            row.attributedTitle = twoLines(other.who, other.config.host)
            row.image = avatar(other.who, size: 28)
            row.state = other === inst ? .on : .off
            row.representedObject = other.config.endpoint
            sub.addItem(row)
        }
        sub.addItem(.separator())
        sub.addItem(link(L("Account settings…"), "\(inst.config.base.absoluteString)/settings/me"))
        let out = action(L("Log out"), #selector(logout(_:)))
        out.representedObject = inst.config.endpoint
        sub.addItem(out)
        sub.addItem(.separator())
        sub.addItem(disabled(String(format: L("Session: %@"), inst.config.source)))
        sub.addItem(action(L("Add session with token…"), #selector(promptLoginFromMenu)))
        sub.addItem(action(L("Detect sessions"), #selector(detectLoginFromMenu)))
        item.submenu = sub
        return item
    }

    /// The team, as the account above it: which one the menu shows (its
    /// projects, its cycle, the icon's count), switched in its submenu.
    private func teamItem(_ inst: Instance) -> NSMenuItem {
        let (name, detail) = inst.shownTeam.map { ($0.name, teamDetail($0)) }
            ?? (L("All teams"), String(format: L("%ld teams"), inst.teams.count))
        let item = NSMenuItem(title: name, action: nil, keyEquivalent: "")
        item.view = TileView(image: teamAvatar(inst.shownTeam?.name ?? "", size: 30), top: name, bottom: detail, chevron: true)
        let sub = NSMenu()
        let all = action("", #selector(showTeam(_:)))
        all.attributedTitle = twoLines(L("All teams"), String(format: L("%ld teams"), inst.teams.count))
        all.image = teamAvatar("", size: 28)
        all.state = inst.shownTeam == nil ? .on : .off
        all.representedObject = [inst.config.endpoint.absoluteString, ""]
        sub.addItem(all)
        sub.addItem(.separator())
        // Own teams first; the ones a global lead only oversees after them.
        let own = inst.teams.filter { !$0.implicit }, overseen = inst.teams.filter { $0.implicit }
        for (i, group) in [own, overseen].enumerated() where !group.isEmpty {
            if i == 1 {
                if !own.isEmpty { sub.addItem(.separator()) }
                sub.addItem(disabled(L("Overseen as a global lead")))
            }
            for t in group {
                let row = action("", #selector(showTeam(_:)))
                row.attributedTitle = twoLines(t.name, teamDetail(t))
                row.image = teamAvatar(t.name, size: 28)
                row.state = inst.shownTeam?.id == t.id ? .on : .off
                row.representedObject = [inst.config.endpoint.absoluteString, t.id]
                sub.addItem(row)
            }
        }
        sub.addItem(.separator())
        sub.addItem(link(L("Teams settings…"), "\(inst.config.base.absoluteString)/settings/teams"))
        item.submenu = sub
        return item
    }

    /// "Lead · 4 people · cycle 2, 3 days left".
    private func teamDetail(_ t: TeamCycle) -> String {
        var parts = [t.role == "lead" ? L("Lead") : L("Member")]
        if !t.personal { parts.append(t.members == 1 ? L("1 person") : String(format: L("%ld people"), t.members)) }
        if let m = CycleMoment(t) {
            parts.append(m.phase == .cooldown ? String(format: L("cooldown, %@ left"), days(m.daysLeft))
                         : String(format: L("cycle %ld, %@ left"), m.number, days(m.daysLeft)))
        }
        return parts.joined(separator: " · ")
    }

    @objc private func showTeam(_ sender: NSMenuItem) {
        guard let pick = sender.representedObject as? [String], pick.count == 2,
              let inst = instances.first(where: { $0.config.endpoint.absoluteString == pick[0] }) else { return }
        inst.shownTeam = inst.teams.first { $0.id == pick[1] }
        inst.todosRead = false
        updateIcon()
        readWork(inst)
        if Prefs.listTodos { readTodos(inst) }
    }

    @objc private func showInstance(_ sender: NSMenuItem) {
        guard let endpoint = sender.representedObject as? URL else { return }
        UserDefaults.standard.set(endpoint.absoluteString, forKey: "shownEndpoint")
        updateIcon()
        // What it shows now, not what the last poll saw.
        if let inst = shown { refreshInstance(inst) }
    }

    // MARK: The list and its TODOs

    /// The menu's list and its mode switch, while the menu is open: rebuilt
    /// in place when a tick or a read changes them.
    private weak var listItem: NSMenuItem?
    private weak var modeItem: NSMenuItem?
    /// When a `bw collect now` started from the menu began; nil when none runs.
    private var collectStarted: Date?
    private weak var checkoutMenuItem: NSMenuItem?
    private var ringTimer: Timer?
    /// `bw update` from the menu's update button is running.
    private var updatingBW = false
    private weak var bannerItem: NSMenuItem?

    private func modeView(_ inst: Instance) -> NSView {
        let open: Int? = inst.todosRead ? inst.openTodos : nil
        let doing = Doing.current.items(inst.view)
        return viewItem(ListModeView(todos: Prefs.listTodos, threads: doing.threads.count, bubbles: doing.bubbles.count,
                                     open: open) { [weak self] todos in
            Prefs.listTodos = todos
            guard let self = self, let inst = self.shown else { return }
            if todos { self.readTodos(inst) }
            self.rebuildList()
            self.updateIcon()
        }, height: 52).view!
    }

    private func listView(_ inst: Instance) -> WorkListView {
        WorkListView(rows: Prefs.listTodos ? todoRows(inst) : workRows(inst),
                     width: MenuMetrics.width, maxHeight: MenuMetrics.listMax) { url in
            NSWorkspace.shared.open(url)
        }
    }

    /// The list again, where it was scrolled to.
    private func rebuildList() {
        guard let inst = shown else { return }
        if let item = listItem {
            let offset = (item.view as? WorkListView)?.offset ?? 0
            let list = listView(inst)
            item.view = list
            list.offset = offset
        }
        modeItem?.view = modeView(inst)
    }

    /// The checkboxes of the threads "Currently doing" picks, in its order.
    private func readTodos(_ inst: Instance) {
        let ids = Doing.current.items(inst.view).threads.map { $0.1.id }
        inst.client.todos(Array(ids.prefix(100))) { [weak self] threads in
            onMain {
                guard let self = self, let threads = threads, self.instances.contains(where: { $0 === inst }) else { return }
                // A tick on its way keeps what it shows until it lands.
                inst.todos = threads.map { t in
                    guard inst.ticking.contains(t.id), let old = inst.todos.first(where: { $0.id == t.id }) else { return t }
                    return old
                }
                inst.todosRead = true
                if inst === self.shown {
                    if Prefs.listTodos { self.rebuildList() }
                    self.updateIcon()
                }
            }
        }
        if inst.canTick == nil {
            inst.client.ticks { can in onMain {
                inst.canTick = can
                #if DEBUG
                Self.say("\(inst.config.host): can tick \(can)")
                #endif
            } }
        }
    }

    /// TODO mode: per thread its open checkboxes under their headings, then
    /// the ones ticked here lately, crossed. A thread with neither is left out.
    private func todoRows(_ inst: Instance) -> [WorkRow] {
        guard inst.todosRead else { return [WorkRow(kind: .note, title: L("Loading…"), url: nil)] }
        let base = inst.config.base.absoluteString
        let life = Dictionary(inst.view.workspaces.flatMap { $0.threads }.map { ($0.id, $0.lifecycle) }, uniquingKeysWith: { a, _ in a })
        let many = Set(inst.todos.map { $0.slug }).count > 1
        let ticked = inst.ticked
        let canTick = inst.canTick ?? false
        var rows: [WorkRow] = []
        for th in inst.todos {
            let open = th.items.filter { !$0.done }
            let crossed = th.items.filter { $0.done && ticked[th.key($0)] != nil }
            guard !open.isEmpty || !crossed.isEmpty else { continue }
            let url = URL(string: "\(base)/w/\(th.slug)/t/\(th.seq)")
            var row = WorkRow(kind: .todoThread, title: "#\(th.seq) \(th.name)" + (many ? "  ·  \(th.workspaceName)" : ""),
                              url: url, trailing: open.isEmpty ? L("all done") : String(format: L("%ld left"), open.count))
            row.image = life[th.id]?.image
            rows.append(row)
            var heading = ""
            for item in open {
                if !item.heading.isEmpty && item.heading != heading {
                    rows.append(WorkRow(kind: .heading, title: item.heading, url: nil))
                }
                heading = item.heading
                rows.append(todoRow(inst, th, item, url, canTick))
            }
            for item in crossed { rows.append(todoRow(inst, th, item, url, canTick)) }
        }
        if rows.isEmpty { rows.append(WorkRow(kind: .note, title: L("No open TODOs in what you are doing"), url: nil)) }
        return rows
    }

    private func todoRow(_ inst: Instance, _ th: TodoThread, _ item: TodoItem, _ url: URL?, _ canTick: Bool) -> WorkRow {
        WorkRow(kind: .todo, title: item.text, url: url, level: item.level, done: item.done,
                tick: canTick ? { [weak self] in onMain { self?.tick(inst, thread: th.id, index: item.index) } } : nil)
    }

    /// Ticks or unticks one: at once in the list, then in its document. If
    /// the document changed meanwhile, it goes back and the list is read
    /// again. One tick at a time per thread.
    private func tick(_ inst: Instance, thread id: String, index: Int) {
        guard !inst.ticking.contains(id), let ti = inst.todos.firstIndex(where: { $0.id == id }),
              let ii = inst.todos[ti].items.firstIndex(where: { $0.index == index }) else { return }
        let item = inst.todos[ti].items[ii]
        let to = !item.done
        let key = inst.todos[ti].key(item)
        inst.todos[ti].items[ii].done = to
        // A tick done sounds at once, before the instance answers.
        if to, Prefs.tickSound { Self.playDone() }
        inst.remember(tick: key, to)
        inst.ticking.insert(id)
        rebuildList()
        updateIcon()
        inst.client.tick(thread: id, base: inst.todos[ti].hash, index: index, text: item.text, done: to) { [weak self] r in
            onMain {
                #if DEBUG
                Self.say("tick \(id)#\(index) → \(to): \(r)")
                #endif
                inst.ticking.remove(id)
                guard let self = self else { return }
                switch r {
                case .success(let hash):
                    if !hash.isEmpty, let i = inst.todos.firstIndex(where: { $0.id == id }) { inst.todos[i].hash = hash }
                case .failure:
                    if let i = inst.todos.firstIndex(where: { $0.id == id }),
                       let j = inst.todos[i].items.firstIndex(where: { $0.index == index }) {
                        inst.todos[i].items[j].done = !to
                    }
                    inst.remember(tick: key, !to)
                    NSSound.beep()
                    self.readTodos(inst)
                }
                self.rebuildList()
                self.updateIcon()
            }
        }
    }

    /// What the person is currently doing, as Settings says ("Currently
    /// doing"): one list, threads then bubbles or the other way round, the
    /// freshest first; each says its project.
    private func workRows(_ inst: Instance) -> [WorkRow] {
        let base = inst.config.base.absoluteString
        let items = Doing.current.items(inst.view)
        let many = Set(inst.view.workspaces.map { $0.id }).count > 1
        func place(_ ws: WorkspaceBoard) -> String { many ? "  ·  \(ws.name)" : "" }
        let threads: [WorkRow] = items.threads.map { ws, t in
            let seq = t.seq.map { "#\($0) " } ?? ""
            var row = WorkRow(kind: .item, title: "\(seq)\(t.name)\(place(ws))",
                              url: URL(string: "\(base)/w/\(ws.slug)/t/\(t.seq ?? 0)"))
            row.image = t.lifecycle.image
            return row
        }
        let bubbles: [WorkRow] = items.bubbles.map { ws, b in
            var row = WorkRow(kind: .item, title: b.name + place(ws), url: URL(string: "\(base)/w/\(ws.slug)"))
            row.image = b.lifecycle.image
            return row
        }
        func section(_ title: String, _ rows: [WorkRow]) -> [WorkRow] {
            [WorkRow(kind: .project, title: "\(title) · \(rows.count)", url: nil)]
                + (rows.isEmpty ? [WorkRow(kind: .note, title: L("Nothing here"), url: nil)] : rows)
        }
        let t = section(L("Threads"), threads), b = section(L("Bubbles"), bubbles)
        return Prefs.bubblesFirst ? b + t : t + b
    }

    // MARK: Health check

    /// Checks what BubbleBar needs, one line each: every instance answers and
    /// its token reads Reports, notifications are allowed, bw is fine (bw
    /// doctor), the collectors are online and the checkout collect is scheduled.
    private func runHealth() {
        settings.checking = true
        settings.health = []
        var lines: [HealthLine] = []
        let lock = NSLock()
        let group = DispatchGroup()
        func add(_ l: HealthLine) { lock.lock(); lines.append(l); lock.unlock() }

        if instances.isEmpty { add(HealthLine(ok: false, title: L("Not signed in to any instance"))) }
        for inst in instances {
            group.enter()
            inst.client.verify { err in
                if let err = err {
                    add(HealthLine(ok: false, title: String(format: L("%@ does not answer"), inst.config.host), detail: err.localizedDescription))
                    group.leave()
                    return
                }
                add(HealthLine(ok: true, title: String(format: L("%@ answers"), inst.config.host)))
                inst.client.readsReports { ok in
                    add(HealthLine(ok: ok, title: ok ? L("Its token reads your Reports") : L("Its token cannot read Reports"),
                                   detail: ok ? "" : L("It is a lean token: log in with bw login, or make it full in Settings → Agent."),
                                   fix: ok ? "" : L("Open Settings → Agent"),
                                   run: ok ? nil : { NSWorkspace.shared.open(inst.config.base.appendingPathComponent("settings/tokens")) }))
                    group.leave()
                }
            }
            let online = inst.devices.filter { $0.online }.count
            if !inst.devices.isEmpty {
                add(HealthLine(ok: online == inst.devices.count,
                               title: String(format: L("Collectors: %ld of %ld online"), online, inst.devices.count)))
            }
        }

        group.enter()
        UNUserNotificationCenter.current().getNotificationSettings { [weak self] s in
            let ok = s.authorizationStatus == .authorized || s.authorizationStatus == .provisional
            let never = s.authorizationStatus == .notDetermined
            add(HealthLine(ok: ok, title: ok ? L("Notifications are allowed") : L("Notifications are not allowed"),
                           detail: ok ? "" : (never ? L("macOS has not asked yet.") : L("Allow them in System Settings → Notifications → BubbleBar.")),
                           fix: ok ? "" : (never ? L("Allow notifications…") : L("Open Notification Settings")),
                           run: ok ? nil : { never ? self?.askNotifications() : Self.openNotificationSettings() }))
            group.leave()
        }

        group.enter()
        DispatchQueue.global(qos: .userInitiated).async {
            let bw = NSHomeDirectory() + "/.bubble/bin/bw"
            guard FileManager.default.isExecutableFile(atPath: bw) else {
                add(HealthLine(ok: false, title: L("bw is not installed"), fix: L("Show me how"),
                               run: { [model = self.settings] in model.howCLI() }))
                group.leave()
                return
            }
            let p = Process()
            p.executableURL = URL(fileURLWithPath: bw)
            p.arguments = ["doctor"]
            let out = Pipe()
            p.standardOutput = out
            p.standardError = out
            do {
                try p.run()
                p.waitUntilExit()
                let text = String(data: out.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8) ?? ""
                let failed = text.split(separator: "\n").filter { $0.hasPrefix("✗") }.map { String($0.dropFirst(2)) }
                add(HealthLine(ok: p.terminationStatus == 0, title: p.terminationStatus == 0 ? L("bw doctor passes") : L("bw doctor finds problems"),
                               detail: failed.joined(separator: "\n")))
            } catch {
                add(HealthLine(ok: false, title: L("bw doctor did not run"), detail: error.localizedDescription))
            }
            group.leave()
        }

        let at = MacFacts.collectAt, auto = MacFacts.collectAuto
        add(HealthLine(ok: at != nil || auto,
                       title: auto ? L("The collect follows the checkout") : at.map { String(format: L("The checkout collect runs at %@"), $0) } ?? L("The checkout collect is not scheduled"),
                       detail: at == nil && !auto ? L("bw collect schedule auto") : "",
                       fix: at == nil && !auto ? L("How…") : "", run: at == nil && !auto ? { [weak self] in self?.settings.howCollect() } : nil))

        group.notify(queue: .main) { [weak self] in
            self?.settings.health = lines.sorted { !$0.ok && $1.ok }
            self?.settings.checking = false
        }
    }

    // MARK: Notifications

    /// The team's notification sound (Assets/notify.caf). macOS does not reliably
    /// play a custom sound from an app that is not installed in Applications
    /// (the dev build runs from .build/), but it always looks in
    /// ~/Library/Sounds: the sound is placed there as BubbleBar.caf at launch.
    /// A kind of notification's sound, as chosen in Settings (NoticeSound):
    /// nil for "none".
    static func sound(_ kind: NoticeKind) -> UNNotificationSound? {
        let id = Prefs.sound(kind)
        switch id {
        case "none": return nil
        case "system": return .default
        default: return installedSounds[id].map { UNNotificationSound(named: UNNotificationSoundName($0)) } ?? .default
        }
    }

    /// Every BubbleBar sound placed in ~/Library/Sounds, by id, under a name
    /// taken from its content (BubbleBar-<id>-<hash>.caf): macOS caches
    /// notification sounds by name, so a new sound needs a new name. Older
    /// BubbleBar sounds there are removed.
    static let installedSounds: [String: String] = {
        let fm = FileManager.default
        let dir = fm.homeDirectoryForCurrentUser.appendingPathComponent("Library/Sounds")
        try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
        var names: [String: String] = [:]
        for (id, _) in NoticeSound.all {
            guard let src = NoticeSound.file(id), let data = try? Data(contentsOf: src) else { continue }
            let hash = SHA256.hash(data: data).prefix(4).map { String(format: "%02x", $0) }.joined()
            let name = "BubbleBar-\(id)-\(hash).caf"
            let dst = dir.appendingPathComponent(name)
            if !fm.fileExists(atPath: dst.path) {
                do { try fm.copyItem(at: src, to: dst) } catch { NSLog("BubbleBar: could not place a sound: %@", "\(error)"); continue }
            }
            names[id] = name
        }
        let keep = Set(names.values)
        for old in (try? fm.contentsOfDirectory(atPath: dir.path)) ?? []
        where old.hasPrefix("BubbleBar") && old.hasSuffix(".caf") && !keep.contains(old) {
            try? fm.removeItem(at: dir.appendingPathComponent(old))
        }
        return names
    }()

    /// Plays a sound as Settings previews it: BubbleBar's from the bundle.
    private var preview: NSSound?
    /// The TODO tick's sound (notify-done.caf), a little softer than a notice.
    private static let doneSound: NSSound? = NoticeSound.file("done").flatMap { NSSound(contentsOf: $0, byReference: true) }
    static func playDone() {
        guard let s = doneSound else { return }
        s.stop()
        s.volume = 0.7
        s.play()
    }

    func playSound(_ id: String) {
        preview?.stop()
        switch id {
        case "none": preview = nil
        case "system":
            // macOS's notification sound is not a file an app can play: its alert sound stands in.
            preview = nil
            NSSound.beep()
        default:
            preview = NoticeSound.file(id).flatMap { NSSound(contentsOf: $0, byReference: true) }
            preview?.play()
        }
    }

    /// The Notifications pane of System Settings, at BubbleBar when it can.
    static func openNotificationSettings() {
        let id = Bundle.main.bundleIdentifier ?? ""
        let urls = ["x-apple.systempreferences:com.apple.Notifications-Settings.extension?id=\(id)",
                    "x-apple.systempreferences:com.apple.preference.notifications"]
        for s in urls {
            if let u = URL(string: s), NSWorkspace.shared.open(u) { return }
        }
    }

    /// macOS's own prompt, for an app it has not asked about yet; then check again.
    private func askNotifications() {
        UNUserNotificationCenter.current().requestAuthorization(options: [.alert, .sound]) { [weak self] _, _ in
            DispatchQueue.main.async {
                self?.refocusSettings()
                self?.runHealth()
            }
        }
    }

    /// Settings back in front. A menu-bar app is not the active one: when a
    /// system prompt, a notification or an alert takes the focus and goes,
    /// macOS gives it to the app before, and Settings ends up behind it.
    private func refocusSettings() {
        guard let w = settingsWindow, w.isVisible else { return }
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
    }

    /// The Report's questions as they appear, on a sample: the same dialogs
    /// as a real one, and nothing is sent.
    private func tryQuestions() {
        let sample: [String: Any] = [
            "id": "test", "day": L("today"), "status": "waiting",
            "questions": [
                ["id": "q1", "text": L("Is the checkout redesign done, or still in progress?"), "required": true, "recommendation": "b",
                 "why": L("The commit says done, but the thread still has two open boxes."),
                 "choices": [["id": "a", "label": L("Done"), "effect": L("Ticks the two boxes and moves the thread to review")],
                             ["id": "b", "label": L("In progress"), "effect": L("Only the logbook line")]]],
                ["id": "q2", "text": L("Keep the idea about dark mode in the Dump?"), "required": false, "recommendation": "a",
                 "choices": [["id": "a", "label": L("Keep it"), "effect": L("It goes to the Dump")],
                             ["id": "b", "label": L("Drop it"), "effect": L("Nothing is written")]]],
            ],
        ]
        guard let rep = WaitingReport(sample) else { return }
        // The same wizard as a real Report, sending nothing.
        let model = WizardModel(rep, test: true)
        model.close = { [weak self] in self?.refocusSettings() }
        WizardWindow.show(model)
    }

    /// A notification of one kind now, with sample data, through the same
    /// code as the real one: to see how it arrives. Nothing is marked seen.
    private func testNotification(_ kind: NoticeKind) {
        let inst = shown ?? instances.first
        let base = inst?.config.base.absoluteString ?? ""
        let test = "test-\(UUID().uuidString)"
        switch kind {
        case .bubble:
            notifyNew(.bubble, name: L("Sample: onboarding for new teams"), workspace: inst?.config.host ?? "Bubble Work", url: base)
        case .thread:
            notifyNew(.thread, name: "#42 " + L("Sample: the welcome email"), workspace: inst?.config.host ?? "Bubble Work", url: base)
        case .report:
            let expires = Date().addingTimeInterval(2 * 3600)
            let f = DateFormatter()
            f.dateFormat = "yyyy-MM-dd HH:mm:ss.SSS'Z'"
            f.timeZone = TimeZone(identifier: "UTC")
            let day = DateFormatter()
            day.dateFormat = "yyyy-MM-dd"
            if let inst = inst, let r = WaitingReport(["id": test, "day": day.string(from: Date()), "status": "waiting",
                                                        "expires_at": f.string(from: expires), "missing_required": ["q1"],
                                                        "questions": [["id": "q1", "required": true], ["id": "q2"]]]) {
                notifyReport(r, from: inst)
            }
        case .grillFrom, .grillOwn:
            var d: [String: Any] = ["kind": "grill", "id": test, "title": L("Sample: the mascot for Burbujas"),
                                    "url": base, "unanswered": 3, "total": 5, "watched": true]
            if kind == .grillFrom { d["from"] = ["name": "Ana"] }
            if let inst = inst, let item = ForYouItem(d) { notifyForYou(item, from: inst) }
        case .cycleEnding:
            if let inst = inst { notifyCycleEnding(team: L("Sample team"), cycle: 4, daysLeft: 3, from: inst) }
        case .cycleCut:
            if let inst = inst { notifyCycleCut(team: L("Sample team"), cycle: 4, CycleCut(finished: 4, cut: 5), from: inst) }
        case .update:
            notifyUpdate(version: "v9.9.9", host: inst?.config.host ?? "bubble.example", id: test)
        }
        // The banner may take the focus for a moment: keep Settings in front.
        DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { [weak self] in self?.refocusSettings() }
        UNUserNotificationCenter.current().getNotificationSettings { [weak self] s in
            // Not allowed: the health check says how.
            if s.authorizationStatus != .authorized && s.authorizationStatus != .provisional {
                DispatchQueue.main.async { self?.runHealth() }
            }
        }
    }

    // MARK: Settings window

    private var settingsWindow: NSWindow?
    private let settings = SettingsModel()

    private func syncSettings() {
        settings.accounts = instances.map { inst in
            AccountInfo(id: inst.config.endpoint, who: inst.who, host: inst.config.host, source: inst.config.source,
                        online: inst.snapshot.error == nil, devices: inst.devices,
                        webSettings: inst.config.base.appendingPathComponent("settings/me"))
        }
        settings.checkout = shown?.checkout
        if !settings.collectBusy { settings.collectAuto = MacFacts.collectAuto }
    }

    @objc private func openSettings() {
        syncSettings()
        settings.logout = { [weak self] endpoint in
            let item = NSMenuItem(); item.representedObject = endpoint
            self?.logout(item); self?.syncSettings()
        }
        settings.add = { [weak self] in self?.promptLoginFromMenu() }
        settings.detect = { [weak self] in self?.detectLoginFromMenu() }
        settings.refresh = { [weak self] in self?.refresh() }
        settings.loginItemOn = { [weak self] in self?.loginEnabled() ?? false }
        settings.loginItem = { [weak self] on in
            guard let self = self, on != self.loginEnabled() else { return }
            self.toggleLogin()
        }
        settings.howCollect = { [weak self] in
            defer { self?.refocusSettings() }
            LoginPrompt.tell(L("The checkout collect"),
                             L("At the checkout time your instance holds, bw reads what happened on this Mac (git, your AI sessions, the terminal) and an AI drafts your Report. A Mac asleep then collects on waking.\n\nTurn on \"Collect my Report at checkout\" here, or in the terminal:\n    bw collect schedule auto\n\nTo try it without sending anything:\n    bw collect now --dry"))
        }
        settings.howCLI = { [weak self] in
            defer { self?.refocusSettings() }
            let base = self?.shown?.config.base.absoluteString ?? L("https://<your instance>")
            LoginPrompt.tell(L("bw in the terminal"),
                             String(format: L("Install it from your instance:\n    curl -fsSL %@/bw/install | sh\n\nThen:\n    bw login %@\n    bw doctor\n\nWith bw, your agents write threads without spending context (/bubble)."), base, base))
        }
        settings.setCollectAuto = { [weak self] on in self?.setCollectAuto(on) }
        settings.runHealth = { [weak self] in self?.runHealth() }
        settings.testNotification = { [weak self] kind in self?.testNotification(kind) }
        settings.playSound = { [weak self] id in self?.playSound(id) }
        settings.openNotificationSettings = { Self.openNotificationSettings() }
        settings.tryQuestions = { [weak self] in self?.tryQuestions() }
        if settingsWindow == nil { settingsWindow = makeSettingsWindow(settings) }
        NSApp.activate(ignoringOtherApps: true)
        settingsWindow?.center()
        settingsWindow?.makeKeyAndOrderFront(nil)
    }

    func menuWillOpen(_ menu: NSMenu) { refresh() }

    func menuDidClose(_ menu: NSMenu) { MenuTip.shared.hideAll() }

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
        sub.addItem(disabled(String(format: L("Session: %@"), inst.config.source)))
        sub.addItem(.separator())
        sub.addItem(link(L("Open on the web"), inst.config.base.absoluteString))
        let out = action(L("Log out"), #selector(logout(_:)))
        out.representedObject = inst.config.endpoint
        sub.addItem(out)
        item.submenu = sub
        return item
    }

    private func bubbleSubmenu(_ bubble: Bubble, ws: WorkspaceBoard, base: URL) -> NSMenu {
        let sub = NSMenu()
        sub.addItem(link(L("Open on the web"), "\(base.absoluteString)/w/\(ws.slug)"))
        let threads = ws.threads
            .filter { $0.bubbleId == bubble.id && $0.lifecycle != .closed }
            .sorted { ($0.seq ?? 0) < ($1.seq ?? 0) }
        if !threads.isEmpty {
            sub.addItem(.separator())
            for t in threads {
                let seqPart = t.seq.map { "#\($0) " } ?? ""
                let item = link("\(seqPart)\(t.name)", "\(base.absoluteString)/w/\(ws.slug)/t/\(t.id)")
                if let name = t.lifecycle.image, let img = NSImage(named: name)?.copy() as? NSImage {
                    img.size = NSSize(width: 16, height: 16)
                    item.image = img
                }
                sub.addItem(item)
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
        let info = response.notification.request.content.userInfo
        DispatchQueue.main.async { self.handleNotice(info) }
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

/// Runs `block` on the main thread in the run loop's common modes, so it runs
/// while the menu is open too: DispatchQueue.main waits for the menu to close.
func onMain(_ block: @escaping () -> Void) {
    CFRunLoopPerformBlock(CFRunLoopGetMain(), CFRunLoopMode.commonModes.rawValue, block)
    CFRunLoopWakeUp(CFRunLoopGetMain())
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory)
app.run()

