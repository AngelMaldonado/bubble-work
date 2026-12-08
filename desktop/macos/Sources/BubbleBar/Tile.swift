// A menu tile: a 3D image, two lines centred on it, and at the right a
// button or the submenu's chevron. Drawn by hand, as a native item with a
// two-line title does not keep its text centred on its image.

import AppKit

final class TileView: NSView {
    static let height: CGFloat = 46

    /// What the button at the right says and does; the menu closes first.
    struct Button {
        let title: String
        let action: () -> Void
    }

    private let icon = NSImageView()
    private let top = NSTextField(labelWithString: "")
    private let bottom = NSTextField(labelWithString: "")
    private let chevron = NSImageView()
    private let button: Button?
    private var pill: Pill?
    private let open: (() -> Void)?
    private var poll: Timer?
    private var highlighted = false { didSet { if highlighted != oldValue { restyle() } } }

    private static let iconSize: CGFloat = 28
    private static let textX: CGFloat = 14 + iconSize + 10
    private static let buttonFont = NSFont.systemFont(ofSize: 12, weight: .semibold)

    /// `open`: what a click on the tile (not its button) does; `chevron`:
    /// whether it has a submenu, which opens on hover as a native item's.
    init(image: NSImage?, top: String, bottom: String, button: Button? = nil, chevron: Bool = false,
         open: (() -> Void)? = nil) {
        self.button = button
        self.open = open
        super.init(frame: NSRect(x: 0, y: 0, width: MenuMetrics.width, height: Self.height))
        autoresizingMask = [.width]

        icon.imageScaling = .scaleProportionallyUpOrDown
        addSubview(icon)
        for (label, font) in [(self.top, NSFont.menuFont(ofSize: 13)), (self.bottom, NSFont.menuFont(ofSize: 11.5))] {
            label.font = font
            label.lineBreakMode = .byTruncatingTail
            label.maximumNumberOfLines = 1
            label.cell?.truncatesLastVisibleLine = true
            addSubview(label)
        }
        if chevron {
            self.chevron.image = NSImage(systemSymbolName: "chevron.right", accessibilityDescription: nil)?
                .withSymbolConfiguration(.init(pointSize: 11, weight: .semibold))
            addSubview(self.chevron)
        }
        if let b = button {
            let p = Pill(title: b.title, font: Self.buttonFont) { [weak self] in self?.fire(b.action) }
            addSubview(p)
            pill = p
        }
        update(image: image, top: top, bottom: bottom)
        // As wide as its text needs, so the menu grows rather than cutting it.
        let text = max(self.top.intrinsicContentSize.width, self.bottom.intrinsicContentSize.width)
        frame.size.width = max(MenuMetrics.width, ceil(Self.textX + text + trailingRoom + 16))
        restyle()
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    /// New image and lines, as the checkout's ringing clock and its count.
    func update(image: NSImage?, top: String, bottom: String) {
        icon.image = image
        self.top.stringValue = top
        self.bottom.stringValue = bottom
        needsLayout = true
    }

    private var buttonSize: NSSize {
        guard let b = button else { return .zero }
        let w = (b.title as NSString).size(withAttributes: [.font: Self.buttonFont]).width
        return NSSize(width: ceil(w) + 22, height: 24)
    }

    private var trailingRoom: CGFloat {
        (button != nil ? buttonSize.width + 10 : 0) + (chevron.image != nil ? 22 : 0) + 6
    }

    override var isFlipped: Bool { true }

    override func layout() {
        super.layout()
        let h = bounds.height
        icon.frame = NSRect(x: 14, y: (h - Self.iconSize) / 2, width: Self.iconSize, height: Self.iconSize)
        // The two lines as one block, centred on the image.
        let th = ceil(top.intrinsicContentSize.height), bh = ceil(bottom.intrinsicContentSize.height)
        let y0 = floor((h - th - bh - 1) / 2)
        let w = bounds.width - Self.textX - trailingRoom - 4
        top.frame = NSRect(x: Self.textX, y: y0, width: w, height: th)
        bottom.frame = NSRect(x: Self.textX, y: y0 + th + 1, width: w, height: bh)
        var right = bounds.width - 14
        if chevron.image != nil {
            chevron.frame = NSRect(x: right - 10, y: (h - 14) / 2, width: 10, height: 14)
            right -= 22
        }
        if let p = pill {
            let s = buttonSize
            p.frame = NSRect(x: right - s.width, y: (h - s.height) / 2, width: s.width, height: s.height)
        }
    }

    private func restyle() {
        top.textColor = highlighted ? .white : .labelColor
        bottom.textColor = highlighted ? NSColor.white.withAlphaComponent(0.85) : .secondaryLabelColor
        chevron.contentTintColor = highlighted ? .white : .secondaryLabelColor
        pill?.lit = highlighted
        needsDisplay = true
    }

    /// The highlight, as a menu item's.
    override func draw(_ dirtyRect: NSRect) {
        guard highlighted else { return }
        NSColor.selectedContentBackgroundColor.setFill()
        NSBezierPath(roundedRect: bounds.insetBy(dx: 5, dy: 0), xRadius: 5, yRadius: 5).fill()
    }

    /// The view is in a window only while the menu is open: follow the
    /// pointer then, as a list row does (tracking areas in menus are not
    /// reliable), and start every opening unlit.
    override func viewDidMoveToWindow() {
        super.viewDidMoveToWindow()
        poll?.invalidate()
        poll = nil
        highlighted = false
        guard window != nil else { return }
        let t = Timer(timeInterval: 0.05, repeats: true) { [weak self] _ in self?.follow() }
        RunLoop.main.add(t, forMode: .common)
        poll = t
    }

    /// The pointer in this view. Inside a menu, an event's locationInWindow
    /// can be in another window's coordinates: the screen's is the truth.
    private var pointer: NSPoint? {
        guard let window = window else { return nil }
        return convert(window.convertPoint(fromScreen: NSEvent.mouseLocation), from: nil)
    }

    private func follow() {
        guard let p = pointer else { return }
        // With a submenu open, the tile stays lit, as a native item does.
        highlighted = bounds.contains(p) || (chevron.image != nil && enclosingMenuItem?.isHighlighted == true
            && enclosingMenuItem?.submenu?.highlightedItem != nil)
    }

    // Claimed, so the mouse-up comes back to this tile inside the menu. A
    // click on the button never reaches here: AppKit gives it to the button.
    override func mouseDown(with event: NSEvent) {}

    override func mouseUp(with event: NSEvent) {
        if let open = open { fire(open) }
    }

    /// Closes the menu, then acts.
    private func fire(_ act: @escaping () -> Void) {
        highlighted = false
        enclosingMenuItem?.menu?.cancelTracking()
        DispatchQueue.main.async { act() }
    }
}

/// The tile's button: a capsule in the accent colour, white on a lit tile.
/// A view of its own, so the click is routed to it by AppKit's hit test
/// rather than by coordinates worked out here.
private final class Pill: NSView {
    private let title: String
    private let font: NSFont
    private let action: () -> Void
    var lit = false { didSet { if lit != oldValue { needsDisplay = true } } }

    init(title: String, font: NSFont, action: @escaping () -> Void) {
        self.title = title
        self.font = font
        self.action = action
        super.init(frame: .zero)
        setAccessibilityRole(.button)
        setAccessibilityLabel(title)
    }

    required init?(coder: NSCoder) { fatalError("not used") }

    override func draw(_ dirtyRect: NSRect) {
        (lit ? NSColor.white : NSColor.controlAccentColor).setFill()
        NSBezierPath(roundedRect: bounds, xRadius: bounds.height / 2, yRadius: bounds.height / 2).fill()
        let attrs: [NSAttributedString.Key: Any] = [
            .font: font, .foregroundColor: lit ? NSColor.selectedContentBackgroundColor : NSColor.white,
        ]
        let s = (title as NSString).size(withAttributes: attrs)
        (title as NSString).draw(at: NSPoint(x: bounds.midX - s.width / 2, y: bounds.midY - s.height / 2), withAttributes: attrs)
    }

    override func mouseDown(with event: NSEvent) {}

    override func mouseUp(with event: NSEvent) {
        action()
    }
}
