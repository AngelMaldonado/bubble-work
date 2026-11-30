/**
 * The UI's language. English is the source: components write English inside
 * `t('…')`, and Spanish is a catalogue keyed by that English text, split by area
 * in `lib/i18n/es/*.ts` (each file default-exports a record) so several people
 * can work on it without touching the same file.
 *
 * The language is the person's choice (prefs.language) or, without one, the
 * instance's (features.language, set by a global lead). The last one known is
 * kept in localStorage, so a reload does not flash the other language. The
 * server is told with the X-Bubble-Lang header (api.ts), and answers in it.
 */
export type Lang = 'en' | 'es';

// Vite replaces this call when it bundles; under bun's test runner it does not
// exist, and the tests run against the English source.
let modules: Record<string, { default: Record<string, string> }> = {};
try {
  modules = import.meta.glob('./i18n/es/*.ts', { eager: true }) as typeof modules;
} catch {
  /* not under Vite */
}
const ES: Record<string, string> = {};
for (const m of Object.values(modules)) Object.assign(ES, m.default);

const KEY = 'bw.lang';
function remembered(): Lang {
  try {
    const v = localStorage.getItem(KEY);
    if (v === 'en' || v === 'es') return v;
  } catch {
    /* private mode: no memory */
  }
  return 'en';
}

// Plain state, not runes: `api.ts` imports this and must run under bun's test
// runner. Changing the language reloads the page, so every screen renders again
// in it; it happens rarely (a setting, or the first visit on this device).
let instance: Lang = remembered();
let person: Lang | '' = '';

export const i18n = {
  get lang(): Lang {
    return person || instance;
  },
  get person(): Lang | '' {
    return person;
  },
  /** what the server and the person say; reloads when the language changes */
  set(inst?: string, pers?: string) {
    const before = remembered();
    if (inst === 'en' || inst === 'es') instance = inst;
    person = pers === 'en' || pers === 'es' ? pers : '';
    let stored = false;
    try {
      localStorage.setItem(KEY, this.lang);
      stored = localStorage.getItem(KEY) === this.lang;
    } catch {
      /* private mode */
    }
    if (typeof document !== 'undefined') {
      document.documentElement.lang = this.lang;
      // Only when the choice is remembered: without storage a reload would
      // come back to English and loop. Then the page stays as it is.
      if (stored && before !== this.lang) location.reload();
    }
  },
};

/** English text in the UI's language. `{name}` in it is replaced from `vars`. */
export function t(en: string, vars?: Record<string, string | number>): string {
  let s = i18n.lang === 'es' ? (ES[en] ?? en) : en;
  if (vars) s = s.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m));
  return s;
}

/** The catalogue, for tests. */
export const catalogue = { es: ES };
