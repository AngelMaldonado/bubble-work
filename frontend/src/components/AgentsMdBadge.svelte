<script lang="ts">
  // Did the agent get the current AGENTS.md? Two states with an icon: up to date,
  // or needs updating (an earlier release, or never read it). The version goes
  // in the tooltip: a hash says nothing to someone scanning a list, and does to
  // someone asking about that agent. A real Tooltip, not `title`, as in
  // Presence: it shows at once and carries the theme.
  import { t } from '../lib/i18n';
  import { Portal, Tooltip } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import { short } from '../lib/agentHealth';
  import { ago } from '../lib/when';

  let {
    read = '',
    at = '',
    want = '',
    role = 'operators',
  }: {
    /** the release it was given; empty if it never read agents_md */
    read?: string;
    at?: string;
    /** the current one for its role; empty if the server does not say */
    want?: string;
    role?: string;
  } = $props();

  const ok = $derived(!!read && !!want && read === want);
  const say = $derived(ok ? t('AGENTS.md up to date') : t('AGENTS.md needs updating'));
</script>

<Tooltip openDelay={120} closeDelay={60} positioning={{ placement: 'top' }}>
  <Tooltip.Trigger>
    {#snippet element(attributes: Record<string, unknown>)}
      <span class="agents-md" class:current={ok} class:stale={!ok} aria-label={say} {...attributes}>
        AGENTS.md <Icon of={ok ? 'check' : 'warning'} tint size="1.05em" />
      </span>
    {/snippet}
  </Tooltip.Trigger>
  <Portal>
    <Tooltip.Positioner>
      <Tooltip.Content>
        <span class="rel-tip">
          <strong>{ok ? t('Up to date') : t('Needs updating')}</strong>
          {#if read}
            <span>{t('read')} <b class="ver">{short(read)}</b>{at ? ` · ${ago(at)}` : ''}</span>
          {:else}
            <span>{t('has never read agents_md')}</span>
          {/if}
          {#if !ok && want}<span>{t('current version')} <b class="ver">{short(want)}</b> ({role})</span>{/if}
        </span>
      </Tooltip.Content>
    </Tooltip.Positioner>
  </Portal>
</Tooltip>

<style>
  .agents-md {
    cursor: default; display: inline-flex; flex: none; align-items: center; gap: 0.3rem;
    padding: 0.15rem 0.45rem 0.15rem 0.55rem; border-radius: 999px;
    background: var(--hover); color: var(--muted); font-size: 0.74rem; white-space: nowrap;
  }
  .agents-md.current { background: color-mix(in oklab, var(--color-success-500) 16%, transparent); color: var(--text); }
  .agents-md.stale { background: color-mix(in oklab, var(--color-warning-500) 20%, transparent); color: var(--text); }
  /* The tooltip is drawn in a portal: :global, like the rest of its style (app.css). */
  :global(.rel-tip) { display: flex; flex-direction: column; gap: 0.1rem; }
  /* The version, in the text: bold and underlined, without a <code> box. */
  :global(.rel-tip .ver) { font-weight: 800; text-decoration: underline; text-underline-offset: 2px; font-variant-numeric: tabular-nums; }
</style>
