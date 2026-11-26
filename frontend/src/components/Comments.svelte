<script lang="ts">
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  // What was said about a thread, in a drawer.
  //
  // A drawer and not a panel beside the document: reading a document and
  // reading a conversation are two different modes, and a panel that steals
  // width from the text makes both worse. Same shape as the bubble drawer.
  //
  // From Skeleton's chat recipe we take the useful half (the list and the
  // composer pinned at the bottom) and drop the rest: its contacts column is our
  // board, and left/right bubbles encode "two parties talking", which is not
  // what happens in a thread. Everyone is on the same side here; what matters is
  // who said it and when.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import { api, type Comment } from '../lib/api';
  import { live } from '../lib/live.svelte';
  import { ago } from '../lib/when';
  import Prose from './Prose.svelte';
  import Crumbs from './Crumbs.svelte';
  import { limited } from '../lib/limits.svelte';
  import { t } from '../lib/i18n';
  import { hueOf } from '../lib/people';

  let {
    open = $bindable(false),
    thread,
    workspace = '',
    title = '',
    crumbs = [],
    onposted,
  }: {
    open?: boolean;
    /** the thread's id; empty while none is open */
    thread: string;
    /** the thread's workspace: without it an `assets/` reference is not
     *  rewritten to the path that serves the file, and the image breaks */
    workspace?: string;
    title?: string;
    /** where you are: the levels ABOVE the title, which is already the leaf */
    crumbs?: (string | null | undefined)[];
    /** something was said — the thread's pulse changed */
    onposted?: () => void;
  } = $props();

  let items = $state<Comment[]>([]);
  let html = $state<Record<string, string>>({});
  let draft = $state('');
  let error = $state('');
  let sending = $state(false);
  let list = $state<HTMLElement | null>(null);

  // The same hue as presence, derived from the id: two screens draw the same
  // person the same way, without storing a colour anywhere.
  const hue = hueOf;

  // Only the newest read lands: an older one that answers late is dropped.
  let commentsTurn = 0;
  async function load() {
    if (!thread) return;
    const mine = ++commentsTurn;
    try {
      const got = await api.comments(thread);
      if (mine !== commentsTurn) return;
      items = got;
      error = '';
      // The body is markdown and the SERVER renders it, like the document: two
      // renderers agree until they don't, and then two screens show the same
      // thing differently.
      const missing = items.filter((c) => html[c.id] === undefined);
      if (missing.length) {
        const done = await Promise.all(missing.map((c) => api.renderMarkdown(c.body, workspace)));
        if (mine !== commentsTurn) return;
        const next = { ...html };
        missing.forEach((c, i) => (next[c.id] = done[i]));
        html = next;
      }
      // At the very bottom: the last thing said is what you came to read.
      requestAnimationFrame(() => list && (list.scrollTop = list.scrollHeight));
    } catch (e) {
      error = (e as Error).message;
    }
  }

  $effect(() => {
    if (!open) return;
    thread;
    load();
    // While the drawer is open, what others say shows up on its own. The message
    // carries the record but not the author's name, so this only says
    // "something moved" and the following read is a small request, filtered by
    // the server, which does not send what this member cannot see.
    //
    // Listen ONLY with the drawer open: a stream per closed screen is a
    // connection the server keeps for something nobody is looking at.
    return live.watch('comments', (data) => {
      const rec = (data as { record?: { thread?: string } } | null)?.record;
      // Another thread is talking; not this conversation.
      if (rec?.thread && rec.thread !== thread) return;
      load();
    });
  });

  async function send() {
    const body = draft.trim();
    if (!body || sending || !thread) return;
    sending = true;
    try {
      await api.comment(thread, body);
      draft = '';
      await load();
      onposted?.();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      sending = false;
    }
  }

</script>

<Dialog {open} onOpenChange={(e: { open: boolean }) => (open = e.open)}>
  <Portal>
    <Dialog.Backdrop class="scrim" />
    <Dialog.Positioner class="drawer-pos">
      <Dialog.Content class="drawer talk">
        <header class="flex items-start gap-3">
          <span class="mt-0.5"><Icon of="chat" size="1.6rem" /></span>
          <div class="min-w-0 flex-1">
            <Crumbs parts={crumbs} />
            <Dialog.Title class="truncate text-lg font-bold">
              {title || t('Comments')}
            </Dialog.Title>
          </div>
          <Dialog.CloseTrigger class="btn btn-sm preset-tonal-surface">✕</Dialog.CloseTrigger>
        </header>

        <!-- The sentence that prevents the model's costliest misunderstanding.
             Without it, everyone's first move is to comment to keep something "alive". -->
        <p class="pulse">
          {t('Commenting does not warm the thread — it keeps the pulse: it says someone is still paying attention, so it is not called abandoned. What warms it is writing the work.')}
          <br />
          {t('What was said cannot be edited or deleted: if something went wrong, say something else below.')}
        </p>

        {#if error}
          <p class="err" role="alert">{error}</p>
        {/if}

        <ul class="stream" bind:this={list}>
          {#each items as c (c.id)}
            <li class="said">
              <span class="who" style="--hue: {hue(c.author)}" title={c.name}>
                {#if c.avatar}<img src={c.avatar} alt="" />{:else}{(c.name[0] ?? '?').toUpperCase()}{/if}
              </span>
              <div class="min-w-0">
                <p class="meta">
                  <b>{c.mine ? t('you') : c.name}</b>
                  <span class="faint">{ago(c.created)}</span>
                </p>
                <Prose compact html={html[c.id] ?? ''} />
              </div>
            </li>
          {:else}
            <li class="faint text-sm">{t('Nobody has said anything yet.')}</li>
          {/each}
        </ul>

        <!-- Pinned at the bottom, like the bubble drawer's "+ thread": writing
             is the action this panel always offers. -->
        <form class="composer" onsubmit={(e) => { e.preventDefault(); send(); }}>
          <textarea
            rows="2"
            placeholder={t('Write… (↵ sends, ⇧↵ new line)')}
            bind:value={draft} {@attach limited('comments.body')}
            onkeydown={(e) => {
              // Enter sends, as in any chat; Shift+Enter is a new line. While an
              // IME is composing, Enter confirms the word and is not a send.
              if (e.key !== 'Enter' || e.shiftKey || e.isComposing) return;
              e.preventDefault();
              // Through the form rather than calling `send`: that way it goes
              // through the field's limit, which hooks into `submit`.
              e.currentTarget.form?.requestSubmit();
            }}></textarea>
          <button class="btn btn-sm preset-filled-primary-500" disabled={!draft.trim() || sending}>
            {#if sending}<Loading compact label={t('Sending comment')} />{:else}{t('Comment')}{/if}
          </button>
        </form>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  /* The column: header and composer stay still, the conversation is the only
     thing that scrolls. */
  :global(.talk) { display: flex; flex-direction: column; }

  .pulse {
    flex: none;
    margin: 0.6rem 0 0;
    padding: 0.5rem 0.7rem;
    border-radius: 10px;
    background: var(--hover);
    color: var(--muted);
    font-size: 0.78rem;
    line-height: 1.45;
  }
  .err {
    flex: none;
    margin: 0.5rem 0 0;
    padding: 0.5rem 0.7rem;
    border-radius: 9px;
    background: color-mix(in oklab, var(--p1, tomato) 14%, transparent);
    color: var(--text);
    font-size: 0.8rem;
  }

  .stream {
    flex: 1 1 auto;
    min-height: 0;
    overflow-y: auto;
    margin: 0.8rem -1.25rem 0;
    padding: 0 1.25rem;
    display: flex;
    flex-direction: column;
    gap: 0.9rem;
    list-style: none;
    scrollbar-width: thin;
    scrollbar-color: color-mix(in oklab, var(--muted) 35%, transparent) transparent;
  }
  .said { display: grid; grid-template-columns: auto 1fr; gap: 0.6rem; }
  .who img { width: 100%; height: 100%; object-fit: cover; }
  .who {
    overflow: hidden;
    flex: none;
    width: 28px;
    height: 28px;
    display: grid;
    place-content: center;
    border-radius: 999px;
    background: oklch(0.72 0.13 var(--hue));
    color: oklch(0.22 0.05 var(--hue));
    font-size: 0.76rem;
    font-weight: 700;
  }
  .meta {
    display: flex;
    align-items: center;
    gap: 0.45rem;
    margin: 0 0 0.15rem;
    font-size: 0.78rem;
  }

  .composer {
    flex: none;
    margin-top: auto;
    padding-top: 0.7rem;
    border-top: 1px solid var(--line);
    display: flex;
    align-items: flex-end;
    gap: 0.5rem;
  }
  .composer textarea {
    flex: 1;
    min-width: 0;
    padding: 0.45rem 0.6rem;
    border: 1px solid var(--line);
    border-radius: 10px;
    background: var(--surface);
    color: var(--text);
    font: inherit;
    font-size: 0.86rem;
    resize: vertical;
  }
  .composer textarea:focus {
    outline: none;
    border-color: color-mix(in oklab, var(--accent) 60%, transparent);
  }
</style>
