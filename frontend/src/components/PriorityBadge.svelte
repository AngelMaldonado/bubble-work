<script lang="ts">
  // A thread's priority, as a badge that opens a menu.
  //
  // It is the thread's OWN (P1…P4), stored apart from its bubble's. Only the
  // global lead changes it; for everyone else it is data, drawn the same with
  // no menu. A menu that opens to say "you can't" is a control that lies.
  import { Menu, Portal } from '@skeletonlabs/skeleton-svelte';
  import { priorityMeaning } from '../lib/priority';
  import { t } from '../lib/i18n';

  let {
    value = '',
    canEdit = false,
    onchange,
    size = 'sm',
  }: {
    value?: string;
    canEdit?: boolean;
    onchange?: (priority: string) => void;
    /** `xs` for a tight row, like a thread's in the drawer */
    size?: 'xs' | 'sm';
  } = $props();

  const label = $derived(value || 'P–');
  const hint = (code: string) => {
    const row = priorityMeaning.find(([c]) => c === code);
    return row ? `${row[1]} · ${row[2].toLowerCase()}` : '';
  };
</script>

{#if canEdit}
  <Menu onSelect={(e: { value: string }) => onchange?.(e.value === 'none' ? '' : e.value)}>
    <Menu.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <!-- `stopPropagation`: it lives inside rows that open on click, and
             choosing a priority is not opening the thread. -->
        <button
          {...attributes}
          class="pb {size} prio-chip {value ? `prio-${value}` : 'unset'}"
          title={value ? t('Priority {value} · {hint} — change', { value, hint: hint(value) }) : t('No priority — set one')}
          onclick={(e) => {
            e.stopPropagation();
            (attributes.onclick as ((e: MouseEvent) => void) | undefined)?.(e);
          }}>{label}<span class="caret" aria-hidden="true">▾</span></button>
      {/snippet}
    </Menu.Trigger>
    <Portal>
      <Menu.Positioner>
        <Menu.Content>
          {#each priorityMeaning as [code] (code)}
            <Menu.Item value={code}>
              <Menu.ItemText>
                <span class="prio-chip prio-{code}">{code}</span>
                <span class="mean">{hint(code)}</span>
              </Menu.ItemText>
            </Menu.Item>
          {/each}
          <Menu.Separator />
          <Menu.Item value="none"><Menu.ItemText><span class="mean">{t('No priority')}</span></Menu.ItemText></Menu.Item>
        </Menu.Content>
      </Menu.Positioner>
    </Portal>
  </Menu>
{:else if value}
  <span class="pb {size} prio-chip prio-{value}" title={t('Priority {value} · {hint}', { value, hint: hint(value) })}>{value}</span>
{/if}

<style>
  .pb { flex: none; display: inline-flex; align-items: center; gap: 0.2rem; line-height: 1.4; }
  .pb.xs { padding: 0 0.35rem; font-size: 0.64rem; }
  button.pb { cursor: pointer; }
  button.pb:hover { filter: brightness(1.12); }
  .unset { background: var(--hover); color: var(--faint); }
  .caret { font-size: 0.55rem; opacity: 0.7; }
  .mean { margin-left: 0.4rem; color: var(--muted); font-size: 0.8rem; }
</style>
