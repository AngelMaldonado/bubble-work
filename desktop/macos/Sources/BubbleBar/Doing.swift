// "Currently doing": what the icon's number counts and the menu lists, as the
// person chose in Settings. Threads and bubbles still open, by one rule:
//   rip     what needs a decision (the 🪦 band)
//   hot     what is producing (the 🔥 band)
//   recent  what was created or touched in the last N days (the board's `at`)
// The freshest first.

import AppKit

enum Doing: String {
    case rip, hot, recent

    static var current: Doing { Doing(rawValue: Prefs.doing) ?? .rip }

    /// The badge's colour: the band's, or the calm one for recent work.
    var badgeColor: NSColor {
        switch self {
        case .rip: return IconState.attention.badgeColor
        case .hot: return IconState.producing.badgeColor
        case .recent: return hex(0x18B78F)
        }
    }

    private func counts(_ life: Lifecycle, _ at: Date?, since: Date) -> Bool {
        guard life != .closed else { return false }
        switch self {
        case .rip: return life == .rip
        case .hot: return life == .hot
        case .recent: return (at ?? .distantPast) >= since
        }
    }

    /// The threads and bubbles of a snapshot this rule picks, freshest first.
    func items(_ snap: Snapshot, now: Date = Date())
        -> (threads: [(WorkspaceBoard, WorkThread)], bubbles: [(WorkspaceBoard, Bubble)]) {
        let since = now.addingTimeInterval(-Double(Prefs.recentDays) * 86_400)
        var threads: [(WorkspaceBoard, WorkThread)] = []
        var bubbles: [(WorkspaceBoard, Bubble)] = []
        for ws in snap.workspaces {
            threads += ws.threads.filter { counts($0.lifecycle, $0.at, since: since) }.map { (ws, $0) }
            bubbles += ws.bubbles.filter { counts($0.lifecycle, $0.at, since: since) }.map { (ws, $0) }
        }
        threads.sort { ($0.1.at ?? .distantPast) > ($1.1.at ?? .distantPast) }
        bubbles.sort { ($0.1.at ?? .distantPast) > ($1.1.at ?? .distantPast) }
        return (threads, bubbles)
    }
}
