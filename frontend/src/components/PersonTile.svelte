<script lang="ts">
  // A person as a row: their face, their name, a line of detail and, on the
  // right, what can be done with them. The same in Settings → Users and
  // Settings → Teams, so a person looks the same in both places.
  import type { Snippet } from 'svelte';
  import { avatarUrl } from '../lib/api';
  import { t } from '../lib/i18n';

  let {
    person,
    name,
    you = false,
    dead = false,
    meta,
    actions,
  }: {
    /** what the face needs; without an avatar, the name's initial */
    person: { id: string; avatar?: string } | null | undefined;
    name: string;
    you?: boolean;
    dead?: boolean;
    meta?: Snippet;
    actions?: Snippet;
  } = $props();
</script>

<li class="person" class:dead>
  <span class="av" aria-hidden="true">
    {#if person?.avatar}<img src={avatarUrl({ id: person.id, avatar: person.avatar }, '64x64')} alt="" />{:else}{name[0]?.toUpperCase()}{/if}
  </span>
  <div class="who">
    <p class="pname">{name}{#if you}<span class="faint">{' · ' + t('you')}</span>{/if}</p>
    {#if meta}<p class="meta">{@render meta()}</p>{/if}
  </div>
  {#if actions}<div class="acts">{@render actions()}</div>{/if}
</li>

<style>
  .person { display: flex; align-items: center; gap: 0.75rem; padding: 0.55rem 0; border-top: 1px solid var(--line); }
  .person.dead { opacity: 0.6; }
  .av {
    display: grid; flex: none; place-content: center; width: 32px; height: 32px; overflow: hidden;
    border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.92rem; font-weight: 700;
  }
  .av img { width: 100%; height: 100%; object-fit: cover; }
  .who { flex: 1; min-width: 0; }
  .pname { margin: 0; font-size: 0.98rem; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .meta { margin: 0.1rem 0 0; color: var(--faint); font-size: 0.82rem; }
  .acts { display: flex; flex: none; align-items: center; gap: 0.5rem; }
  /* On a narrow screen (with the column as a rail) the actions drop to their
     own row, under the name. */
  @media (max-width: 640px) {
    .person { flex-wrap: wrap; }
    .who { flex-basis: calc(100% - 44px); }
    .acts { flex: 1 1 100%; margin-left: 44px; flex-wrap: wrap; }
  }
</style>
