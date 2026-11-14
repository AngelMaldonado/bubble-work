<script lang="ts">
  // Un diagrama en grande: toda la pantalla, para leer uno que en la columna del
  // documento queda chico. Lo abre el botón de la esquina de cada diagrama
  // (lib/prose.ts → diagramTools); Esc o el fondo lo cierran.
  import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
  import XIcon from '@lucide/svelte/icons/x';

  let { svg = '', onclose }: { svg?: string; onclose: () => void } = $props();
</script>

<Dialog open={!!svg} onOpenChange={(e: { open: boolean }) => { if (!e.open) onclose(); }}>
  <Portal>
    <Dialog.Backdrop class="scrim" style="z-index: 55" />
    <Dialog.Positioner class="fixed inset-0 flex items-center justify-center p-3 sm:p-6" style="z-index: 56">
      <Dialog.Content class="card bg-surface-100-900 shadow-xl diagram-full">
        <header class="bar">
          <Dialog.Title class="text-sm font-bold">Diagrama</Dialog.Title>
          <Dialog.CloseTrigger class="btn-icon btn-icon-sm hover:preset-tonal ml-auto" aria-label="Cerrar">
            <XIcon size={18} />
          </Dialog.CloseTrigger>
        </header>
        <!-- El SVG ya lo dibujó el documento: aquí sólo se muestra, a todo lo que da. -->
        <div class="stage">{@html svg}</div>
      </Dialog.Content>
    </Dialog.Positioner>
  </Portal>
</Dialog>

<style>
  :global(.diagram-full) {
    width: 100%;
    height: 100%;
    display: flex;
    flex-direction: column;
    border-radius: 16px;
    overflow: hidden;
  }
  .bar { display: flex; align-items: center; gap: 0.5rem; padding: 0.55rem 0.75rem; border-bottom: 1px solid var(--line); }
  .stage {
    flex: 1;
    min-height: 0;
    overflow: auto;
    display: grid;
    place-items: center;
    padding: 1.5rem;
    background: var(--surface-solid);
  }
  /* mermaid le pone un max-width en línea al SVG: aquí manda la pantalla. */
  .stage :global(svg) {
    width: 100%;
    height: 100%;
    max-width: none !important;
    max-height: 100%;
  }
  .stage :global(.diagram-tools) { display: none; }
</style>
