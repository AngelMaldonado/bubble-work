<script lang="ts">
  /**
   * The betting table's notes (lib/tableToasts): bottom-left, the newest at
   * the bottom pushing the older ones up, each fainter than the one below,
   * gone after a few seconds.
   */
  import { flip } from 'svelte/animate';
  import { fade, fly } from 'svelte/transition';
  import { tableToasts } from '../lib/tableToasts.svelte';

  const list = $derived(tableToasts.list);
</script>

<ol class="toasts" aria-live="polite">
  {#each list as x, i (x.id)}
    <li class="toast {x.tone}" style="--age: {list.length - 1 - i}" animate:flip={{ duration: 260 }}
      in:fly={{ y: 24, duration: 260 }} out:fade={{ duration: 420 }}>
      <span class="sym" aria-hidden="true">{x.sym}</span>
      <span class="what"><b>{x.title}</b>{#if x.sub}<small>{x.sub}</small>{/if}</span>
    </li>
  {/each}
</ol>

<style>
  .toasts {
    position: fixed; left: 1.2rem; bottom: 1.2rem; z-index: var(--z-chrome, 40);
    display: flex; flex-direction: column; gap: 0.45rem; width: min(21rem, calc(100vw - 2.4rem));
    margin: 0; padding: 0; list-style: none; pointer-events: none;
  }
  .toast {
    display: flex; align-items: center; gap: 0.65rem; padding: 0.55rem 0.85rem 0.55rem 0.6rem;
    border-radius: 14px; background: rgb(18 22 30 / 0.86); color: white; backdrop-filter: blur(8px);
    box-shadow: 0 10px 24px -12px rgb(0 0 0 / 0.6);
    /* the older, the fainter */
    opacity: calc(0.92 - var(--age) * 0.22);
    transition: opacity 0.3s ease;
  }
  .sym { display: grid; place-items: center; flex: none; width: 1.9rem; height: 1.9rem; border-radius: 999px; font-size: 1rem; font-weight: 900; background: rgb(255 255 255 / 0.1); }
  .bet .sym { background: #f2c14e; color: #1d1d1d; }
  .pass .sym { background: #d9485f; }
  .table .sym { background: #1f7a4f; }
  .what { display: grid; min-width: 0; }
  .what b { font-size: 0.85rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .what small { font-size: 0.72rem; color: rgb(255 255 255 / 0.65); }
</style>
