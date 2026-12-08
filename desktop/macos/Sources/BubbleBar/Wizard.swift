// The Report's questions as a wizard: one question per step with its choices
// as cards (the recommended one picked already, so Return takes it), the
// person's own words as one more card, Back and Next, then a review of every
// answer (each one editable) and Publish. Each answer is sent as its step is
// left, as the dialogs did, so closing halfway keeps what was answered.
//
// Keys: 1–9 pick a choice, Return goes on, Escape closes ("Later").

import AppKit
import SwiftUI

final class WizardModel: ObservableObject {
    enum Phase: Equatable { case question(Int), review, published }

    @Published var report: WaitingReport
    @Published var phase: Phase
    /// The pick on each question: a choice id, or "own" with `words`.
    @Published var picks: [String: String] = [:]
    @Published var words: [String: String] = [:]
    @Published var sending = false
    @Published var error = ""
    /// Which way the last step went, for the slide.
    @Published var forward = true

    /// Sends one answer; nil error when it was taken. A test sends nothing.
    var send: (_ q: WaitingReport.Question, _ a: Answer, _ done: @escaping (WaitingReport?, String?) -> Void) -> Void = { _, _, done in done(nil, nil) }
    var publishNow: (_ done: @escaping (String?) -> Void) -> Void = { done in done(nil) }
    var close: () -> Void = {}
    let test: Bool

    init(_ report: WaitingReport, test: Bool = false) {
        self.report = report
        self.test = test
        let first = report.questions.firstIndex { report.answers[$0.id] == nil && report.own[$0.id] == nil }
        phase = first.map { .question($0) } ?? .review
        var picks: [String: String] = [:], words: [String: String] = [:]
        for q in report.questions {
            if let own = report.own[q.id] { picks[q.id] = "own"; words[q.id] = own }
            else if let c = report.answers[q.id] { picks[q.id] = c }
            else if !q.recommendation.isEmpty { picks[q.id] = q.recommendation }
        }
        self.picks = picks
        self.words = words
    }

    var questions: [WaitingReport.Question] { report.questions }

    func answer(for q: WaitingReport.Question) -> Answer? {
        guard let p = picks[q.id] else { return nil }
        if p == "own" {
            let w = (words[q.id] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
            return w.isEmpty ? nil : .own(w)
        }
        return .choice(p)
    }

    /// What the review says was answered.
    func answerText(_ q: WaitingReport.Question) -> String? {
        switch answer(for: q) {
        case .choice(let id)?: return q.choices.first { $0.id == id }?.label ?? id
        case .own(let w)?: return "“\(w)”"
        case nil: return nil
        }
    }

    var missing: [WaitingReport.Question] { questions.filter { $0.required && answer(for: $0) == nil } }

    func pick(_ index: Int) {
        guard case .question(let i) = phase, questions.indices.contains(i) else { return }
        let q = questions[i]
        if index < q.choices.count { picks[q.id] = q.choices[index].id }
        else if index == q.choices.count { picks[q.id] = "own" }
    }

    func back() {
        error = ""
        forward = false
        switch phase {
        case .question(let i) where i > 0: phase = .question(i - 1)
        case .review where !questions.isEmpty: phase = .question(questions.count - 1)
        default: break
        }
    }

    /// Sends this step's answer, then the next step. An optional question
    /// left without an answer is skipped: at expiry it takes the recommendation.
    func next() {
        guard !sending else { return }
        error = ""
        guard case .question(let i) = phase else {
            if phase == .review { publish() }
            return
        }
        let q = questions[i]
        let go = { [weak self] in
            guard let self = self else { return }
            self.forward = true
            self.phase = i + 1 < self.questions.count ? .question(i + 1) : .review
        }
        guard let a = answer(for: q) else {
            if q.required { error = L("This one is required: pick a choice or write your own.") } else { go() }
            return
        }
        sending = true
        send(q, a) { [weak self] now, err in
            onMain {
                guard let self = self else { return }
                self.sending = false
                if let err = err { self.error = err; return }
                if let now = now { self.report = now }
                go()
            }
        }
    }

    func publish() {
        guard missing.isEmpty, !sending else { return }
        sending = true
        publishNow { [weak self] err in
            onMain {
                guard let self = self else { return }
                self.sending = false
                if let err = err { self.error = err; return }
                self.forward = true
                self.phase = .published
            }
        }
    }

    func edit(_ q: WaitingReport.Question) {
        guard let i = questions.firstIndex(where: { $0.id == q.id }) else { return }
        forward = false
        phase = .question(i)
    }
}

struct WizardView: View {
    @ObservedObject var model: WizardModel
    @FocusState private var writing: Bool

    private let accent = Color(red: 0x18 / 255, green: 0xB7 / 255, blue: 0x8F / 255)

    var body: some View {
        VStack(spacing: 0) {
            header
            Divider().opacity(0.5)
            ZStack {
                switch model.phase {
                case .question(let i): question(i).id("q\(i)").transition(slide)
                case .review: review.id("review").transition(slide)
                case .published: published.id("done").transition(.opacity.combined(with: .scale(scale: 0.96)))
                }
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .top)
            .animation(.spring(response: 0.38, dampingFraction: 0.86), value: model.phase)
            if model.phase != .published {
                Divider().opacity(0.5)
                footer
            }
        }
        .frame(width: 560, height: 560)
        .background(.regularMaterial)
        .background(keys)
    }

    private var slide: AnyTransition {
        .asymmetric(insertion: .move(edge: model.forward ? .trailing : .leading).combined(with: .opacity),
                    removal: .move(edge: model.forward ? .leading : .trailing).combined(with: .opacity))
    }

    // MARK: Header: the Report, and how far along

    private var header: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack(spacing: 12) {
                if let img = NSImage(named: "i3d-question") {
                    Image(nsImage: img).resizable().frame(width: 36, height: 36)
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(String(format: L("Your Report for %@"), model.report.day))
                        .font(.system(size: 15, weight: .semibold))
                    Text(model.test ? L("A test: nothing is sent.")
                         : model.report.summary.isEmpty ? L("A few questions before it is published.") : model.report.summary)
                        .font(.system(size: 11.5)).foregroundStyle(.secondary).lineLimit(2)
                }
                Spacer()
            }
            if !model.questions.isEmpty { progress }
        }
        .padding(.horizontal, 22).padding(.top, 18).padding(.bottom, 14)
    }

    private var progress: some View {
        let total = model.questions.count
        let at: Int = {
            switch model.phase {
            case .question(let i): return i
            case .review, .published: return total
            }
        }()
        return HStack(spacing: 6) {
            ForEach(0..<total, id: \.self) { i in
                let q = model.questions[i]
                Capsule()
                    .fill(i == at ? accent : model.answer(for: q) != nil && i < at ? accent.opacity(0.45) : Color.primary.opacity(0.12))
                    .frame(height: 5)
                    .overlay(alignment: .center) {
                        if q.required && model.answer(for: q) == nil && i != at {
                            Capsule().stroke(Color.orange.opacity(0.7), lineWidth: 1)
                        }
                    }
            }
            Text(at < total ? String(format: L("%ld of %ld"), at + 1, total) : L("Review"))
                .font(.system(size: 11, weight: .medium)).foregroundStyle(.secondary)
                .frame(minWidth: 52, alignment: .trailing)
        }
        .animation(.easeOut(duration: 0.25), value: model.phase)
    }

    // MARK: One question

    private func question(_ i: Int) -> some View {
        let q = model.questions[i]
        return ScrollView {
            VStack(alignment: .leading, spacing: 12) {
                HStack(spacing: 6) {
                    Chip(text: q.required ? L("Required") : L("Optional"), color: q.required ? .orange : .secondary)
                    if !q.required {
                        Text(L("Unanswered, it takes the recommendation."))
                            .font(.system(size: 11)).foregroundStyle(.tertiary)
                    }
                }
                Text(q.text).font(.system(size: 17, weight: .semibold)).fixedSize(horizontal: false, vertical: true)
                if !q.why.isEmpty {
                    Text(q.why).font(.system(size: 12.5)).foregroundStyle(.secondary).fixedSize(horizontal: false, vertical: true)
                }
                VStack(spacing: 8) {
                    ForEach(Array(q.choices.enumerated()), id: \.element.id) { n, c in
                        ChoiceCard(key: n + 1, title: c.label, detail: c.effect,
                                   recommended: c.id == q.recommendation,
                                   selected: model.picks[q.id] == c.id, accent: accent) {
                            model.picks[q.id] = c.id
                        }
                    }
                    ownCard(q, key: q.choices.count + 1)
                }
                .padding(.top, 4)
                if !model.error.isEmpty {
                    Label(model.error, systemImage: "exclamationmark.circle.fill")
                        .font(.system(size: 12)).foregroundStyle(.red)
                }
            }
            .padding(.horizontal, 22).padding(.vertical, 16)
        }
    }

    private func ownCard(_ q: WaitingReport.Question, key: Int) -> some View {
        let on = model.picks[q.id] == "own"
        return VStack(alignment: .leading, spacing: 8) {
            ChoiceCard(key: key, title: L("In my own words…"), detail: on ? "" : L("The items keep their draft; your words go on their Logbook line."),
                       recommended: false, selected: on, accent: accent) {
                model.picks[q.id] = "own"
                writing = true
            }
            if on {
                TextEditor(text: Binding(get: { model.words[q.id] ?? "" }, set: { model.words[q.id] = $0 }))
                    .font(.system(size: 13))
                    .focused($writing)
                    .frame(height: 78)
                    .padding(6)
                    .background(RoundedRectangle(cornerRadius: 8).fill(Color.primary.opacity(0.05)))
                    .overlay(RoundedRectangle(cornerRadius: 8).stroke(accent.opacity(0.5), lineWidth: 1))
                    .transition(.opacity.combined(with: .move(edge: .top)))
            }
        }
        .animation(.easeOut(duration: 0.2), value: on)
    }

    // MARK: Review

    private var review: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                Text(model.missing.isEmpty ? L("Ready to publish") : L("Some answers are missing"))
                    .font(.system(size: 17, weight: .semibold))
                Text(model.missing.isEmpty ? L("Publishing writes what each item says into your threads.")
                     : L("Required questions need an answer before it is published."))
                    .font(.system(size: 12.5)).foregroundStyle(.secondary)
                ForEach(model.questions, id: \.id) { q in
                    Button { model.edit(q) } label: {
                        HStack(alignment: .top, spacing: 10) {
                            Image(systemName: model.answer(for: q) != nil ? "checkmark.circle.fill"
                                  : q.required ? "exclamationmark.circle.fill" : "circle.dashed")
                                .foregroundStyle(model.answer(for: q) != nil ? accent : q.required ? .orange : .secondary)
                                .font(.system(size: 15))
                            VStack(alignment: .leading, spacing: 3) {
                                Text(q.text).font(.system(size: 13)).foregroundStyle(.primary)
                                    .multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                                Text(model.answerText(q) ?? (q.required ? L("No answer yet") : L("The recommendation, at expiry")))
                                    .font(.system(size: 12, weight: .medium))
                                    .foregroundStyle(model.answer(for: q) != nil ? accent : .secondary)
                            }
                            Spacer()
                            Text(L("Edit")).font(.system(size: 11)).foregroundStyle(.secondary)
                        }
                        .padding(10)
                        .background(RoundedRectangle(cornerRadius: 10).fill(Color.primary.opacity(0.04)))
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
                if !model.error.isEmpty {
                    Label(model.error, systemImage: "exclamationmark.circle.fill")
                        .font(.system(size: 12)).foregroundStyle(.red)
                }
            }
            .padding(.horizontal, 22).padding(.vertical, 16)
        }
    }

    // MARK: Published

    private var published: some View {
        VStack(spacing: 14) {
            Spacer()
            if let img = NSImage(named: "i3d-check") {
                Image(nsImage: img).resizable().frame(width: 96, height: 96)
                    .shadow(color: accent.opacity(0.35), radius: 18)
            }
            Text(model.test ? L("Test: published") : L("Report published"))
                .font(.system(size: 20, weight: .semibold))
            Text(model.test ? L("This was a test: nothing was sent.") : L("It was written to your threads."))
                .font(.system(size: 13)).foregroundStyle(.secondary)
            Button(L("Done")) { model.close() }
                .keyboardShortcut(.defaultAction)
                .controlSize(.large)
                .padding(.top, 6)
            Spacer()
        }
        .frame(maxWidth: .infinity)
    }

    // MARK: Footer: Later, Back, Next / Publish

    private var footer: some View {
        HStack(spacing: 10) {
            Button(L("Later")) { model.close() }
                .keyboardShortcut(.cancelAction)
            Spacer()
            if model.sending { ProgressView().controlSize(.small) }
            if canGoBack {
                Button(L("Back")) { model.back() }.disabled(model.sending)
            }
            Button(primaryTitle) { model.next() }
                .keyboardShortcut(writing ? KeyboardShortcut("\r", modifiers: .command) : .defaultAction)
                .disabled(model.sending || (model.phase == .review && !model.missing.isEmpty))
                .controlSize(.large)
        }
        .padding(.horizontal, 22).padding(.vertical, 12)
    }

    private var canGoBack: Bool {
        switch model.phase {
        case .question(let i): return i > 0
        case .review: return !model.questions.isEmpty
        case .published: return false
        }
    }

    private var primaryTitle: String {
        switch model.phase {
        case .question(let i): return i + 1 < model.questions.count ? L("Next") : L("Review")
        case .review: return L("Publish")
        case .published: return L("Done")
        }
    }

    /// 1–9 pick a choice while not writing.
    private var keys: some View {
        ZStack {
            ForEach(1..<10, id: \.self) { n in
                Button("") { if !writing { model.pick(n - 1) } }
                    .keyboardShortcut(KeyEquivalent(Character("\(n)")), modifiers: [])
                    .opacity(0)
            }
        }
        .frame(width: 0, height: 0)
    }
}

/// A choice as a card: its key, its label and what it does; the recommended
/// one marked; the picked one lit.
private struct ChoiceCard: View {
    let key: Int
    let title: String
    let detail: String
    let recommended: Bool
    let selected: Bool
    let accent: Color
    let action: () -> Void
    @State private var hover = false

    var body: some View {
        Button(action: action) {
            HStack(alignment: .top, spacing: 12) {
                Text("\(key)")
                    .font(.system(size: 11, weight: .semibold, design: .rounded))
                    .frame(width: 20, height: 20)
                    .background(Circle().fill(selected ? accent : Color.primary.opacity(0.08)))
                    .foregroundStyle(selected ? .white : .secondary)
                VStack(alignment: .leading, spacing: 3) {
                    HStack(spacing: 6) {
                        Text(title).font(.system(size: 13.5, weight: .semibold)).foregroundStyle(.primary)
                        if recommended { Chip(text: L("Recommended"), color: accent) }
                    }
                    if !detail.isEmpty {
                        Text(detail).font(.system(size: 12)).foregroundStyle(.secondary)
                            .multilineTextAlignment(.leading).fixedSize(horizontal: false, vertical: true)
                    }
                }
                Spacer(minLength: 0)
                Image(systemName: selected ? "largecircle.fill.circle" : "circle")
                    .font(.system(size: 15)).foregroundStyle(selected ? accent : Color.secondary.opacity(0.6))
            }
            .padding(12)
            .background(RoundedRectangle(cornerRadius: 11)
                .fill(selected ? accent.opacity(0.12) : Color.primary.opacity(hover ? 0.06 : 0.035)))
            .overlay(RoundedRectangle(cornerRadius: 11)
                .stroke(selected ? accent.opacity(0.8) : Color.primary.opacity(0.08), lineWidth: selected ? 1.5 : 1))
            .contentShape(Rectangle())
            .scaleEffect(selected ? 1.0 : hover ? 1.005 : 1)
            .animation(.easeOut(duration: 0.15), value: selected)
        }
        .buttonStyle(.plain)
        .onHover { hover = $0 }
    }
}

private struct Chip: View {
    let text: String
    let color: Color
    var body: some View {
        Text(text.uppercased())
            .font(.system(size: 9, weight: .bold)).tracking(0.4)
            .padding(.horizontal, 6).padding(.vertical, 2)
            .foregroundStyle(color)
            .background(Capsule().fill(color.opacity(0.14)))
    }
}

/// The wizard's window: one at a time, in front.
enum WizardWindow {
    private static var window: NSWindow?

    static func show(_ model: WizardModel) {
        window?.close()
        let host = NSHostingController(rootView: WizardView(model: model))
        let w = NSWindow(contentViewController: host)
        w.title = L("Your Report")
        w.styleMask = [.titled, .closable, .fullSizeContentView]
        w.titlebarAppearsTransparent = true
        w.isMovableByWindowBackground = true
        w.isReleasedWhenClosed = false
        w.center()
        let previous = model.close
        model.close = { previous(); w.close() }
        window = w
        NSApp.activate(ignoringOtherApps: true)
        w.makeKeyAndOrderFront(nil)
    }
}
