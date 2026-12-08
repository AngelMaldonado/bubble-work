<script lang="ts">
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // An ephemeral artifact, where answers are given. Today, a grill.
  //
  // The agent asks from the terminal; here you see the decision tree as it
  // grows and the questions as cards. Each brings its recommendation:
  // ✅ accepts it, ✏️ replaces it with what you say. On send, the agent is told
  // "ready" in the terminal and reads what was answered.
  //
  // The agent does NOT draw the tree: each question declares what it depends on,
  // and the edges and colours come from that — answered, on the frontier (can be
  // answered now), blocked (waits for another). Derived, like heat. A blocked
  // question is not answered until its parents are (the server refuses it); a
  // parent answered in the draft already unlocks it. Between the cards, dotted
  // arrows say what follows from what.
  //
  // It finds out by itself: every new entry arrives through the stream.
  import { onDestroy, untrack } from 'svelte';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { ApiError, api, type Artifact, type ArtifactQuestion } from '../lib/api';
  import {
    acceptAll as acceptAllOf, answersOf, arrowPath, depArrows, keptDrafts, mergedDrafts, pickedChoice, recommendedChoice, restoredDrafts, stateOf, waitsFor, type Draft,
  } from '../lib/grill';
  import { draftSaver, refused, type DraftSaver } from '../lib/draftSaver';
  import { live } from '../lib/live.svelte';
  import { ago, when } from '../lib/when';
  import Prose from './Prose.svelte';
  import FocusHeader from './FocusHeader.svelte';
  import Minimap from './Minimap.svelte';
  import { roundSections } from '../lib/minimap';
  import { artifactRights, askedBy, askedTo } from '../lib/forYou';
  import AskerFace from './AskerFace.svelte';

  let { id, onback }: { id: string; onback: () => void } = $props();

  let art = $state<Artifact | null>(null);
  let failed = $state('');
  let sending = $state(false);
  let sent = $state(false);
  let deleting = $state(false);
  let doom = $state<Doom>(null);
  let readGeneration = 0;
  let stopped = false;
  // A grill addressed to someone: its addressee answers it, only its creator
  // deletes or pins it.
  const rights = $derived(art ? artifactRights(art, api.me) : { remove: false, pin: false });
  const canDelete = $derived(rights.remove);
  const asker = $derived(art ? askedBy(art, api.me?.id) : null);
  const askee = $derived(art ? askedTo(art, api.me?.id) : null);
  /** what has not been sent yet */
  let drafts = $state<Record<string, Draft>>({});
  /** answered questions being answered again */
  let reopened = $state<Record<string, boolean>>({});
  // What is picked and not sent yet is kept on the server, for this person and
  // this artifact, until it is sent: another browser, a reload, or leaving and
  // coming back does not lose it. The agent hears nothing of it before «Send».
  type Kept = { drafts: Record<string, Draft>; reopened: Record<string, boolean> };
  /** the artifact whose kept draft was read into `drafts`: nothing is saved
   *  before it is, or an empty screen would overwrite it */
  let draftsFor = '';
  let saver: DraftSaver<Kept> | null = null;

  const isOpen = $derived(art?.status === 'open');
  const questions = $derived(art?.questions ?? []);
  /** A question's state with the draft: a parent answered here unlocks its children. */
  const stateHere = (q: ArtifactQuestion) => stateOf(q, questions, drafts);
  /** Drops the drafts that no longer hold (see `keptDrafts`), only if any. */
  function prune() {
    const kept = keptDrafts(questions, drafts, reopened);
    if (Object.keys(kept).length !== Object.keys(drafts).length) drafts = kept;
  }
  const rounds = $derived([...new Set(questions.map((q) => q.round))].sort((a, b) => a - b));
  // The minimap: the rounds, each question a dash in its state's colour.
  const mapSections = $derived(roundSections(questions, stateHere));
  const pending = $derived(Object.keys(drafts).length);
  const unanswered = $derived(questions.filter((q) => q.state !== 'answered'));
  const handoff = $derived(art?.entries?.find((e) => e.type === 'handoff'));
  const notes = $derived(art?.entries?.filter((e) => e.type === 'note') ?? []);

  async function load() {
    if (deleting || stopped) return;
    const target=id, owner=api.me?.id, turn=++readGeneration;
    const current = () => !stopped && !deleting && turn===readGeneration && target===id && owner===api.me?.id;
    try {
      // The kept draft is read once per artifact; until it is, it is asked again.
      const needDraft = draftsFor !== target;
      const [next, saved] = await Promise.all([
        api.artifact(target),
        needDraft ? api.artifactDraft(target).catch(() => null) : null,
      ]);
      if (!current()) return;
      art = next;
      if (needDraft && saved) {
        const kept = restoredDrafts(null, saved);
        saver?.known(kept);
        const merged = mergedDrafts(kept, $state.snapshot({ drafts, reopened }));
        drafts = merged.drafts;
        reopened = merged.reopened;
        draftsFor = target;
      }
      // Answered meanwhile (in the terminal, say): those drafts no longer hold.
      // Handed off, nothing is answered any more.
      if (next.status !== 'open') { drafts = {}; reopened = {}; }
      else prune();
      failed = '';
    } catch (e) {
      if (current()) {
        if (e instanceof ApiError && e.status===404) { art=null; drafts={}; reopened={}; failed=t('This artifact is no longer available.'); }
        else failed = (e as Error).message || t('could not read');
      }
    }
  }

  function remove() {
    const victim=art, owner=api.me?.id;
    if (!victim || !canDelete || sending || deleting) return;
    doom={
      title: t('Delete “{title}”?', { title: victim.title }),
      crumbs: [t('Ephemeral artifacts')],
      body: t('The artifact and all its publications or questions and answers will be deleted, with no recovery. The durable threads and documents are kept.') + (pending ? t(' The answers you have not sent yet are discarded too.') : ''),
      go: async () => {
        failed=''; deleting=true; ++readGeneration; clearTimeout(soon);
        try {
          await api.deleteArtifact(victim.id);
          if (!stopped && id===victim.id && owner===api.me?.id) onback();
        } catch (e) {
          if (!stopped && id===victim.id && owner===api.me?.id) failed=(e as Error).message || t('Could not delete');
        } finally {
          if (!stopped && id===victim.id && owner===api.me?.id) deleting=false;
        }
      },
    };
  }

  let soon: ReturnType<typeof setTimeout> | undefined;
  function nudge(data: unknown) {
    const rec = (data as { record?: { artifact?: string; id?: string } } | null)?.record;
    if (rec?.artifact && rec.artifact !== id) return;
    if (!rec?.artifact && rec?.id && rec.id !== id) return;
    clearTimeout(soon);
    soon = setTimeout(load, 200);
  }

  $effect(() => {
    void id;
    void api.me?.id;
    deleting = false;
    sending = false;
    doom = null;
    failed = '';
    art = null;
    // What the previous artifact had pending still goes, to that one.
    void saver?.flush();
    const target = id;
    saver = draftSaver((v: Kept) => api.saveArtifactDraft(target, v), { giveUp: refused });
    drafts = {};
    reopened = {};
    draftsFor = '';
    sent = false;
    untrack(() => { void load(); });
  });
  // Every change to the draft is kept (read deep, so a typed answer counts too):
  // a moment after the last one, and a failed save is tried again while what
  // is on screen stays as it is.
  $effect(() => {
    const snapshot = $state.snapshot({ drafts, reopened });
    if (draftsFor === id) saver?.set(snapshot);
  });
  const off1 = live.watch('artifact_entries', nudge);
  const off2 = live.watch('artifacts', nudge);
  // An agent waiting does not travel through the stream (it is an open
  // connection, not a row), so ask again while someone is looking.
  const every = setInterval(load, 20_000);
  onDestroy(() => {
    void saver?.flush();
    stopped=true; ++readGeneration;
    clearInterval(every);
    clearTimeout(soon);
    off1();
    off2();
  });

  function accept(q: ArtifactQuestion) {
    drafts[q.id] = { verdict: 'accepted', text: '' };
    sent = false;
  }
  function override(q: ArtifactQuestion) {
    drafts[q.id] = { verdict: 'override', text: drafts[q.id]?.text ?? '' };
    sent = false;
  }
  /** Picking an option answers with it; if it is the recommended one, accepts it. */
  function pick(q: ArtifactQuestion, choice: string) {
    drafts[q.id] = choice === recommendedChoice(q.choices, q.recommendation)
      ? { verdict: 'accepted', text: '' }
      : { verdict: 'override', text: choice };
    sent = false;
  }
  function undo(q: ArtifactQuestion) {
    delete drafts[q.id];
    delete reopened[q.id];
    // What it had unlocked waits again.
    prune();
  }
  function acceptAll() {
    drafts = acceptAllOf(questions, drafts);
    sent = false;
  }

  async function send() {
    if (!art || !pending || sending || deleting) return;
    const target=art.id, owner=api.me?.id;
    const current = () => !stopped && !deleting && target===id && owner===api.me?.id;
    // Parents first: the server refuses a child before its parent.
    const answers = answersOf(questions, drafts);
    const empty = answers.find((a) => a.verdict === 'override' && !a.text);
    if (empty) {
      failed = t('{question}: write your answer, or accept it', { question: empty.question });
      return;
    }
    sending = true;
    try {
      const next = await api.answerArtifact(target, answers);
      if (!current()) return;
      art = next;
      drafts = {};
      reopened = {};
      sent = true;
      failed = '';
    } catch (e) {
      if (current()) failed = (e as Error).message || t('could not send');
    } finally {
      if (current()) sending = false;
    }
  }

  async function pin() {
    if (!art || deleting || !rights.pin) return;
    const target=art.id, owner=api.me?.id;
    const current = () => !stopped && !deleting && target===id && owner===api.me?.id;
    try {
      const next = await api.pinArtifact(target, !art.pinned);
      if (current()) art = next;
    } catch (e) {
      if (current()) failed = (e as Error).message;
    }
  }

  function daysLeft(a: Artifact) {
    if (a.pinned) return t('pinned: does not expire');
    if (!a.expires_at) return '';
    const d = Math.ceil((when(a.expires_at) - Date.now()) / 86_400_000);
    return d <= 0 ? t('expires today') : t('expires in {d} d', { d });
  }

  // ---- the tree ----
  const esc = (s: string) =>
    s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  const label = (s: string, max = 70) => {
    const one = s.replace(/[\n\r]+/g, ' ').trim();
    const cut = one.length > max ? one.slice(0, one.lastIndexOf(' ', max) > max * 0.6 ? one.lastIndexOf(' ', max) : max) + '…' : one;
    return cut.replace(/"/g, '#quot;');
  };
  const node = (qid: string) => 'n_' + qid.replace(/[^A-Za-z0-9_]/g, '_');

  const tree = $derived.by(() => {
    if (!art || !questions.length) return '';
    const lines = ['flowchart TD', `  root(["${label(art.title, 110)}"])`];
    const known = new Set(questions.map((q) => q.id));
    for (const q of questions) {
      const glyph = q.state === 'answered' ? '✔ ' : q.state === 'frontier' ? '❓ ' : '';
      lines.push(`  ${node(q.id)}["${glyph}${label(q.id)} · ${label(q.title)}"]`);
      const deps = (q.depends_on ?? []).filter((d) => known.has(d));
      if (!deps.length) lines.push(`  root --> ${node(q.id)}`);
      // Dotted, like the arrows between the cards: «follows from».
      for (const d of deps) lines.push(`  ${node(d)} -.-> ${node(q.id)}`);
      lines.push(`  class ${node(q.id)} ${q.state}`);
    }
    lines.push(
      '  classDef answered fill:#14532d,stroke:#22c55e,color:#ecfdf5',
      '  classDef frontier fill:#9a3412,stroke:#f97316,color:#fff7ed,stroke-width:2px',
      '  classDef blocked fill:#1e293b,stroke:#475569,color:#94a3b8',
    );
    return `<pre><code class="language-mermaid">${esc(lines.join('\n'))}</code></pre>`;
  });

  // ---- the arrows between the cards ----
  // Measured from the cards (where each one's id sits), drawn in a gutter to
  // their left; which goes where, in which lane, is `depArrows`.
  let list = $state<HTMLElement>();
  let anchors = $state<Record<string, number>>({});
  const arrowId = $props.id();
  const LANE = 12;
  const arrows = $derived(depArrows(questions, anchors));
  const gutter = $derived(arrows.length ? 26 + Math.max(...arrows.map((a) => a.lane)) * LANE : 0);
  /** What scrolls the page (the app's pane), for the minimap's scroll-spy. */
  const scroller = $derived.by(() => {
    let e = list?.parentElement ?? null;
    while (e && !/(auto|scroll)/.test(getComputedStyle(e).overflowY)) e = e.parentElement;
    return e;
  });
  function measure() {
    if (!list) return;
    const top = list.getBoundingClientRect().top;
    const out: Record<string, number> = {};
    for (const el of list.querySelectorAll<HTMLElement>('[data-anchor]')) {
      const r = el.getBoundingClientRect();
      out[el.dataset.anchor ?? ''] = Math.round(r.top - top + r.height / 2);
    }
    if (JSON.stringify(out) !== JSON.stringify(anchors)) anchors = out;
  }
  // Cards grow and shrink (a textarea, an answer, the width): measure again.
  function watchList(el: HTMLElement) {
    let f = 0;
    const again = () => { cancelAnimationFrame(f); f = requestAnimationFrame(measure); };
    const ro = new ResizeObserver(again);
    ro.observe(el);
    again();
    return () => { ro.disconnect(); cancelAnimationFrame(f); };
  }
  $effect(() => {
    void questions;
    const f = requestAnimationFrame(measure);
    return () => cancelAnimationFrame(f);
  });

  /** Clicking a tree node goes to its card. */
  function jump(e: MouseEvent) {
    const g = (e.target as Element).closest('g.node');
    const m = g?.id.match(/n_([A-Za-z0-9_]+)/);
    if (!m) return;
    const q = questions.find((x) => node(x.id) === 'n_' + m[1]);
    if (q) document.getElementById('q-' + q.id)?.scrollIntoView({ behavior: 'smooth', block: 'center' });
  }
</script>

<div class="art">
  <FocusHeader backLabel={t('Brain')} backDescription={t('Back to Brain')} {onback} title={art?.title ?? t('Temporary artifacts')}>
    {#if asker}
      <span class="asked"><AskerFace person={asker} size={22} /> {t("{name}'s agent is asking you", { name: asker.name || t('Someone') })}</span>
    {:else if askee}
      <span class="asked"><AskerFace person={askee} size={22} /> {t('Asked to {name}', { name: askee.name || t('Someone') })}</span>
    {/if}
    {#snippet actions()}
      {#if art}
        <span class="chip"><Icon of={art.kind === 'markdown' ? 'document' : 'fire'} tint /> {art.kind === 'markdown' ? t('.md document · read only') : t('grill')}</span>
        {#if art.watched}
          <span class="chip watched"><Icon of="eyes" tint /> {asker ? t('their agent is waiting for your answers') : t('your agent is waiting for your answers')}</span>
        {:else if art.live}
          <span class="chip live"><span class="dot"></span> {t('agent active')}</span>
        {/if}
        {#if !isOpen}<span class="chip"><Icon of="check" tint /> {t('handed off')}</span>{/if}
        {#if art.kind === 'grill'}<span class="chip">{t('{answered}/{total} answered', { answered: art.answered, total: art.total })}</span>{:else if art.document}<span class="chip">{t('revision {seq}', { seq: art.document.seq })}</span>{/if}
        {#if rights.pin}
          <button class="chip pin" class:on={art.pinned} onclick={pin} disabled={deleting}
            title={art.pinned ? t('Let it expire') : t('Pin: do not let it expire')}>
            <Icon of="pin" tint /> {daysLeft(art)}
          </button>
        {:else if daysLeft(art)}<span class="chip"><Icon of="pin" tint /> {daysLeft(art)}</span>{/if}
        {#if canDelete}<button class="chip delete-artifact" onclick={remove} disabled={sending || deleting}>
          {#if deleting}<Loading compact label={t('Deleting artifact')} />{:else}<Icon of="trash" danger /> {t('Delete artifact')}{/if}
        </button>{/if}
      {/if}
    {/snippet}
  </FocusHeader>

  {#if failed}<p class="oops" role="alert">{failed}</p>{/if}

  {#if !art && !failed}
    <div class="artifact-loading"><Loading label={t('Loading artifact')} /></div>
  {:else if art?.kind === 'markdown'}
    <section class="published">
      {#if art.document}
        <h2>{art.document.filename}</h2>
        <Prose html={art.document.html ?? ''} scrollKey={`artifact.${art.id}.document`} />
      {:else}<p class="muted">{t('The agent has not published this document yet.')}</p>{/if}
      {#if !isOpen}<p class="muted">{t('Handed off. The durable work lives in its destinations; this document is still ephemeral.')}</p>{/if}
    </section>
  {:else if art}
    <div class="body">
      <section class="tree">
        <h2>{t('Decision tree')}</h2>
        {#if tree}
          <!-- svelte-ignore a11y_click_events_have_key_events -->
          <!-- svelte-ignore a11y_no_static_element_interactions -->
          <!-- Remounted on every tree change: mermaid swaps the block for an
               SVG, and {@html} no longer finds the node it has to remove —
               without the key, every new round drew another tree below. -->
          <div class="diagram" onclick={jump}>
            {#key tree}<Prose html={tree} compact />{/key}
          </div>
          <p class="legend">
            <span class="sw answered"></span> {t('answered')}
            <span class="sw frontier"></span> {t('can be answered now')}
            <span class="sw blocked"></span> {t('waits for another')}
          </p>
        {:else}
          <p class="muted">{t('The agent has not asked anything yet. It shows up here as soon as it does.')}</p>
        {/if}
        {#if notes.length}
          <h2>{t('Agent notes')}</h2>
          {#each notes as n (n.seq)}
            <div class="note"><Prose html={n.html ?? ''} compact /></div>
          {/each}
        {/if}
      </section>

      {#if mapSections.length}<Minimap sections={mapSections} {scroller} label={t('navigate the grill')} />{/if}
      <section class="questions" bind:this={list} {@attach watchList} style:--gutter="{gutter}px">
        {#if arrows.length}
          <!-- What follows from what: a dotted arrow from a question to each one
               that depends on it. Orange while the child still waits. -->
          <svg class="deps" width={gutter} aria-hidden="true">
            <defs>
              <!-- A marker takes its colour from where it is defined, not from
                   the path: one per colour. -->
              {#each ['done', 'waiting'] as k (k)}
                <marker id="{arrowId}-{k}" class={k} viewBox="0 0 6 6" refX="5" refY="3" markerWidth="5" markerHeight="5" orient="auto">
                  <path d="M 0.5 0.5 L 5 3 L 0.5 5.5" />
                </marker>
              {/each}
            </defs>
            {#each arrows as a (a.from + '>' + a.to)}
              {@const child = questions.find((x) => x.id === a.to)}
              {@const waiting = !!child && waitsFor(child, questions, drafts).includes(a.from)}
              <path class="dep" class:waiting d={arrowPath(a, gutter, LANE, 15, 7)}
                marker-end="url(#{arrowId}-{waiting ? 'waiting' : 'done'})">
                <title>{t('{child} follows from {parent}', { child: a.to, parent: a.from })}</title>
              </path>
            {/each}
          </svg>
        {/if}
        {#if handoff}
          <div class="handed">
            <Icon of="check" tint /> {t('Handed off {ago}. The work now lives in {n} destination(s) — this record is read-only and expires unless you pin it.', { ago: ago(handoff.at ?? ''), n: ((handoff.data.targets as { kind: string }[]) ?? []).length })}
          </div>
        {/if}

        {#each rounds as r (r)}
          <h2 id="round-{r}" class="round">{t('Round {r}', { r })}</h2>
          {#each questions.filter((q) => q.round === r) as q (q.id)}
            {@const d = drafts[q.id]}
            {@const st = stateHere(q)}
            {@const editing = isOpen && st !== 'blocked' && (q.state !== 'answered' || reopened[q.id])}
            <article id="q-{q.id}" class="card q {st}" class:drafted={!!d}>
              <header>
                <span class="qid" data-anchor={q.id}>{q.id}</span>
                <h3>{q.title}</h3>
                {#if st === 'blocked'}
                  <span class="wait">{t('waits for {ids}', { ids: waitsFor(q, questions, drafts).join(', ') })}</span>
                {:else if q.depends_on?.length}
                  <span class="wait">{t('follows from {ids}', { ids: q.depends_on.join(', ') })}</span>
                {/if}
              </header>
              <Prose html={q.body_html ?? ''} compact />
              {#if q.choices?.length}
                {@const picked = pickedChoice(q, d, !!reopened[q.id])}
                <div class="choices">
                  {#each q.choices as c (c)}
                    <button class="pick choice" disabled={!editing}
                      class:on={picked === c} aria-pressed={picked === c}
                      onclick={() => pick(q, c)}>{c}</button>
                  {/each}
                </div>
              {/if}
              <div class="rec">
                <span class="arrow"><Icon of="arrow" size="1.4em" tint /></span>
                <Prose html={q.recommendation_html ?? ''} compact />
              </div>

              {#if q.answer && !reopened[q.id]}
                <p class="given">
                  {#if q.answer.verdict === 'accepted'}<Icon of="check" tint /> {t('Accepted')}{:else}<Icon of="pencil" tint /> {t('Your answer')}{/if}
                  <span class="via">· {q.answer.via === 'harness' ? t('in the terminal') : t('here')}</span>
                  {#if isOpen}
                    <button class="link" onclick={() => (reopened[q.id] = true)}>{t('change')}</button>
                  {/if}
                </p>
                {#if q.answer.verdict === 'override' && q.answer.html}
                  <div class="given-text"><Prose html={q.answer.html} compact /></div>
                {/if}
              {/if}

              {#if editing}
                <div class="verbs">
                  <button class="pick" class:on={d?.verdict === 'accepted'} onclick={() => accept(q)}>
                    <Icon of="check" /> {t('Accept')}
                  </button>
                  <button class="pick" class:on={d?.verdict === 'override'} onclick={() => override(q)}>
                    <Icon of="pencil" /> {t('Another answer')}
                  </button>
                  {#if d || reopened[q.id]}
                    <button class="link" onclick={() => undo(q)}>{t('undo')}</button>
                  {/if}
                </div>
                {#if d?.verdict === 'override'}
                  <textarea class="textarea" rows="3" placeholder={t('Your answer, and why')}
                    bind:value={drafts[q.id].text}></textarea>
                {/if}
              {/if}
            </article>
          {/each}
        {/each}
      </section>
    </div>

    {#if isOpen && (unanswered.length || pending || sent)}
      <footer class="send">
        {#if sent && !pending}
          {#if art.watched}
            <span>{t('Sent.')} <Icon of="eyes" tint /> {t('Your agent already knows: wait for the next round here.')}</span>
          {:else}
            <span>{t('Sent. Tell your agent')} <b>{t('“ready”')}</b> {t('in the terminal for the next round.')}</span>
          {/if}
        {:else}
          <span class="muted">{t('{pending} to send · {unanswered} unanswered', { pending, unanswered: unanswered.length })}</span>
          {#if unanswered.length}
            <button class="btn btn-sm preset-tonal-surface" onclick={acceptAll}>{t('Accept all')}</button>
          {/if}
          <button class="btn btn-sm preset-filled-primary-500" disabled={!pending || sending} onclick={send}>
            {#if sending}<Loading compact label={t('Sending answers')} />{:else}{!pending ? t('Send answers') : pending === 1 ? t('Send 1 answer') : t('Send {n} answers', { n: pending })}{/if}
          </button>
        {/if}
      </footer>
    {/if}
  {/if}
</div>

<Confirm bind:ask={doom} />

<style>
  .chip.delete-artifact { color: var(--color-error-500); }
  .chip.delete-artifact:hover { background: color-mix(in oklab, var(--color-error-500) 10%, transparent); }
  .published { max-width: 1200px; margin: 2rem auto; padding: 0 1.5rem; }
  .published h2 { color: var(--faint); font-size: 0.9rem; margin-bottom: 1.5rem; }
  .artifact-loading { height: calc(100dvh - 10rem); min-height: 10rem; }
  .art { min-height: 100vh; padding-bottom: 6rem; }
  .chip {
    padding: 0.1rem 0.5rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    font-size: 0.72rem;
    background: transparent;
    color: var(--muted);
  }
  .chip.live { border-color: tomato; display: inline-flex; align-items: center; gap: 0.4rem; }
  .chip .dot { width: 8px; height: 8px; border-radius: 999px; background: tomato; }
  .asked { display: inline-flex; flex: none; align-items: center; gap: 0.4rem; color: var(--text); font-size: 0.8rem; font-weight: 600; }
  .chip.watched { border-color: #22c55e; color: #4ade80; }
  .pin { cursor: pointer; }
  .pin.on { border-color: var(--accent); color: var(--accent); }
  .oops { margin: 0.8rem 1.2rem; color: var(--p1, tomato); font-size: 0.85rem; }

  /* One column, like a document: the same width as a thread's prose
     (Prose: 940px). The tree and notes on top; below, the rounds in order. */
  .body {
    display: flex;
    flex-direction: column;
    gap: 1.5rem;
    padding: 1.2rem;
    max-width: 940px;
    margin: 0 auto;
  }
  h2 { margin: 0.8rem 0; font-size: 0.9rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .diagram { cursor: pointer; }
  .diagram :global(.prose) { max-width: none; }
  .legend { display: flex; align-items: center; gap: 0.4rem; flex-wrap: wrap; font-size: 0.88rem; color: var(--muted); }
  .sw { width: 10px; height: 10px; border-radius: 3px; display: inline-block; margin-left: 0.5rem; }
  .sw.answered { background: #22c55e; }
  .sw.frontier { background: #f97316; }
  .sw.blocked { background: #475569; }
  .note { padding: 0.4rem 0.7rem; border-left: 2px solid var(--line); margin: 0.3rem 0; }
  .note :global(.prose) { font-size: 17px; line-height: 1.6; }

  /* The arrows' gutter, left of the cards: as wide as the lanes need. */
  .questions { position: relative; padding-left: var(--gutter, 0px); }
  .deps { position: absolute; top: 0; left: 0; height: 100%; overflow: visible; pointer-events: none; }
  .deps .dep { fill: none; stroke: var(--muted); stroke-width: 2.6; stroke-dasharray: 0.1 6.5; stroke-linecap: round; opacity: 0.9; }
  .deps .dep.waiting { stroke: #f97316; }
  .deps marker path { fill: none; stroke-width: 1; stroke-linecap: round; stroke-linejoin: round; }
  .deps marker.done path { stroke: var(--muted); }
  .deps marker.waiting path { stroke: #f97316; }

  .round { scroll-margin-top: 5rem; }
  .q { padding: 1.3rem 1.5rem; margin-bottom: 1.1rem; border: 1px solid var(--line); border-radius: 14px; scroll-margin-top: 5rem; }
  .q.frontier { border-color: #f97316; }
  .q.answered { opacity: 0.85; }
  .q.blocked { opacity: 0.6; }
  .q.drafted { box-shadow: 0 0 0 2px color-mix(in oklab, var(--accent) 45%, transparent); }
  .q header { display: flex; align-items: baseline; gap: 0.5rem; flex-wrap: wrap; margin-bottom: 0.3rem; }
  .qid { font-family: var(--mono, ui-monospace, monospace); font-size: 0.85rem; color: var(--muted); }
  h3 { font-size: 1.3rem; font-weight: 750; line-height: 1.25; }
  .wait { font-size: 0.85rem; color: var(--muted); }
  /* The size of a thread's prose (Prose: 18px): a question reads like a document. */
  .q :global(.prose) { font-size: 18px; line-height: 1.65; }
  .rec { display: flex; gap: 0.5rem; align-items: baseline; margin-top: 0.9rem; padding: 0.75rem 1rem;
    border-radius: 10px; background: color-mix(in oklab, var(--accent) 9%, transparent); }
  .rec :global(.prose) { font-weight: 600; }
  .rec :global(.prose > :last-child), .note :global(.prose > :last-child),
  .given-text :global(.prose > :last-child) { margin-bottom: 0; }
  .choices { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-top: 0.8rem; }
  .verbs { display: flex; align-items: center; gap: 0.6rem; margin-top: 0.9rem; flex-wrap: wrap; }

  /* A button that looks like a button: solid background, border, shadow, and it
     lifts under the cursor. Picked, it fills with the accent. Options and verbs
     are the same gesture —answering— so they share the same shape. */
  .pick {
    display: inline-flex;
    align-items: center;
    gap: 0.45rem;
    padding: 0.55rem 1.05rem;
    border: 1px solid color-mix(in oklab, var(--text) 18%, var(--line));
    border-radius: 12px;
    background: color-mix(in oklab, var(--text) 7%, var(--surface-solid));
    color: var(--text);
    font-size: 1rem;
    font-weight: 600;
    line-height: 1.2;
    cursor: pointer;
    box-shadow: 0 1px 0 rgb(255 255 255 / 0.06) inset, 0 3px 8px rgb(0 0 0 / 0.28);
    transition: transform 0.12s ease, background 0.12s ease, border-color 0.12s ease, box-shadow 0.12s ease;
  }
  .pick:hover:not(:disabled) {
    transform: translateY(-1px);
    border-color: var(--accent);
    background: color-mix(in oklab, var(--accent) 14%, var(--surface-solid));
    box-shadow: 0 1px 0 rgb(255 255 255 / 0.08) inset, 0 6px 14px rgb(0 0 0 / 0.32);
  }
  .pick:active:not(:disabled) { transform: translateY(0); box-shadow: 0 1px 3px rgb(0 0 0 / 0.3); }
  .pick:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .pick.on {
    border-color: var(--accent);
    background: var(--accent);
    color: white;
  }
  .pick:disabled { cursor: default; opacity: 0.6; box-shadow: none; }
  @media (prefers-reduced-motion: reduce) { .pick { transition: none; } .pick:hover { transform: none; } }

  .given-text { margin-top: 0.3rem; padding-left: 0.7rem; border-left: 2px solid var(--accent); }
  .given { margin-top: 0.7rem; font-size: 1rem; }
  .via { color: var(--muted); font-size: 0.85rem; }
  .link { background: none; border: none; color: var(--accent); cursor: pointer; font-size: 0.92rem; text-decoration: underline; }
  textarea { width: 100%; margin-top: 0.7rem; font-size: 1rem; padding: 0.6rem 0.8rem; }
  .handed { padding: 0.7rem 0.9rem; margin-bottom: 1rem; border: 1px solid #22c55e; border-radius: 12px; font-size: 0.85rem; }

  .send {
    position: fixed;
    left: 50%;
    bottom: calc(1rem + var(--safe-b));
    transform: translateX(-50%);
    z-index: var(--z-chrome);
    display: flex;
    align-items: center;
    gap: 0.6rem;
    padding: 0.5rem 0.6rem 0.5rem 1rem;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--surface-solid);
    box-shadow: 0 10px 30px rgb(0 0 0 / 0.25);
    font-size: 0.85rem;
    max-width: calc(100vw - 8rem);
  }
</style>
