<script lang="ts">
  import Icon from './Icon.svelte';
  import Prose from './Prose.svelte';
  import { artifactUrl } from '../lib/routes';
  import { t } from '../lib/i18n';
  // An inbox item, opened.
  //
  // Deliberately thinner than a card: an inbox item has no objective, no impact
  // and no urgency, and that absence IS what makes it an inbox item. Asking for
  // them here would turn capture into triage, which is the thing an inbox exists
  // to keep apart.
  //
  // What it does get is room to think — the same markdown field a card has, so
  // "the client asks for X" can grow into what X actually is before anybody decides
  // where it goes.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import XIcon from '@lucide/svelte/icons/x';
  import MarkdownField from './MarkdownField.svelte';
  import DumpLabelsBar from './DumpLabelsBar.svelte';
  import { limited, tooLong } from '../lib/limits.svelte';

  export type Note = {
    id: string; text: string; from: string; when: string; body?: string;
    /** who sent it, when that is known (lib/dumpAuthors): their id, name and face */
    by?: string; byName?: string; byAvatar?: string;
    /** from a WhatsApp number nobody linked */
    unknown?: boolean;
    /** the channel or integration it came by; empty, written in the app */
    source?: string;
    /** false: a teammate's, which this person reads but may not discard */
    deletable?: boolean;
    /** its team (empty: the global bucket), for the Dumper's labels */
    team?: string;
    /** what the Dumper says of it, and how faded it is */
    labels?: import('../lib/api').DumpLabels;
    /** a voice note: where to play it, and how its transcription is going */
    audio?: string;
    transcript?: 'pending' | 'done' | 'failed' | 'off' | '';
    /** The artifact expires, never the note that holds it. */
    artifacts?: { id: string; title: string; expires_at?: string; pinned: boolean }[];
  };

  // Whether the description is being written in. The dialog stops listening for
  // Escape while it is: in vim that key leaves insert mode, and a modal that
  // closes on it throws away what was being typed.
  let editingBody = $state(false);

  let {
    open = $bindable(false),
    note = $bindable(null),
    render,
    onattach,
    onsave,
    onpromote,
    onpitch,
    onlabels,
    ondelete,
    readonly = false,
    onopenartifact,
  }: {
    open?: boolean;
    note?: Note | null;
    render?: (md: string) => string | Promise<string>;
    /** store an image pasted into the note and say how it is cited */
    onattach?: (noteId: string, file: File) => Promise<{ path: string } | null | void>;
    /** save what was written. The panel does NOT write to the API: whoever
     *  writes is who knows how to confirm, retry and say it failed — and here it
     *  was missing entirely, so the title and text lived in the list's object
     *  and vanished on reload. */
    onsave?: (patch: { text: string; body: string }) => void;
    /** send it to the board, where it acquires an objective and a priority */
    onpromote?: (note: Note) => void;
    /** shape a pitch from it, for the betting table (leads) */
    onpitch?: (note: Note) => void;
    /** the Dumper's labels changed (a person set them): read them again */
    onlabels?: () => void;
    ondelete?: (id: string) => void;
    readonly?: boolean;
    onopenartifact?: (id: string) => void;
  } = $props();

  const anim =
    'transition transition-discrete opacity-0 translate-y-[100px] ' +
    'starting:data-[state=open]:opacity-0 starting:data-[state=open]:translate-y-[100px] ' +
    'data-[state=open]:opacity-100 data-[state=open]:translate-y-0';

  let body = $state('');
  let seeded = $state<string | null>(null);
  let watched = $state('');
  $effect(() => {
    if (note && note.id !== seeded) {
      seeded = note.id;
      body = note.body ?? '';
      // Opening a note is NOT editing it: without this line, merely looking at
      // it would fire a write nobody asked for.
      watched = body;
    }
  });
  $effect(() => {
    if (note && !readonly) note.body = body;
  });

  // Saved when typing stops, not on every key: a two-paragraph note would be
  // two hundred requests, and only the last one matters.
  //
  // And also on close, without waiting: closing is exactly the moment somebody
  // assumes their work was saved.
  // `MarkdownField` does not report its changes, so the value is watched.
  $effect(() => {
    const v = body;
    if (!note || seeded !== note.id || v === watched) return;
    watched = v;
    touched();
  });

  let pending: ReturnType<typeof setTimeout> | null = null;
  function touched() {
    if (!note || readonly) return;
    if (pending) clearTimeout(pending);
    pending = setTimeout(flush, 600);
  }
  // What does not fit is NOT sent: the server would refuse the whole PATCH
  // —title included— and the screen, which saves by itself, would have nowhere
  // to say so. It stays in the field, with a notice of how much it is over, and
  // the note does not close until it fits: closing it would lose it silently.
  const blocked = $derived(
    note ? (tooLong('dump_items.note', note.text) ?? tooLong('dump_items.body', body)) : null,
  );
  let refused = $state(false);
  $effect(() => {
    if (!blocked) refused = false;
  });

  let readHTML = $state('');
  let readError = $state('');
  $effect(() => {
    if (!readonly || !note) return;
    let current = true;
    readHTML = ''; readError = '';
    const source = note.body ?? '';
    Promise.resolve(render?.(source) ?? '').then((html) => { if (current) readHTML = html; })
      .catch((e) => { if (current) readError = String(e); });
    return () => { current = false; };
  });

  /** Saves if it fits. `false` if not: nothing was sent. */
  function flush(): boolean {
    if (pending) clearTimeout(pending);
    pending = null;
    if (!note || readonly) return true;
    if (blocked) return false;
    onsave?.({ text: note.text, body });
    return true;
  }
  /** Close, or say why not. */
  function leave(): boolean {
    if (flush()) return true;
    refused = true;
    return false;
  }
</script>

<!-- Escape never closes this one either — same editor, same reason as the card
     sheet. -->
<Dialog
  {open}
  closeOnEscape={readonly}
  onOpenChange={(e: { open: boolean }) => {
    if (!e.open && !leave()) return;
    open = e.open;
  }}>
  <Portal>
    <Dialog.Backdrop
      class="scrim"
      style="z-index: var(--z-drawer-scrim)" />
    <Dialog.Positioner
      class="fixed inset-0 flex items-center justify-center p-4"
      style="z-index: var(--z-drawer)">
      <Dialog.Content class="card bg-surface-100-900 w-full max-w-3xl p-4 shadow-xl dump-sheet {anim}">
        {#if note}
          <header class="flex items-center justify-between gap-3">
            <Dialog.Title class="min-w-0 flex-1 text-lg font-bold">
              {#if readonly}{note.text}{:else}<input autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" class="ttl" bind:value={note.text} oninput={touched} onblur={flush} {@attach limited('dump_items.note')} aria-label={t('what came in')} />{/if}
            </Dialog.Title>
            <Dialog.CloseTrigger class="btn-icon hover:preset-tonal" aria-label={t('Close')} title={t('Close')}>
              <XIcon class="size-4" />
            </Dialog.CloseTrigger>
          </header>

          <!-- The middle scrolls; the title and the actions stay in view. -->
          <div class="sheet-body">
          <p class="who">{note.from} · {note.when}</p>
          {#if note.labels}
            <DumpLabelsBar id={note.id} team={note.team ?? ''} labels={note.labels} onchanged={onlabels} />
          {/if}
          {#if note.audio}
            <div class="voice">
              <audio controls preload="none" src={note.audio}></audio>
              {#if note.transcript === 'pending'}<span class="faint">{t('transcribing…')}</span>
              {:else if note.transcript === 'failed'}<span class="faint">{t('could not be transcribed yet: it will be tried again')}</span>
              {:else if note.transcript === 'off'}<span class="faint">{t('not transcribed: the AI has no voice model')}</span>{/if}
            </div>
          {/if}

          {#if readonly}
            {#if readError}<p role="alert">{readError}</p>{/if}
            <Prose html={readHTML} scrollKey={`inbox.${note.id}`} />
          {:else}
          <MarkdownField aiWhat="an idea in the team's Dump"
            bind:value={body}
            onattach={onattach && note ? (f) => onattach(note!.id, f) : undefined}
            bind:editing={editingBody}
            limit="dump_items.body"
            {render}
            minHeight="min(22rem, 40dvh)"
            placeholder={t('what exactly was asked? who does it affect? whatever you know, even half of it…')} />

          {/if}
          {#if note.artifacts?.length}
            <nav class="artifacts" aria-label={t('Artifacts of the capture')}>
              {#each note.artifacts as a (a.id)}
                <a href={artifactUrl(a.id)} onclick={(e) => {
                  if (!onopenartifact || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button !== 0) return;
                  e.preventDefault(); onopenartifact(a.id);
                }}>{a.title} <span>{a.pinned ? t('pinned') : t('ephemeral')}</span> →</a>
              {/each}
            </nav>
          {/if}
          </div>
          <!-- Read-only cannot organise, but can discard: the read-only inbox
               shows what you captured and what belongs to the teams you lead,
               which is exactly what the delete rule lets you throw away. -->
          {#if !readonly || (ondelete && note.deletable !== false)}<footer>
            {#if !readonly}
              {#if blocked}
                <p class="unsaved" class:nudge={refused} role="alert">
                  {t('This note is not being saved.')} {blocked}
                </p>
              {/if}
              <button class="promote" disabled={!!blocked} onclick={() => { if (!leave()) return; onpromote?.(note); open = false; }}>
                {t('→ organise')}
              </button>
              {#if onpitch}
                <button class="promote" disabled={!!blocked} onclick={() => { if (!leave()) return; onpitch?.(note); open = false; }}>
                  <Icon of="cards" tint /> {t('Shape a pitch')}
                </button>
              {/if}
            {/if}
            {#if ondelete && note.deletable !== false}
              <button class="danger" onclick={() => { ondelete?.(note.id); open = false; }}>
                <Icon of="trash" danger /> {t('discard')}
              </button>
            {/if}
          </footer>{/if}
        {/if}
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  .artifacts { display: flex; flex-direction: column; gap: 0.4rem; }
  .artifacts a { padding: 0.65rem 0.8rem; border: 1px solid var(--border); border-radius: 10px; color: var(--accent); }
  .artifacts a:hover { background: var(--surface-hover); }
  .artifacts span { color: var(--faint); font-size: 0.75rem; margin-left: 0.5rem; }
  .unsaved {
    flex: 1 1 100%;
    margin: 0;
    padding: 0.4rem 0.65rem;
    border-radius: 8px;
    font-size: 0.8rem;
    color: var(--color-error-500);
    background: color-mix(in oklab, var(--color-error-500) 10%, transparent);
    border: 1px solid color-mix(in oklab, var(--color-error-500) 40%, transparent);
  }
  .unsaved.nudge { animation: limit-nudge 0.32s ease; }
  .promote:disabled { opacity: 0.5; cursor: not-allowed; }
  .ttl {
    width: 100%;
    padding: 0.2rem 0;
    border: none;
    background: transparent;
    color: var(--text);
    font-size: 1.05rem;
    font-weight: 700;
  }
  .who { margin: 0; color: var(--faint); font-size: 0.75rem; }
  footer { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem; }
  .promote {
    padding: 0.35rem 0.7rem;
    border: 1px solid color-mix(in oklab, var(--accent) 45%, transparent);
    border-radius: 8px;
    color: var(--accent);
    font-size: 0.82rem;
  }
  .promote:hover { background: color-mix(in oklab, var(--accent) 12%, transparent); }
  .danger {
    margin-left: auto;
    padding: 0.35rem 0.6rem;
    border-radius: 8px;
    color: var(--faint);
    font-size: 0.82rem;
  }
  .danger:hover {
    color: var(--color-error-500);
    background: color-mix(in oklab, var(--color-error-500) 12%, transparent);
  }
  .voice { display: flex; align-items: center; gap: 0.7rem; flex-wrap: wrap; }
  .voice audio { height: 2.2rem; max-width: 100%; }
  .voice .faint { color: var(--muted); font-size: 0.85rem; }
  /* Never taller than the screen: the sheet is a column whose middle scrolls. */
  :global(.dump-sheet) { display: flex; flex-direction: column; gap: 1rem; max-height: calc(100dvh - 2rem); }
  .sheet-body { display: flex; flex-direction: column; gap: 1rem; min-height: 0; overflow-y: auto; overscroll-behavior: contain; padding-right: 0.15rem; }
</style>
