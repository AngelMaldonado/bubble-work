// The menu's own views (SwiftUI inside NSMenuItems) and the Settings window.
//
// The menu reads like Tailscale's: a header with the state and a switch, the
// account as a row with its avatar, then the work in a list that scrolls
// within a maximum height, devices, settings and quit. What has a submenu
// stays a native menu item (the account, devices); what does not is a view.

import AppKit
import SwiftUI

// MARK: - Preferences

/// What the person tunes in Settings; read by the app on every refresh.
enum Prefs {
    static let d = UserDefaults.standard
    static func register() {
        d.register(defaults: ["colorIcon": true, "notifyNew": true, "notifyReports": true, "notifyGrills": true, "paused": false, "refreshSeconds": 60, "badgeCounts": "rip", "noticeStyle": "banner"])
        // Once: BubbleBar's own banners became the default, also for whoever
        // had macOS notifications; from then on, their choice stands.
        if !d.bool(forKey: "noticeStyleMigrated") {
            d.set("banner", forKey: "noticeStyle")
            d.set(true, forKey: "noticeStyleMigrated")
        }
        // A sound chosen before it was renamed or removed: back to the kind's own.
        for k in NoticeKind.allCases {
            let key = "sound.\(k.rawValue)"
            if let id = d.string(forKey: key), !NoticeSound.all.contains(where: { $0.id == id }) { d.removeObject(forKey: key) }
        }
    }
    static var paused: Bool { get { d.bool(forKey: "paused") } set { d.set(newValue, forKey: "paused") } }
    static var notifyNew: Bool { d.bool(forKey: "notifyNew") }
    static var notifyReports: Bool { d.bool(forKey: "notifyReports") }
    static var notifyGrills: Bool { d.bool(forKey: "notifyGrills") }
    static var refreshSeconds: Int { max(30, d.integer(forKey: "refreshSeconds")) }
    /// A kind of notification's sound (a NoticeSound id) and image: "own",
    /// "classic" (the orb) or "none".
    static func sound(_ k: NoticeKind) -> String {
        guard let id = d.string(forKey: "sound.\(k.rawValue)"), NoticeSound.all.contains(where: { $0.id == id }) else { return k.defaultSound }
        return id
    }
    static func image(_ k: NoticeKind) -> String { d.string(forKey: "image.\(k.rawValue)") ?? "own" }
    /// "banner" (BubbleBar's own, the default) or "system" (macOS notifications).
    static var bannerStyle: Bool { d.string(forKey: "noticeStyle") == "banner" }
    /// What the number on the icon counts: "rip" (bubbles that need a
    /// decision) or "hot" (bubbles producing).
    static var badgeCountsHot: Bool { d.string(forKey: "badgeCounts") == "hot" }
}

// MARK: - Avatar

/// A circle with the person's initial, coloured from their name (as Tailscale).
func avatar(_ name: String, size: CGFloat = 28) -> NSImage {
    let palette = [0x2F6B4F, 0x3B5BA5, 0x8A4FB0, 0xB0573B, 0x2E7D8C, 0x7A6A2B].map(hex)
    let h = name.unicodeScalars.reduce(0) { ($0 &* 31 &+ Int($1.value)) & 0x7fffffff }
    let color = palette[h % palette.count]
    let letter = String(name.trimmingCharacters(in: .whitespaces).first ?? "?").uppercased()
    let image = NSImage(size: NSSize(width: size, height: size))
    image.lockFocus()
    color.setFill()
    NSBezierPath(ovalIn: NSRect(x: 0, y: 0, width: size, height: size)).fill()
    let font = NSFont.systemFont(ofSize: size * 0.46, weight: .medium)
    let attrs: [NSAttributedString.Key: Any] = [.font: font, .foregroundColor: NSColor.white]
    let s = NSAttributedString(string: letter, attributes: attrs)
    let r = s.size()
    s.draw(at: NSPoint(x: (size - r.width) / 2, y: (size - r.height) / 2))
    image.unlockFocus()
    return image
}

/// A two-line menu title: the first line normal, the second secondary.
func twoLines(_ top: String, _ bottom: String) -> NSAttributedString {
    let s = NSMutableAttributedString(string: top, attributes: [.font: NSFont.menuFont(ofSize: 13)])
    s.append(NSAttributedString(string: "\n" + bottom, attributes: [
        .font: NSFont.menuFont(ofSize: 12), .foregroundColor: NSColor.secondaryLabelColor,
    ]))
    return s
}

// MARK: - Menu header

struct HeaderView: View {
    let title: String
    let version: String
    let subtitle: String
    @State var on: Bool
    let toggled: (Bool) -> Void

    var body: some View {
        HStack(alignment: .center) {
            VStack(alignment: .leading, spacing: 1) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text(title).font(.system(size: 14, weight: .semibold))
                    Text(version)
                        .font(.system(size: 11, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .help(L("BubbleBar's version"))
                }
                Text(subtitle).font(.system(size: 12)).foregroundStyle(.secondary).lineLimit(1)
            }
            Spacer()
            Toggle("", isOn: $on)
                .toggleStyle(.switch)
                .labelsHidden()
                .help(on ? L("Notifications on") : L("Notifications paused"))
                .onChange(of: on) { toggled($0) }
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        .frame(minWidth: MenuMetrics.width, maxWidth: .infinity)
    }
}

// MARK: - A later BubbleBar, at the very top

/// The update offer: the first thing in the menu, a button that cannot be
/// missed. While it installs it says so and cannot be pressed again.
struct UpdateBannerView: View {
    let version: String
    let current: String
    let installing: Bool
    let install: () -> Void

    var body: some View {
        Button(action: install) {
            HStack(spacing: 8) {
                if installing {
                    ProgressView().controlSize(.small)
                } else {
                    Image(systemName: "arrow.down.circle.fill").font(.system(size: 16))
                }
                VStack(alignment: .leading, spacing: 0) {
                    Text(String(format: L(installing ? "Updating BubbleBar to %@…" : "Update BubbleBar to %@…"), version))
                        .font(.system(size: 13, weight: .semibold))
                    Text(String(format: L("You have %@"), current))
                        .font(.system(size: 11)).opacity(0.85)
                }
                Spacer()
            }
            .foregroundStyle(.white)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .frame(maxWidth: .infinity)
            .background(RoundedRectangle(cornerRadius: 7).fill(Color.accentColor))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .disabled(installing)
        .padding(.horizontal, 8)
        .padding(.vertical, 4)
        .frame(minWidth: MenuMetrics.width, maxWidth: .infinity)
    }
}

enum MenuMetrics {
    static let width: CGFloat = 320
    static let listMax: CGFloat = 300
}

// MARK: - The work, in a list that scrolls

/// A SwiftUI view as a menu item, sized to what it draws.
func viewItem<V: View>(_ view: V, height: CGFloat) -> NSMenuItem {
    let item = NSMenuItem()
    let host = NSHostingView(rootView: view)
    host.frame = NSRect(x: 0, y: 0, width: MenuMetrics.width, height: height)
    // As wide as the menu, which native items can make wider than the minimum.
    host.autoresizingMask = [.width]
    item.view = host
    return item
}

/// Each kind of notification BubbleBar sends, with its own sound and image
/// (Assets/notify-*.caf and notify-*.png), both chosen in Settings.
enum NoticeKind: String, CaseIterable {
    case bubble, thread, report, grillFrom, grillOwn, update
    var title: String {
        switch self {
        case .bubble: return L("New bubble")
        case .thread: return L("New thread")
        case .report: return L("Report waiting for answers")
        case .grillFrom: return L("Someone grilling you")
        case .grillOwn: return L("A grill waiting for your answers")
        case .update: return L("BubbleBar update")
        }
    }
    /// Its own sound (a NoticeSound id).
    var defaultSound: String {
        switch self {
        case .bubble: return "classic"
        case .thread: return "step"
        case .report: return "note"
        case .grillFrom: return "call"
        case .grillOwn: return "ask"
        case .update: return "rise"
        }
    }
    /// Its own image, in the app's Resources.
    var imageName: String {
        switch self {
        case .bubble: return "notify-bubble"
        case .thread: return "notify-thread"
        case .report: return "notify-report"
        case .grillFrom: return "notify-grill-from"
        case .grillOwn: return "notify-grill"
        case .update: return "notify-update"
        }
    }
}

/// The sounds a notification can make: BubbleBar's (Assets/notify-<id>.caf,
/// "classic" is notify.caf; the rest are motifs in its voice, sounds.py),
/// macOS's default, or none.
enum NoticeSound {
    static let all: [(id: String, label: String)] = [
        ("classic", L("Classic")), ("step", L("Step")), ("note", L("Note")), ("call", L("Call")),
        ("ask", L("Question")), ("rise", L("Rise")), ("drop", L("Drop")),
        ("system", L("macOS default")), ("none", L("None")),
    ]
    /// The bundled file of a BubbleBar sound; nil for "system" and "none".
    static func file(_ id: String) -> URL? {
        id == "classic" ? Bundle.main.url(forResource: "notify", withExtension: "caf")
            : Bundle.main.url(forResource: "notify-\(id)", withExtension: "caf")
    }
}

// MARK: - Settings window
// MARK: - Settings window

/// What Settings shows of each followed instance.
struct AccountInfo: Identifiable {
    let id: URL
    let who: String
    let host: String
    let source: String
    let online: Bool
    let devices: [DeviceInfo]
    let webSettings: URL
}

final class SettingsModel: ObservableObject {
    @Published var accounts: [AccountInfo] = []
    var logout: (URL) -> Void = { _ in }
    var add: () -> Void = {}
    var detect: () -> Void = {}
    var open: (URL) -> Void = { NSWorkspace.shared.open($0) }
    var refresh: () -> Void = {}
    var loginItem: (Bool) -> Void = { _ in }
    var loginItemOn: () -> Bool = { false }
    var howCollect: () -> Void = {}
    var howCLI: () -> Void = {}
    /// The health check: its lines, and whether it is running.
    @Published var health: [HealthLine] = []
    @Published var checking = false
    var runHealth: () -> Void = {}
    var testNotification: (NoticeKind) -> Void = { _ in }
    var playSound: (String) -> Void = { _ in }
    var openNotificationSettings: () -> Void = {}
    var tryQuestions: () -> Void = {}
}

/// One line of the health check.
struct HealthLine: Identifiable {
    let id = UUID()
    let ok: Bool
    let title: String
    var detail: String = ""
    /// A link to fix it, when there is one: its words and what it does.
    var fix: String = ""
    var run: (() -> Void)? = nil
}

// The Settings window, as Tailscale's: toolbar tabs (Accounts, Settings,
// About), and pages of right-aligned labels with their controls, a grey
// line under what needs explaining, and Manage… where the web does it.

/// Facts Settings shows about this Mac: whether bw is installed, and when the
/// checkout collect runs (the launchd agent `bw collect schedule` installs).
enum MacFacts {
    static var home: String { NSHomeDirectory() }
    static var bwInstalled: Bool { FileManager.default.isExecutableFile(atPath: home + "/.bubble/bin/bw") }
    static var collectAt: String? {
        let plist = home + "/Library/LaunchAgents/space.bubble.bw.collect.plist"
        guard let d = NSDictionary(contentsOfFile: plist),
              let cal = d["StartCalendarInterval"] as? [String: Int],
              let h = cal["Hour"], let m = cal["Minute"] else { return nil }
        return String(format: "%02d:%02d", h, m)
    }
}

/// The pages' measures: a fixed width, a label column and a controls column.
enum Page {
    static let width: CGFloat = 600
    static let controls: CGFloat = 400
}

/// A row of the page: the label right-aligned in its column, the controls beside it.
private struct Row<Content: View>: View {
    let label: String
    @ViewBuilder let content: Content
    var body: some View {
        GridRow(alignment: .firstTextBaseline) {
            Text(label.isEmpty ? "" : label + ":").gridColumnAlignment(.trailing)
            VStack(alignment: .leading, spacing: 6) { content }
                .frame(width: Page.controls, alignment: .leading)
        }
    }
}

/// A checkbox with an optional grey explanation under it.
private struct Check: View {
    let title: String
    var note: String = ""
    @Binding var on: Bool
    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            Toggle(title, isOn: $on).toggleStyle(.checkbox)
            if !note.isEmpty {
                Text(note).font(.system(size: 11)).foregroundStyle(.secondary)
                    .padding(.leading, 20).fixedSize(horizontal: false, vertical: true)
            }
        }
    }
}

/// A grey or green dot with its text, and a button at the right.
private struct Status: View {
    let on: Bool
    let text: String
    var button: String = ""
    var action: () -> Void = {}
    var body: some View {
        HStack {
            Circle().fill(on ? Color.green : Color.gray).frame(width: 8, height: 8)
            Text(text)
            Spacer()
            if !button.isEmpty { Button(button, action: action) }
        }
    }
}

struct SettingsPage: View {
    @ObservedObject var model: SettingsModel
    @AppStorage("colorIcon") private var colorIcon = true
    @AppStorage("notifyNew") private var notifyNew = true
    @AppStorage("notifyReports") private var notifyReports = true
    @AppStorage("notifyGrills") private var notifyGrills = true
    @AppStorage("paused") private var paused = false
    @AppStorage("refreshSeconds") private var refreshSeconds = 60
    @AppStorage("badgeCounts") private var badgeCounts = "rip"
    @State private var atLogin = false

    private var devices: [(AccountInfo, DeviceInfo)] { model.accounts.flatMap { a in a.devices.map { (a, $0) } } }

    var body: some View {
        Grid(alignment: .leading, horizontalSpacing: 10, verticalSpacing: 16) {
            Row(label: L("General")) {
                HStack {
                    Check(title: L("Notifications on"), on: Binding(get: { !paused }, set: { paused = !$0 }))
                    Spacer()
                    Button(L("Try the questions")) { model.tryQuestions() }
                }
                Check(title: L("New bubbles and threads"), on: $notifyNew).disabled(paused)
                Check(title: L("Reports waiting for answers"),
                      note: L("At checkout, your Report waits for your answers before publishing on its own."), on: $notifyReports)
                    .disabled(paused)
                Check(title: L("Grills waiting for your answers"), on: $notifyGrills).disabled(paused)
                Check(title: L("Open BubbleBar at login"), on: $atLogin)
                    .onChange(of: atLogin) { model.loginItem($0) }
                Check(title: L("Color icon"), on: $colorIcon)
            }
            Row(label: L("Refresh")) {
                Picker("", selection: $refreshSeconds) {
                    Text(L("Every 30 seconds")).tag(30)
                    Text(L("Every minute")).tag(60)
                    Text(L("Every 5 minutes")).tag(300)
                }
                .labelsHidden().pickerStyle(.menu).fixedSize()
            }
            Row(label: L("Number on the icon")) {
                Picker("", selection: $badgeCounts) {
                    Text(L("Bubbles that need a decision")).tag("rip")
                    Text(L("Bubbles producing")).tag("hot")
                }
                .labelsHidden().pickerStyle(.menu).fixedSize()
            }
            Divider().gridCellColumns(2)
            Row(label: L("Collectors")) {
                Status(on: devices.contains { $0.1.online },
                       text: devices.isEmpty ? L("None") : String(format: L("%ld of %ld online"), devices.filter { $0.1.online }.count, devices.count),
                       button: L("Manage…")) {
                    if let a = model.accounts.first { model.open(a.webSettings.deletingLastPathComponent().appendingPathComponent("devices")) }
                }
                ForEach(devices, id: \.1.id) { (a, d) in
                    Text("\(d.name) · \(d.detail)" + (model.accounts.count > 1 ? " · \(a.host)" : ""))
                        .font(.system(size: 11)).foregroundStyle(.secondary).padding(.leading, 16)
                }
            }
            Row(label: L("Checkout")) {
                Status(on: MacFacts.collectAt != nil,
                       text: MacFacts.collectAt.map { String(format: L("Your Report is collected at %@"), $0) } ?? L("Not scheduled"),
                       button: L("How…")) { model.howCollect() }
            }
            Row(label: L("Health")) {
                HStack(spacing: 8) {
                    Button(L("Check")) { model.runHealth() }.disabled(model.checking)
                    if model.checking { ProgressView().controlSize(.small) }
                }
                ForEach(model.health) { line in
                    HStack(alignment: .firstTextBaseline, spacing: 6) {
                        Image(systemName: line.ok ? "checkmark.circle.fill" : "xmark.circle.fill")
                            .foregroundStyle(line.ok ? Color.green : Color.red)
                        VStack(alignment: .leading, spacing: 1) {
                            Text(line.title)
                            if !line.detail.isEmpty {
                                Text(line.detail).font(.system(size: 11)).foregroundStyle(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                            if let run = line.run, !line.fix.isEmpty {
                                Button(line.fix, action: run).buttonStyle(.link).font(.system(size: 11))
                            }
                        }
                    }
                }
            }
            Row(label: L("Terminal")) {
                Status(on: MacFacts.bwInstalled,
                       text: MacFacts.bwInstalled ? L("bw: Bubble Work from the terminal.") : L("bw is not installed."),
                       button: L("Show me how")) { model.howCLI() }
            }
        }
        .padding(.horizontal, 24).padding(.vertical, 22)
        .frame(width: Page.width, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
        .onAppear { atLogin = model.loginItemOn() }
    }
}

struct AccountsPage: View {
    @ObservedObject var model: SettingsModel
    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            if model.accounts.isEmpty {
                // Markdown, as a literal Text would render it: `bw login` in code font.
                let empty = L("Not signed in. Sign in with `bw login`, or add one with its token.")
                Text((try? AttributedString(markdown: empty)) ?? AttributedString(empty)).foregroundStyle(.secondary)
            }
            ForEach(model.accounts) { a in
                HStack(spacing: 12) {
                    Image(nsImage: avatar(a.who, size: 36))
                    VStack(alignment: .leading, spacing: 2) {
                        Text(a.who).font(.system(size: 13, weight: .medium))
                        Text(a.host).font(.system(size: 12)).foregroundStyle(.secondary)
                        Text(a.source).font(.system(size: 11)).foregroundStyle(.tertiary).lineLimit(1)
                    }
                    Spacer()
                    Circle().fill(a.online ? Color.green : Color.gray).frame(width: 8, height: 8)
                        .help(a.online ? L("Online") : L("Offline"))
                    Button(L("Settings…")) { model.open(a.webSettings) }
                    Button(L("Log out")) { model.logout(a.id) }
                }
                Divider()
            }
            HStack {
                Button(L("Add session…")) { model.add() }
                Button(L("Detect sessions")) { model.detect() }
            }
        }
        .padding(.horizontal, 24).padding(.vertical, 22)
        .frame(width: Page.width, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
    }
}

struct AboutPage: View {
    var body: some View {
        VStack(spacing: 10) {
            if let icon = NSApp.applicationIconImage { Image(nsImage: icon).resizable().frame(width: 72, height: 72) }
            Text("BubbleBar").font(.system(size: 18, weight: .semibold))
            Text(String(format: L("Version %@"), AppVersion.current))
                .foregroundStyle(.secondary)
            Text(L("Your work in Bubble Work, from the menu bar.")).foregroundStyle(.secondary)
        }
        .padding(30)
        .frame(width: Page.width)
        .fixedSize(horizontal: false, vertical: true)
    }
}

/// Notifications: each kind with its sound and image, a ▶ to hear the sound
/// and a test to see the whole notification.
struct NotificationsPage: View {
    @ObservedObject var model: SettingsModel
    @AppStorage("paused") private var paused = false
    @AppStorage("noticeStyle") private var style = "banner"

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline) {
                Text(L("Style") + ":")
                Picker("", selection: $style) {
                    Text(L("BubbleBar banners")).tag("banner")
                    Text(L("macOS notifications")).tag("system")
                }
                .labelsHidden().pickerStyle(.menu).fixedSize()
            }
            if style == "banner" {
                VStack(alignment: .leading, spacing: 4) {
                    Text(L("BubbleBar draws the banner itself, at the top right: the big image and its logo small, which macOS notifications cannot do without a paid Apple developer account. Focus does not silence it and it is not kept in Notification Center, unless BubbleBar's alert style in System Settings is None: then macOS keeps it there, without a second banner."))
                        .font(.system(size: 11)).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                    Button(L("Open macOS notification settings…")) { model.openNotificationSettings() }
                        .buttonStyle(.link).font(.system(size: 11))
                }
            }
            Divider()
            HStack {
                Text(L("Each kind of notification with its sound and image.")).foregroundStyle(.secondary)
                Spacer()
                Button(L("Send all as a test")) { NoticeKind.allCases.forEach(model.testNotification) }.disabled(paused)
            }
            Grid(alignment: .leading, horizontalSpacing: 10, verticalSpacing: 10) {
                GridRow {
                    Text("")
                    Text(L("Sound")).font(.system(size: 11)).foregroundStyle(.secondary)
                    Text("")
                    Text(L("Image")).font(.system(size: 11)).foregroundStyle(.secondary)
                    Text("")
                }
                ForEach(NoticeKind.allCases, id: \.self) { kind in
                    NoticeRow(kind: kind, model: model, paused: paused)
                }
            }
            if paused {
                Text(L("Notifications are paused: turn them on in Settings to send a test."))
                    .font(.system(size: 11)).foregroundStyle(.secondary)
            }
        }
        .padding(30)
        .frame(width: Page.width)
        .fixedSize(horizontal: false, vertical: true)
    }
}

private struct NoticeRow: View {
    let kind: NoticeKind
    @ObservedObject var model: SettingsModel
    let paused: Bool
    @AppStorage private var sound: String
    @AppStorage private var image: String

    init(kind: NoticeKind, model: SettingsModel, paused: Bool) {
        self.kind = kind
        self.model = model
        self.paused = paused
        _sound = AppStorage(wrappedValue: kind.defaultSound, "sound.\(kind.rawValue)")
        _image = AppStorage(wrappedValue: "own", "image.\(kind.rawValue)")
    }

    var body: some View {
        GridRow(alignment: .center) {
            Text(kind.title + ":").gridColumnAlignment(.trailing)
            Picker("", selection: $sound) {
                ForEach(NoticeSound.all, id: \.id) { s in Text(s.label).tag(s.id) }
            }
            .labelsHidden().pickerStyle(.menu).frame(width: 140)
            .onChange(of: sound) { model.playSound($0) }
            Button { model.playSound(sound) } label: { Image(systemName: "play.fill") }
                .buttonStyle(.borderless).help(L("Play the sound")).disabled(sound == "none")
            Picker("", selection: $image) {
                Text(L("Its own")).tag("own")
                Text(L("Classic orb")).tag("classic")
                Text(L("None")).tag("none")
            }
            .labelsHidden().pickerStyle(.menu).frame(width: 120)
            Button(L("Test")) { model.testNotification(kind) }.disabled(paused)
        }
    }
}

/// The window: toolbar tabs with icons, as a Mac app's settings.
func makeSettingsWindow(_ model: SettingsModel) -> NSWindow {
    let tabs = NSTabViewController()
    tabs.tabStyle = .toolbar
    func tab<V: View>(_ title: String, _ symbol: String, _ view: V) -> NSTabViewItem {
        let host = NSHostingController(rootView: view)
        host.sizingOptions = [.preferredContentSize] // the window takes each page's size
        let item = NSTabViewItem(viewController: host)
        item.label = title
        item.image = NSImage(systemSymbolName: symbol, accessibilityDescription: title)
        return item
    }
    tabs.addTabViewItem(tab(L("Accounts"), "person.crop.circle", AccountsPage(model: model)))
    tabs.addTabViewItem(tab(L("Settings"), "slider.horizontal.3", SettingsPage(model: model)))
    tabs.addTabViewItem(tab(L("Notifications"), "bell.badge", NotificationsPage(model: model)))
    tabs.addTabViewItem(tab(L("About"), "info.circle", AboutPage()))
    tabs.selectedTabViewItemIndex = 1
    // The window takes its content controller's title, and a toolbar tab
    // controller passes on the selected page's, which has none: the window
    // read "Untitled". It keeps one title, whatever the tab.
    tabs.canPropagateSelectedChildViewControllerTitle = false
    tabs.title = L("Settings")
    let w = NSWindow(contentViewController: tabs)
    w.title = L("Settings")
    w.styleMask = [.titled, .closable]
    w.toolbarStyle = .preference
    w.isReleasedWhenClosed = false
    return w
}
