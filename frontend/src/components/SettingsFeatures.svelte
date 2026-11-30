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
  import FilterPick from './FilterPick.svelte';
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
    {t('Only Code and the experimental features are switched: the default is picked here, and each team can turn them on or off on its own in Settings → Teams. When off, a feature does not reach the agents either: its tools do not show up. The views (planner, sequence, roadmap, flow, inventory, My space) are always there: each person picks the ones they want in their sidebar, in Settings → My user.')}
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  <div class="set-card">
    <div class="lang" class:off={saving || !features.id}>
      <b>{t('Instance language')}</b>
      <FilterPick items={[{ value: 'en', label: t('English') }, { value: 'es', label: t('Spanish') }]}
        value={features.language ?? 'en'} label={t('Instance language')} allowEmpty={false}
        onchange={async (v) => {
          const language = v === 'es' ? 'es' : 'en';
          if (language === (features.language ?? 'en')) return;
          await set({ language });
          i18n.set(language, i18n.person);
        }} />
    </div>
    <p class="help">
      {t('The default for everyone who has not chosen their own, and the language agents are addressed in: the guide, the tool descriptions and the server messages they read.')}
    </p>
  </div>
  {#if !features.id}
    <p class="set-err">{t('There is no features row on the server: the migration has not been applied.')}</p>
  {/if}

  <div class="set-card">
    {#each TEAM_FEATURES as f (f.key)}
      {@const mascot = f.key === 'watcher' || f.key === 'dumper'}
      <div class="feature">
        <div class="feature-control" title={f.upcoming ? t('Coming soon') : undefined}>
          <Switch
            checked={!f.upcoming && !!features[f.key]}
            disabled={f.upcoming || saving || !features.id}
            onCheckedChange={(e: { checked: boolean }) => set({ [f.key]: e.checked })}>
            <Switch.Control><Switch.Thumb /></Switch.Control>
            <Switch.Label><Icon of={mascot ? `${f.key}-working` : f.icon} size={mascot ? '1.6em' : undefined} tint /> {f.label}</Switch.Label>
            <Switch.HiddenInput />
          </Switch>
          {#if f.upcoming}<span class="help">{t('Coming soon')}</span>{/if}
        </div>
        <p class="help">{f.help}{f.experimental && !f.upcoming ? '. Experimental.' : '.'}</p>
      </div>
    {/each}
  </div>
</section>

<style>
  .lang { display: flex; align-items: center; gap: 0.6rem; }
  .lang.off { opacity: 0.55; pointer-events: none; }
  .lang :global([data-scope='combobox'][data-part='root']) { width: min(16rem, 100%); }
  .feature { display: flex; flex-direction: column; gap: 0.4rem; }
  .feature-control { display: flex; align-items: center; flex-wrap: wrap; gap: 0.6rem; }
  .feature + .feature { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
</style>
