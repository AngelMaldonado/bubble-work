// The work list in the menu: what the person is currently doing, threads and
// bubbles in two sections (or projects and their bubbles), inside a maximum
// height. It scrolls with the trackpad or the wheel, with no scroll
// bar. AppKit rows, so they highlight and open as menu items do.
//
// The row under the pointer is found by asking where the pointer is, not by
// tracking areas: inside a menu, macOS delivers entered/exited events late,
// twice or not at all (Apple Forums 740196, 749138), and rows stayed lit.
// While the menu is open the list looks every 50 ms (a timer in `.common`
// mode: an open menu runs the event-tracking run loop mode).

import AppKit

/// One line of the list: a section's or project's title, a bubble, a thread,
/// an item of the flat list, a note; in TODO mode a thread, a heading and a
/// checkbox.
struct WorkRow {
    enum Kind { case project, bubble, thread, item, note, todoThread, heading, todo }
    let kind: Kind
    let title: String
    let url: URL?
    /// Dim text at the row's right ("5 left").
    var trailing: String? = nil
    /// A checkbox's nesting, and whether it is ticked.
    var level = 0
    var done = false
    /// Ticks or unticks a checkbox; nil: it only opens.
    var tick: (() -> Void)? = nil
    /// Its band's 3D image (Assets), drawn before the title.
    var image: String? = nil

    var height: CGFloat {
        switch kind {
        case .heading: return 20
        default: return WorkListView.rowHeight
        }
    }
}

final class WorkListView: NSView {
    static let rowHeight: CGFloat = 28

    private let scroll = NSScrollView()
    private var rowViews: [RowView] = []
    private var poll: Timer?

    init(rows: [WorkRow], width: CGFloat, maxHeight: CGFloat, open: @escaping (URL) -> Void) {
        let content = rows.reduce(0) { $0 + $1.height } + 8
        let height = min(maxHeight, content)
        super.init(frame: NSRect(x: 0, y: 0, width: width, height: height))
        // As wide as the menu, which native items can make wider than `width`.
        autoresizingMask = [.width]

        // The rows, top to bottom, in a flipped document view.
        let doc = FlippedView(frame: NSRect(x: 0, y: 0, width: width, height: content))
        doc.autoresizingMask = [.width]
        var y: CGFloat = 4
        for row in rows {
            let v = RowView(row: row, frame: NSRect(x: 0, y: y, width: width, height: row.height), open: open)
            v.autoresizingMask = [.width]
            doc.addSubview(v)
            rowViews.append(v)
            y += row.height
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

    /// How far it is scrolled: kept when the list is rebuilt under the pointer.
    var offset: CGFloat {
        get { scroll.contentView.bounds.origin.y }
        set {
            let maxY = max(0, (scroll.documentView?.frame.height ?? 0) - scroll.contentView.bounds.height)
            scroll.contentView.scroll(to: NSPoint(x: 0, y: min(maxY, max(0, newValue))))
            scroll.reflectScrolledClipView(scroll.contentView)
        }
    }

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
    private let trailing = NSTextField(labelWithString: "")
    private let box = NSImageView()
    var highlighted = false { didSet { if highlighted != oldValue { redraw() } } }
    var clickable: Bool {
        (row.kind == .todo && row.tick != nil) || (row.url != nil && [.bubble, .thread, .item, .todoThread, .todo].contains(row.kind))
    }

    init(row: WorkRow, frame: NSRect, open: @escaping (URL) -> Void) {
        self.row = row
        self.open = open
        super.init(frame: frame)
        label.lineBreakMode = .byTruncatingTail
        label.maximumNumberOfLines = 1
        var indent: CGFloat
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
        case .item:
            label.stringValue = row.title
            label.font = .menuFont(ofSize: 13)
            indent = 14
        case .note:
            label.stringValue = row.title
            label.font = .menuFont(ofSize: 12)
            indent = 14
        case .todoThread:
            label.stringValue = row.title
            label.font = .systemFont(ofSize: 13, weight: .medium)
            indent = 14
        case .heading:
            label.stringValue = row.title.uppercased()
            label.font = .systemFont(ofSize: 9.5, weight: .semibold)
            indent = 36
        case .todo:
            // The circle, then the text; a ticked one crossed.
            let x = 34 + CGFloat(row.level) * 14
            box.frame = NSRect(x: x, y: (frame.height - 15) / 2, width: 15, height: 15)
            box.imageScaling = .scaleProportionallyUpOrDown
            addSubview(box)
            indent = x + 21
            if row.done {
                label.attributedStringValue = NSAttributedString(string: row.title, attributes: [
                    .font: NSFont.menuFont(ofSize: 12.5), .strikethroughStyle: NSUnderlineStyle.single.rawValue,
                ])
            } else {
                label.stringValue = row.title
                label.font = .menuFont(ofSize: 12.5)
            }
        }
        // The band's 3D image before the title, in place of its emoji.
        if let name = row.image, let img = NSImage(named: name), [.item, .todoThread].contains(row.kind) {
            let icon = NSImageView(frame: NSRect(x: indent, y: (frame.height - 18) / 2, width: 18, height: 18))
            icon.image = img
            icon.imageScaling = .scaleProportionallyUpOrDown
            addSubview(icon)
            indent += 25
        }
        var room: CGFloat = 12
        if let t = row.trailing {
            trailing.stringValue = t
            trailing.font = .systemFont(ofSize: 11)
            trailing.alignment = .right
            trailing.sizeToFit()
            let w = ceil(trailing.frame.width)
            trailing.frame = NSRect(x: frame.width - w - 14, y: (frame.height - 15) / 2, width: w, height: 15)
            trailing.autoresizingMask = [.minXMargin]
            addSubview(trailing)
            room = w + 22
        }
        label.frame = NSRect(x: indent, y: (frame.height - 17) / 2 - (row.kind == .project ? -3 : row.kind == .heading ? -2 : 0),
                             width: frame.width - indent - room, height: 17)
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
        case .bubble, .item, .todoThread: label.textColor = highlighted ? .white : .labelColor
        case .thread: label.textColor = highlighted ? .white : .secondaryLabelColor
        case .heading: label.textColor = .tertiaryLabelColor
        case .todo:
            label.textColor = highlighted ? .white : row.done ? .tertiaryLabelColor : .labelColor
            let symbol = row.done ? "checkmark.circle.fill" : "circle"
            let img = NSImage(systemSymbolName: symbol, accessibilityDescription: nil)?
                .withSymbolConfiguration(.init(pointSize: 13, weight: .regular))
            box.image = img
            box.contentTintColor = highlighted ? .white
                : row.done ? NSColor.systemGreen.withAlphaComponent(0.8)
                : row.tick == nil ? .tertiaryLabelColor : .secondaryLabelColor
        }
        trailing.textColor = highlighted ? .white : .tertiaryLabelColor
    }

    /// The highlight, inset from the menu's edges and rounded, as a menu item's.
    override func draw(_ dirtyRect: NSRect) {
        guard highlighted else { return }
        NSColor.selectedContentBackgroundColor.setFill()
        NSBezierPath(roundedRect: bounds.insetBy(dx: 5, dy: 0), xRadius: 5, yRadius: 5).fill()
    }

    // Claimed, so the mouse-up comes back to this row inside the menu.
    override func mouseDown(with event: NSEvent) {}

    override func mouseUp(with event: NSEvent) {
        // A checkbox ticks wherever it is clicked, in the background, and the
        // menu stays open; only its thread's header opens the web.
        if row.kind == .todo, let tick = row.tick { tick(); return }
        guard clickable, let url = row.url else { return }
        highlighted = false
        enclosingMenuItem?.menu?.cancelTracking()
        open(url)
    }
}
