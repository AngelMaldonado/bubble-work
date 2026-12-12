import AppKit
import SwiftUI

// `.help` draws nothing inside the menu: AppKit shows no tooltips for views
// while a menu tracks the pointer. `.menuTip` is the same small label, in a
// panel of its own above the menu, after the usual pause. One serves the app:
// only one shows at a time.

extension View {
    /// A tooltip that also shows inside the status menu.
    func menuTip(_ text: String) -> some View { modifier(MenuTipModifier(text: text)) }
}

private struct MenuTipModifier: ViewModifier {
    let text: String
    @State private var hover = false

    func body(content: Content) -> some View {
        content
            .background(MenuTipAnchor(text: text, hover: hover))
            .onHover { hover = $0 }
    }
}

/// Where the tip points: an empty view behind the content, so its frame on
/// screen is known.
private struct MenuTipAnchor: NSViewRepresentable {
    let text: String
    let hover: Bool

    func makeNSView(context: Context) -> NSView { NSView() }

    func updateNSView(_ view: NSView, context: Context) {
        if hover { MenuTip.shared.show(text, for: view) } else { MenuTip.shared.hide(for: view) }
    }

    static func dismantleNSView(_ view: NSView, coordinator: ()) { MenuTip.shared.hide(for: view) }
}

final class MenuTip {
    static let shared = MenuTip()
    static let delay: TimeInterval = 0.5

    private var panel: NSPanel?
    private weak var owner: NSView?
    private var pending: Timer?
    /// When the last tip went away: the next one, right after, shows at once,
    /// as the system's do between neighbours (and across a menu rebuild).
    private var hiddenAt: Date?

    func show(_ text: String, for view: NSView) {
        pending?.invalidate()
        owner = view
        // A timer in the common modes: the main queue does not run while the
        // menu tracks, so `asyncAfter` would never fire there.
        let timer = Timer(timeInterval: Self.delay, repeats: false) { [weak self, weak view] _ in
            guard let self = self, let view = view, self.owner === view,
                  let window = view.window, window.isVisible else { return }
            self.present(text, at: window.convertToScreen(view.convert(view.bounds, to: nil)),
                         in: window.screen?.visibleFrame ?? .zero)
        }
        // Moving to a neighbour: its enter can arrive before the old one's
        // leave, so the tip showing is replaced at once.
        let showing = panel?.isVisible == true
        if showing || hiddenAt.map({ Date().timeIntervalSince($0) < 0.3 }) == true { timer.fire(); return }
        RunLoop.main.add(timer, forMode: .common)
        pending = timer
    }

    func hide(for view: NSView) {
        guard owner === view else { return }
        hideAll()
    }

    /// The menu closed or was rebuilt: no hover will say it ended.
    func hideAll() {
        pending?.invalidate()
        pending = nil
        owner = nil
        if panel?.isVisible == true { hiddenAt = Date() }
        panel?.orderOut(nil)
    }

    private func present(_ text: String, at anchor: NSRect, in screen: NSRect) {
        let host = NSHostingView(rootView: MenuTipLabel(text: text))
        let size = host.fittingSize
        host.frame = NSRect(origin: .zero, size: size)
        let p = panel ?? makePanel()
        p.contentView = host
        p.setFrame(NSRect(origin: Self.origin(for: size, under: anchor, in: screen), size: size), display: true)
        p.orderFrontRegardless()
    }

    private func makePanel() -> NSPanel {
        let p = NSPanel(contentRect: .zero, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered, defer: true)
        p.isOpaque = false
        p.backgroundColor = .clear
        p.hasShadow = true
        p.ignoresMouseEvents = true
        p.hidesOnDeactivate = false
        // Above the open menu.
        p.level = NSWindow.Level(rawValue: NSWindow.Level.popUpMenu.rawValue + 1)
        p.collectionBehavior = [.canJoinAllSpaces, .transient, .ignoresCycle]
        panel = p
        return p
    }

    /// Centred under the anchor, as the system's tooltips sit; above it when
    /// the screen ends below; never off the screen sideways. Screen
    /// coordinates: y grows upwards.
    static func origin(for size: NSSize, under anchor: NSRect, in screen: NSRect, gap: CGFloat = 4) -> NSPoint {
        var y = anchor.minY - gap - size.height
        if !screen.isEmpty, y < screen.minY { y = anchor.maxY + gap }
        var x = anchor.midX - size.width / 2
        if !screen.isEmpty { x = max(screen.minX + 4, min(x, screen.maxX - size.width - 4)) }
        return NSPoint(x: x.rounded(), y: y.rounded())
    }
}

/// The system tooltip's look: small text on the window's background, a hairline.
private struct MenuTipLabel: View {
    let text: String

    var body: some View {
        Text(text)
            .font(.system(size: 11))
            .fixedSize()
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(RoundedRectangle(cornerRadius: 5, style: .continuous).fill(Color(nsColor: .windowBackgroundColor)))
            .overlay(RoundedRectangle(cornerRadius: 5, style: .continuous).strokeBorder(Color.primary.opacity(0.15)))
    }
}
