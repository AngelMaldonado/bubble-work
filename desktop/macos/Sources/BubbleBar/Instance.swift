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
    /// The person's teams with their cycles (`team_list`).
    var teams: [TeamCycle] = []
    /// The checkboxes of the threads "Currently doing" picks (TODO mode).
    var todos: [TodoThread] = []
    /// Whether they have been read since the list's threads last changed.
    var todosRead = false
    /// Whether this token may tick them; nil until asked.
    var canTick: Bool?
    /// The threads with a tick on its way: one at a time each.
    var ticking: Set<String> = []
    /// The person's own work in each team's cycle under way, by team id
    /// (`cycle_summary`), for the teams whose tile the menu shows.
    var work: [String: CycleWork] = [:]
    /// The checkout the instance holds for this Mac; nil on a server without it.
    var checkout: CheckoutInfo?

    private var teamKey: String { "team:\(config.endpoint.absoluteString)" }

    /// The team the menu shows, picked in its team submenu; nil is all of
    /// them (also when the picked one is gone).
    var shownTeam: TeamCycle? {
        get {
            guard let id = UserDefaults.standard.string(forKey: teamKey) else { return nil }
            return teams.first { $0.id == id }
        }
        set { UserDefaults.standard.set(newValue?.id, forKey: teamKey) }
    }

    /// The snapshot as the menu and the icon show it: the shown team's
    /// projects, or all of them. Notifications still follow every team.
    var view: Snapshot {
        guard let t = shownTeam else { return snapshot }
        var s = snapshot
        s.workspaces = s.workspaces.filter { $0.team == t.id }
        return s
    }
    /// The person's devices, when the token lists them.
    var devices: [DeviceInfo] = []
    /// The person's name, from the instance (people_list), when it has one.
    var name: String?
    /// How to call the person: their name, the login's email, or the host.
    var who: String { name ?? (config.who.isEmpty ? config.host : config.who) }

    private var reportKey: String { "report:\(config.endpoint.absoluteString)" }
    private var checkoutKey: String { "checkout:\(config.endpoint.absoluteString)" }

    /// True the first time a checkout is seen ten minutes away: warn once per
    /// checkout, across restarts.
    func takeCheckoutWarning(_ at: Date) -> Bool {
        let d = UserDefaults.standard, id = "\(Int(at.timeIntervalSince1970))"
        if d.string(forKey: checkoutKey) == id { return false }
        d.set(id, forKey: checkoutKey)
        return true
    }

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

    private var cyclesKey: String { "cycles:\(config.endpoint.absoluteString)" }

    /// Whether a cycle's moment ("ending:<team>:<n>", "cut:<team>:<n>") was
    /// already notified.
    func cycleNoticed(_ key: String) -> Bool {
        (UserDefaults.standard.stringArray(forKey: cyclesKey) ?? []).contains(key)
    }

    /// True the first time: notify once per team, cycle and moment, across
    /// restarts. The newest few are remembered.
    func takeCycleNotice(_ key: String) -> Bool {
        let d = UserDefaults.standard
        var seen = d.stringArray(forKey: cyclesKey) ?? []
        if seen.contains(key) { return false }
        seen.append(key)
        d.set(Array(seen.suffix(64)), forKey: cyclesKey)
        return true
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
        UserDefaults.standard.removeObject(forKey: cyclesKey)
        UserDefaults.standard.removeObject(forKey: teamKey)
        forgetTicks()
        UserDefaults.standard.removeObject(forKey: bubblesKey)
        UserDefaults.standard.removeObject(forKey: threadsKey)
    }
}
