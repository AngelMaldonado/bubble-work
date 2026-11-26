<script lang="ts">
  // The Grill Me composer: the text, the attachments (images and audio) and
  // what is cited with @.
  //
  //   · An image is uploaded as soon as it is attached (📎, paste or drag).
  //   · An audio (a file or recorded with 🎙) is uploaded and at the same time
  //     transcribed IN THE BROWSER (lib/transcribe.ts); it cannot be sent until
  //     it has its transcript, which is what reaches the AI.
  //   · `@` opens a menu: projects › modules › threads › files. Navigate it
  //     (→ enters, ← leaves) or type the name to search every level. What is
  //     chosen stays as a chip and travels with the message.
  import type { Snippet } from 'svelte';
  import { onDestroy, tick } from 'svelte';
  import SendIcon from '@lucide/svelte/icons/send';
  import PaperclipIcon from '@lucide/svelte/icons/paperclip';
  import MicIcon from '@lucide/svelte/icons/mic';
  import SquareIcon from '@lucide/svelte/icons/square';
  import XIcon from '@lucide/svelte/icons/x';
  import ChevronRightIcon from '@lucide/svelte/icons/chevron-right';
  import ChevronLeftIcon from '@lucide/svelte/icons/chevron-left';
  import Loading from './Loading.svelte';
  import { api, type GrillRef, type GrillOutgoing } from '../lib/api';
  import { transcribe } from '../lib/transcribe';
  import { t, i18n } from '../lib/i18n';

  let {
    team = '',
    disabled = false,
    busy = false,
    placeholder = '',
    onsend,
    actions,
    hint = true,
  }: {
    team?: string;
    disabled?: boolean;
    /** the AI is answering: typing is allowed, sending is not */
    busy?: boolean;
    placeholder?: string;
    /** true if it was sent: then the composer empties */
    onsend: (msg: GrillOutgoing) => Promise<boolean>;
    actions?: Snippet;
    hint?: boolean;
  } = $props();

  let draft = $state('');
  let area = $state<HTMLTextAreaElement | null>(null);

  // ---- attachments ----------------------------------------------------------------

  type Pending = {
    key: number; kind: 'image' | 'audio'; name: string; preview: string;
    id?: string; transcript?: string;
    state: 'uploading' | 'transcribing' | 'model' | 'ready' | 'error';
    pct?: number; error?: string;
  };
  let pending = $state<Pending[]>([]);
  let keys = 0;
  const ready = $derived(pending.every((p) => p.state === 'ready'));

  function kindOf(f: File): 'image' | 'audio' | '' {
    if (f.type.startsWith('image/')) return 'image';
    if (f.type.startsWith('audio/') || f.type === 'video/webm') return 'audio';
    return '';
  }

  function patch(key: number, p: Partial<Pending>) {
    const i = pending.findIndex((x) => x.key === key);
    if (i >= 0) pending[i] = { ...pending[i], ...p };
  }

  async function add(files: FileList | File[]) {
    for (const f of Array.from(files)) {
      const kind = kindOf(f);
      if (!kind) continue;
      const key = ++keys;
      pending = [...pending, {
        key, kind, name: f.name || (kind === 'audio' ? t('voice note') : t('image')),
        preview: kind === 'image' ? URL.createObjectURL(f) : '', state: 'uploading',
      }];
      if (kind === 'image') {
        api.grillUpload(f).then(
          (r) => patch(key, { id: r.id, state: 'ready' }),
          (e) => patch(key, { state: 'error', error: (e as Error).message }),
        );
        continue;
      }
      // Audio: upload and transcribe at once; ready when both are done.
      const up = api.grillUpload(f);
      const text = transcribe(f, (p) =>
        patch(key, p.stage === 'model' ? { state: 'model', pct: p.pct } : { state: 'transcribing' }));
      patch(key, { state: 'transcribing' });
      Promise.all([up, text]).then(
        async ([r, heard]) => {
          const said = heard.trim() || t('(nothing could be made out in the audio)');
          await api.grillTranscript(r.id, said);
          patch(key, { id: r.id, transcript: said, state: 'ready' });
        },
        (e) => patch(key, { state: 'error', error: (e as Error).message }),
      );
    }
  }

  async function remove(p: Pending) {
    pending = pending.filter((x) => x.key !== p.key);
    if (p.preview) URL.revokeObjectURL(p.preview);
    if (p.id) api.grillDropFile(p.id).catch(() => { /* already gone */ });
  }

  let picker = $state<HTMLInputElement | null>(null);
  function paste(e: ClipboardEvent) {
    const files = e.clipboardData?.files;
    if (files?.length && Array.from(files).some((f) => kindOf(f))) {
      e.preventDefault();
      add(files);
    }
  }
  let dragging = $state(false);
  function drop(e: DragEvent) {
    e.preventDefault();
    dragging = false;
    if (e.dataTransfer?.files.length) add(e.dataTransfer.files);
  }

  // ---- record ---------------------------------------------------------------------

  let recorder: MediaRecorder | null = null;
  let recording = $state(false);
  let seconds = $state(0);
  let clock: ReturnType<typeof setInterval> | undefined;
  let micError = $state('');

  async function record() {
    if (recording) return stop();
    micError = '';
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true });
      const type = ['audio/webm;codecs=opus', 'audio/webm', 'audio/mp4'].find((t) => MediaRecorder.isTypeSupported(t)) ?? '';
      recorder = new MediaRecorder(stream, type ? { mimeType: type } : undefined);
      const chunks: Blob[] = [];
      recorder.ondataavailable = (e) => e.data.size && chunks.push(e.data);
      recorder.onstop = () => {
        stream.getTracks().forEach((t) => t.stop());
        const mime = recorder?.mimeType || type || 'audio/webm';
        const ext = mime.includes('mp4') ? 'm4a' : 'webm';
        const when = new Date().toLocaleTimeString(i18n.lang, { hour: '2-digit', minute: '2-digit' });
        add([new File(chunks, `${t('voice note {when}', { when })}.${ext}`, { type: mime.split(';')[0] })]);
        recorder = null;
      };
      recorder.start();
      recording = true;
      seconds = 0;
      clock = setInterval(() => seconds++, 1000);
    } catch {
      micError = t('The browser did not allow the microphone.');
    }
  }
  function stop() {
    clearInterval(clock);
    recording = false;
    recorder?.stop();
  }
  onDestroy(() => {
    clearInterval(clock);
    if (recorder && recorder.state !== 'inactive') recorder.stop();
  });
  const mmss = (s: number) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;

  // ---- @ ------------------------------------------------------------------------------

  let refs = $state<GrillRef[]>([]);
  let menuOpen = $state(false);
  let query = $state('');
  let trail = $state<GrillRef[]>([]); // where the menu is: project › module › thread
  let items = $state<GrillRef[]>([]);
  let active = $state(0);
  let loadingRefs = $state(false);
  let at = -1; // where the «@…» starts in the text

  // The «@something» being typed right before the cursor.
  function mention(): { start: number; q: string } | null {
    if (!area) return null;
    const upto = draft.slice(0, area.selectionStart ?? draft.length);
    const m = upto.match(/(^|\s)@([^\s@]*)$/);
    return m ? { start: upto.length - m[2].length - 1, q: m[2] } : null;
  }

  let reqs = 0;
  async function load() {
    const n = ++reqs;
    loadingRefs = true;
    try {
      const where = trail[trail.length - 1];
      const r = query.trim()
        ? await api.grillRefs({ team, q: query.trim() })
        : await api.grillRefs({ team, kind: where?.kind, id: where?.id });
      if (n !== reqs) return;
      // Only a list of well-shaped entries: any other answer (an error that
      // came as text, an old server) is an empty menu, not loose characters
      // the menu would draw as entries.
      items = Array.isArray(r) ? r.filter((x) => x && typeof x.kind === 'string' && typeof x.id === 'string') : [];
      active = 0;
    } catch {
      if (n === reqs) items = [];
    } finally {
      if (n === reqs) loadingRefs = false;
    }
  }

  let debounce: ReturnType<typeof setTimeout> | undefined;
  function oninput() {
    const m = mention();
    if (!m) {
      menuOpen = false;
      return;
    }
    at = m.start;
    if (!menuOpen) {
      menuOpen = true;
      trail = [];
    }
    if (m.q !== query || !items.length) {
      query = m.q;
      clearTimeout(debounce);
      debounce = setTimeout(load, query ? 150 : 0);
    }
  }

  async function choose(r: GrillRef) {
    // The «@query» becomes «@Name»; the reference stays as a chip.
    const end = area?.selectionStart ?? draft.length;
    const label = r.kind === 'file' ? r.path?.split('/').pop() ?? r.label : r.label.replace(/^#\d+\s/, '');
    draft = draft.slice(0, at) + '@' + label + ' ' + draft.slice(end);
    if (!refs.some((x) => x.kind === r.kind && x.id === r.id && x.path === r.path)) refs = [...refs, r];
    menuOpen = false;
    query = '';
    await tick();
    const pos = at + label.length + 2;
    area?.focus();
    area?.setSelectionRange(pos, pos);
  }
  function into(r: GrillRef) {
    if (!r.more) return choose(r);
    trail = [...trail, r];
    // What was typed after the @ was a search; inside a level, you navigate.
    if (query) {
      const end = area?.selectionStart ?? draft.length;
      draft = draft.slice(0, at + 1) + draft.slice(end);
      query = '';
    }
    load();
    area?.focus();
  }
  function back() {
    trail = trail.slice(0, -1);
    load();
    area?.focus();
  }

  function keydown(e: KeyboardEvent) {
    if (menuOpen) {
      if (e.key === 'ArrowDown') { e.preventDefault(); active = Math.min(items.length - 1, active + 1); return; }
      if (e.key === 'ArrowUp') { e.preventDefault(); active = Math.max(0, active - 1); return; }
      if ((e.key === 'ArrowRight' || e.key === 'Tab') && items[active]?.more) { e.preventDefault(); into(items[active]); return; }
      if (e.key === 'ArrowLeft' && trail.length && !query) { e.preventDefault(); back(); return; }
      if (e.key === 'Enter' && items[active]) { e.preventDefault(); choose(items[active]); return; }
      if (e.key === 'Escape') { e.preventDefault(); menuOpen = false; return; }
    }
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      submit();
    }
  }

  const icon = { project: '🗂', bubble: '🫧', thread: '🧵', file: '📄', pitch: '🃏' } as const;

  // ---- send ---------------------------------------------------------------------------

  const can = $derived(!disabled && !busy && !recording && ready && (!!draft.trim() || pending.length > 0));

  /** Sends what is typed (or `text`, if given: the round of answers) with the attachments. */
  export async function submit(text?: string) {
    const body = (text ?? draft).trim();
    if (disabled || busy || recording || !ready || (!body && !pending.length)) return;
    const sent = await onsend({
      text: body,
      files: pending.map((p) => p.id!).filter(Boolean),
      refs: refs.map(({ kind, id, path, label }) => ({ kind, id, path, label })),
    });
    if (!sent) return;
    for (const p of pending) if (p.preview) URL.revokeObjectURL(p.preview);
    pending = [];
    refs = [];
    draft = '';
  }
  /** Cites `r` as if it had been picked with @: a chip, and «@Name» in the text. */
  export async function cite(r: GrillRef) {
    if (!refs.some((x) => x.kind === r.kind && x.id === r.id && x.path === r.path)) refs = [...refs, r];
    draft = (draft.trim() ? draft.trimEnd() + ' ' : '') + '@' + r.label + ' ';
    await tick();
    area?.focus();
    area?.setSelectionRange(draft.length, draft.length);
  }
  /** What is typed, for whoever builds the message (the round of answers adds it). */
  export function text() {
    return draft;
  }
</script>

<form class="composer card preset-outlined-surface-200-800" class:dragging
  ondragover={(e) => { e.preventDefault(); dragging = true; }} ondragleave={() => (dragging = false)} ondrop={drop}
  onsubmit={(e) => { e.preventDefault(); submit(); }}>
  {#if menuOpen}
    <!-- `mousedown` does nothing: choosing does not take focus from the text. -->
    <div class="menu card preset-filled-surface-50-950" role="listbox" aria-label={t('Cite with @')} tabindex="-1"
      onmousedown={(e) => e.preventDefault()}>
      <div class="m-head">
        {#if trail.length && !query}
          <button type="button" class="m-back" onclick={back} aria-label={t('Up one level')}><ChevronLeftIcon size={14} /></button>
          <span class="m-trail">{trail.map((x) => x.label).join(' › ')}</span>
        {:else if query}
          <span class="m-trail">{t('Searching «{query}» in projects, modules and threads', { query })}</span>
        {:else}
          <span class="m-trail">{t('Projects · → enters, Enter cites')}</span>
        {/if}
        {#if loadingRefs}<Loading compact label={t('Searching')} />{/if}
      </div>
      {#if !items.length && !loadingRefs}
        <p class="m-empty">{query ? t('Nothing is called that.') : t('There is nothing to cite here.')}</p>
      {/if}
      <ul>
        {#each items as r, i (`${i}:${r.kind}:${r.id}:${r.path ?? ''}`)}
          <li class:on={i === active} class:done={r.done}>
            <button type="button" class="m-pick" role="option" aria-selected={i === active}
              onmouseenter={() => (active = i)} onclick={() => choose(r)}>
              <span aria-hidden="true">{icon[r.kind]}</span>
              <span class="m-label">{r.kind === 'file' ? (r.path?.split('/').pop() ?? r.label) : r.label}</span>
              {#if r.sub && (query || r.kind === 'file')}<span class="m-sub">{r.sub}</span>{/if}
            </button>
            {#if r.more}
              <button type="button" class="m-into" aria-label={t('See what is inside')} title={t('See what is inside')} onclick={() => into(r)}>
                <ChevronRightIcon size={14} />
              </button>
            {/if}
          </li>
        {/each}
      </ul>
    </div>
  {/if}

  {#if refs.length || pending.length}
    <div class="chips">
      {#each refs as r, i (`${i}:${r.kind}:${r.id}:${r.path ?? ''}`)}
        <span class="chip ref" title={r.sub ? `${r.sub} › ${r.label}` : r.label}>
          {icon[r.kind]} {r.kind === 'file' ? (r.path?.split('/').pop() ?? r.label) : r.label}
          <button type="button" aria-label={t('Remove the citation')} onclick={() => (refs = refs.filter((x) => x !== r))}><XIcon size={12} /></button>
        </span>
      {/each}
      {#each pending as p (p.key)}
        <span class="chip file" class:err={p.state === 'error'} title={p.error ?? p.transcript ?? p.name}>
          {#if p.kind === 'image'}<img src={p.preview} alt="" />{:else}🎙{/if}
          <span class="f-name">{p.name}</span>
          {#if p.state === 'uploading'}<Loading compact label={t('Uploading')} />
          {:else if p.state === 'model'}<span class="f-state">{t('voice model {pct}%', { pct: p.pct ?? 0 })}</span>
          {:else if p.state === 'transcribing'}<span class="f-state"><Loading compact label={t('Transcribing')} /> {t('transcribing')}</span>
          {:else if p.state === 'error'}<span class="f-state">{t('could not')}</span>{/if}
          <button type="button" aria-label={t('Remove')} onclick={() => remove(p)}><XIcon size={12} /></button>
        </span>
      {/each}
    </div>
  {/if}

  <textarea bind:this={area} rows="2" bind:value={draft} {oninput} onkeydown={keydown} onpaste={paste}
    onblur={() => setTimeout(() => (menuOpen = false), 150)}
    disabled={disabled} aria-label={t('Message for the AI')} {placeholder}></textarea>

  <div class="c-row">
    <input bind:this={picker} type="file" accept="image/*,audio/*" multiple hidden
      onchange={(e) => { const f = (e.currentTarget as HTMLInputElement).files; if (f) add(f); (e.currentTarget as HTMLInputElement).value = ''; }} />
    <button type="button" class="tool" aria-label={t('Attach an image or audio')} title={t('Attach an image or audio')} {disabled}
      onclick={() => picker?.click()}><PaperclipIcon size={16} /></button>
    <button type="button" class="tool" class:rec={recording} {disabled} onclick={record}
      aria-label={recording ? t('Finish the recording') : t('Record a voice note')} title={recording ? t('Finish the recording') : t('Record a voice note')}>
      {#if recording}<SquareIcon size={14} /> <span class="t">{mmss(seconds)}</span>{:else}<MicIcon size={16} />{/if}
    </button>
    {@render actions?.()}
    {#if micError}<span class="f-state err-t">{micError}</span>
    {:else if hint}<span class="hint">{t('@ cites · Enter sends · Shift+Enter, another line')}</span>{/if}
    <button class="btn-icon btn-icon-sm preset-filled-primary-500 send" type="submit" aria-label={t('Send')} disabled={!can}>
      <SendIcon size={16} />
    </button>
  </div>
</form>

<style>
  .composer { position: relative; flex: none; display: flex; flex-direction: column; gap: 0.4rem; padding: 0.6rem 0.6rem 0.5rem 0.85rem; border-radius: 18px; background: var(--surface, var(--bg)); }
  .composer:focus-within { border-color: var(--color-primary-500); }
  .composer.dragging { border-style: dashed; border-color: var(--color-primary-500); }
  textarea { width: 100%; resize: none; min-height: 2.8rem; max-height: 14rem; field-sizing: content; border: 0; outline: 0; background: transparent; padding: 0.15rem 0; font: inherit; font-size: 1rem; line-height: 1.5; color: inherit; }
  .c-row { display: flex; align-items: center; gap: 0.35rem; }
  .tool { display: inline-flex; align-items: center; gap: 0.3rem; height: 30px; min-width: 30px; justify-content: center; padding: 0 0.4rem; border-radius: 8px; color: var(--muted); }
  .tool:hover:not(:disabled) { background: var(--hover); color: var(--text); }
  .tool.rec { color: white; background: var(--color-error-500); }
  .tool .t { font-size: 0.75rem; font-variant-numeric: tabular-nums; }
  .hint { margin-left: auto; font-size: 0.72rem; color: var(--faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .send { margin-left: auto; }
  .hint + .send { margin-left: 0.25rem; }

  .chips { display: flex; flex-wrap: wrap; gap: 0.35rem; }
  .chip { display: inline-flex; align-items: center; gap: 0.35rem; max-width: 18rem; padding: 0.15rem 0.35rem 0.15rem 0.5rem; border-radius: 999px; background: var(--hover); font-size: 0.78rem; }
  .chip.ref { color: var(--color-primary-600); background: color-mix(in oklab, var(--color-primary-500) 12%, transparent); }
  .chip.file { border-radius: 10px; }
  .chip.err { color: var(--color-error-500); }
  .chip img { width: 26px; height: 26px; object-fit: cover; border-radius: 6px; }
  .chip button { display: grid; place-content: center; width: 18px; height: 18px; border-radius: 50%; color: var(--faint); }
  .chip button:hover { background: var(--bg); color: var(--text); }
  .f-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .f-state { display: inline-flex; align-items: center; gap: 0.25rem; font-size: 0.7rem; color: var(--faint); white-space: nowrap; }
  .err-t { color: var(--color-error-500); margin-left: auto; }

  /* The @ menu opens ABOVE the composer: below it does not fit. */
  .menu { text-align: left; position: absolute; left: 0.5rem; right: 0.5rem; bottom: calc(100% + 0.4rem); z-index: 5; max-height: 18rem; display: flex; flex-direction: column; padding: 0.35rem; border-radius: 14px; box-shadow: 0 8px 30px color-mix(in oklab, black 18%, transparent); }
  .m-head { display: flex; align-items: center; gap: 0.35rem; padding: 0.15rem 0.4rem 0.35rem; font-size: 0.72rem; color: var(--faint); }
  .m-back { display: grid; place-content: center; width: 22px; height: 22px; border-radius: 6px; }
  .m-back:hover { background: var(--hover); }
  .m-trail { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .m-empty { margin: 0; padding: 0.5rem; font-size: 0.82rem; color: var(--faint); }
  .menu ul { list-style: none; margin: 0; padding: 0; overflow-y: auto; }
  .menu li { display: flex; align-items: center; border-radius: 8px; }
  .menu li.on { background: var(--hover); }
  .menu li.done { opacity: 0.6; }
  .m-pick { flex: 1; min-width: 0; display: flex; align-items: center; gap: 0.45rem; padding: 0.4rem 0.5rem; text-align: left; font-size: 0.86rem; }
  .m-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .m-sub { margin-left: auto; padding-left: 0.5rem; font-size: 0.72rem; color: var(--faint); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 45%; }
  .m-into { display: grid; place-content: center; width: 28px; height: 28px; border-radius: 6px; color: var(--muted); }
  .m-into:hover { background: var(--bg); }
</style>
