// A row of tabs that stays one row: what fits is shown, the rest goes behind a
// «…» tile. When the chosen tab is one of the hidden ones, the tile itself
// shows it (with a small «…»), so the row keeps its order and nothing swaps.

/** How many of `widths`, in order, fit in `room` beside a tile `tile` wide. */
function fitting(widths: number[], room: number, tile: number, gap: number): number {
  let used = tile;
  let n = 0;
  for (; n < widths.length; n++) {
    const next = used + gap + widths[n];
    if (next > room) break;
    used = next;
  }
  return n;
}

/** Which of `keys` are shown in the row, given each tab's width, the room,
 *  the bare «…» tile's width, the gap between items, the chosen tab, and what
 *  the tile adds to a tab's width when it shows the chosen one (`extra`: the
 *  small «…»). All shown when they all fit. A chosen tab not in the result
 *  goes in the tile. */
export function fitTabs<K>(keys: K[], widths: number[], room: number, more: number, gap: number, chosen: K, extra: number): K[] {
  const total = widths.reduce((s, w) => s + w, 0) + gap * Math.max(0, widths.length - 1);
  if (total <= room) return [...keys];
  const n = Math.max(1, fitting(widths, room, more, gap));
  const at = keys.indexOf(chosen);
  if (at < n) return keys.slice(0, n);
  // The chosen tab rides in the tile, which grows to hold it: fewer may fit.
  return keys.slice(0, fitting(widths, room, widths[at] + extra, gap));
}
