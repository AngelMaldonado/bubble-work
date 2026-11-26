<script lang="ts">
  /**
   * What the Dumper says of a Dump note, in its sheet: the kind, the theme,
   * whether it was said again (or repeats something), and the team it seems
   * to belong to. Each is a suggestion anyone in the team can change; once a
   * person does, the Dumper leaves it alone.
   */
  import Icon from './Icon.svelte';
  import { api, type DumpKind, type DumpLabels, type DumpTheme } from '../lib/api';
  import { t } from '../lib/i18n';
  import { teams } from '../lib/teams.svelte';

  let { id, team, labels, onchanged }: { id: string; team: string; labels: DumpLabels; onchanged?: () => void } = $props();

  let themes = $state<DumpTheme[]>([]);
  let naming = $state(false);
  let newTheme = $state('');
  let error = $state('');
  $effect(() => {
    if (!team) return;
    api.dumpThemes(team).then((r) => (themes = r.themes)).catch(() => {});
  });

  const KINDS: { k: DumpKind; label: string }[] = [
    { k: 'bug', label: t('bug') }, { k: 'request', label: t('request') }, { k: 'idea', label: t('idea') },
    { k: 'question', label: t('question') }, { k: 'chore', label: t('chore') },
  ];

  async function label(body: Parameters<typeof api.labelDumpItem>[1]) {
    error = '';
    try {
      await api.labelDumpItem(id, body);
      onchanged?.();
    } catch (e) {
      error = (e as Error).message;
    }
  }
  async function move() {
    if (!labels.suggested_team) return;
    try {
      await api.update('dump_items', id, { team: labels.suggested_team });
      onchanged?.();
    } catch (e) {
      error = (e as Error).message;
    }
  }
</script>

<div class="labels" aria-label={t('What the Dumper says')}>
  <span class="who"><Icon of="dump" tint size="1.1rem" /> {labels.title || t('The Dumper has not read it yet')}</span>
  {#if team}
    <div class="row">
      <label class="pick">
        <span>{t('Kind')}</span>
        <select value={labels.kind ?? ''} onchange={(e) => label({ kind: e.currentTarget.value })}>
          <option value="">—</option>
          {#each KINDS as k (k.k)}<option value={k.k}>{k.label}</option>{/each}
        </select>
      </label>
      <label class="pick">
        <span>{t('Theme')}</span>
        {#if naming}
          <input class="new" bind:value={newTheme} maxlength="80" placeholder={t('A short topic')}
            onkeydown={(e) => { if (e.key === 'Enter' && newTheme.trim()) { label({ new_theme: newTheme.trim() }); naming = false; newTheme = ''; } if (e.key === 'Escape') naming = false; }} />
        {:else}
          <select value={labels.theme ?? ''} onchange={(e) => { const v = e.currentTarget.value; if (v === '+') naming = true; else label({ theme: v }); }}>
            <option value="">{labels.theme_label && !labels.theme ? labels.theme_label : '—'}</option>
            {#each themes as th (th.id)}<option value={th.id}>{th.label}{th.pinned ? ' 📌' : ''}</option>{/each}
            {#if teams.leads(team)}<option value="+">{t('+ New theme…')}</option>{/if}
          </select>
        {/if}
      </label>
      {#if labels.repeats}
        <span class="again">{t('said {n} more times', { n: labels.repeats })}</span>
      {:else if labels.signal}
        <span class="again">{t('repeats an earlier note')}</span>
        <button type="button" class="link" onclick={() => label({ unrepeat: true })}>{t('not a repeat')}</button>
      {/if}
    </div>
  {/if}
  {#if labels.suggested_team && labels.suggested_team !== team}
    <div class="row">
      <span class="faint">{t('Seems to belong to {team}', { team: teams.name(labels.suggested_team) || labels.suggested_team })}</span>
      <button type="button" class="link" onclick={move}>{t('Move it there')}</button>
    </div>
  {/if}
  {#if labels.summary}<p class="summary">{labels.summary}</p>{/if}
  {#if error}<p class="err" role="alert">{error}</p>{/if}
</div>

<style>
  .labels { display: grid; gap: 0.4rem; padding: 0.6rem 0.75rem; border: 1px dashed color-mix(in oklab, var(--accent) 40%, var(--line)); border-radius: 12px; font-size: 0.88rem; }
  .who { display: flex; align-items: center; gap: 0.35rem; font-weight: 650; }
  .row { display: flex; align-items: center; gap: 0.5rem 0.9rem; flex-wrap: wrap; }
  .pick { display: inline-flex; align-items: center; gap: 0.35rem; }
  .pick span { color: var(--muted); }
  select, .new { padding: 0.15rem 0.4rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface-solid); color: var(--text); font-size: 0.86rem; }
  .again { padding: 0.05rem 0.5rem; border-radius: 999px; background: color-mix(in oklab, var(--accent) 15%, transparent); color: var(--accent); font-weight: 650; }
  .link { padding: 0; border: 0; background: none; color: var(--accent); text-decoration: underline; font-size: 0.86rem; }
  .summary { margin: 0; color: var(--muted); }
  .faint { color: var(--muted); }
  .err { margin: 0; color: var(--color-error-500, #c33); }
</style>
