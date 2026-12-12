// Keeping BubbleBar as new as the instances it follows.
//
// An instance embeds the BubbleBar built with it (/bw/BubbleBar.zip), lists its
// SHA-256 in /bw/SHA256SUMS (the files the installer and `bw update` verify)
// and its version in /bw/versions.json. BubbleBar's version is its own
// (desktop/macos/VERSION), apart from the server's. So the update needs no
// feed or key of its own: when a followed instance serves a later BubbleBar,
// the menu offers it; the download must match its checksum and pass
// `codesign --verify` before it replaces anything, and then BubbleBar restarts.
//
// Only versions compare (vX.Y.Z): anything else is never offered anything.
//
// bw is kept along: `bw update` replaces ~/.bubble/bin/bw whenever it differs
// from what bw's own instance serves (its SHA-256 in that SHA256SUMS), so the
// check here is the same comparison, and the menu's button runs `bw update`.

import AppKit
import CryptoKit
import Foundation

enum AppVersion {
    /// This app's version, stamped into Info.plist by build.sh.
    static let current: String = Bundle.main.object(forInfoDictionaryKey: "BubbleWorkVersion") as? String ?? "dev"

    /// What the menu shows: the release or, for a dev build (no release
    /// stamped, so it is never offered one), the sources' version and "dev".
    static let display: String = current != "dev" ? current
        : (Bundle.main.object(forInfoDictionaryKey: "BubbleBarSourceVersion") as? String).map { "\($0) dev" } ?? "dev"

    /// Whether `latest` is a later release than `current`. False at any
    /// doubt: a notice for an update that does not exist teaches people to
    /// ignore the one that does (internal/release.Newer says the same).
    static func newer(_ current: String, _ latest: String) -> Bool {
        guard let a = parse(current), let b = parse(latest) else { return false }
        for i in 0..<3 where a[i] != b[i] { return b[i] > a[i] }
        return false
    }

    static func parse(_ v: String) -> [Int]? {
        let s = v.trimmingCharacters(in: .whitespaces)
        guard s.hasPrefix("v") else { return nil }
        let parts = s.dropFirst().split(separator: ".", omittingEmptySubsequences: false)
        guard parts.count == 3 else { return nil }
        let nums = parts.compactMap { p -> Int? in
            !p.isEmpty && p.allSatisfy({ $0.isASCII && $0.isNumber }) ? Int(p) : nil
        }
        return nums.count == 3 ? nums : nil
    }
}

struct AvailableUpdate {
    let version: String
    /// The instance it comes from: scheme://host[:port].
    let base: URL
    var host: String { base.host.map { h in h + (base.port.map { ":\($0)" } ?? "") } ?? base.absoluteString }
}

enum UpdateError: LocalizedError {
    case noPackage(String)
    case checksum
    case signature
    case notWritable(String)
    case unexpected(String)

    var errorDescription: String? {
        switch self {
        case .noPackage(let host): return String(format: L("%@ does not serve BubbleBar."), host)
        case .checksum: return L("The download does not match its checksum: nothing was replaced.")
        case .signature: return L("The download's signature does not verify: nothing was replaced.")
        case .notWritable(let path): return String(format: L("BubbleBar cannot replace itself in %@."), path)
        case .unexpected(let what): return what
        }
    }
}

final class Updater {
    /// The newest BubbleBar a followed instance serves, later than this one.
    private(set) var available: AvailableUpdate?
    /// The instance bw is logged into, when it serves a bw other than the
    /// installed one: `bw update` would replace it.
    private(set) var bwFrom: String?
    private var bwChecked: Date?
    private(set) var installing = false
    private var checking = false
    private var lastCheck: Date?
    /// A forced check asked for while another ran: the instances to ask
    /// right after it. At launch each saved instance is added (and forces a
    /// check) one after the other; dropping these asked only the first.
    private var recheck: [URL]?
    /// Releases are rare and the check is two small requests per instance.
    static let interval: TimeInterval = 6 * 3600

    /// Ask every followed instance which BubbleBar it serves. Throttled
    /// unless `force`; `done` runs on the main thread when there is an answer.
    func check(_ bases: [URL], force: Bool = false, done: @escaping () -> Void) {
        // Nothing to ask (yet) is not a check: an instance added later is asked at once.
        guard AppVersion.parse(AppVersion.current) != nil, !bases.isEmpty, !installing else { return }
        if checking {
            if force { recheck = bases }
            return
        }
        if !force, let last = lastCheck, Date().timeIntervalSince(last) < Self.interval { return }
        checking = true
        lastCheck = Date()
        let current = AppVersion.current
        DispatchQueue.global(qos: .utility).async {
            var best: AvailableUpdate?
            for base in Set(bases) {
                guard let data = try? Self.get(base.appendingPathComponent("bw/versions.json"), timeout: 15),
                      let json = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
                      let v = json["bubblebar"] as? String,
                      AppVersion.newer(current, v),
                      best.map({ AppVersion.newer($0.version, v) }) ?? true,
                      (try? Self.packageSum(base)) != nil
                else { continue }
                best = AvailableUpdate(version: v, base: base)
            }
            DispatchQueue.main.async {
                self.checking = false
                self.available = best
                done()
                if let again = self.recheck {
                    self.recheck = nil
                    self.check(again, force: true, done: done)
                }
            }
        }
    }

    /// Whether bw's instance serves another bw than ~/.bubble/bin/bw. Throttled
    /// as the app's check unless `force`; also in a dev build.
    func checkBW(force: Bool = false, done: @escaping () -> Void) {
        if !force, let last = bwChecked, Date().timeIntervalSince(last) < Self.interval { return }
        bwChecked = Date()
        DispatchQueue.global(qos: .utility).async {
            let from = Self.bwStale()
            DispatchQueue.main.async {
                self.bwFrom = from
                done()
            }
        }
    }

    /// `bw update`; `done` on the main thread with its error, if any.
    func updateBW(done: @escaping (String?) -> Void) {
        BW.run(["update"], timeout: 180) { [weak self] status, out in
            if status == 0 { self?.bwFrom = nil }
            done(status == 0 ? nil : (out.isEmpty ? String(format: L("bw ended with %ld"), Int(status)) : String(out.suffix(300))))
        }
    }

    private static func bwStale() -> String? {
        let fm = FileManager.default
        let bin = fm.homeDirectoryForCurrentUser.appendingPathComponent(".bubble/bin/bw")
        let logins = fm.homeDirectoryForCurrentUser.appendingPathComponent(".bubble/login.json")
        guard fm.isExecutableFile(atPath: bin.path),
              let data = try? Data(contentsOf: logins),
              let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
              let endpoint = (root["default"] as? String) ?? ((root["logins"] as? [[String: Any]])?.first?["endpoint"] as? String),
              let url = URL(string: endpoint), let host = url.host,
              let base = URL(string: "\(url.scheme ?? "https")://\(host)\(url.port.map { ":\($0)" } ?? "")"),
              let sums = try? get(base.appendingPathComponent("bw/SHA256SUMS"), timeout: 15),
              let mine = try? Data(contentsOf: bin)
        else { return nil }
        #if arch(arm64)
        let name = "bw-darwin-arm64"
        #else
        let name = "bw-darwin-amd64"
        #endif
        var want: String?
        for line in String(decoding: sums, as: UTF8.self).split(separator: "\n") {
            let f = line.split(whereSeparator: { $0 == " " || $0 == "\t" })
            if f.count == 2, f[1] == name { want = String(f[0]).lowercased() }
        }
        guard let want = want else { return nil }
        let got = SHA256.hash(data: mine).map { String(format: "%02x", $0) }.joined()
        return got == want ? nil : base.host.map { h in h + (base.port.map { ":\($0)" } ?? "") }
    }

    /// Download, verify and put the new BubbleBar where this one is. `done`
    /// runs on the main thread; on success the caller relaunches.
    func install(_ up: AvailableUpdate, done: @escaping (Error?) -> Void) {
        guard !installing else { return }
        installing = true
        DispatchQueue.global(qos: .userInitiated).async {
            let result: Error?
            do {
                try Self.replace(with: up)
                result = nil
            } catch {
                result = error
            }
            DispatchQueue.main.async {
                self.installing = false
                done(result)
            }
        }
    }

    /// Start the new copy once this one has quit, and quit.
    static func relaunch() {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/sh")
        p.arguments = ["-c", "/bin/sleep 1; /usr/bin/open \"$0\"", Bundle.main.bundleURL.path]
        try? p.run()
        NSApp.terminate(nil)
    }

    // MARK: The work, off the main thread

    private static func replace(with up: AvailableUpdate) throws {
        let fm = FileManager.default
        let current = Bundle.main.bundleURL
        let parent = current.deletingLastPathComponent()
        guard fm.isWritableFile(atPath: parent.path) else { throw UpdateError.notWritable(parent.path) }

        let want = try packageSum(up.base)
        let zip = try get(up.base.appendingPathComponent("bw/BubbleBar.zip"), timeout: 300)
        let got = SHA256.hash(data: zip).map { String(format: "%02x", $0) }.joined()
        guard got == want else { throw UpdateError.checksum }

        // Staged on the same volume as the app, so the swap is a rename.
        let stage = try fm.url(for: .itemReplacementDirectory, in: .userDomainMask, appropriateFor: current, create: true)
        defer { try? fm.removeItem(at: stage) }
        let zipURL = stage.appendingPathComponent("BubbleBar.zip")
        try zip.write(to: zipURL)
        let out = stage.appendingPathComponent("out")
        try run("/usr/bin/ditto", ["-x", "-k", zipURL.path, out.path])
        let fresh = out.appendingPathComponent("BubbleBar.app")
        guard fm.fileExists(atPath: fresh.appendingPathComponent("Contents/Info.plist").path) else {
            throw UpdateError.unexpected(L("The download has no BubbleBar.app inside."))
        }
        do { try run("/usr/bin/codesign", ["--verify", "--deep", "--strict", fresh.path]) } catch { throw UpdateError.signature }

        _ = try fm.replaceItemAt(current, withItemAt: fresh)
    }

    /// BubbleBar.zip's SHA-256, as the instance lists it.
    private static func packageSum(_ base: URL) throws -> String {
        let sums = String(decoding: try get(base.appendingPathComponent("bw/SHA256SUMS"), timeout: 15), as: UTF8.self)
        for line in sums.split(separator: "\n") {
            let f = line.split(whereSeparator: { $0 == " " || $0 == "\t" })
            if f.count == 2, f[1] == "BubbleBar.zip" { return String(f[0]).lowercased() }
        }
        throw UpdateError.noPackage(base.host ?? base.absoluteString)
    }

    private static func get(_ url: URL, timeout: TimeInterval) throws -> Data {
        var req = URLRequest(url: url, cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: timeout)
        req.setValue("BubbleBar/\(AppVersion.current)", forHTTPHeaderField: "User-Agent")
        let sem = DispatchSemaphore(value: 0)
        var result: Result<Data, Error> = .failure(UpdateError.unexpected(L("no data")))
        URLSession.shared.dataTask(with: req) { data, res, err in
            if let err = err {
                result = .failure(err)
            } else if let http = res as? HTTPURLResponse, http.statusCode != 200 {
                result = .failure(UpdateError.unexpected(String(format: L("%@ answered %ld"), url.absoluteString, http.statusCode)))
            } else {
                result = .success(data ?? Data())
            }
            sem.signal()
        }.resume()
        sem.wait()
        return try result.get()
    }

    private static func run(_ tool: String, _ args: [String]) throws {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: tool)
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        try p.run()
        p.waitUntilExit()
        if p.terminationStatus != 0 {
            throw UpdateError.unexpected(String(format: L("%@ failed (%d)"), tool, p.terminationStatus))
        }
    }
}
