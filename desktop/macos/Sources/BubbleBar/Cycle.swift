// The team's moment in its cycle, as the web app's frame shows it
// (frontend/src/lib/cycle.ts, CycleFrame): its last days are "about to end",
// then comes the cooldown. BubbleBar shows the person's work in the cycle as
// cards, and notifies each team once per cycle: on entering its last days, and
// when Super Cut has closed it. Read from `team_list` and `cycle_cut`; nothing is stored but
// what was already notified.

import SwiftUI

/// A team as `team_list` gives it, with its cycle.
struct TeamCycle {
    let id: String
    let name: String
    /// "lead" or "member": the person's.
    let role: String
    let personal: Bool
    let members: Int
    /// Lead only by being a global lead: a team overseen, not one's own.
    let implicit: Bool
    /// The first cycle's start (UTC midnight), nil without a cycle.
    let start: Date?
    let weeks: Int
    let cooldown: Int
    let endingDays: Int

    init?(_ d: [String: Any]) {
        guard let id = d["id"] as? String, !id.isEmpty else { return nil }
        self.id = id
        name = d["name"] as? String ?? ""
        role = d["role"] as? String ?? ""
        personal = d["personal"] as? Bool ?? false
        members = (d["members"] as? [Any])?.count ?? 0
        implicit = d["implicit"] as? Bool ?? false
        weeks = d["cycle_weeks"] as? Int ?? 0
        cooldown = d["cooldown_weeks"] as? Int ?? 0
        endingDays = d["ending_days"] as? Int ?? 3
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd"
        f.timeZone = TimeZone(identifier: "UTC")
        f.locale = Locale(identifier: "en_US_POSIX")
        start = (d["cycle_start"] as? String).flatMap { f.date(from: String($0.prefix(10))) }
    }
}

/// Where a team is in its cycle at a moment.
struct CycleMoment {
    enum Phase { case building, ending, cooldown }
    let phase: Phase
    /// The cycle's number (a cooldown carries its cycle's).
    let number: Int
    /// Whole days until the period ends, at least 1 while it lasts.
    let daysLeft: Int
    /// How much of the period has gone, 0–1.
    let progress: Double
    /// The cooldown's length in weeks, or the cycle's.
    let weeks: Int
    /// How long the period has run.
    let elapsed: TimeInterval

    private static let day: TimeInterval = 86_400
    private static let week: TimeInterval = 7 * day

    /// The same arithmetic as the web's `cycleNow` and `cyclePhase`. Nil
    /// before the first cycle, or without one.
    init?(_ t: TeamCycle, now: Date = Date()) {
        guard let anchor = t.start, t.weeks >= 1, now >= anchor else { return nil }
        let cool = max(0, t.cooldown)
        let build = Double(t.weeks) * Self.week
        let period = build + Double(cool) * Self.week
        let gone0 = now.timeIntervalSince(anchor)
        let k = floor(gone0 / period)
        let cycleStart = k * period
        let inCooldown = gone0 >= cycleStart + build && cool > 0
        let s = inCooldown ? cycleStart + build : cycleStart
        let len = inCooldown ? cool : t.weeks
        let e = s + Double(len) * Self.week
        let left = e - gone0
        number = Int(k) + 1
        weeks = len
        elapsed = gone0 - s
        progress = min(1, max(0, (gone0 - s) / (e - s)))
        daysLeft = max(1, Int(ceil(left / Self.day)))
        if inCooldown {
            phase = .cooldown
        } else {
            let ending = Double(max(1, t.endingDays)) * Self.day
            phase = left <= ending ? .ending : .building
        }
    }
}

func days(_ n: Int) -> String {
    n == 1 ? L("1 day") : String(format: L("%ld days"), n)
}

/// How a cycle's bets ended, as `cycle_cut` says: finished by a person by
/// its end, against still open then (what Super Cut closed).
struct CycleCut {
    let finished: Int
    let cut: Int

    init(finished: Int, cut: Int) {
        self.finished = finished
        self.cut = cut
    }

    init(_ d: [String: Any]) {
        let bets = (d["stats"] as? [String: Any])?["bets"] as? [String: Any]
        finished = bets?["done"] as? Int ?? 0
        cut = bets?["open"] as? Int ?? 0
    }

    /// "4 of 9 bets finished, 5 cut · the cooldown is in".
    var line: String {
        let bets = finished + cut
        let head = bets == 0 ? L("No bets in this cycle")
            : cut == 0 ? String(format: L("All %ld bets finished"), bets)
            : String(format: L("%ld of %ld bets finished, %ld cut"), finished, bets, cut)
        return head + " · " + L("the cooldown is in")
    }
}

extension BubbleClient {
    /// The person's own work in a team's cycle under way; nil when the call
    /// fails, as on a server older than the tool.
    func cycleSummary(team: String, _ completion: @escaping (CycleWork?) -> Void) {
        call("cycle_summary", ["team": team]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any] else { completion(nil); return }
            completion(CycleWork(d))
        }
    }

    /// The teams the person sees, with their cycles; nil when the call fails.
    func teams(_ completion: @escaping ([TeamCycle]?) -> Void) {
        call("team_list", [:]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any], let list = d["teams"] as? [[String: Any]]
            else { completion(nil); return }
            completion(list.compactMap(TeamCycle.init))
        }
    }

    /// How a team's cycle ended; nil when the call fails, as on a server
    /// older than the tool.
    func cycleCut(team: String, cycle: Int, _ completion: @escaping (CycleCut?) -> Void) {
        call("cycle_cut", ["team": team, "cycle": cycle]) { r in
            guard case .success(let any) = r, let d = any as? [String: Any] else { completion(nil); return }
            completion(CycleCut(d))
        }
    }
}

// MARK: - The menu's row

extension CycleMoment {
    /// The cards for a team: the person's work in this cycle, once read.
    func cards(_ t: TeamCycle, work: CycleWork?) -> WorkCardsModel? {
        guard let w = work, w.cycle == number else { return nil }
        let title = phase == .cooldown ? String(format: L("Your work in cycle %ld"), number) : L("Your work so far")
        return WorkCardsModel(title: t.name + " · " + title, cards: w.cards)
    }
}

/// The person's own work in a cycle (`cycle_summary`): per kind, how many
/// they worked on and how many got done.
struct CycleWork {
    let cycle: Int
    let bets: (worked: Int, done: Int)
    let bubbles: (worked: Int, done: Int)
    let threads: (worked: Int, done: Int)
    let grills: (worked: Int, done: Int)

    init(_ d: [String: Any]) {
        func pair(_ k: String) -> (Int, Int) {
            let v = d[k] as? [String: Any]
            return (v?["worked"] as? Int ?? 0, v?["done"] as? Int ?? 0)
        }
        cycle = d["cycle"] as? Int ?? 0
        bets = pair("bets")
        bubbles = pair("bubbles")
        threads = pair("threads")
        grills = pair("grills")
    }

    var cards: [WorkCard] {
        func card(_ k: WorkCard.Kind, _ v: (worked: Int, done: Int), _ label: String) -> WorkCard {
            WorkCard(kind: k, worked: v.worked, done: String(format: L("%ld done"), v.done), label: label)
        }
        return [card(.bets, bets, L("Bets")), card(.bubbles, bubbles, L("Bubbles")),
                card(.threads, threads, L("Threads")), card(.grills, grills, L("Grills"))]
    }
}

/// A team's cycle as a tile (CycleTile.swift), with the person's work in it.
/// Its line opens Cycles; each card, the web's list of that kind.
struct CycleRowView: View {
    let model: WorkCardsModel
    let openCard: (WorkCard.Kind) -> Void

    var body: some View {
        WorkCards(model: model, openCard: openCard)
            .padding(.horizontal, 14)
            .padding(.vertical, 9)
            .frame(minWidth: MenuMetrics.width, maxWidth: .infinity)
    }
}
