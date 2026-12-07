// The app's icons: 3D renders generated with Codex in the style of the
// artifacts' brain — clay at rest, colour on hover.
// They live in `public/i3d/<name>-clay.png` and `-color.png`.
//
// An emoji in a string was how everything was drawn, and many of those strings
// are DATA (a bubble's band, a sidebar pin's face). That is why `Icon` accepts
// an emoji or a name, and this map is the only translation: data saying 🔥 is
// drawn with the `fire` icon without anyone changing the model.
//
// What is missing here is not an oversight: typographic glyphs (← ⌘ ✕ ↵ …) are
// interface text, and an emoji inside a `title`, an `<option>` or a mermaid
// label can only be text.
export const ICONS = [
  'fire', 'dormant', 'tombstone', 'trophy', 'thread', 'bubble', 'compass', 'search',
  'calendar', 'check', 'people', 'trash', 'book', 'board', 'inbox', 'chat', 'pin',
  'eyes', 'pencil', 'cabinet', 'sun', 'moon', 'theme', 'robot', 'gear', 'door',
  'paperclip', 'map', 'tools', 'document', 'key', 'warning', 'question', 'arrow',
  'target', 'numbers', 'image', 'link', 'brain', 'prompt',
  // AI fury: the robot's head in four moods (internal/fury).
  'zen', 'irritated', 'furious', 'unleashed',
  // The cycle badge: the week of a cycle (warm) and of a cooldown (frosted).
  'cycle-1', 'cycle-2', 'cycle-3', 'cycle-4', 'cycle-5', 'cycle-6', 'cycle-7', 'cycle-8',
  'cooldown-1', 'cooldown-2',
  // The board's layouts, for the HUD button that cycles through them.
  'buoyancy', 'blobs', 'graph3d',
  // Inputs: the Dump (raw captures), the Inbox's bet cards, the betting
  // table's chips and an idea (💡 capture).
  'dump', 'cards', 'chips', 'idea',
  // The Cycles page (Flow): work in repeating cycles.
  'cycles',
  // The AIs as characters, one pose per mood (Mascot): the Dumper, a
  // raccoon; the Watcher, an owl.
  'dumper-working', 'dumper-asleep', 'dumper-error',
  'watcher-working', 'watcher-asleep', 'watcher-error',
  // The checkout: when the day's Report is collected (Settings, BubbleBar).
  'alarm',
] as const;
export type IconName = (typeof ICONS)[number];

const byEmoji: Record<string, IconName> = {
  '🔥': 'fire', '😴': 'dormant', '🪦': 'tombstone', '🏆': 'trophy', '🧵': 'thread',
  '🫧': 'bubble', '🧭': 'compass', '🔍': 'search', '🗓': 'calendar', '📅': 'calendar',
  '✅': 'check', '👥': 'people', '🗑': 'trash', '📖': 'book', '🗂': 'board',
  '📥': 'inbox', '💬': 'chat', '📌': 'pin', '👀': 'eyes', '✏': 'pencil', '🗄': 'cabinet',
  '☀': 'sun', '🌙': 'moon', '🌗': 'theme', '🤖': 'robot', '⚙': 'gear', '🚪': 'door',
  '📎': 'paperclip', '🗺': 'map', '🛠': 'tools', '📄': 'document', '🔑': 'key',
  '⚠': 'warning', '❓': 'question', '➡': 'arrow', '🎯': 'target', '🔢': 'numbers',
  '🖼': 'image', '🔗': 'link', '🧠': 'brain', '📜': 'prompt',
  // 🔥 is still heat: "Unleashed" is asked for by name (furyIcon).
  '😌': 'zen', '😤': 'irritated', '😡': 'furious',
  '💡': 'idea', '🃏': 'cards', '🗃': 'dump',
};

/** The icon for a fury level, 0 to 3. By name, not emoji: the 🔥 of
 *  "Unleashed" is the same as the hot heat band's. */
export const furyIcon = (level: number): IconName =>
  (['zen', 'irritated', 'furious', 'unleashed'] as const)[Math.max(0, Math.min(3, level))];

/** The icon for an emoji or a name; null if there is none (the text is drawn). */
export function iconFor(of: string): IconName | null {
  if ((ICONS as readonly string[]).includes(of)) return of as IconName;
  return byEmoji[of.replace(/\uFE0F/g, '')] ?? null;
}

/** clay: clay (at rest) · color: the brand gradient (hover) · tint: the
 *  object's natural colours — orange fire, golden trophy — for what is always
 *  shown lit (menu, bands, floating buttons). */
export type IconVariant = 'clay' | 'color' | 'tint';
export const iconSrc = (n: IconName, v: IconVariant) =>
  // The brain lives apart (public/brain/) and its NATURAL colour is
  // `tint.png`, the same as the artifacts orb; `color.png` is the tinted variant.
  n === 'brain' ? `/brain/${v}.png` : `/i3d/${n}-${v}.png`;
