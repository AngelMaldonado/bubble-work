<script lang="ts">
  // AI fury: the rules that decide when something important is breaking
  // (internal/fury). The global lead edits them, the same for every team; the
  // rest read them to understand why something is furious.
  //
  // The preview computes with the rules being edited, even when the feature is
  // off: it is calibrated with real data before anything glows.
  import { Switch } from '@skeletonlabs/skeleton-svelte';
  import FuryLevelPick from './FuryLevelPick.svelte';
  import Loading from './Loading.svelte';
  import Icon from './Icon.svelte';
  import { furyIcon, iconSrc } from '../lib/icons';
  import { api, type FuryHook, type FuryLevel, type FuryPreview, type FuryRules, type Person } from '../lib/api';
  import { ago } from '../lib/when';
  import { t } from '../lib/i18n';

  let { me }: { me: Person } = $props();
  const canEdit = $derived(me.role === 'lead');

  let on = $state(false);
  let rules = $state<FuryRules | null>(null);
  let saved = $state('');
  let levels = $state<FuryLevel[]>([]);
  let error = $state('');
  let saving = $state(false);
  let preview = $state<FuryPreview | null>(null);
  let previewing = $state(false);

  async function load() {
    try {
      const r = await api.furyRules();
      on = r.on;
      rules = r.rules;
      saved = JSON.stringify(r.rules);
      levels = r.levels;
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  load();

  const dirty = $derived(!!rules && JSON.stringify(rules) !== saved);
  // What the office traffic light shows at each level.
  const LIGHT = [t('green light'), t('yellow light'), t('red light'), t('blinking red light')];

  // The preview follows what is edited, with a pause so it is not requested on
  // every keystroke.
  let timer: ReturnType<typeof setTimeout> | undefined;
  $effect(() => {
    const snapshot = rules ? JSON.stringify(rules) : '';
    if (!canEdit || !snapshot) return;
    clearTimeout(timer);
    timer = setTimeout(async () => {
      previewing = true;
      try {
        preview = await api.furyPreview(JSON.parse(snapshot));
        error = '';
      } catch (e) {
        error = (e as Error).message;
      } finally {
        previewing = false;
      }
    }, 350);
    return () => clearTimeout(timer);
  });

  async function save(reset = false) {
    if (!rules) return;
    saving = true;
    try {
      const r = await api.saveFuryRules(rules, reset);
      rules = r.rules;
      saved = JSON.stringify(r.rules);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    } finally {
      saving = false;
    }
  }

  // ---- traffic lights: the webhook (global lead only) ----
  let hook = $state<FuryHook | null>(null);
  let hookUrl = $state('');
  let secret = $state('');
  let hookBusy = $state('');
  let hookMsg = $state('');
  let secretCopied = $state(false);
  async function loadHook() {
    if (!canEdit) return;
    try { hook = await api.furyHook(); hookUrl = hook.url; } catch (e) { hookMsg = (e as Error).message; }
  }
  loadHook();
  async function hookDo(what: string, p: () => Promise<FuryHook & { secret?: string; status?: string }>) {
    hookBusy = what; hookMsg = '';
    try {
      const r = await p();
      hook = r; hookUrl = r.url;
      if (r.secret) secret = r.secret;
      // "Last sent" says the result; here only the errors.
      if (r.status && (r as { failed?: number }).failed) hookMsg = r.status;
    } catch (e) { hookMsg = (e as Error).message; }
    finally { hookBusy = ''; }
  }
  async function copySecret() {
    try { await navigator.clipboard.writeText(secret); secretCopied = true; setTimeout(() => (secretCopied = false), 1800); }
    catch { hookMsg = t('The browser did not allow copying to the clipboard.'); }
  }

  const lv = (n: number) => levels[n] ?? { level: n, name: '', emoji: '', color: '', blink: false };
</script>

{#snippet level(get: () => number, set: (v: number) => void, label: string)}
  <FuryLevelPick value={get()} {levels} {label} {canEdit} onchange={set} />
{/snippet}

{#snippet num(get: () => number, set: (v: number) => void, label: string, unit: string)}
  <label class="num">
    <input class="input" type="number" min="1" value={get()} disabled={!canEdit} aria-label={label}
      oninput={(e) => { const v = Number((e.currentTarget as HTMLInputElement).value); if (v >= 1) set(Math.round(v)); }} />
    <span>{unit}</span>
  </label>
{/snippet}

{#snippet toggle(get: () => boolean, set: (v: boolean) => void, title: string)}
  <Switch checked={get()} disabled={!canEdit} onCheckedChange={(e: { checked: boolean }) => set(e.checked)}>
    <Switch.Control><Switch.Thumb /></Switch.Control>
    <Switch.Label><b>{title}</b></Switch.Label>
    <Switch.HiddenInput />
  </Switch>
{/snippet}

<section class="set-section">
  <p class="set-lead">
    {t('The AI gets angry when something important is breaking, and says so with a level. It is computed by itself with these rules, always says why, and turns off when the cause is fixed. It does not change the heat or the board\'s order. “High priority” is P1 or P2.')}
  </p>

  <!-- The AI's four moods, large: the head, its name and the LED the office
       traffic light shows. -->
  <ul class="gallery" aria-label={t('Fury levels')}>
    {#each levels as l (l.level)}
      <li class="lvface">
        <img class="big" class:fury-unleashed={l.level === 3} src={iconSrc(furyIcon(l.level), 'tint')} alt="" />
        <b class="display lvname">{l.name}</b>
        <span class="light" title={LIGHT[l.level]}><span class="led {l.color}" class:blink={l.blink}></span>{LIGHT[l.level]}</span>
      </li>
    {/each}
  </ul>

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}
  {#if !on}
    <p class="set-note">
      {t('Fury is')} <b>{t('switched off')}</b>{t(': nobody sees it.')} {canEdit ? t('It is turned on in Settings → Features.') : t('The global lead turns it on.')}
    </p>
  {/if}

  {#if !rules}
    <Loading label={t('Reading the rules')} />
  {:else}
    <div class="set-card rules">
      <div class="rule">
        {@render toggle(() => rules!.overdue.on, (v) => (rules!.overdue.on = v), t('Overdue'))}
        <p class="help">{t('High priority past its due date and not finished.')}</p>
        <div class="knobs">
          <span>{t('produces')}</span>{@render level(() => rules!.overdue.level, (v) => (rules!.overdue.level = v), t('Overdue level'))}
          <span>{t('and with more than')}</span>{@render num(() => rules!.overdue.late_days, (v) => (rules!.overdue.late_days = v), t('Days late'), t('days late'))}
          {@render level(() => rules!.overdue.late_level, (v) => (rules!.overdue.late_level = v), t('Long overdue level'))}
        </div>
      </div>

      <div class="rule">
        {@render toggle(() => rules!.inflated.on, (v) => (rules!.inflated.on = v), t('Bloated bubble'))}
        <p class="help">
          {t('An open bubble with a lot of work on it. It has to pass every threshold; words and threads count closed ones too, and active days are distinct days with evidence.')}
        </p>
        <div class="knobs">
          <span>{t('at least')}</span>
          {@render num(() => rules!.inflated.threads, (v) => (rules!.inflated.threads = v), t('Threads'), t('threads'))}
          {@render num(() => rules!.inflated.words, (v) => (rules!.inflated.words = v), t('Words'), t('words'))}
          {@render num(() => rules!.inflated.active_days, (v) => (rules!.inflated.active_days = v), t('Active days'), t('active days'))}
          {@render num(() => rules!.inflated.age_days, (v) => (rules!.inflated.age_days = v), t('Days open'), t('days open'))}
        </div>
        <div class="knobs">
          <span>{t('produces')}</span>{@render level(() => rules!.inflated.level, (v) => (rules!.inflated.level = v), t('Bloated level'))}
          <span>{t('and with double of everything')}</span>{@render level(() => rules!.inflated.double_level, (v) => (rules!.inflated.double_level = v), t('Very bloated level'))}
        </div>
      </div>

      <div class="rule">
        {@render toggle(() => rules!.forgotten.on, (v) => (rules!.forgotten.on = v), t('Important and forgotten'))}
        <p class="help">{t('High priority and the heat says nobody touches it.')}</p>
        <div class="knobs">
          <span><Icon of="dormant" tint /> {t('dormant')}</span>{@render level(() => rules!.forgotten.dormant_level, (v) => (rules!.forgotten.dormant_level = v), t('Forgotten dormant level'))}
          <span><Icon of="tombstone" tint /> {t('in the grave')}</span>{@render level(() => rules!.forgotten.rip_level, (v) => (rules!.forgotten.rip_level = v), t('Forgotten in the grave level'))}
        </div>
      </div>

      <div class="rule">
        {@render toggle(() => rules!.ownerless.on, (v) => (rules!.ownerless.on = v), t('Important and ownerless'))}
        <p class="help">{t('High priority with no assignees (a thread) or no owners (a bubble).')}</p>
        <div class="knobs">
          <span>{t('produces')}</span>{@render level(() => rules!.ownerless.level, (v) => (rules!.ownerless.level = v), t('Ownerless level'))}
        </div>
      </div>

      <div class="rule">
        {@render toggle(() => rules!.late_in_cycle.on, (v) => (rules!.late_in_cycle.on = v), t('Late in the cycle'))}
        <p class="help">{t('High priority, planned for the cycle, and nobody has started it as the cycle ends.')}</p>
        <div class="knobs">
          <span>{t('in the last')}</span>{@render num(() => rules!.late_in_cycle.last_days, (v) => (rules!.late_in_cycle.last_days = v), t('Last days of the cycle'), t('days of the cycle'))}
          <span>{t('produces')}</span>{@render level(() => rules!.late_in_cycle.level, (v) => (rules!.late_in_cycle.level = v), t('Late in the cycle level'))}
        </div>
      </div>

      <div class="rule">
        {@render toggle(() => rules!.cooldown_spill.on, (v) => (rules!.cooldown_spill.on = v), t('Spills into the cooldown'))}
        <p class="help">{t('The circuit breaker: the cycle ended and work from its plan is still in progress. Any priority.')}</p>
        <div class="knobs">
          <span>{t('produces')}</span>{@render level(() => rules!.cooldown_spill.level, (v) => (rules!.cooldown_spill.level = v), t('Cooldown spill level'))}
        </div>
      </div>

      {#if canEdit}
        <div class="set-row actions">
          <button class="btn btn-sm preset-tonal-surface" disabled={saving} onclick={() => save(true)}>{t('Default settings')}</button>
          <button class="btn btn-sm preset-filled-primary-500 ml-auto" disabled={saving || !dirty} onclick={() => save()}>
            {#if saving}<Loading compact label={t('Saving')} />{:else}{dirty ? t('Save') : t('Saved')}{/if}
          </button>
        </div>
      {/if}
    </div>

    {#if canEdit}
      <div class="set-card">
        <div class="set-row">
          <h3 class="m-0">{t('With these rules, right now')}</h3>
          {#if previewing}<Loading compact label={t('Computing')} />{/if}
        </div>
        {#if preview}
          <p class="help tallies">
            {#each [3, 2, 1] as n (n)}
              <span class="tally" title={lv(n).name} aria-label={`${preview.levels[n]} ${lv(n).name}`}>
                <Icon of={furyIcon(n)} tint size="2.6rem" /><b>{preview.levels[n]}</b>
              </span>
            {/each}
            <span>{t('{bubbles} bubbles and {threads} threads', { bubbles: preview.counts.bubble, threads: preview.counts.thread })}{on ? '' : t(', even though fury is off')}.</span>
          </p>
          <ul class="items">
            {#each preview.items.slice(0, 25) as it (it.kind + it.id)}
              <li>
                <span class="head" title={it.fury.name}><Icon of={furyIcon(it.fury.level)} tint size="2.6rem" label={it.fury.name} /></span>
                <span class="what">
                  <span><b>{it.name}</b> <span class="faint">· {it.kind === 'bubble' ? t('bubble') : t('thread #{seq}', { seq: String(it.seq) })} · {it.workspace}</span></span>
                  <span class="why">{it.fury.reasons.map((r) => (r.thread_name ? t('“{name}”:', { name: r.thread_name }) + ' ' : '') + r.text).join(' · ')}</span>
                </span>
              </li>
            {:else}
              <li class="faint">{t('Nothing would trigger:')} <Icon of="zen" tint /> Zen.</li>
            {/each}
          </ul>
        {/if}
      </div>

      <!-- The office traffic lights: Bubble notifies a URL, signed. -->
      <div class="set-card hook">
        <h3 class="m-0">{t('Traffic lights')}</h3>
        <p class="help">
          {t('Bubble tells this URL each person\'s light —the fury of their threads and bubbles— when it changes and in a heartbeat every 5 minutes. Each notice is signed')}
          (<code>X-Bubble-Signature</code>, {t('HMAC-SHA256 of the body). The receiver distributes to each desk, and the traffic light turns off if it stops hearing heartbeats. To test without hardware:')}
          <code>BUBBLE_FURY_SECRET=… just dev fury listen</code>.
        </p>
        <form class="set-row" onsubmit={(e) => { e.preventDefault(); hookDo('save', () => api.saveFuryHook({ url: hookUrl.trim() })); }}>
          <input class="input grow" type="url" placeholder="https://receptor.oficina.local/fury" bind:value={hookUrl}
            autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" aria-label={t('Receiver URL')} />
          <button class="btn btn-sm preset-filled-primary-500" disabled={!!hookBusy || hookUrl.trim() === (hook?.url ?? '')}>
            {#if hookBusy === 'save'}<Loading compact label={t('Saving')} />{:else}{t('Save')}{/if}
          </button>
        </form>
        {#if secret}
          <!-- The only time the secret leaves the server. -->
          <div class="secret-box" role="status">
            <span class="help">{t('Secret to verify the signatures. Copy it now: it is not shown again.')}</span>
            <code class="secret">{secret}</code>
            <div class="set-row">
              <button class="btn btn-sm preset-filled-primary-500" onclick={copySecret}>{secretCopied ? t('✓ copied') : t('Copy secret')}</button>
              <button class="btn btn-sm preset-tonal-surface ml-auto" onclick={() => (secret = '')}>{t('I saved it')}</button>
            </div>
          </div>
        {/if}
        {#if hook?.url}
          <div class="set-row">
            <button class="btn btn-sm preset-tonal-surface" disabled={!!hookBusy} onclick={() => hookDo('test', () => api.testFuryHook())}>
              {#if hookBusy === 'test'}<Loading compact label={t('Sending')} />{:else}{t('Send heartbeat now')}{/if}
            </button>
            <button class="btn btn-sm preset-tonal-surface" disabled={!!hookBusy} onclick={() => hookDo('rotate', () => api.saveFuryHook({ rotate: true }))}>
              {t('Generate another secret')}
            </button>
            {#if hook.last_at}
              <span class="faint text-sm ml-auto">{t('Last sent {ago}: {status}', { ago: ago(hook.last_at), status: hook.last_status })}</span>
            {/if}
          </div>
        {/if}
        {#if hookMsg}<p class="help">{hookMsg}</p>{/if}
      </div>
    {/if}
  {/if}
</section>

<style>
  .rules { display: grid; gap: 0; }
  .rule { display: grid; gap: 0.45rem; }
  .rule + .rule { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .knobs { display: flex; flex-wrap: wrap; align-items: center; gap: 0.45rem 0.6rem; font-size: 0.92rem; color: var(--muted); }
  .gallery { display: grid; grid-template-columns: repeat(auto-fill, minmax(9.5rem, 1fr)); gap: 0.5rem 1rem; margin: 0.25rem 0 0.5rem; padding: 0; list-style: none; }
  .lvface { display: grid; justify-items: center; gap: 0.15rem; text-align: center; }
  .lvface .big { width: 128px; height: 128px; }
  .lvname { font-size: 1.6rem; line-height: 1.1; }
  .light { display: inline-flex; align-items: center; gap: 0.4rem; color: var(--muted); font-size: 0.84rem; white-space: nowrap; }
  /* The traffic light's LED: a light, with its halo. */
  .led { width: 0.75rem; height: 0.75rem; border-radius: 999px; box-shadow: 0 0 0 2px color-mix(in oklab, currentColor 18%, transparent), 0 0 10px 1px currentColor; }
  .led.green { color: #22c55e; background: #22c55e; }
  .led.yellow { color: #facc15; background: #facc15; }
  .led.red { color: #ef4444; background: #ef4444; }
  .led.blink { animation: fury-blink 1s steps(2, start) infinite; }
  @keyframes fury-blink { to { visibility: hidden; } }
  @media (prefers-reduced-motion: reduce) { .led.blink { animation: none; } }
  .tallies { display: flex; flex-wrap: wrap; align-items: center; gap: 0.25rem 0.9rem; }
  .tally { display: inline-flex; align-items: center; gap: 0.15rem; color: var(--text); font-size: 1.05rem; }
  .head { flex: none; display: inline-flex; }
  .num { display: inline-flex; align-items: center; gap: 0.35rem; }
  .num input { width: 6rem; }
  .actions { margin-top: 1rem; padding-top: 1rem; border-top: 1px solid var(--line); }
  .items { margin: 0.6rem 0 0; padding: 0; list-style: none; }
  .items li { display: flex; align-items: flex-start; gap: 0.6rem; padding: 0.45rem 0; border-top: 1px solid var(--line); font-size: 0.92rem; }
  .what { display: grid; min-width: 0; }
  .why { color: var(--muted); font-size: 0.84rem; }
  .hook { display: grid; gap: 0.6rem; }
  .hook .grow { flex: 1; min-width: 14rem; }
  .secret-box { display: grid; gap: 0.4rem; padding: 0.75rem; border-radius: 10px; background: color-mix(in oklab, var(--accent) 10%, transparent); }
  .secret { display: block; padding: 0.45rem 0.65rem; border-radius: 8px; background: var(--hover); font-size: 0.88rem; overflow-x: auto; white-space: nowrap; user-select: all; }
  .set-note { margin: 0; padding: 0.5rem 0.75rem; border-radius: 8px; background: var(--hover); font-size: 0.92rem; }
</style>
