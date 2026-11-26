// What just happened at the betting table, as short notes bottom-left: a bet,
// a pass, a card brought to the felt or dealt into the hand, by you or by
// another lead (read from the table's live reloads). They fade on their own.
// One stack for every table on screen ("All teams" shows several).

export type TableToast = { id: number; sym: string; tone: 'bet' | 'pass' | 'deal' | 'table'; title: string; sub?: string };

const LIFE = 5200;
const MAX = 4;
let seq = 0;

export const tableToasts = $state<{ list: TableToast[] }>({ list: [] });

export function toast(t: Omit<TableToast, 'id'>) {
  const id = ++seq;
  tableToasts.list = [...tableToasts.list, { ...t, id }].slice(-MAX);
  setTimeout(() => (tableToasts.list = tableToasts.list.filter((x) => x.id !== id)), LIFE);
}
