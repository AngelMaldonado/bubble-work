// One logged-in Bubble Work instance. BubbleBar keeps every saved login
// running at once: each has its own client, last snapshot and the ids it has
// already announced.

import Foundation

final class Instance {
    let config: BubbleConfig
    let client: BubbleClient
    var snapshot = Snapshot(error: L("Loading…"))
    /// The person's newest Report, when the token reads it.
    var report: WaitingReport?
    /// What waits on the person's answers (grills, Grill Me rounds); empty on
    /// a server without `for_you`.
    var forYou: [ForYouItem] = []
    /// The person's devices, when the token lists them.
    var devices: [DeviceInfo] = []
    /// The person's name, from the instance (people_list), when it has one.
    var name: String?
    /// How to call the person: their name, the login's email, or the host.
    var who: String { name ?? (config.who.isEmpty ? config.host : config.who) }

    private var reportKey: String { "report:\(config.endpoint.absoluteString)" }

    /// True the first time a Report id is seen waiting: notify once per Report,
    /// across restarts.
    func takeNewReport(_ id: String) -> Bool {
        let d = UserDefaults.standard
        if d.string(forKey: reportKey) == id { return false }
        d.set(id, forKey: reportKey)
        return true
    }

    private var forYouKey: String { "foryou:\(config.endpoint.absoluteString)" }

    /// The items not notified yet; all of them are remembered: notify once
    /// per item while it waits, across restarts. What no longer waits is
    /// forgotten, so a later round of questions on it notifies again.
    func takeNewForYou(_ items: [ForYouItem]) -> [ForYouItem] {
        let d = UserDefaults.standard
        let seen = Set(d.stringArray(forKey: forYouKey) ?? [])
        d.set(items.map { $0.key }, forKey: forYouKey)
        return items.filter { !seen.contains($0.key) }
    }

    // Known bubble/thread ids, to spot new ones between polls. Persisted per
    // endpoint so a restart does not re-announce everything; didSeed = there
    // is history, so what is new can be announced.
    private var seenBubbles: Set<String>
    private var seenThreads: Set<String>
    private var didSeed: Bool

    private var bubblesKey: String { "seen:\(config.endpoint.absoluteString):bubbles" }
    private var threadsKey: String { "seen:\(config.endpoint.absoluteString):threads" }

    init(_ config: BubbleConfig) {
        self.config = config
        client = BubbleClient(config)
        let d = UserDefaults.standard
        seenBubbles = Set(d.stringArray(forKey: "seen:\(config.endpoint.absoluteString):bubbles") ?? [])
        seenThreads = Set(d.stringArray(forKey: "seen:\(config.endpoint.absoluteString):threads") ?? [])
        didSeed = !seenBubbles.isEmpty || !seenThreads.isEmpty
    }

    /// Record what this snapshot shows and return what appeared since the
    /// last one. The first snapshot ever seeds silently: a backlog is not news.
    func takeFresh(_ snap: Snapshot) -> (bubbles: [(WorkspaceBoard, Bubble)], threads: [(WorkspaceBoard, WorkThread)]) {
        guard snap.error == nil else { return ([], []) }
        var bubbles: [(WorkspaceBoard, Bubble)] = []
        var threads: [(WorkspaceBoard, WorkThread)] = []
        for ws in snap.workspaces {
            for b in ws.bubbles where !seenBubbles.contains(b.id) { bubbles.append((ws, b)) }
            for t in ws.threads where !seenThreads.contains(t.id) { threads.append((ws, t)) }
        }
        for ws in snap.workspaces {
            ws.bubbles.forEach { seenBubbles.insert($0.id) }
            ws.threads.forEach { seenThreads.insert($0.id) }
        }
        let d = UserDefaults.standard
        d.set(Array(seenBubbles), forKey: bubblesKey)
        d.set(Array(seenThreads), forKey: threadsKey)
        guard didSeed else { didSeed = true; return ([], []) }
        return (bubbles, threads)
    }

    /// On logout: its history goes with it.
    func forget() {
        UserDefaults.standard.removeObject(forKey: reportKey)
        UserDefaults.standard.removeObject(forKey: forYouKey)
        UserDefaults.standard.removeObject(forKey: bubblesKey)
        UserDefaults.standard.removeObject(forKey: threadsKey)
    }
}
