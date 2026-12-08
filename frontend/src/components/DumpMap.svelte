<script lang="ts">
  /**
   * The Dump as a map: the Blobs view (BlobGraph) over the Dump. One blob per
   * theme (the Dumper's, or a lead's), one sphere per signal — something said,
   * bigger the more it came back —, coloured by kind and fading as nobody
   * repeats it; archived ones only with "Include faded". Where a betting
   * table looks for what keeps coming back.
   *
   * The Blobs view's gestures: drag to move around, the wheel to zoom, the
   * cursor swells what it passes over. A click on a sphere opens its note
   * (its theme is changed there); on a blob's name or inside, its panel:
   * rename or pin it, merge it, shape a pitch from it (the team's leads).
   */
  import BlobGraph from './BlobGraph.svelte';
  import Icon from './Icon.svelte';
  import { api, type DumpTheme } from '../lib/api';
  import type { Look } from '../lib/encoding';
  import type { GraphGroup, GraphNode } from '../lib/graph';
  import { t } from '../lib/i18n';
  import type { Note } from './InboxSheet.svelte';
  import { BUCKET, FADE_OPACITY, KIND_SPHERE, heads as headsOf, regionOf, repeatSize, shown, unsortedOf, unsortedTeam } from '../lib/dumpMap';
  import { teams as teamStore } from '../lib/teams.svelte';

  let {
    notes,
    teams,
    lead = false,
    global = false,
    onopen,
    onchanged,
    onpitch,
    q = '',
    faded = false,
  }: {
    notes: Note[];
    /** the teams whose themes are drawn: one, or in "All teams" several
     *  (each blob then says its team) */
    teams: string[];
    /** a lead's map: a theme's leads merge it and shape pitches from it */
    lead?: boolean;
    /** the global lead also sees the global bucket */
    global?: boolean;
    onopen: (n: Note) => void;
    /** something changed (a theme renamed, merged): read again */
    onchanged?: () => void;
    onpitch?: (theme: string) => void;
    /** the toolbar's search (PlannerView owns the toolbar: the same in Map and Pool) */
    q?: string;
    /** "Include faded" */
    faded?: boolean;
  } = $props();

  let themes = $state<DumpTheme[]>([]);
  let error = $state('');
  async function loadThemes() {
    if (!teams.length) { themes = []; return; }
    themes = (await Promise.all(teams.map((tm) => api.dumpThemes(tm).then((r) => r.themes).catch(() => [] as DumpTheme[])))).flat();
  }
  $effect(() => { void teams.join(); void notes.length; loadThemes(); });
  const multi = $derived(teams.length > 1);
  const teamOf = (region: string) => themes.find((th) => th.id === region)?.team ?? unsortedTeam(region);
  const named = (label: string, team: string) => (multi && team ? `${label} · ${teamStore.name(team)}` : label);


  const themeIds = $derived(new Set(themes.map((th) => th.id)));
  const drawn = $derived(shown(notes, faded));
  // One sphere per signal: an item and its repeats count once.
  const heads = $derived(headsOf(drawn.visible));
  const groupOf = (n: Note) => regionOf(n, themeIds);
  // What floats over the top of the canvas: the planner's header (46 px) and
  // this toolbar. The camera frames below it and the zoom pill sits under it.
  const TOP = 46 + 56;
  const nameOf = (n: Note) => {
    const title = n.labels?.title || n.text;
    return n.labels?.repeats ? `${title} · ×${n.labels.repeats + 1}` : title;
  };
  const nodes = $derived<(GraphNode & { note: Note })[]>(heads.map((n) => ({
    id: n.id, name: nameOf(n), team: n.team ?? '', project: n.from, group: groupOf(n),
    life: 'hot', level: 'calm', priority: '', kind: 'threads', note: n,
  })));
  const groups = $derived.by<GraphGroup[]>(() => {
    const used = new Set(nodes.map((n) => n.group));
    const sized = [...themes].sort((a, b) => b.items - a.items || a.label.localeCompare(b.label));
    return [
      ...sized.filter((th) => used.has(th.id)).map((th) => ({ id: th.id, name: named(th.label, th.team) + (th.pinned ? ' 📌' : '') })),
      ...teams.filter((tm) => used.has(unsortedOf(tm))).map((tm) => ({ id: unsortedOf(tm), name: named(t('Unsorted'), tm) })),
      ...(global && used.has(BUCKET) ? [{ id: BUCKET, name: t('Global bucket') }] : []),
    ];
  });
  const matches = (n: Note) => {
    const s = q.trim().toLowerCase();
    return !s || `${n.text} ${n.labels?.title ?? ''} ${n.labels?.summary ?? ''} ${n.body ?? ''}`.toLowerCase().includes(s);
  };
  const looks = $derived(new Map<string, Look>(heads.map((n) => [n.id, {
    size: repeatSize(n.labels?.repeats),
    sphere: KIND_SPHERE[n.labels?.kind ?? 'none'],
    match: matches(n),
    fade: FADE_OPACITY[n.labels?.fade ?? 'fresh'],
  }])));
  // A lead reads a theme's totals; anyone else, only their own spheres.
  const meta = (g: { id: string; members: unknown[] }) => {
    const th = themes.find((x) => x.id === g.id);
    return th && teamStore.leads(th.team)
      ? t('{items} items · {signals} signals', { items: th.items, signals: th.signals })
      : t('{n} signals', { n: g.members.length });
  };

  // ---- the theme's panel ----
  let selected = $state('');
  const theme = $derived(themes.find((th) => th.id === selected));
  const members = $derived(heads.filter((n) => groupOf(n) === selected));
  let label = $state('');
  let mergeInto = $state('');
  $effect(() => { label = theme?.label ?? ''; mergeInto = ''; });
  const leadsTheme = $derived(!!theme && teamStore.leads(theme.team));
  async function act(go: () => Promise<unknown>) {
    error = '';
    try { await go(); await loadThemes(); onchanged?.(); } catch (e) { error = (e as Error).message; }
  }
  const rename = () => theme && label.trim() && label.trim() !== theme.label && act(() => api.saveDumpTheme(theme.id, { label: label.trim() }));
  const pin = () => theme && act(() => api.saveDumpTheme(theme.id, { pinned: !theme.pinned }));
  const merge = () => theme && mergeInto && act(async () => { await api.mergeDumpTheme(theme.id, mergeInto); selected = mergeInto; });
  const regionName = (id: string) =>
    id === BUCKET ? t('Global bucket')
    : unsortedTeam(id) ? named(t('Unsorted'), unsortedTeam(id))
    : named(themes.find((th) => th.id === id)?.label ?? '', teamOf(id));
</script>

<!-- The whole screen is the canvas, under the planner's blurred header: the
     toolbar floats inside it, below the header; the kinds sit at the bottom
     left, the hints above the HUD at the bottom right. -->
<div class="dmap">
  <div class="stage">
    <BlobGraph {nodes} universe={nodes} {groups} links={[]} kind="threads" canvas fury={false} {looks} padTop={TOP}
      resetKey={`${teams.join()}:${faded}`} empty={t('Nothing in the Dump to draw.')}
      onopen={(node) => onopen(node.note)} ongroup={(id) => (selected = id)} groupMeta={meta}>
      {#snippet legend()}
        <div class="legend kinds" aria-label={t('Kinds')}>
          {#each Object.values(KIND_SPHERE) as s (s.key)}<span><i style:background={`linear-gradient(150deg, ${s.g1}, ${s.g2}, ${s.g3})`}></i>{s.label}</span>{/each}
        </div>
        <div class="legend hints">
          <span>{t('Size: how often it came back')}</span>
          <span>{t('Faint: nobody repeated it')}</span>
          <span>{t('Drag to move · wheel to zoom')}</span>
          <span>{t('Click a theme for its panel')}</span>
        </div>
      {/snippet}
    </BlobGraph>

    {#if error}<p class="err" role="alert">{error}</p>{/if}

    {#if selected}
      <aside class="panel" aria-label={regionName(selected)}>
        <header>
          {#if theme && leadsTheme}
            <input class="tname" bind:value={label} maxlength="80" aria-label={t('Theme name')}
              onblur={rename} onkeydown={(e) => { if (e.key === 'Enter') (e.currentTarget as HTMLInputElement).blur(); }} />
            <button type="button" class="icon" class:on={theme.pinned} title={theme.pinned ? t('Unpin: it can fade') : t('Pin: it never fades away')} onclick={pin}><Icon of="pin" tint={theme.pinned} size="1.1rem" /></button>
          {:else}
            <b class="tname">{regionName(selected)}</b>
          {/if}
          <button type="button" class="icon" aria-label={t('Close')} onclick={() => (selected = '')}>✕</button>
        </header>
        {#if theme?.summary}<p class="faint sum">{theme.summary}</p>{/if}
        <ul>
          {#each members as n (n.id)}
            {@const s = KIND_SPHERE[n.labels?.kind ?? 'none']}
            <li><button type="button" onclick={() => onopen(n)}>
              <i style:background={`linear-gradient(150deg, ${s.g1}, ${s.g2}, ${s.g3})`}></i>
              <span>{n.labels?.title || n.text}</span>
              {#if n.labels?.repeats}<b>×{n.labels.repeats + 1}</b>{/if}
            </button></li>
          {/each}
        </ul>
        {#if theme && leadsTheme && lead}
          <div class="acts">
            {#if onpitch}
              <!-- Only where the team works with the betting table. -->
              <button type="button" class="btn btn-sm preset-filled-primary-500" onclick={() => onpitch?.(theme.id)}>
                <Icon of="cards" tint size="1rem" /> {t('Shape a pitch')}
              </button>
            {/if}
            {#if themes.some((x) => x.id !== theme.id && x.team === theme.team)}
              <span class="merge">
                <select bind:value={mergeInto} aria-label={t('Merge into')}>
                  <option value="">{t('Merge into…')}</option>
                  {#each themes.filter((x) => x.id !== theme.id && x.team === theme.team) as x (x.id)}<option value={x.id}>{x.label}</option>{/each}
                </select>
                <button type="button" class="btn btn-sm preset-tonal-surface" disabled={!mergeInto} onclick={merge}>{t('Merge')}</button>
              </span>
            {/if}
          </div>
        {/if}
        {#if theme && leadsTheme}<p class="faint hint">{t('Renaming or pinning makes it yours: the Dumper will not rename or merge it away.')}</p>{/if}
      </aside>
    {/if}
  </div>
</div>

<style>
  .dmap { position: absolute; inset: 0; }
  .stage { position: absolute; inset: 0; }
  /* The zoom pill on the planner's toolbar row: below the blurred header. */
  .stage { --controls-top: calc(var(--topbar-h, 46px) + 0.75rem); }
  .stage :global(.graph.canvas) { position: absolute; inset: 0; height: auto; }
  .faint { color: var(--muted); }
  .err { position: absolute; z-index: 3; top: calc(var(--topbar-h, 46px) + 3.6rem); left: 50%; transform: translateX(-50%); margin: 0;
    padding: 0.3rem 0.7rem; border-radius: 999px; background: var(--surface-solid); color: var(--color-error-500, #c33); font-size: 0.85rem; }
  /* The legends, stacked: the kinds at the bottom left of the screen, the
     hints over the planner's HUD (42 px buttons at 1 rem) at the bottom right. */
  .legend { position: absolute; z-index: 2; display: flex; flex-direction: column; gap: 0.3rem; color: var(--faint); font-size: 0.74rem; pointer-events: none; }
  .legend.kinds { left: 1rem; bottom: 1rem; }
  .legend.kinds span { display: inline-flex; align-items: center; gap: 0.4rem; }
  .legend.hints { right: 1rem; bottom: calc(1rem + 42px + 0.8rem); align-items: flex-end; text-align: right; }
  .kinds i, .panel li i { display: inline-block; width: 0.7rem; height: 0.7rem; border-radius: 999px; }
  .panel { position: absolute; z-index: 3; top: calc(var(--topbar-h, 46px) + 0.75rem); right: 1rem; bottom: calc(1rem + 42px + 0.8rem); width: min(22rem, calc(100% - 2rem)); display: flex; flex-direction: column; gap: 0.5rem;
    padding: 0.8rem; border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid); box-shadow: 0 10px 30px rgb(0 0 0 / 0.18); }
  .panel header { display: flex; align-items: center; gap: 0.4rem; }
  .tname { flex: 1; min-width: 0; padding: 0.1rem 0.3rem; border: 1px solid transparent; border-radius: 8px; background: transparent; color: var(--text); font-family: var(--font-display); font-size: 1.2rem; }
  input.tname:hover, input.tname:focus { border-color: var(--line); outline: none; }
  .icon { display: grid; place-items: center; width: 1.9rem; height: 1.9rem; padding: 0; border: 0; border-radius: 999px; background: transparent; color: var(--muted); }
  .icon:hover, .icon.on { background: var(--hover); }
  .sum { margin: 0; font-size: 0.85rem; }
  .panel ul { flex: 1; min-height: 0; overflow-y: auto; margin: 0; padding: 0; list-style: none; display: grid; align-content: start; gap: 0.2rem; }
  .panel li button { display: flex; align-items: center; gap: 0.45rem; width: 100%; padding: 0.35rem 0.4rem; border: 0; border-radius: 8px; background: transparent; color: inherit; text-align: left; font-size: 0.88rem; }
  .panel li button:hover { background: var(--hover); }
  .panel li span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .panel li b { color: var(--accent); font-size: 0.8rem; }
  .acts { display: flex; flex-wrap: wrap; gap: 0.4rem; align-items: center; }
  .merge { display: inline-flex; gap: 0.3rem; }
  .merge select { padding: 0.15rem 0.4rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-solid); color: var(--text); font-size: 0.85rem; max-width: 10rem; }
  .hint { margin: 0; font-size: 0.75rem; }
  /* On a phone the toolbar is Map / Pool alone, and the fit button shares
     its row: the panel opens under that row. */
  @media (max-width: 720px) {
    .panel { top: calc(var(--topbar-h, 46px) + 3.6rem); left: 0.75rem; right: 0.75rem; width: auto; bottom: calc(0.75rem + 12px + var(--hud-size) + 0.6rem + var(--safe-b)); }
    /* The kinds in one row above the HUD; the hints are about a mouse. */
    .legend.kinds { flex-direction: row; flex-wrap: wrap; gap: 0.2rem 0.8rem; bottom: calc(0.75rem + 12px + var(--hud-size) + 0.5rem + var(--safe-b)); }
    .legend.hints { display: none; }
  }
</style>
