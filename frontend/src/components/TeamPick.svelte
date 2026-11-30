<script lang="ts">
  // The team picker of the bars (planner, sequence, roadmap, channels): the
  // same themed menu as the column's, not a native `<select>` —the system draws
  // that menu and the theme does not reach it—. A pill with the team's icon and
  // name, and a list that marks the current one and the private ones.
  import { Menu, Portal } from '@skeletonlabs/skeleton-svelte';
  import { t } from '../lib/i18n';
  import ChevronsUpDownIcon from '@lucide/svelte/icons/chevrons-up-down';
  import CheckIcon from '@lucide/svelte/icons/check';
  import Icon from './Icon.svelte';
  import type { Team } from '../lib/api';

  let {
    teams,
    value,
    onchange,
    label = t('Team'),
  }: {
    teams: Pick<Team, 'id' | 'name' | 'personal'>[];
    value: string;
    onchange?: (id: string) => void;
    /** what the button says to a screen reader */
    label?: string;
  } = $props();

  const now = $derived(teams.find((tm) => tm.id === value) ?? teams[0]);
</script>

<Menu positioning={{ placement: 'bottom-start' }} onSelect={(e: { value: string }) => onchange?.(e.value)}>
  <Menu.Trigger>
    {#snippet element(attributes: Record<string, unknown>)}
      <button {...attributes} class="team-pick" aria-label={`${label}: ${now?.name ?? ''}`} title={`${label}: ${now?.name ?? ''}`}>
        <Icon of={now?.personal ? 'key' : 'people'} size="20px" tint />
        <span class="name">{now?.name ?? ''}</span>
        <ChevronsUpDownIcon class="size-4 chev" />
      </button>
    {/snippet}
  </Menu.Trigger>
  <Portal>
    <Menu.Positioner>
      <Menu.Content class="team-pick-menu">
        {#each teams as tm (tm.id)}
          <Menu.Item value={tm.id}>
            <span class="face"><Icon of={tm.personal ? 'key' : 'people'} tint /></span>
            <Menu.ItemText>{tm.name}</Menu.ItemText>
            {#if tm.personal}<span class="tag">{t('private')}</span>{/if}
            {#if tm.id === now?.id}<CheckIcon class="size-4 check" aria-label={t('current')} />{/if}
          </Menu.Item>
        {/each}
      </Menu.Content>
    </Menu.Positioner>
  </Portal>
</Menu>

<style>
  .team-pick {
    display: inline-flex; align-items: center; gap: 0.45rem; max-width: 16rem;
    padding: 0.25rem 0.6rem 0.25rem 0.45rem; border-radius: 999px;
    border: 1px solid var(--line); background: var(--surface-solid); color: var(--text);
    font-size: 0.85rem; font-weight: 700;
  }
  .team-pick:hover { background: var(--hover); }
  .team-pick:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  .name { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .team-pick :global(.chev) { flex: none; color: var(--muted); }
  :global(.team-pick-menu) { min-width: 13rem; }
  :global(.team-pick-menu [data-part='item']) { display: flex; align-items: center; gap: 0.55rem; justify-content: flex-start; }
  :global(.team-pick-menu .face) { width: 1rem; text-align: center; }
  :global(.team-pick-menu .tag) { margin-left: auto; padding: 0 0.4rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.68rem; font-weight: 700; }
  :global(.team-pick-menu .check) { margin-left: auto; color: var(--accent); }
  :global(.team-pick-menu .tag + .check) { margin-left: 0.3rem; }
</style>
