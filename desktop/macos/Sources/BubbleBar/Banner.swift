// BubbleBar's own notification banners: the default style (Settings →
// Notifications → Style; macOS notifications are the other).
//
// macOS lays a notification out by itself: the app's icon on the left, a small
// thumbnail on the right. The layout with a big picture and the app's logo
// small (a "communication notification") needs an entitlement only a paid Apple
// Developer account grants. So, as an option, BubbleBar draws the banner
// itself: a panel at the top right, under the menu bar, where macOS puts its
// own; it never takes the focus, shows over full-screen apps, slides in, stays
// a few seconds (longer under the pointer) and stacks.
//
// What it is not: it is not kept in Notification Center (BubbleBar also sends
// the macOS notification when BubbleBar's alert style there is None, so the
// history stays without showing twice), it is not on the lock screen, and
// Focus does not silence it.

import AppKit
import SwiftUI

struct Banner {
    let kind: NoticeKind
    let title: String
    let subtitle: String
    let body: String
    let image: NSImage?
}

final class BannerCenter {
    static let width: CGFloat = 400
    /// The room around the card inside the panel: for the close button.
    static let inset: CGFloat = 8
    static let gap: CGFloat = 2
    static let maxShown = 4
    static let stay: TimeInterval = 6

    private final class Shown {
        let panel: NSPanel
        var timer: Timer?
        init(_ panel: NSPanel) { self.panel = panel }
    }

    /// Newest first.
    private var shown: [Shown] = []

    private var reduceMotion: Bool { NSWorkspace.shared.accessibilityDisplayShouldReduceMotion }

    func show(_ banner: Banner, open: @escaping () -> Void) {
        let panel = NSPanel(contentRect: .zero, styleMask: [.nonactivatingPanel, .borderless], backing: .buffered, defer: true)
        panel.isFloatingPanel = true
        panel.level = .statusBar
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .stationary, .ignoresCycle]
        panel.backgroundColor = .clear
        panel.isOpaque = false
        panel.hasShadow = false   // the card draws its own, inside the panel
        panel.hidesOnDeactivate = false
        panel.isMovable = false

        let item = Shown(panel)
        let view = BannerView(
            banner: banner,
            open: { [weak self, weak item] in open(); if let item = item { self?.dismiss(item) } },
            close: { [weak self, weak item] in if let item = item { self?.dismiss(item) } },
            hovering: { [weak self, weak item] on in
                guard let self = self, let item = item else { return }
                if on { item.timer?.invalidate() } else { self.schedule(item, after: 3) }
            })
        let host = NSHostingView(rootView: view)
        host.frame.size = host.fittingSize
        panel.setContentSize(host.fittingSize)
        panel.contentView = host

        shown.insert(item, at: 0)
        while shown.count > Self.maxShown, let last = shown.last { dismiss(last) }
        let frames = layout()
        // In from the right edge, the others moving down to make room.
        if let target = frames.first {
            panel.setFrame(reduceMotion ? target : target.offsetBy(dx: 40, dy: 0), display: false)
            panel.alphaValue = 0
            panel.orderFrontRegardless()
            NSAnimationContext.runAnimationGroup { ctx in
                ctx.duration = 0.28
                ctx.timingFunction = CAMediaTimingFunction(name: .easeOut)
                panel.animator().setFrame(target, display: true)
                panel.animator().alphaValue = 1
                for (s, f) in zip(shown.dropFirst(), frames.dropFirst()) { s.panel.animator().setFrame(f, display: true) }
            }
        }
        schedule(item, after: Self.stay)
    }

    private func schedule(_ item: Shown, after seconds: TimeInterval) {
        item.timer?.invalidate()
        item.timer = Timer.scheduledTimer(withTimeInterval: seconds, repeats: false) { [weak self, weak item] _ in
            if let item = item { self?.dismiss(item) }
        }
    }

    private func dismiss(_ item: Shown) {
        guard let i = shown.firstIndex(where: { $0 === item }) else { return }
        item.timer?.invalidate()
        shown.remove(at: i)
        let panel = item.panel
        let frames = layout()
        NSAnimationContext.runAnimationGroup({ ctx in
            ctx.duration = 0.22
            ctx.timingFunction = CAMediaTimingFunction(name: .easeIn)
            if !reduceMotion { panel.animator().setFrame(panel.frame.offsetBy(dx: 40, dy: 0), display: true) }
            panel.animator().alphaValue = 0
            for (s, f) in zip(shown, frames) { s.panel.animator().setFrame(f, display: true) }
        }, completionHandler: { panel.orderOut(nil) })
    }

    /// Where each shown banner goes, newest at the top: the top right of the
    /// screen with the menu bar, under it, as macOS's own.
    private func layout() -> [NSRect] {
        guard let screen = NSScreen.screens.first else { return [] }
        let area = screen.visibleFrame
        var top = area.maxY - 6
        return shown.map { s in
            let size = s.panel.frame.size
            let f = NSRect(x: area.maxX - size.width - 6, y: top - size.height, width: size.width, height: size.height)
            top -= size.height + Self.gap
            return f
        }
    }
}

private struct BannerView: View {
    let banner: Banner
    let open: () -> Void
    let close: () -> Void
    let hovering: (Bool) -> Void
    @State private var hover = false

    private static let logo: NSImage = NSImage(named: "AppIcon") ?? NSApp.applicationIconImage

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            if let img = banner.image {
                Image(nsImage: img).resizable().interpolation(.high).scaledToFit()
                    .frame(width: 78, height: 78)
            }
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Image(nsImage: Self.logo).resizable().interpolation(.high).frame(width: 14, height: 14)
                    Text("BubbleBar").font(.system(size: 11, weight: .medium)).foregroundStyle(.secondary)
                    Text("· " + L("now")).font(.system(size: 11)).foregroundStyle(.tertiary)
                }
                .padding(.bottom, 2)
                Text(banner.title).font(.system(size: 13, weight: .semibold)).lineLimit(2)
                if !banner.subtitle.isEmpty {
                    Text(banner.subtitle).font(.system(size: 12, weight: .medium)).lineLimit(1)
                }
                if !banner.body.isEmpty {
                    Text(banner.body).font(.system(size: 12)).foregroundStyle(.secondary).lineLimit(3)
                }
            }
            Spacer(minLength: 0)
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 10)
        .frame(width: BannerCenter.width - 2 * BannerCenter.inset, alignment: .leading)
        .background(BannerMaterial().clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous)))
        .overlay(RoundedRectangle(cornerRadius: 18, style: .continuous).strokeBorder(Color.primary.opacity(0.08)))
        .shadow(color: .black.opacity(0.22), radius: 10, y: 4)
        .overlay(alignment: .topLeading) {
            if hover {
                Button(action: close) {
                    Image(systemName: "xmark").font(.system(size: 9, weight: .bold))
                        .frame(width: 18, height: 18)
                        .background(Circle().fill(.regularMaterial))
                        .overlay(Circle().strokeBorder(Color.primary.opacity(0.12)))
                }
                .buttonStyle(.plain)
                .offset(x: -6, y: -6)
                .help(L("Close"))
            }
        }
        .contentShape(Rectangle())
        .onTapGesture(perform: open)
        .onHover { on in hover = on; hovering(on) }
        .padding(BannerCenter.inset)
    }
}

/// The frosted background macOS's notifications have.
private struct BannerMaterial: NSViewRepresentable {
    func makeNSView(context: Context) -> NSVisualEffectView {
        let v = NSVisualEffectView()
        v.material = .popover
        v.blendingMode = .behindWindow
        v.state = .active
        return v
    }
    func updateNSView(_ nsView: NSVisualEffectView, context: Context) {}
}
