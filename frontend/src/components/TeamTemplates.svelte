<script lang="ts">
  /**
   * A team's thread templates: named starting documents. A lead writes them and
   * may mark one as the default; a new thread starts from it unless whoever
   * creates it picks another or a blank one. Nothing is enforced afterwards.
   */
  import { api, type ThreadTemplate } from '../lib/api';
  import { t } from '../lib/i18n';

  let { team, lead }: { team: string; lead: boolean } = $props();

  let templates = $state<ThreadTemplate[]>([]);
  let editing = $state<{ id: string; name: string; body: string; is_default: boolean } | null>(null);
  let error = $state('');
  let busy = $state(false);

  async function load() {
    try {
      templates = await api.teamTemplates(team);
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    void team;
    load();
  });

  async function save() {
    if (!editing) return;
    busy = true;
    error = '';
    try {
      await api.saveTemplate(team, editing.id, { name: editing.name, body: editing.body, is_default: editing.is_default });
      editing = null;
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }

  async function remove(id: string) {
    busy = true;
    try {
      await api.deleteTemplate(id);
      if (editing?.id === id) editing = null;
      await load();
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="tpl">
  <b>{t('Thread templates')}</b>
  {#if !templates.length && !lead}
    <span class="faint text-sm">{t('none: threads start blank')}</span>
  {/if}
  <ul>
    {#each templates as tp (tp.id)}
      <li>
        {#if lead}
          <button class="name" type="button" onclick={() => (editing = { ...tp })}>{tp.name}</button>
        {:else}
          <span class="name">{tp.name}</span>
        {/if}
        {#if tp.is_default}<span class="badge">{t('default')}</span>{/if}
      </li>
    {/each}
    {#if lead && !editing}
      <li><button class="add" type="button" onclick={() => (editing = { id: '', name: '', body: '# {{name}}\n\n', is_default: !templates.length })}>{t('+ New template')}</button></li>
    {/if}
  </ul>

  {#if editing}
    <form class="edit" onsubmit={(e) => { e.preventDefault(); save(); }}>
      <input placeholder={t('Name (Spike, Bug, Feature…)')} bind:value={editing.name} maxlength="80" />
      <textarea rows="8" bind:value={editing.body} aria-label={t('The document a thread starts with')}></textarea>
      <p class="faint text-sm"><code>{'{{name}}'}</code> {t('becomes the thread\'s name. It is only a starting point: nothing forces anyone to follow it.')}</p>
      <label class="text-sm"><input type="checkbox" bind:checked={editing.is_default} /> {t('default for new threads')}</label>
      <div class="row">
        {#if editing.id}
          <button type="button" class="danger" disabled={busy} onclick={() => editing && remove(editing.id)}>{t('Delete')}</button>
        {/if}
        <span class="grow"></span>
        <button type="button" disabled={busy} onclick={() => (editing = null)}>{t('Cancel')}</button>
        <button class="primary" disabled={busy || !editing.name.trim()}>{t('Save')}</button>
      </div>
    </form>
  {/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
</div>

<style>
  .tpl { display: grid; gap: 0.4rem; margin-top: 0.8rem; }
  ul { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  li { display: flex; align-items: center; gap: 0.3rem; }
  .name, .add { padding: 0.15rem 0.6rem; border: 1px solid var(--line); border-radius: 999px; background: var(--surface); font-size: 0.85rem; }
  .add { color: var(--muted); }
  .badge { font-size: 0.68rem; color: var(--muted); }
  .edit { display: grid; gap: 0.4rem; max-width: 40rem; }
  .edit input:not([type]), .edit textarea { padding: 0.35rem 0.5rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); font-size: 0.85rem; }
  .edit textarea { font-family: ui-monospace, monospace; }
  .row { display: flex; gap: 0.4rem; align-items: center; }
  .row button { padding: 0.25rem 0.7rem; border: 1px solid var(--line); border-radius: 8px; font-size: 0.85rem; }
  .row .primary { background: var(--color-primary-500, #5b5bd6); color: white; border-color: transparent; }
  .row .danger { color: var(--color-error-500, #c33); }
  .grow { flex: 1; }
  .faint { color: var(--muted); }
  .err { color: var(--color-error-500, #c33); font-size: 0.85rem; }
</style>
