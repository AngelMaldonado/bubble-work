<script lang="ts">
  // Who has a thread, said and changed in one chip: their faces and names, and
  // a press opens the project's people to tick or untick. Without `onchange`
  // it only says who. A popover, not a menu: it stays open while several
  // people are ticked, and it has a search field.
  import { Popover, Portal } from '@skeletonlabs/skeleton-svelte';
  import CheckIcon from '@lucide/svelte/icons/check';
  import UserPlusIcon from '@lucide/svelte/icons/user-plus';
  import { t } from '../lib/i18n';
  import { hueOf, initials, matchingPeople } from '../lib/people';
  import { touch } from '../lib/viewport.svelte';

  type Person = { id: string; name: string; avatar?: string };
  let { people, value, onchange, label = t('Who has it') }: {
    /** the project's people: who can be picked */
    people: Person[];
    /** who has it now, by id */
    value: string[];
    onchange?: (ids: string[]) => void;
    label?: string;
  } = $props();

  let find = $state('');
  const chosen = $derived(value.map((id) => people.find((p) => p.id === id)).filter((p): p is Person => !!p));
  const shortlist = $derived(matchingPeople(people, find));
  const names = $derived(chosen.map((p) => p.name).join(', '));
  function toggle(id: string) {
    onchange?.(value.includes(id) ? value.filter((x) => x !== id) : [...value, id]);
  }
</script>

{#snippet faces()}
  {#each chosen.slice(0, 3) as p (p.id)}
    {#if p.avatar}<img class="face" src={p.avatar} alt="" />
    {:else}<span class="face initials" style:--h={hueOf(p.id)}>{initials(p.name)}</span>{/if}
  {/each}
{/snippet}

{#if onchange}
  <!-- On a touch screen the search is not focused on opening: the keyboard
       would cover the list it is there to filter. -->
  <Popover positioning={{ placement: 'bottom-start' }} autoFocus={!touch.on} onOpenChange={() => (find = '')}>
    <Popover.Trigger>
      {#snippet element(attributes: Record<string, unknown>)}
        <button {...attributes} type="button" class="people-pick" class:empty={!chosen.length}
          aria-label={`${label}: ${names || t('nobody')}`} title={`${label}: ${names || t('nobody')}`}>
          {#if chosen.length}{@render faces()}<span class="names">{names}</span>
          {:else}<UserPlusIcon class="size-4" /><span class="names">{t('Assign')}</span>{/if}
        </button>
      {/snippet}
    </Popover.Trigger>
    <Portal>
      <Popover.Positioner>
        <Popover.Content class="people-pick-card">
          <input class="find" bind:value={find} placeholder={t('add someone…')} aria-label={t('Search people')}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
          <ul role="listbox" aria-multiselectable="true" aria-label={label}>
            {#each shortlist as p (p.id)}
              <li>
                <button type="button" role="option" aria-selected={value.includes(p.id)} onclick={() => toggle(p.id)}>
                  {#if p.avatar}<img class="face" src={p.avatar} alt="" />
                  {:else}<span class="face initials" style:--h={hueOf(p.id)}>{initials(p.name)}</span>{/if}
                  <span class="nm">{p.name}</span>
                  {#if value.includes(p.id)}<CheckIcon class="size-4 check" />{/if}
                </button>
              </li>
            {:else}
              <li class="none">{t('nobody else in this project')}</li>
            {/each}
          </ul>
        </Popover.Content>
      </Popover.Positioner>
    </Portal>
  </Popover>
{:else if chosen.length}
  <span class="people-pick still" title={`${label}: ${names}`}>{@render faces()}<span class="names">{names}</span></span>
{/if}

<style>
  .people-pick {
    display: inline-flex; align-items: center; gap: 0.3rem; max-width: 16rem; min-width: 0;
    padding: 0.2rem 0.6rem 0.2rem 0.3rem; border: 1px solid var(--line); border-radius: 999px;
    background: var(--surface); color: var(--text); font-size: 0.8rem; font-weight: 600; cursor: pointer;
  }
  .people-pick.empty { padding-left: 0.55rem; color: var(--muted); }
  .people-pick.still { cursor: default; }
  button.people-pick:hover, .people-pick[aria-expanded='true'] { background: var(--hover); }
  .names { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .face { flex: none; width: 1.35rem; height: 1.35rem; border-radius: 999px; object-fit: cover; }
  .face + .face { margin-left: -0.55rem; box-shadow: 0 0 0 2px var(--surface); }
  .initials {
    display: inline-grid; place-items: center; font-size: 0.55rem; font-weight: 800; color: white;
    background: hsl(var(--h) 55% 45%);
  }
  :global(.people-pick-card) {
    z-index: var(--z-float); width: min(18rem, calc(100vw - 2rem)); padding: 0.5rem;
    border: 1px solid var(--line); border-radius: 14px; background: var(--surface-solid); color: var(--text);
    box-shadow: 0 12px 32px rgb(0 0 0 / 0.3);
  }
  .find {
    width: 100%; box-sizing: border-box; margin-bottom: 0.35rem; padding: 0.45rem 0.6rem;
    border: 1px solid var(--line); border-radius: 10px; background: var(--surface); color: var(--text); font-size: 0.88rem;
  }
  ul { display: grid; gap: 2px; max-height: 16rem; overflow-y: auto; margin: 0; padding: 0; list-style: none; }
  li button {
    display: flex; align-items: center; gap: 0.55rem; width: 100%; min-height: 2.4rem; padding: 0.3rem 0.5rem;
    border: 0; border-radius: 9px; background: none; color: inherit; font-size: 0.9rem; text-align: left; cursor: pointer;
  }
  li button:hover, li button[aria-selected='true'] { background: var(--hover); }
  li button .face { width: 1.6rem; height: 1.6rem; }
  .nm { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  li button :global(.check) { color: var(--accent); }
  .none { padding: 0.5rem; color: var(--muted); font-size: 0.82rem; }
</style>
