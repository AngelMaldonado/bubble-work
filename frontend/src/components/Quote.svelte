<script lang="ts">
  // Una cita de un documento, legible: con sus saltos de línea, recortada a unas
  // pocas líneas y con «ver todo» cuando es larga. Una cita se lee para saber
  // DE QUÉ habla el comentario; el comentario es lo que importa.
  let { text = '', lines = 3, expandable = true }: { text?: string; lines?: number; /** sin «ver todo» (dentro de un botón) */ expandable?: boolean } = $props();
  let open = $state(false);
  // Un diagrama citado llega como su bloque de código: se dice qué es y la
  // fuente sólo se ve al abrirla.
  const diagram = $derived.by(() => {
    const m = /^```(mermaid|excalidraw)\n([\s\S]*?)\n?```$/.exec(text.trim());
    if (!m) return null;
    const first = m[2].trim().split('\n')[0]?.trim() ?? '';
    return { kind: m[1], type: m[1] === 'mermaid' ? first.split(/\s/)[0] : 'dibujo', source: m[2].trim() };
  });
  let box = $state<HTMLElement>();
  let long = $state(false);
  $effect(() => {
    void text;
    void lines;
    if (!box || open) return;
    long = box.scrollHeight > box.clientHeight + 1;
  });
</script>

<div class="quote">
  {#if diagram}
    <p class="dg"><span aria-hidden="true">◇</span> Diagrama · {diagram.type}</p>
    {#if open}<pre class="src">{diagram.source}</pre>{/if}
    {#if expandable}
      <button type="button" class="more" onclick={(e) => { e.stopPropagation(); open = !open; }}>{open ? 'ocultar la fuente' : 'ver la fuente'}</button>
    {/if}
  {:else}
    <p bind:this={box} class="qt" class:open style:--lines={lines}>{text}</p>
  {/if}
  {#if !diagram && expandable && (long || open)}
    <button type="button" class="more" onclick={(e) => { e.stopPropagation(); open = !open; }}>{open ? 'ver menos' : 'ver todo'}</button>
  {/if}
</div>

<style>
  .quote {
    border-left: 3px solid var(--color-warning-500);
    padding: 0.05rem 0 0.05rem 0.6rem;
    min-width: 0;
  }
  .qt {
    margin: 0;
    font-size: 0.82rem;
    line-height: 1.45;
    color: var(--muted);
    font-style: italic;
    white-space: pre-line;
    overflow-wrap: anywhere;
    display: -webkit-box;
    -webkit-line-clamp: var(--lines);
    line-clamp: var(--lines);
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .qt.open { display: block; -webkit-line-clamp: unset; line-clamp: unset; overflow: visible; }
  .dg { margin: 0; font-size: 0.82rem; font-weight: 600; color: var(--muted); }
  .src {
    margin: 0.3rem 0 0;
    padding: 0.45rem 0.55rem;
    max-height: 14rem;
    overflow: auto;
    border-radius: 8px;
    background: var(--hover);
    font-size: 0.74rem;
    line-height: 1.4;
    white-space: pre;
  }
  .more {
    margin-top: 0.15rem;
    padding: 0;
    font-size: 0.72rem;
    font-weight: 600;
    color: var(--color-primary-500);
    background: none;
    border: 0;
    cursor: pointer;
  }
  .more:hover { text-decoration: underline; }
</style>
