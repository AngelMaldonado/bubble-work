<script lang="ts">
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';
  // Buoyancy: the calibration the server uses to decide what floats.
  //
  // Five numbers in one `tuning` row, and changing them recalibrates the board
  // of the WHOLE department on the next computation — no migration or backfill,
  // because nothing stores a band. That is why they are said in words of what
  // they produce, and why only the global lead edits them.
  import { Slider, Switch } from '@skeletonlabs/skeleton-svelte';
  import { api, type Tuning } from '../lib/api';
  import { ago } from '../lib/when';

  let { canEdit = false }: { canEdit?: boolean } = $props();

  let saved = $state<Tuning | null>(null);
  let error = $state('');
  let saving = $state(false);
  let done = $state('');

  // The form, in the units people think in: days, not hours.
  let cycleDays = $state(7);
  let dormant = $state(2);
  let decay = $state(2);
  let grace = $state(1);
  let ownerlessRip = $state(true);
  // Temporary artifacts: they live in the same calibration row.
  let artDays = $state(30);

  function seed(tu: Tuning) {
    saved = tu;
    // Integers: the slider moves one by one. An old value with decimals is
    // rounded when read (and saved that way only if "Save" is pressed).
    cycleDays = Math.max(1, Math.round(tu.cycle_hours / 24));
    dormant = Math.max(1, Math.round(tu.dormant_cycles));
    decay = Math.max(1, Math.round(tu.decay_cycles));
    grace = Math.max(0, Math.round(tu.grace_cycles));
    ownerlessRip = !!tu.ownerless_is_rip;
    artDays = tu.artifact_days && tu.artifact_days > 0 ? Math.round(tu.artifact_days) : 30;
  }

  $effect(() => {
    api.tuning().then(seed).catch((e) => (error = (e as Error).message));
  });

  const hours = $derived(Math.round(cycleDays * 24));
  const dirty = $derived(
    !!saved &&
      (hours !== saved.cycle_hours ||
        dormant !== saved.dormant_cycles ||
        decay !== saved.decay_cycles ||
        grace !== saved.grace_cycles ||
        ownerlessRip !== !!saved.ownerless_is_rip ||
        artDays !== (saved.artifact_days && saved.artifact_days > 0 ? saved.artifact_days : 30)),
  );

  // What the server would refuse or what would leave the board meaningless,
  // said before saving.
  const invalid = $derived(
    !(hours >= 1)
      ? t('the heat window has to last at least one hour')
      : !(dormant >= 1)
        ? t('it takes at least one heat window to fall asleep')
        : !(decay > 0)
          ? t('the cooling has to be greater than zero')
          : !(grace >= 0)
            ? t('the grace cannot be negative')
            : '',
  );

  // How much something floats as time passes without evidence: e^(−cycles / cooling).
  const afterOne = $derived(decay > 0 ? Math.round(Math.exp(-1 / decay) * 100) : 0);
  const afterTwo = $derived(decay > 0 ? Math.round(Math.exp(-2 / decay) * 100) : 0);
  const days = (n: number) => {
    const d = Math.round(n * cycleDays * 10) / 10;
    return d === 1 ? t('1 day') : t('{n} days', { n: d });
  };

  async function save() {
    if (!saved || invalid) return;
    saving = true;
    error = '';
    done = '';
    try {
      seed(
        await api.setTuning(saved.id, {
          cycle_hours: hours,
          dormant_cycles: dormant,
          decay_cycles: decay,
          grace_cycles: grace,
          ownerless_is_rip: ownerlessRip,
          artifact_days: artDays,
        }),
      );
      done = t('Saved. The board recalibrates the next time it is requested.');
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }
</script>

{#snippet cycleHelp()}{t('The window everything is measured against: what produced evidence within it is')} <Icon of="fire" tint />.{/snippet}
{#snippet dormantHelp()}{t('How much silence it takes to go from')} <Icon of="fire" tint /> {t('to')} <Icon of="dormant" tint />.{/snippet}
{#snippet decayHelp()}{t('Sorts within each band: the higher, the longer something that no longer produces stays on top. Today it floats at {one}% after one heat window and at {two}% after two.', { one: afterOne, two: afterTwo })}{/snippet}
{#snippet artHelp()}{artDays === 1 ? t('A grill or a draft nobody touches or pins deletes itself 1 day after its last movement: writing or answering in it, handing it off or unpinning it restarts the count, and pinned does not expire. Lowering it deletes, within the next hour, the ones already past the new limit.') : t('A grill or a draft nobody touches or pins deletes itself {n} days after its last movement: writing or answering in it, handing it off or unpinning it restarts the count, and pinned does not expire. Lowering it deletes, within the next hour, the ones already past the new limit.', { n: artDays })}{/snippet}
{#snippet graceHelp()}{t('A newly created thread without evidence reads as new, not as abandoned, during this time.')}{/snippet}

<!-- One calibration number: its name and its value in words on top, the
     slider, and what it produces. -->
{#snippet tune(label: string, value: number, min: number, max: number, marks: number[], set: (v: number) => void, said: string, aside: string, help: import('svelte').Snippet)}
  <div class="field">
    <!-- Skeleton's Slider (`@skeletonlabs/skeleton-svelte`), one by one. -->
    <Slider value={[value]} {min} max={Math.max(max, value)} step={1} disabled={!canEdit || saving}
      onValueChange={(e: { value: number[] }) => set(e.value[0])}>
      <div class="head">
        <Slider.Label class="name">{label}</Slider.Label>
        <span class="said">{said}{#if aside}<span class="aside">{aside}</span>{/if}</span>
      </div>
      <Slider.Control>
        <Slider.Track><Slider.Range /></Slider.Track>
        <Slider.Thumb index={0} aria-label={label}><Slider.HiddenInput /></Slider.Thumb>
      </Slider.Control>
      <Slider.MarkerGroup>
        {#each marks as m (m)}<Slider.Marker value={m}>{m}</Slider.Marker>{/each}
      </Slider.MarkerGroup>
    </Slider>
    <span class="help">{@render help()}</span>
  </div>
{/snippet}

<section class="set-section">
  <p class="set-lead">
    {t('How the server decides what floats. A change here recalibrates the board of the whole department at once: nothing stores a band, so there is nothing to migrate.')}
    {#if !canEdit}<br /><b>{t('Only the global lead changes it.')}</b>{/if}
  </p>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  {#if saved}
    <!-- Flat on the background, and one slider per number: you calibrate by
         dragging and watching what it produces, not by typing figures. The
         ranges cover what is sensible; what the server refuses is said below anyway. -->
    <fieldset class="grid" disabled={!canEdit || saving}>
      {@render tune(t('Heat window'), cycleDays, 1, 30, [1, 7, 14, 21, 30], (v) => (cycleDays = v), cycleDays === 1 ? t('1 day') : t('{n} days', { n: cycleDays }), t('= {n} hours', { n: hours }), cycleHelp)}
      {@render tune(t('Falls asleep after'), dormant, 1, 12, [1, 2, 3, 4, 6, 8, 10, 12], (v) => (dormant = v), dormant === 1 ? t('1 heat window without evidence') : t('{n} heat windows without evidence', { n: dormant }), `= ${days(dormant)}`, dormantHelp)}
      {@render tune(t('Cooling'), decay, 1, 10, [1, 2, 3, 4, 5, 6, 7, 8, 9, 10], (v) => (decay = v), decay === 1 ? t('1 heat window') : t('{n} heat windows', { n: decay }), '', decayHelp)}
      {@render tune(t('Grace at birth'), grace, 0, 6, [0, 1, 2, 3, 4, 5, 6], (v) => (grace = v), grace === 1 ? t('1 heat window') : t('{n} heat windows', { n: grace }), `= ${days(grace)}`, graceHelp)}

      <div class="field">
        <Switch
          checked={ownerlessRip}
          disabled={!canEdit || saving}
          onCheckedChange={(e: { checked: boolean }) => (ownerlessRip = e.checked)}>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <Switch.Label>{t('With nobody in charge, what is dormant falls to')} <Icon of="tombstone" tint /></Switch.Label>
          <Switch.HiddenInput />
        </Switch>
        <span class="help">{t('Something quiet with no owner is not a nap: it is a pending decision. What keeps producing stays')} <Icon of="fire" tint /> {t('all the same.')}</span>
      </div>

      <!-- Not buoyancy, but it lives in the same calibration row and is saved
           with the same button. -->
      <h3 class="sub">{t('Temporary artifacts')}</h3>
      {@render tune(t('Deleted after'), artDays, 1, 180, [1, 30, 60, 90, 120, 150, 180], (v) => (artDays = v), artDays === 1 ? t('1 day without movement') : t('{n} days without movement', { n: artDays }), '', artHelp)}
    </fieldset>

    {#if canEdit}
      <div class="set-row">
        <button class="btn btn-sm preset-filled-primary-500" onclick={save} disabled={!dirty || !!invalid || saving}>
          {#if saving}<Loading compact label={t('Saving settings')} />{:else}{t('Save')}{/if}
        </button>
        <button class="btn btn-sm preset-tonal-surface" onclick={() => saved && seed(saved)} disabled={!dirty || saving}>
          {t('Discard')}
        </button>
        {#if invalid}<span class="set-err">{invalid}</span>{:else if done}<span class="set-ok">{done}</span>{/if}
        {#if saved.updated}<span class="faint ml-auto text-xs">{t('changed {ago}', { ago: ago(saved.updated) })}</span>{/if}
      </div>
    {/if}
  {:else if !error}
    <Loading label={t('Reading settings')} />
  {/if}
</section>

<style>
  .grid { display: flex; flex-direction: column; gap: 1.6rem; margin: 0; padding: 0; border: 0; min-width: 0; }
  /* As wide as the section: a longer track is a finer control. */
  .field { display: flex; flex-direction: column; gap: 0.45rem; width: 100%; }
  /* Zag's marks are absolutely positioned and their group takes no height: it
     gets one line's worth, so they do not fall on the help. */
  .field :global([data-scope='slider'][data-part='marker-group']) { position: relative; height: 1.1rem; margin-top: 0.15rem; }
  .head { display: flex; align-items: baseline; gap: 0.75rem; margin-bottom: 0.35rem; }
  .field :global(.name) { font-size: 1.02rem; font-weight: 600; }
  .said { margin-left: auto; font-size: 0.92rem; font-weight: 700; font-variant-numeric: tabular-nums; }
  .aside { margin-left: 0.4rem; color: var(--faint); font-size: 0.8rem; font-weight: 500; }
  .sub { margin: 0.4rem 0 -0.6rem; padding-top: 1.2rem; border-top: 1px solid var(--line); font-size: 1.15rem; font-weight: 700; }
  .help { color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
</style>
