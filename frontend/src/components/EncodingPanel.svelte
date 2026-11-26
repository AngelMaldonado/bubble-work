<script lang="ts">
  // What the bubbles' size and color say, and what is highlighted: the
  // lib/encoding model, by hand. A search over three columns (size, color,
  // highlight), opened from the filter button under the view's zoom.
  import { t } from '../lib/i18n';
  import { COLOR_LABELS, DEFAULT_ENCODING, PRESET_LABELS, SIZE_LABELS, sizeApplies, toggleSize, type ColorBy, type Encoding, type Preset, type SizeBy } from '../lib/encoding';

  let { value = $bindable(), level, onclose }: { value: Encoding; level: 'bubbles' | 'threads'; onclose: () => void } = $props();
  const sizes = Object.entries(SIZE_LABELS) as [SizeBy, string][];
  const colors = Object.entries(COLOR_LABELS) as [ColorBy, string][];
  const presets = Object.entries(PRESET_LABELS) as [Preset, string][];
  const set = (patch: Partial<Encoding>) => (value = { ...value, ...patch });
  const toggle = (p: Preset) => set({ presets: value.presets.includes(p) ? value.presets.filter((x) => x !== p) : [...value.presets, p] });
</script>

<div class="enc" role="dialog" aria-label={t('Size, color and filters')} tabindex="-1"
  onkeydown={(e) => { if (e.key === 'Escape') onclose(); }}>
  <header>
    <b>{t('What the bubbles say')}</b>
    <button class="x" aria-label={t('Close')} onclick={onclose}>✕</button>
  </header>
  <input class="input" placeholder={t('Name, project or tag…')} value={value.text} oninput={(e) => set({ text: e.currentTarget.value })}
    aria-label={t('Search the bubbles')} autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
  <!-- One column per question: how big, which color, what stands out. -->
  <div class="cols">
    <section>
      <h5>{t('Size')}</h5>
      <div class="list" role="group" aria-label={t('What size shows (several can be added up)')}>
        {#each sizes as [k, label] (k)}
          {#if sizeApplies(k, level)}
            <button class:on={value.size.includes(k)} aria-pressed={value.size.includes(k)} onclick={() => set({ size: toggleSize(value.size, k) })}>
              <span class="box multi" aria-hidden="true"></span>{t(label)}
            </button>
          {/if}
        {/each}
      </div>
      <p class="hint">{t('Pick several to add them up; "Same" clears them.')}</p>
    </section>
    <section>
      <h5>{t('Color')}</h5>
      <div class="list" role="group" aria-label={t('What color shows')}>
        {#each colors as [k, label] (k)}
          <button class:on={value.color === k} aria-pressed={value.color === k} onclick={() => set({ color: k })}>
            <span class="box one" aria-hidden="true"></span>{t(label)}
          </button>
        {/each}
      </div>
    </section>
    <section>
      <h5>{t('Highlight')}</h5>
      <div class="list" role="group" aria-label={t('Filters')}>
        {#each presets as [k, label] (k)}
          <button class:on={value.presets.includes(k)} aria-pressed={value.presets.includes(k)} onclick={() => toggle(k)}>
            <span class="box multi" aria-hidden="true"></span>{t(label)}
          </button>
        {/each}
      </div>
    </section>
  </div>
  <footer>
    <div class="chips" role="group" aria-label={t('What does not pass the filter')}>
      <button class:on={value.mode === 'dim'} aria-pressed={value.mode === 'dim'} onclick={() => set({ mode: 'dim' })}>{t('Dim the rest')}</button>
      <button class:on={value.mode === 'hide'} aria-pressed={value.mode === 'hide'} onclick={() => set({ mode: 'hide' })}>{t('Hide the rest')}</button>
    </div>
    <button class="reset" onclick={() => (value = { ...DEFAULT_ENCODING })}>{t('Reset')}</button>
  </footer>
</div>

<style>
  .enc {
    width: min(46rem, calc(100vw - 2rem)); max-height: min(36rem, calc(100dvh - 9rem)); overflow-y: auto;
    padding: 0.9rem 1rem; border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid);
    box-shadow: 0 12px 40px rgb(0 0 0 / 0.3); display: grid; gap: 0.75rem;
  }
  header, footer { display: flex; align-items: center; justify-content: space-between; gap: 0.6rem; flex-wrap: wrap; }
  .x { width: 28px; height: 28px; border-radius: 999px; }
  .x:hover { background: var(--hover); }
  .input { width: 100%; font-size: 0.85rem; }
  /* Three columns, each a question; on a narrow screen they stack. */
  .cols { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.4rem 1rem; }
  .cols section { min-width: 0; padding-left: 0.75rem; border-left: 1px solid var(--line); }
  .cols section:first-child { padding-left: 0; border-left: 0; }
  h5 { margin: 0 0 0.4rem; font-size: 0.68rem; font-weight: 800; letter-spacing: 0.1em; text-transform: uppercase; color: var(--muted); }
  .list { display: grid; gap: 0.1rem; }
  .list button {
    display: flex; align-items: center; gap: 0.5rem; width: 100%; padding: 0.28rem 0.45rem; border-radius: 8px;
    font-size: 0.82rem; text-align: left; color: var(--text);
  }
  .list button:hover { background: var(--hover); }
  .list button.on { background: color-mix(in oklab, var(--accent) 14%, transparent); font-weight: 650; }
  .list button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
  /* A square for what adds up (several at once), a circle for a single pick. */
  .box { flex: none; width: 0.85rem; height: 0.85rem; border: 1.5px solid var(--muted); border-radius: 3px; }
  .box.one { border-radius: 999px; }
  .on .box { border-color: var(--accent); background: var(--accent); box-shadow: inset 0 0 0 2px var(--surface-solid); }
  .chips { display: flex; flex-wrap: wrap; gap: 0.3rem; }
  .chips button { padding: 0.25rem 0.6rem; border-radius: 999px; border: 1px solid var(--line); font-size: 0.8rem; }
  .chips button:hover { background: var(--hover); }
  .chips button.on { background: color-mix(in oklab, var(--accent) 22%, transparent); border-color: color-mix(in oklab, var(--accent) 60%, var(--line)); font-weight: 650; }
  .hint { margin: 0.35rem 0 0; color: var(--faint); font-size: 0.72rem; }
  .reset { font-size: 0.8rem; color: var(--muted); text-decoration: underline; }
  @media (max-width: 650px) {
    .cols { grid-template-columns: 1fr; }
    .cols section { padding-left: 0; border-left: 0; padding-top: 0.5rem; border-top: 1px solid var(--line); }
    .cols section:first-child { padding-top: 0; border-top: 0; }
  }
</style>
