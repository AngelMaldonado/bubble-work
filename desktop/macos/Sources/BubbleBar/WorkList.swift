// The work list in the menu: projects, their open bubbles and threads, inside
// a maximum height. It scrolls with the trackpad or the wheel, with no scroll
// bar. AppKit rows, so they highlight and open as menu items do.
//
// The row under the pointer is found by asking where the pointer is, not by
// tracking areas: inside a menu, macOS delivers entered/exited events late,
// twice or not at all (Apple Forums 740196, 749138), and rows stayed lit.
// While the menu is open the list looks every 50 ms (a timer in `.common`
// mode: an open menu runs the event-tracking run loop mode).

import AppKit

/// One line of the list: a project's title, a bubble or one of its threads.
struct WorkRow {
    enum Kind { case project, bubble, thread, note }
    let kind: Kind
    let title: String
    let url: URL?
}

final class WorkListView: NSView {
    static let rowHeight: CGFloat = 24

    private let scroll = NSScrollView()
    private var rowViews: [RowView] = []
    private var poll: Timer?

    init(rows: [WorkRow], width: CGFloat, maxHeight: CGFloat, open: @escaping (URL) -> Void) {
        let content = CGFloat(rows.count) * Self.rowHeight + 8
        let height = min(maxHeight, content)
        super.init(frame: NSRect(x: 0, y: 0, width: width, height: height))
        // As wide as the menu, which native items can make wider than `width`.
        autoresizingMask = [.width]

        // The rows, top to bottom, in a flipped document view.
        let doc = FlippedView(frame: NSRect(x: 0, y: 0, width: width, height: content))
        doc.autoresizingMask = [.width]
        var y: CGFloat = 4
        for row in rows {
            let v = RowView(row: row, frame: NSRect(x: 0, y: y, width: width, height: Self.rowHeight), open: open)
            v.autoresizingMask = [.width]
            doc.addSubview(v)
            rowViews.append(v)
            y += Self.rowHeight
        }
        scroll.frame = bounds
        scroll.autoresizingMask = [.width, .height]
        scroll.drawsBackground = false
        scroll.hasVerticalScroller = false
        scroll.hasHorizontalScroller = false
        scroll.verticalScrollElasticity = .none
        scroll.documentView = doc
        addSubview(scroll)
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    /// The view is in a window only while the menu is open: watch the pointer
    /// then, and start every opening with nothing lit.
    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        poll?.invalidate()
        poll = nil
        rowViews.forEach { $0.highlighted = false }
        guard window != nil else { return }
        let t = Timer(timeInterval: 0.05, repeats: true) { [weak self] _ in self?.follow() }
        RunLoop.main.add(t, forMode: .common)
        poll = t
    }

    /// Lights the row under the pointer, and only that one.
    private func follow() {
        guard let window = window else { return }
        let inWindow = window.convertPoint(fromScreen: NSEvent.mouseLocation)
        let local = convert(inWindow, from: nil)
        var hit: RowView?
        if bounds.contains(local) {
            hit = rowViews.first { $0.clickable && $0.bounds.contains($0.convert(inWindow, from: nil)) }
        }
        for v in rowViews where v.highlighted != (v === hit) { v.highlighted = (v === hit) }
    }
}

/// A document view that lays out from the top.
private final class FlippedView: NSView {
    override var isFlipped: Bool { true }
}

/// A row: a project's title, a bubble, a thread or a note. Bubbles and threads
/// highlight under the pointer, as menu items do, and open on click.
final class RowView: NSView {
    private let row: WorkRow
    private let open: (URL) -> Void
    private let label = NSTextField(labelWithString: "")
    var highlighted = false { didSet { if highlighted != oldValue { redraw() } } }
    var clickable: Bool { row.url != nil && (row.kind == .bubble || row.kind == .thread) }

    init(row: WorkRow, frame: NSRect, open: @escaping (URL) -> Void) {
        self.row = row
        self.open = open
        super.init(frame: frame)
        label.lineBreakMode = .byTruncatingTail
        label.maximumNumberOfLines = 1
        let indent: CGFloat
        switch row.kind {
        case .project:
            label.stringValue = row.title.uppercased()
            label.font = .systemFont(ofSize: 11, weight: .semibold)
            indent = 14
        case .bubble:
            label.stringValue = row.title
            label.font = .menuFont(ofSize: 13)
            indent = 14
        case .thread:
            label.stringValue = row.title
            label.font = .menuFont(ofSize: 12)
            indent = 34
        case .note:
            label.stringValue = row.title
            label.font = .menuFont(ofSize: 12)
            indent = 28
        }
        label.frame = NSRect(x: indent, y: (frame.height - 17) / 2 - (row.kind == .project ? -3 : 0),
                             width: frame.width - indent - 12, height: 17)
        label.autoresizingMask = [.width]
        addSubview(label)
        redraw()
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override var isFlipped: Bool { true }

    private func redraw() {
        needsDisplay = true
        switch row.kind {
        case .project: label.textColor = .secondaryLabelColor
        case .note: label.textColor = .tertiaryLabelColor
        case .bubble: label.textColor = highlighted ? .white : .labelColor
        case .thread: label.textColor = highlighted ? .white : .secondaryLabelColor
        }
    }

    /// The highlight, inset from the menu's edges and rounded, as a menu item's.
    override func draw(_ dirtyRect: NSRect) {
        guard highlighted else { return }
        NSColor.selectedContentBackgroundColor.setFill()
        NSBezierPath(roundedRect: bounds.insetBy(dx: 5, dy: 0), xRadius: 5, yRadius: 5).fill()
    }

    override func mouseUp(with event: NSEvent) {
        guard clickable, let url = row.url else { return }
        highlighted = false
        enclosingMenuItem?.menu?.cancelTracking()
        open(url)
    }
}
