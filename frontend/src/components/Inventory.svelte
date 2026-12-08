<script lang="ts">
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  import Icon from './Icon.svelte';
  // The inventory: where what makes all this work lives.
  //
  // VPS, domains, contracted services, licences. It is not work —documenting a
  // server is not evidence that reality changed, and this warms nothing— but
  // it is the first thing somebody looks for at three in the morning, and until
  // now it lived in one person's head or in a chat nobody can find.
  //
  // Two levels and a detail: the gallery of groups, their things inside, and
  // the modal with what to know about one. Two levels because "where is the
  // DNS?" and "when does THIS domain renew?" are different questions, and a
  // flat list of forty rows answers neither well.
  import { DatePicker, Dialog, Portal, parseDate } from '@skeletonlabs/skeleton-svelte';
  import { weekStart } from '../lib/weekStart.svelte';
  import { api, type InvGroup, type InvItem } from '../lib/api';
  import { guess, lit } from '../lib/art';
  import { logos } from '../lib/logos.svelte';
  import InvTile from './InvTile.svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { ago } from '../lib/when';
  import Prose from './Prose.svelte';
  import MarkdownField from './MarkdownField.svelte';
  import ThemeToggle from './ThemeToggle.svelte';
  import { limited } from '../lib/limits.svelte';
  import { i18n, t } from '../lib/i18n';
  import { narrow } from '../lib/viewport.svelte';

  let {
    onback,
    onsearch,
    canWrite = false,
  }: {
    onback?: () => void;
    onsearch?: () => void;
    /** the global lead writes; the rest read — and only if it was assigned to them */
    canWrite?: boolean;
  } = $props();

  let groups = $state<InvGroup[]>([]);
  let items = $state<InvItem[]>([]);
  let inGroup = $state<InvGroup | null>(null);
  let open = $state<InvItem | null>(null);
  let html = $state('');
  let error = $state('');

  // Creating a group, with its piece. It lives on screen and not in the
  // PocketBase panel because choosing the drawing IS part of creating the
  // category: you see how the gallery will look while you decide.
  let making = $state(false);
  /** the group being edited; `null` while a new one is created */
  let editingGroup = $state<InvGroup | null>(null);
  let fresh = $state({ name: '', note: '', art: '' });
  let doom = $state<Doom>(null);

  // Creating and editing a THING. One form for both: they are the same
  // fields, and two forms would be two places to forget one.
  let thing = $state<Partial<InvItem> | null>(null);
  // Writing its notes in the editor: Escape leaves the editor (or vim's insert
  // mode), not the form.
  let notesEditing = $state(false);
  let pickingFor = $state<'group' | 'item'>('group');
  let hunting = $state('');
  let catalog = $state<{ slug: string; title: string }[]>([]);

  async function loadCatalog() {
    if (catalog.length) return;
    try {
      catalog = await fetch('/3dicons/index.json').then((r) => r.json());
    } catch {
      catalog = [];
    }
  }

  const q = $derived(hunting.trim().toLowerCase());
  const shortlist = $derived(catalog.filter((c) => c.title.toLowerCase().includes(q)).slice(0, 60));

  /** The ones that really show up in an infrastructure inventory. Three and a
   *  half thousand unfiltered brands are not a picker, they are a directory —
   *  so without a search these show, and searching shows everything else. */
  const USUAL = [
    'cloudflare', 'hetzner', 'digitalocean', 'amazonwebservices', 'googlecloud',
    'microsoftazure', 'vercel', 'netlify', 'railway', 'render', 'fly', 'linode',
    'ovh', 'namecheap', 'godaddy', 'porkbun', 'github', 'gitlab', 'docker',
    'postgresql', 'mysql', 'sqlite', 'redis', 'mongodb', 'supabase', 'firebase',
    'stripe', 'sentry', 'grafana', 'cloudinary', 'letsencrypt', 'nginx',
    'ubuntu', 'debian', 'proxmox', 'tailscale', 'wireguard', 'zoho', 'protonmail',
  ];

  const brands = $derived(
    q.length < 2
      ? USUAL.map((slug) => logos.all.find((b) => b.slug === slug)).filter(Boolean).slice(0, 40)
      : logos.all.filter((b) => b.title.toLowerCase().includes(q)).slice(0, 40),
  ) as { slug: string; title: string; hex: string }[];

  async function saveGroup() {
    const name = fresh.name.trim();
    if (!name) return;
    // Without an explicit choice, the word decides: creating "Domains" should
    // not also force choosing an icon.
    const fields = { name, note: fresh.note.trim(), art: fresh.art || guess(name) };
    try {
      if (editingGroup) await api.update('inventory_groups', editingGroup.id, fields);
      else await api.createInvGroup(fields);
      making = false;
      editingGroup = null;
      fresh = { name: '', note: '', art: '' };
      await loadGroups();
      if (inGroup) {
        inGroup = groups.find((g) => g.id === inGroup?.id) ?? null;
      }
    } catch (e) {
      error = (e as Error).message;
    }
  }

  function groupAction(what: string, g: InvGroup) {
    if (what === 'open') return enter(g);
    if (what === 'add') {
      inGroup = g;
      api.invItems(g.id).then((rows) => (items = rows));
      thing = { group: g.id };
      loadCatalog();
      return;
    }
    if (what === 'edit') {
      editingGroup = g;
      fresh = { name: g.name, note: g.note ?? '', art: g.art ?? '' };
      pickingFor = 'group';
      making = true;
      loadCatalog();
      return;
    }
    if (what === 'drop') {
      doom = {
        title: t('Delete the group “{name}”?', { name: g.name }),
        body: t('It takes the {n} things inside it with it. What they documented —where each thing lived, when it renewed— is nowhere else.', { n: String(g.items) }),
        go: async () => {
          try {
            await api.remove('inventory_groups', g.id);
            if (inGroup?.id === g.id) {
              inGroup = null;
              items = [];
            }
            await loadGroups();
          } catch (e) {
            error = (e as Error).message;
          }
        },
      };
    }
  }

  function itemAction(what: string, i: InvItem) {
    if (what === 'open') return show(i);
    if (what === 'panel' && i.url) return void window.open(i.url, '_blank', 'noreferrer');
    if (what === 'vault' && i.vault) return void window.open(i.vault, '_blank', 'noreferrer');
    if (what === 'edit') {
      thing = { ...i };
      pickingFor = 'item';
      loadCatalog();
      return;
    }
    if (what === 'drop') {
      doom = {
        title: t('Delete “{name}”?', { name: i.name }),
        body: t('It leaves the inventory. If the thing still exists and is still being paid for, deleting it here only makes sure nobody remembers it.'),
        go: async () => {
          try {
            await api.remove('inventory_items', i.id);
            if (inGroup) items = await api.invItems(inGroup.id);
            await loadGroups();
          } catch (e) {
            error = (e as Error).message;
          }
        },
      };
    }
  }

  /** The chosen day as `2026-09-15`.
   *
   *  NOT `valueAsString`: Zag formats it for the LOCALE, so with es-MX it gives
   *  "15/09/2026" and the server silently rejects it — the same bug that cost
   *  an afternoon in the planner, so here it is built by hand from the three
   *  numbers, which are the same date in any language. */
  function isoDay(d?: { year: number; month: number; day: number }) {
    if (!d) return '';
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.year}-${pad(d.month)}-${pad(d.day)}`;
  }

  const renewValue = $derived.by(() => {
    const day = (thing?.renews_at ?? '').slice(0, 10);
    if (!/^\d{4}-\d{2}-\d{2}$/.test(day)) return [];
    try {
      return [parseDate(day)];
    } catch {
      return [];
    }
  });

  /** Save a thing: the same function for a new one and a changed one. */
  async function saveThing() {
    const t = thing;
    if (!t?.name?.trim()) return;
    const fields: Record<string, unknown> = {
      group: t.group,
      name: t.name.trim(),
      provider: t.provider ?? '',
      url: t.url ?? '',
      vault: t.vault ?? '',
      cost: t.cost ?? '',
      notes: t.notes ?? '',
      art: t.art ?? '',
    };
    // A date or the empty value that clears it; never half of one.
    const day = (t.renews_at ?? '').slice(0, 10);
    fields.renews_at = /^\d{4}-\d{2}-\d{2}$/.test(day) ? `${day} 00:00:00.000Z` : '';
    try {
      if (t.id) await api.update('inventory_items', t.id, fields);
      else await api.createInvItem(fields);
      thing = null;
      if (inGroup) items = await api.invItems(inGroup.id);
      await loadGroups();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  // The brands: loaded once, so a thing whose provider is called "Cloudflare"
  // takes its logo without anybody choosing it.
  logos.load();

  /** A thing's piece, in order of who knows best: what was chosen by hand, its
   *  provider's brand, and otherwise the group's. */
  function pieceOf(i: InvItem): { art: string; hex: string } {
    if (i.art) {
      const b = i.art.startsWith('si:') ? logos.find(i.art.slice(3)) : null;
      return { art: i.art, hex: b?.hex ?? '' };
    }
    const brand = logos.find(i.provider ?? '') ?? logos.find(i.name);
    if (brand) return { art: `si:${brand.slug}`, hex: brand.hex };
    return { art: inGroup?.art ?? '', hex: '' };
  }

  async function loadGroups() {
    try {
      groups = await api.invGroups();
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  loadGroups();

  async function enter(g: InvGroup) {
    inGroup = g;
    try {
      items = await api.invItems(g.id);
    } catch (e) {
      error = (e as Error).message;
    }
  }

  async function show(i: InvItem) {
    open = i;
    html = '';
    if (i.notes) {
      try {
        html = await api.renderMarkdown(i.notes);
      } catch {
        html = '';
      }
    }
  }

  /** How long until it renews, in words. What earns this screen its place: a
   *  domain that expires is the classic "nobody noticed". */
  function renewal(at?: string) {
    if (!at) return null;
    const days = Math.round((Date.parse(at.replace(' ', 'T')) - Date.now()) / 86400000);
    if (Number.isNaN(days)) return null;
    if (days < 0) return { words: t('expired {ago}', { ago: ago(at) }), urgent: true };
    if (days === 0) return { words: t('renews today'), urgent: true };
    if (days <= 30) return { words: t('renews in {n} d', { n: days }), urgent: days <= 7 };
    return { words: t('renews in {n} months', { n: Math.round(days / 30) }), urgent: false };
  }

  const soon = $derived(
    items
      .map((i) => ({ item: i, r: renewal(i.renews_at) }))
      .filter((x) => x.r?.urgent).length,
  );
</script>

<div class="screen" aria-label={t('inventory')}>
  <div class="topbar page-top">
    <button class="back" onclick={() => { if (narrow.on && inGroup) { inGroup = null; items = []; } else onback?.(); }} aria-label={narrow.on && inGroup ? t('all groups') : t('back to the board')}>
      <span class="back-text"><span aria-hidden="true">←</span> {t('board')}</span><ChevronLeftIcon class="back-chev" aria-hidden="true" />
    </button>
    <h2 class="ttl">{t('Inventory')}</h2>
    {#if inGroup}
      <span class="faint">·</span>
      <button class="crumb" onclick={() => { inGroup = null; items = []; }}>{t('all groups')}</button>
      <span class="faint">›</span>
      <span class="here">{inGroup.name}</span>
    {:else}
      <span class="faint text-xs tagline">{t('where what makes all this work lives')}</span>
    {/if}
    {#if canWrite && !inGroup}
      <button class="new" onclick={() => { editingGroup = null; fresh = { name: '', note: '', art: '' }; pickingFor = 'group'; making = true; loadCatalog(); }}>
        {t('+ group')}
      </button>
    {:else if canWrite && inGroup}
      <button class="new" onclick={() => { thing = { group: inGroup?.id }; pickingFor = 'item'; loadCatalog(); }}>
        {t('+ thing')}
      </button>
    {/if}
  </div>

  {#if error}
    <p class="failed" role="alert">{error}</p>
  {/if}

  <div class="body">
    {#if !inGroup}
      <!-- The gallery. Groups are data and not a list in the code: what kinds
           of things a department contracts changes without anybody
           recompiling. -->
      <ul class="gallery">
        {#each groups as g (g.id)}
          <li>
            <InvTile
              title={g.name}
              sub={g.items === 1 ? t('1 thing') : t('{n} things', { n: String(g.items) })}
              art={g.art ?? ''}
              image={g.image ?? ''}
              hint={g.note ?? ''}
              actions={canWrite
                ? [
                    { value: 'open', label: t('Open') },
                    { value: 'add', label: t('+ thing here') },
                    { value: 'edit', label: t('Rename or change the piece') },
                    { value: 'drop', label: t('Delete the group'), tone: 'danger' as const },
                  ]
                : []}
              onopen={() => enter(g)}
              onaction={(what) => groupAction(what, g)} />
          </li>
        {:else}
          <li class="empty">
            <p class="faint">
              {t('Nothing has been inventoried yet.')}
              {#if canWrite}
                {t('Groups and their things are created from the PocketBase panel for now.')}
              {/if}
            </p>
          </li>
        {/each}
      </ul>
    {:else}
      {#if soon}
        <p class="renew-warn">
          {soon === 1 ? t('1 thing renews soon, or has already expired.') : t('{n} things renew soon, or have already expired.', { n: soon })}
        </p>
      {/if}
      <ul class="gallery">
        {#each items as i (i.id)}
          {@const r = renewal(i.renews_at)}
          <li>
            <InvTile
              title={i.name}
              sub={i.provider ?? ''}
              art={pieceOf(i).art}
              hex={pieceOf(i).hex}
              image={i.image ?? ''}
              badge={r?.words ?? ''}
              urgent={r?.urgent ?? false}
              hint={[i.provider, r?.words, i.cost].filter(Boolean).join(' · ')}
              actions={canWrite
                ? [
                    { value: 'open', label: t('See the detail') },
                    { value: 'edit', label: t('Edit') },
                    ...(i.url ? [{ value: 'panel', label: t('Open the panel ↗') }] : []),
                    ...(i.vault ? [{ value: 'vault', label: t('Open the vault ↗') }] : []),
                    { value: 'drop', label: t('Delete'), tone: 'danger' as const },
                  ]
                : []}
              onopen={() => show(i)}
              onaction={(what) => itemAction(what, i)} />
          </li>
        {:else}
          <li class="empty"><p class="faint">{t('This group is empty.')}</p></li>
        {/each}
      </ul>
    {/if}
  </div>
</div>

<div class="hud hud-row">
  <button class="hud-btn" onclick={onsearch} title={t('Search · ⌘K')}><Icon of="search" size="1.35rem" tint /></button>
  <ThemeToggle floating={false} />
</div>

{#if making}
  <Dialog open onOpenChange={() => (making = false)}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-start justify-center overflow-y-auto p-4 pt-[7vh]"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-2xl space-y-4 p-5 shadow-xl">
          <header class="flex items-start gap-3">
            <Dialog.Title class="min-w-0 flex-1 text-lg font-bold">
              {editingGroup ? t('Edit the group') : t('New group')}
            </Dialog.Title>
            <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
          </header>

          <form onsubmit={(e) => { e.preventDefault(); saveGroup(); }} class="space-y-3">
            <input
              class="input"
              placeholder={t('What is it called? (Domains, VPS, Licences…)')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={fresh.name} {@attach limited('inventory_groups.name')}
              {@attach (el: HTMLInputElement) => el.focus()} />
            <input
              class="input"
              placeholder={t('A line on what it holds (optional)')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={fresh.note} {@attach limited('inventory_groups.note')} />

            <div class="picker">
              <div class="picker-head">
                <span class="lbl">{t('The piece')}</span>
                <input
                  class="input find"
                  placeholder={t('search…')}
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  bind:value={hunting} />
                <span class="faint text-xs">
                  {fresh.art ? fresh.art.replace(/-/g, ' ') : t('by the name: {art}', { art: guess(fresh.name || '') })}
                </span>
              </div>
              <!-- In COLOUR here: choosing means looking at the piece, and for
                   that you must see it as it is. In the gallery it lives in
                   clay, which is another question — there forty are compared,
                   here one is chosen. And no brands: a GROUP is a kind of thing
                   —domains, VPS— and belongs to nobody. The brand belongs to
                   what is inside. -->
              <ul class="picks">
                {#each shortlist as c (c.slug)}
                  <li>
                    <button
                      type="button"
                      class="pick"
                      class:on={fresh.art === c.slug}
                      title={c.title}
                      onclick={() => (fresh.art = c.slug)}>
                      <img src={lit(c.slug)} alt={c.title} loading="lazy" />
                    </button>
                  </li>
                {/each}
              </ul>
            </div>

            <div class="flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (making = false)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-primary-500" disabled={!fresh.name.trim()}>{t('Create')}</button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

{#if thing}
  <!-- Creating and editing a thing, in the same form: they are the same
       fields, and two forms would be two places to forget one. -->
  <Dialog open closeOnEscape={!notesEditing} onOpenChange={() => { thing = null; notesEditing = false; }}>
    <Portal>
      <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
      <Dialog.Positioner
        class="fixed inset-0 flex items-start justify-center overflow-y-auto p-4 pt-[7vh]"
        style="z-index: var(--z-drawer)">
        <Dialog.Content class="card bg-surface-100-900 w-full max-w-2xl space-y-4 p-5 shadow-xl">
          <header class="flex items-start gap-3">
            <Dialog.Title class="min-w-0 flex-1 text-lg font-bold">
              {thing.id ? t('Edit') : t('New thing')}{inGroup ? ` · ${inGroup.name}` : ''}
            </Dialog.Title>
            <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
          </header>

          <form onsubmit={(e) => { e.preventDefault(); saveThing(); }} class="space-y-3">
            <div class="pair">
              <input class="input" placeholder={t('What is it called? (vps-01, cuby.mx…)')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={thing.name} {@attach limited('inventory_items.name')} {@attach (el: HTMLInputElement) => el.focus()} />
              <input class="input" placeholder={t('Provider (Hetzner, Cloudflare…)')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={thing.provider} {@attach limited('inventory_items.provider')} />
            </div>
            <div class="pair">
              <input class="input" placeholder={t('Cost (6 EUR/month)')}
                autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                bind:value={thing.cost} {@attach limited('inventory_items.cost')} />
              <!-- The same calendar as the planner. An `<input type=date>`
                   draws differently in every browser and in none looks like
                   this app; and above all, two ways to pick a date in the same
                   product are two ways to get it wrong. -->
              <DatePicker
                openOnClick
                defaultValue={renewValue}
                onValueChange={(e: { value: { year: number; month: number; day: number }[] }) =>
                  (thing = { ...thing, renews_at: isoDay(e.value?.[0]) })}
                locale={i18n.lang === 'es' ? 'es-MX' : 'en-US'}
                startOfWeek={weekStart.day}>
                <!-- No label above: the rest of this sheet asks from inside the
                     field, and a loose label threw the row out of line. -->
                <DatePicker.Control class="input dp-control">
                  <DatePicker.Input placeholder={t('Renews')} autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
                  <DatePicker.Trigger><Icon of="calendar" /></DatePicker.Trigger>
                </DatePicker.Control>
                <!-- No portal, as in the planner card: a modal dialog turns off
                     events outside itself and hands them back layer by layer,
                     so a calendar that lands in <body> draws fine and receives
                     not a single click. -->
                <DatePicker.Positioner>
                  <DatePicker.Content class="dp-content">
                    <DatePicker.View view="day">
                      <DatePicker.Context>
                        {#snippet children(dp)}
                          <DatePicker.ViewControl class="dp-nav">
                            <DatePicker.PrevTrigger>‹</DatePicker.PrevTrigger>
                            <DatePicker.ViewTrigger><DatePicker.RangeText /></DatePicker.ViewTrigger>
                            <DatePicker.NextTrigger>›</DatePicker.NextTrigger>
                          </DatePicker.ViewControl>
                          <DatePicker.Table>
                            <DatePicker.TableHead>
                              <DatePicker.TableRow>
                                {#each dp().weekDays as d, i (i)}
                                  <DatePicker.TableHeader>{d.short}</DatePicker.TableHeader>
                                {/each}
                              </DatePicker.TableRow>
                            </DatePicker.TableHead>
                            <DatePicker.TableBody>
                              {#each dp().weeks as week, i (i)}
                                <DatePicker.TableRow>
                                  {#each week as day, j (j)}
                                    <DatePicker.TableCell value={day}>
                                      <DatePicker.TableCellTrigger>{day.day}</DatePicker.TableCellTrigger>
                                    </DatePicker.TableCell>
                                  {/each}
                                </DatePicker.TableRow>
                              {/each}
                            </DatePicker.TableBody>
                          </DatePicker.Table>
                        {/snippet}
                      </DatePicker.Context>
                    </DatePicker.View>
                  </DatePicker.Content>
                </DatePicker.Positioner>
              </DatePicker>
            </div>
            <input class="input" placeholder={t('Panel URL')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={thing.url} />
            <input class="input" placeholder={t('Link to the vault — NEVER the password')}
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              bind:value={thing.vault} />
            <MarkdownField bind:value={thing.notes} bind:editing={notesEditing} minHeight="6rem" limit="inventory_items.notes"
              aiWhat="the notes of an item of infrastructure (a server, a domain, a service)"
              placeholder={t('Notes (markdown): what runs here, what depends on this…')} render={(md) => api.renderMarkdown(md)} />

            <!-- Only brands. A THING belongs to someone —a VPS is at Hetzner,
                 a domain at Namecheap— and its logo says that faster than any
                 object. The 3D pieces are for groups, which are kinds of thing
                 and belong to nobody. -->
            <div class="picker">
              <div class="picker-head">
                <span class="lbl">{t('The brand')}</span>
                <input class="input find" placeholder={t('search among 3459…')}
                  autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
                  bind:value={hunting} />
                <span class="faint text-xs">
                  {thing.art
                    ? thing.art.replace(/^si:/, '')
                    : logos.find(thing.provider ?? '')
                      ? t("its provider's")
                      : t("its group's piece")}
                </span>
              </div>
              <ul class="picks">
                <li>
                  <!-- None: inherits the group's piece. Without this, choosing
                       a brand by mistake could not be undone. -->
                  <button type="button" class="pick none" class:on={!thing.art}
                    title={t("none — the group's")} onclick={() => (thing = { ...thing, art: '' })}>
                    <span>—</span>
                  </button>
                </li>
                {#each brands as b (b.slug)}
                  <li>
                    <button type="button" class="pick brand-pick" class:on={thing.art === `si:${b.slug}`}
                      title={b.title} onclick={() => (thing = { ...thing, art: `si:${b.slug}` })}>
                      <span style="--mask: url(/logos/{b.slug}.svg); --brand: #{b.hex}"></span>
                    </button>
                  </li>
                {/each}
              </ul>
            </div>

            <div class="flex justify-end gap-2">
              <button type="button" class="btn btn-sm preset-tonal-surface" onclick={() => (thing = null)}>
                {t('Cancel')}
              </button>
              <button class="btn btn-sm preset-filled-primary-500" disabled={!thing.name?.trim()}>
                {t('Save')}
              </button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Positioner>
    </Portal>
  </Dialog>
{/if}

<Confirm bind:ask={doom} />

<Dialog open={!!open} onOpenChange={() => (open = null)}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner
      class="fixed inset-0 flex items-start justify-center overflow-y-auto p-4 pt-[8vh]"
      style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 w-full max-w-xl space-y-4 p-5 shadow-xl">
        {#if open}
          {@const r = renewal(open.renews_at)}
          <header class="flex items-start gap-3">
            <Dialog.Title class="min-w-0 flex-1 text-lg font-bold">{open.name}</Dialog.Title>
            <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
          </header>

          {#if open.image}
            <img class="hero" src={open.image} alt="" />
          {/if}

          <dl class="facts">
            {#if open.provider}
              <dt>{t('Provider')}</dt>
              <dd>{open.provider}</dd>
            {/if}
            {#if open.cost}
              <dt>{t('Cost')}</dt>
              <dd>{open.cost}</dd>
            {/if}
            {#if r}
              <dt>{t('Renewal')}</dt>
              <dd class:urgent={r.urgent}>{r.words}</dd>
            {/if}
            {#if open.url}
              <dt>{t('Panel')}</dt>
              <dd><a href={open.url} target="_blank" rel="noreferrer">{open.url}</a></dd>
            {/if}
            {#if open.vault}
              <dt>{t('Credentials')}</dt>
              <dd>
                <a href={open.vault} target="_blank" rel="noreferrer">{t('in the vault ↗')}</a>
                <span class="faint">{t('— no passwords are kept here')}</span>
              </dd>
            {/if}
          </dl>

          {#if html}
            <!-- Notes are something other than the data: a line separates
                 them, or the first paragraph reads as the last field's value. -->
            <div class="notes"><Prose compact {html} /></div>
          {/if}
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    height: 100dvh;
    overflow: hidden;
  }
  .topbar {
    flex: none;
    display: flex;
    align-items: center;
    gap: 0.6rem;
    height: 46px;
    padding: 0 0.9rem;
    border-bottom: 1px solid var(--line);
    background: var(--header-bg);
    -webkit-backdrop-filter: var(--header-blur);
    backdrop-filter: var(--header-blur);
  }
  .back {
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.82rem;
  }
  .back:hover { color: var(--text); background: var(--hover); }
  .ttl { margin: 0; font-size: 0.95rem; font-weight: 700; }
  .crumb { color: var(--muted); font-size: 0.82rem; }
  .crumb:hover { color: var(--text); text-decoration: underline; }
  .here { font-size: 0.82rem; font-weight: 600; }
  .back, .new { flex: none; white-space: nowrap; }

  .body { flex: 1 1 auto; min-height: 0; overflow-y: auto; padding: 1.2rem 1.4rem 5rem; }

  .renew-warn {
    max-width: 1100px;
    margin: 0 auto 1rem;
    padding: 0.55rem 0.8rem;
    border-radius: 10px;
    background: color-mix(in oklab, var(--warm, orange) 18%, transparent);
    color: var(--text);
    font-size: 0.84rem;
  }

  /* A gallery, not a table: what is looked for here is recognised by its
     shape before its name. The tile and its hover live in `InvTile`. */
  .gallery {
    max-width: 1100px;
    margin: 0 auto;
    padding: 0;
    list-style: none;
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(210px, 1fr));
    gap: 1rem;
  }
  dd.urgent { color: var(--p1, tomato); font-weight: 600; }
  .empty { grid-column: 1 / -1; }

  .new {
    margin-left: auto;
    padding: 0.25rem 0.7rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface);
    color: var(--muted);
    font-size: 0.8rem;
  }
  .new:hover { color: var(--text); background: var(--hover); }

  .pair { display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  @media (max-width: 620px) { .pair { grid-template-columns: 1fr; } }

  .picker { display: grid; gap: 0.5rem; }
  .picker-head { display: flex; align-items: center; gap: 0.6rem; }
  .lbl { color: var(--faint); font-size: 0.7rem; font-weight: 700; letter-spacing: 0.04em; text-transform: uppercase; }
  .find { flex: 1; max-width: 14rem; }
  .picks {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(64px, 1fr));
    gap: 0.4rem;
    max-height: 15rem;
    overflow-y: auto;
    margin: 0;
    padding: 0.2rem;
    list-style: none;
    border: 1px solid var(--line);
    border-radius: 12px;
  }
  .pick {
    width: 100%;
    aspect-ratio: 1;
    display: grid;
    place-items: center;
    border-radius: 10px;
    background: transparent;
    padding: 0.25rem;
  }
  .pick img { max-width: 100%; max-height: 100%; object-fit: contain; }
  /* In the PICKER the brand is painted in its colour from the start: here one
     is being chosen, and for that you must see it as it is. In the gallery it
     lives in grey, which is another question. */
  .pick.none span { color: var(--faint); font-size: 1.1rem; }
  .brand-pick span {
    width: 60%;
    height: 60%;
    background: var(--brand);
    -webkit-mask: var(--mask) center / contain no-repeat;
    mask: var(--mask) center / contain no-repeat;
  }
  .pick:hover { background: var(--hover); }
  .pick.on { background: color-mix(in oklab, var(--accent) 18%, transparent); outline: 2px solid var(--accent); }

  .facts {
    display: grid;
    grid-template-columns: auto 1fr;
    /* Baseline, not `start`: the label is small uppercase type and the value is
       normal text, so aligning them by the top edge leaves them floating at
       different heights — which is what showed. They align on the line they
       are written on, as on an index card. */
    align-items: baseline;
    gap: 0.55rem 1rem;
    margin: 0;
    font-size: 0.88rem;
  }
  .facts dt {
    color: var(--faint);
    font-size: 0.68rem;
    font-weight: 700;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    /* Right-aligned: the label column has very different widths —PANEL,
       CREDENTIALS— and left-aligned they leave a random offset against the
       values. Hugging their column, every value starts on the same vertical. */
    text-align: right;
    white-space: nowrap;
  }
  .facts dd { margin: 0; min-width: 0; overflow-wrap: anywhere; line-height: 1.5; }
  .notes { padding-top: 0.9rem; border-top: 1px solid var(--line); }
  .hero { width: 100%; max-height: 220px; object-fit: contain; border-radius: 10px; background: var(--hover); }

  .hud {
    position: fixed;
    right: 1rem;
    bottom: calc(1rem + var(--safe-b));
    z-index: var(--z-chrome);
    display: flex;
    gap: 0.5rem;
  }
  .hud-btn {
    width: var(--hud-size);
    height: var(--hud-size);
    display: grid;
    place-content: center;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    font-size: 1rem;
  }
  .hud-btn:hover { background: var(--hover); }

  .failed {
    margin: 0.6rem auto;
    max-width: 1100px;
    padding: 0.5rem 0.75rem;
    border-radius: 10px;
    background: color-mix(in oklab, var(--p1, tomato) 14%, transparent);
    color: var(--text);
    font-size: 0.85rem;
  }
  /* A phone: the tagline gives way to the buttons. */
  @media (max-width: 720px) {
    .tagline { display: none; }
    .body { padding-inline: 1rem; }
    /* Two to a row: a phone shows twice as many things at a glance. */
    .gallery { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 0.75rem; }
    /* No path: inside a group its name is the title, and back goes up to
       the groups. */
    .topbar:has(.here) :is(.ttl, .faint, .crumb) { display: none; }
    .here { flex: 1 1 auto; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 0.95rem; font-weight: 700; }
  }
</style>
