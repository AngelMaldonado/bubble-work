// The checkout: the time the instance holds for collecting the person's
// Report (`checkout_get`), and this Mac's part in it. bw collects
// (`bw collect schedule auto` installs a launchd agent that runs
// `bw collect due` every few minutes); BubbleBar only shows it, warns ten
// minutes before, and turns it on or off by running bw.

import AppKit

struct CheckoutInfo {
    /// "18:30"; empty: no checkout time, nothing is collected by itself.
    let time: String
    /// "you" or "team".
    let from: String
    let tz: String
    let today: String
    let notToday: Bool
    let holiday: Bool
    /// The next checkout; nil with no time.
    let nextAt: Date?
    /// The days owed now, oldest first.
    let due: [String]

    init?(_ d: [String: Any]) {
        guard let time = d["time"] as? String else { return nil }
        self.time = time
        from = d["from"] as? String ?? ""
        tz = d["tz"] as? String ?? ""
        today = d["today"] as? String ?? ""
        notToday = d["not_today"] as? Bool ?? false
        holiday = d["holiday"] as? Bool ?? false
        nextAt = (d["next_at"] as? String).flatMap { ISO8601DateFormatter().date(from: $0) }
        due = d["due"] as? [String] ?? []
    }

    /// The next checkout as the menu says it: "18:30", or "Mon 18:30" when it
    /// is not today.
    func when(now: Date = Date()) -> String {
        guard let at = nextAt else { return time }
        let f = DateFormatter()
        f.dateFormat = Calendar.current.isDate(at, inSameDayAs: now) ? "HH:mm" : "EEE HH:mm"
        return f.string(from: at)
    }
}

extension BubbleClient {
    /// The checkout for this Mac; nil when the call fails, as on a server
    /// older than the tool.
    func checkout(_ completion: @escaping (CheckoutInfo?) -> Void) {
        call("checkout_get", ["host": Self.hostName, "tz": TimeZone.current.identifier]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any] else { completion(nil); return }
            completion(CheckoutInfo(d))
        }
    }

    /// Skips today's checkout, or takes the skip back.
    func setNotToday(_ on: Bool, _ completion: @escaping (Bool) -> Void) {
        call("checkout_set", ["not_today": on]) { r in
            if case .success = r { completion(true) } else { completion(false) }
        }
    }

    /// The name bw sends as the collect's host (Go's os.Hostname, without ".local"): a part
    /// collected here is matched by it.
    static var hostName: String {
        var u = utsname()
        uname(&u)
        let name = withUnsafePointer(to: &u.nodename) {
            $0.withMemoryRebound(to: CChar.self, capacity: Int(_SYS_NAMELEN)) { String(cString: $0) }
        }
        return name.hasSuffix(".local") ? String(name.dropLast(".local".count)) : name
    }
}

/// bw, run through the person's login shell, so it gets their PATH (the AI
/// CLIs a collect drafts with) and writes it into the agent it installs.
enum BW {
    static var path: String { NSHomeDirectory() + "/.bubble/bin/bw" }
    static var installed: Bool { FileManager.default.isExecutableFile(atPath: path) }

    /// The environment that points bw at one instance (`BW_INSTANCE`, its
    /// host[:port]), instead of bw's default login.
    static func env(for config: BubbleConfig) -> [String: String] {
        guard let host = config.endpoint.host else { return [:] }
        return ["BW_INSTANCE": host + (config.endpoint.port.map { ":\($0)" } ?? "")]
    }

    /// Runs `bw <args>` off the main thread, with `env` added to BubbleBar's
    /// environment; the exit status and what it said, back on the main thread.
    /// Killed after `timeout` seconds.
    static func run(_ args: [String], env: [String: String] = [:], timeout: TimeInterval = 60, _ done: @escaping (Int32, String) -> Void) {
        DispatchQueue.global(qos: .userInitiated).async {
            let shell = ProcessInfo.processInfo.environment["SHELL"].flatMap { $0.isEmpty ? nil : $0 } ?? "/bin/zsh"
            let quoted = ([path] + args).map { "'" + $0.replacingOccurrences(of: "'", with: "'\\''") + "'" }.joined(separator: " ")
            let p = Process()
            p.executableURL = URL(fileURLWithPath: shell)
            // -i reads .zshrc, where PATH is usually set; +m leaves job
            // control off, so the shell does not try to take a terminal it
            // inherited (the dev build runs from a tmux pane) and stop there.
            // Nothing waits on input: stdin is empty.
            p.arguments = ["-l", "-i", "+m", "-c", "exec " + quoted]
            if !env.isEmpty {
                p.environment = ProcessInfo.processInfo.environment.merging(env) { _, new in new }
            }
            p.standardInput = FileHandle.nullDevice
            let out = Pipe()
            p.standardOutput = out
            p.standardError = out
            do { try p.run() } catch {
                DispatchQueue.main.async { done(-1, error.localizedDescription) }
                return
            }
            var killed = false
            let killer = DispatchWorkItem { if p.isRunning { killed = true; p.terminate() } }
            DispatchQueue.global().asyncAfter(deadline: .now() + timeout, execute: killer)
            let data = out.fileHandleForReading.readDataToEndOfFile()
            p.waitUntilExit()
            killer.cancel()
            var text = (String(data: data, encoding: .utf8) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            if killed { text = String(format: L("bw did not finish within %ld seconds."), Int(timeout)) }
            let status = killed ? -1 : p.terminationStatus
            DispatchQueue.main.async { done(status, text) }
        }
    }
}

// MARK: - The collect running, whoever started it

/// A collect under way on this Mac: bw writes ~/.bubble/state/collecting.json
/// while `bw collect now` runs (from launchd, the terminal or BubbleBar).
struct RunningCollect: Equatable {
    let day: String
    let started: Date

    /// The one running now; nil when there is none, or the file is a crash's
    /// leftover (its process is gone).
    static func read() -> RunningCollect? {
        let path = NSHomeDirectory() + "/.bubble/state/collecting.json"
        guard let data = FileManager.default.contents(atPath: path),
              let d = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let pid = d["pid"] as? Int, kill(pid_t(pid), 0) == 0 else { return nil }
        let started = (d["started"] as? String).flatMap { ISO8601DateFormatter().date(from: $0) } ?? Date()
        return RunningCollect(day: d["day"] as? String ?? "", started: started)
    }
}

// MARK: - The menu's checkout tile

enum CheckoutTile {
    /// The alarm clock (Assets/i3d-alarm.png); while a collect runs it rings:
    /// a quick wobble, then a rest, as an alarm clock does.
    static func image(size: CGFloat = 30, ringing: Bool = false, at t: TimeInterval = 0) -> NSImage? {
        guard let base = NSImage(named: "i3d-alarm") else { return nil }
        var angle: CGFloat = 0
        if ringing {
            let phase = t.truncatingRemainder(dividingBy: 1.1)
            if phase < 0.6 { angle = CGFloat(sin(phase * 2 * .pi * 6)) * 11 * CGFloat(1 - phase / 0.6) }
        }
        let img = NSImage(size: NSSize(width: size, height: size), flipped: false) { rect in
            let ctx = NSGraphicsContext.current?.cgContext
            ctx?.translateBy(x: rect.midX, y: rect.midY)
            ctx?.rotate(by: angle * .pi / 180)
            ctx?.translateBy(x: -rect.midX, y: -rect.midY)
            base.draw(in: rect.insetBy(dx: 1.5, dy: 1.5))
            return true
        }
        return img
    }

    /// The tile's two lines.
    static func lines(_ c: CheckoutInfo, auto: Bool, running: RunningCollect?, now: Date = Date()) -> (String, String) {
        if let r = running {
            let s = max(0, Int(now.timeIntervalSince(r.started)))
            return (L("Collecting your Report…"),
                    String(format: L("%@ · %ld:%02ld · an AI drafts it on this Mac"), r.day.isEmpty ? c.today : r.day, s / 60, s % 60))
        }
        if c.time.isEmpty {
            return (L("No checkout time"), L("Set yours in the web, or a lead sets the team's"))
        }
        if c.notToday || c.holiday {
            return (c.holiday ? L("A holiday today") : L("Not today"), String(format: L("Next Report %@"), c.when(now: now)))
        }
        guard auto else {
            return (String(format: L("Checkout at %@"), c.when(now: now)), L("This Mac does not collect at it"))
        }
        return (String(format: L("Report at %@"), c.when(now: now)), until(c.nextAt, now: now))
    }

    /// "In 2 h 10 min · on this Mac".
    static func until(_ at: Date?, now: Date) -> String {
        guard let at = at else { return L("Collects on this Mac") }
        let m = max(0, Int(at.timeIntervalSince(now) / 60))
        let left = m < 60 ? String(format: L("in %ld min"), m) : m < 24 * 60
            ? String(format: L("in %ld h %ld min"), m / 60, m % 60) : String(format: L("in %ld days"), m / (24 * 60))
        return String(format: L("%@ · collects on this Mac"), left)
    }
}
