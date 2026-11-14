<script lang="ts">
  import Icon from './Icon.svelte';
  // Features: which parts of the product the department has turned on.
  //
  // Turning on or off belongs to the global lead, and the whole department
  // notices at once. Turning off deletes nothing: the data stays and turning
  // back on brings things back as they were.
  import { Switch } from '@skeletonlabs/skeleton-svelte';
  import { api, type Features } from '../lib/api';
  import { TEAM_FEATURES } from '../lib/features';
  import { i18n, t } from '../lib/i18n';

  let { features, onfeatures }: { features: Features; onfeatures?: (f: Features) => void } = $props();

  let saving = $state(false);
  let error = $state('');

  async function set(fields: Partial<Omit<Features, 'id' | 'updated'>>) {
    if (!features.id) return;
    saving = true;
    error = '';
    try {
      onfeatures?.(await api.setFeatures(features.id, fields));
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">
    {t('Parts of the product the department can turn on or off. Turning off deletes nothing: when turned back on, everything is as it was left.')}
  </p>
  <p class="set-lead">
    {t('Everything but My space belongs to each team: the default is picked here, and each team can turn it on or off on its own in Settings → Teams. When off, a feature does not reach the agents either: its tools do not show up. My space belongs to each person and applies to everyone.')}
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  <div class="set-card">
    <label class="lang">
      <b>{t('Instance language')}</b>
      <select value={features.language ?? 'en'} disabled={saving || !features.id}
        onchange={async (e) => {
          const language = e.currentTarget.value as 'en' | 'es';
          await set({ language });
          i18n.set(language, i18n.person);
        }}>
        <option value="en">{t('English')}</option>
        <option value="es">{t('Spanish')}</option>
      </select>
    </label>
    <p class="help">
      {t('The default for everyone who has not chosen their own, and the language agents are addressed in: the guide, the tool descriptions and the server messages they read.')}
    </p>
  </div>
  {#if !features.id}
    <p class="set-err">{t('There is no features row on the server: the migration has not been applied.')}</p>
  {/if}

  <div class="set-card">
    <div class="feature">
      <Switch
        checked={features.space !== false}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ space: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="pin" tint /> {t('My space')}</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        {t('A personal canvas of sticky notes: notes, images and links to projects, only for whoever writes them. When on, it shows up as “My space” in the column. Turning it off deletes no note.')}
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={features.sequence}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ sequence: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="compass" tint /> {t('Execution sequence')}</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        {t('A single line with the order in which the department executes threads, with parallel steps, that advances by itself as threads are finished. When on, it shows up as a planner panel, as “Sequence” in the column, in each bubble\'s drawer and in the MCP\'s')} <code>next</code>
        {t('tool.')}
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={!!features.roadmap}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ roadmap: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="map" tint /> Roadmap</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        {t('The calendar as a winding path: the past upwards, the future downwards. Modules and threads with a date are squares with their band, and each person is a piece standing on the first thing that is theirs. Read only. When on, it shows up as “Roadmap” in the column.')}
      </p>
    </div>
    <div class="feature">
      <Switch
        checked={!!features.fury}
        disabled={saving || !features.id}
        onCheckedChange={(e: { checked: boolean }) => set({ fury: e.checked })}>
        <Switch.Control><Switch.Thumb /></Switch.Control>
        <Switch.Label><Icon of="furious" tint /> {t('AI fury')}</Switch.Label>
        <Switch.HiddenInput />
      </Switch>
      <p class="help">
        {t('The AI gets angry when something important breaks: overdue high priority, bloated, forgotten or ownerless bubble. When on, agents see it through MCP with its reasons. The rules are in Settings → Fury, where they can be calibrated with real data before turning it on. Experimental.')}
      </p>
    </div>
    {#each TEAM_FEATURES.filter((f) => f.key === 'code' || f.key === 'artifacts' || f.key === 'inventory' || f.key === 'grillme') as f (f.key)}
      <div class="feature">
        <Switch
          checked={!!features[f.key]}
          disabled={saving || !features.id}
          onCheckedChange={(e: { checked: boolean }) => set({ [f.key]: e.checked })}>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <Switch.Label><Icon of={f.icon} tint /> {f.label}</Switch.Label>
          <Switch.HiddenInput />
        </Switch>
        <p class="help">{f.help}{f.experimental ? '. Experimental.' : '.'}</p>
      </div>
    {/each}
  </div>
</section>

<style>
  .lang { display: flex; align-items: center; gap: 0.6rem; }
  .lang select { padding: 0.2rem 0.4rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
  .feature { display: flex; flex-direction: column; gap: 0.4rem; }
  .feature + .feature { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .help { margin: 0; color: var(--faint); font-size: 0.8rem; line-height: 1.45; }
</style>
