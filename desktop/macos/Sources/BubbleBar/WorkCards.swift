// The person's own work in a team's cycle as menu cards with the app's 3D
// icons (i3d-*.png): how many they worked on, how many got done. Only SwiftUI
// and plain values, so it renders outside the app too.

import SwiftUI

struct WorkCardsModel {
    /// "TI · your work so far"
    let title: String
    let cards: [WorkCard]
}

/// One kind of the person's work in the cycle: bets, bubbles, threads, grills.
struct WorkCard: Identifiable {
    enum Kind: String { case bets, bubbles, threads, grills }
    let kind: Kind
    let worked: Int
    /// "8 done"
    let done: String
    /// "Threads"
    let label: String
    /// How many wait on the person now (grills to answer): a badge.
    var waiting = 0
    var id: String { kind.rawValue }

    /// Its 3D icon, as the cooldown scene's.
    var image: String {
        switch kind {
        case .bets: return "i3d-chips"
        case .bubbles: return "i3d-bubble"
        case .threads: return "i3d-thread"
        case .grills: return "i3d-question"
        }
    }

    /// Its tone, as the scene's tiles.
    var tone: Color {
        switch kind {
        case .bets: return Color(red: 251 / 255, green: 191 / 255, blue: 36 / 255)
        case .bubbles: return Color(red: 251 / 255, green: 146 / 255, blue: 60 / 255)
        case .threads: return Color(red: 244 / 255, green: 114 / 255, blue: 182 / 255)
        case .grills: return Color(red: 167 / 255, green: 139 / 255, blue: 250 / 255)
        }
    }
}

struct WorkCards: View {
    let model: WorkCardsModel
    /// Each card opens its kind's list.
    var openCard: (WorkCard.Kind) -> Void = { _ in }

    var body: some View {
        VStack(alignment: .leading, spacing: 7) {
            Text(model.title.uppercased())
                .font(.system(size: 9, weight: .heavy)).tracking(0.8)
                .foregroundStyle(.secondary)
            HStack(spacing: 6) {
                ForEach(model.cards) { card in
                    Button { openCard(card.kind) } label: { CardView(card: card) }
                        .buttonStyle(.plain)
                }
            }
        }
    }
}

/// A card: the icon, how many were worked on, how many got done, the kind.
private struct CardView: View {
    let card: WorkCard
    @Environment(\.colorScheme) private var scheme
    @State private var hover = false

    var body: some View {
        VStack(spacing: 1) {
            Group {
                if let img = NSImage(named: card.image) {
                    Image(nsImage: img).resizable().interpolation(.high).scaledToFit()
                } else {
                    Circle().fill(card.tone.opacity(0.5))
                }
            }
            .frame(width: 30, height: 30)
            .shadow(color: .black.opacity(0.3), radius: 4, y: 3)
            .padding(.bottom, 2)
            Text("\(card.worked)")
                .font(.system(size: 20, weight: .semibold, design: .rounded).monospacedDigit())
                .foregroundStyle(card.tone)
            Text(card.done)
                .font(.system(size: 10).monospacedDigit()).foregroundStyle(.secondary).lineLimit(1)
            Text(card.label.uppercased())
                .font(.system(size: 8.5, weight: .heavy)).tracking(0.6)
                .foregroundStyle(.primary.opacity(0.75)).lineLimit(1).minimumScaleFactor(0.8)
                .padding(.top, 1)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 8)
        .padding(.horizontal, 4)
        .background(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .fill(RadialGradient(colors: [card.tone.opacity(scheme == .dark ? 0.2 : 0.16), card.tone.opacity(0.02)],
                                     center: .top, startRadius: 0, endRadius: 70))
        )
        .overlay(RoundedRectangle(cornerRadius: 12, style: .continuous).stroke(card.tone.opacity(hover ? 0.8 : 0.3), lineWidth: hover ? 1.5 : 1))
        .overlay(alignment: .topTrailing) {
            if card.waiting > 0 {
                Text("\(card.waiting)")
                    .font(.system(size: 9, weight: .bold).monospacedDigit()).foregroundStyle(.white)
                    .padding(.horizontal, 5).frame(minWidth: 16, minHeight: 16)
                    .background(Capsule().fill(Color(red: 0.94, green: 0.16, blue: 0.2)))
                    .offset(x: 4, y: -4)
            }
        }
        .scaleEffect(hover ? 1.03 : 1)
        .animation(.easeOut(duration: 0.12), value: hover)
        .contentShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
        .onHover { hover = $0 }
    }
}
