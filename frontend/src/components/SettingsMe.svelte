<script lang="ts">
  import { i18n, t } from '../lib/i18n';
  import Loading from './Loading.svelte';
  // My user: the name what I write is signed with, my face and my password. The
  // email is shown and not changed: doing it right means verifying the new one
  // by email, and this instance sends no email.
  import { api, avatarUrl, type Checkout, type Person } from '../lib/api';
  import { limited } from '../lib/limits.svelte';
  import FilterPick from './FilterPick.svelte';
  import { weekStart } from '../lib/weekStart.svelte';
  import { WEEKDAYS } from '../lib/week';
  import { onboarding } from '../lib/onboarding.svelte';
  import { releaseWelcome } from '../lib/releaseWelcome.svelte';
  import { Switch } from '@skeletonlabs/skeleton-svelte';
  import Icon from './Icon.svelte';
  import SettingsSoul from './SettingsSoul.svelte';
  import { sidebar } from '../lib/sidebar.svelte';
  import { teams, ALL_TEAMS } from '../lib/teams.svelte';
  import { backdrops, backdropVars, PALETTE, type Backdrop } from '../lib/backdrop.svelte';
  import { zones } from '../lib/checkout';

  let { me, onme }: { me: Person; onme?: (p: Person) => void } = $props();

  // ---- checkout ----
  // When my Report is collected by itself: my team's time or my own, in my
  // time zone; "not today" skips today. Machines collect only where I opted
  // in (bw collect schedule auto, BubbleBar).
  let co = $state<Checkout | null>(null);
  let coErr = $state('');
  api.checkout().then((c) => (co = c), () => {});
  async function setCo(patch: { time?: string; tz?: string; not_today?: boolean }) {
    coErr = '';
    try {
      co = await api.setCheckout(patch);
    } catch (e) {
      coErr = (e as Error).message;
    }
  }
  const nextCollect = $derived.by(() => {
    if (!co?.next_at) return '';
    try {
      return new Intl.DateTimeFormat(i18n.lang, { weekday: 'long', day: 'numeric', month: 'long', hour: '2-digit', minute: '2-digit', timeZone: co.tz }).format(new Date(co.next_at));
    } catch {
      return co.next_at;
    }
  });

  // ---- calendar ----
  // The day the week starts on: used by the roadmap (its weeks, its goals, the
  // week number), the planner's calendar and the date pickers.
  weekStart.load().catch(() => {});
  const dayItems = WEEKDAYS.map((d, i) => ({ value: String(i), label: d[0].toUpperCase() + d.slice(1) }));
  // Monday first, as a week is read here; Sunday last.
  const weekItems = [...dayItems.slice(1), dayItems[0]];
  let sideErr = $state('');

  // ---- appearance ----
  // The backdrop per team: whichever is picked here is edited, and the page
  // shows it live while it is the one in view.
  const themeTeams = $derived([
    ...(teams.canAll ? [{ id: ALL_TEAMS, name: t('All teams') }] : []),
    ...teams.list.map((tm) => ({ id: tm.id, name: tm.name })),
  ]);
  // Picked here, or else the one in view. Resolved late on purpose: opened by
  // its address, this screen draws before the teams are read.
  let picked = $state('');
  const themeTeam = $derived(picked || (teams.viewing ? ALL_TEAMS : teams.current));
  const bd = $derived(backdrops.of(themeTeam));
  const toStyle = (v: Record<string, string>) => Object.entries(v).map(([k, x]) => `${k}: ${x}`).join('; ');
  let themeErr = $state('');
  function setBd(patch: Partial<Backdrop>, save = true) {
    themeErr = '';
    const next = { ...bd, ...patch };
    if (save) backdrops.set(themeTeam, next).catch((e) => (themeErr = (e as Error).message));
    else backdrops.preview(themeTeam, next);
  }
  // The person's own language, read from their preferences: `i18n.person` is
  // plain state, set when the app's boot reads them, which can land after
  // this screen draws and would leave the choice showing as the instance's.
  let myLang = $state<'' | 'en' | 'es'>(i18n.person);
  api.prefs().then((p) => (myLang = p.language === 'en' || p.language === 'es' ? p.language : ''));
  let weekMsg = $state('');
  let weekErr = $state('');
  async function saveWeek(v: string) {
    weekMsg = weekErr = '';
    try {
      await weekStart.set(Number(v));
      weekMsg = t('Saved.');
    } catch (e) {
      weekErr = (e as Error).message;
    }
  }

  // ---- name ----
  let name = $state('');
  let nameSeeded = '';
  $effect(() => {
    // Seeded when the person changes, not on every render: typing here must not
    // be undone because something above repainted.
    if (me.id !== nameSeeded) {
      nameSeeded = me.id;
      name = me.display_name ?? '';
    }
  });
  let savingName = $state(false);
  let nameMsg = $state('');
  let nameErr = $state('');
  async function saveName() {
    savingName = true;
    nameMsg = nameErr = '';
    try {
      onme?.(await api.updateMe({ display_name: name.trim() }));
      nameMsg = t('Saved.');
    } catch (e) {
      nameErr = (e as Error).message;
    } finally {
      savingName = false;
    }
  }

  // ---- avatar ----
  let fileInput = $state<HTMLInputElement | null>(null);
  let avatarErr = $state('');
  let uploading = $state(false);
  async function upload(file: File | undefined) {
    if (!file) return;
    avatarErr = '';
    if (file.size > 2 * 1024 * 1024) {
      avatarErr = t('The image is over 2 MB.');
      return;
    }
    uploading = true;
    try {
      const form = new FormData();
      form.append('avatar', file);
      onme?.(await api.updateMe(form));
    } catch (e) {
      avatarErr = (e as Error).message;
    } finally {
      uploading = false;
      if (fileInput) fileInput.value = '';
    }
  }
  async function removeAvatar() {
    avatarErr = '';
    uploading = true;
    try {
      onme?.(await api.updateMe({ avatar: null }));
    } catch (e) {
      avatarErr = (e as Error).message;
    } finally {
      uploading = false;
    }
  }

  // ---- password ----
  let oldPass = $state('');
  let newPass = $state('');
  let again = $state('');
  let savingPass = $state(false);
  let passMsg = $state('');
  let passErr = $state('');

  // Their own WhatsApp number: what they send to a team's WhatsApp is signed by
  // them (bubble.LinkWhatsApp). Hidden from everyone else; empty unlinks it.
  let wa = $state('');
  let waSaved = $state('');
  let waBusy = $state(false);
  let waMsg = $state('');
  let waErr = $state('');
  const asTyped = (n: string) => (n ? '+' + n : '');
  api.myWhatsApp().then((r) => (wa = waSaved = asTyped(r.number))).catch(() => {});
  async function saveWhatsApp(e: SubmitEvent) {
    e.preventDefault();
    waBusy = true;
    waMsg = waErr = '';
    try {
      const r = await api.setMyWhatsApp(wa.trim());
      wa = waSaved = asTyped(r.number);
      waMsg = !r.number
        ? t('Unlinked.')
        : r.claimed
          ? t('Linked. {n} earlier captures are now yours.', { n: r.claimed })
          : t('Linked.');
    } catch (err) {
      waErr = (err as Error).message;
    } finally {
      waBusy = false;
    }
  }
  const passProblem = $derived(
    !newPass
      ? ''
      : newPass.length < 8
        ? t('at least 8 characters')
        : again && again !== newPass
          ? t('they do not match')
          : '',
  );
  async function savePass(e: SubmitEvent) {
    e.preventDefault();
    if (passProblem || !oldPass || newPass !== again) return;
    savingPass = true;
    passMsg = passErr = '';
    try {
      onme?.(await api.changePassword(oldPass, newPass));
      oldPass = newPass = again = '';
      passMsg = t('Password changed. Your other sessions were closed.');
    } catch (e) {
      passErr = (e as Error).message;
    } finally {
      savingPass = false;
    }
  }

  const initial = $derived((me.display_name || me.email || '?')[0]?.toUpperCase());
</script>

<section class="set-section">
  <div class="set-card">
    <h3>{t('Profile')}</h3>
    <div class="profile">
      <div class="avatar-col">
        <button
          class="avatar"
          onclick={() => fileInput?.click()}
          disabled={uploading}
          title={t('Change the photo')}
          aria-label={t('Change the photo')}>
          {#if me.avatar}
            <img src={avatarUrl(me, '160x160')} alt="" />
          {:else}
            <span>{initial}</span>
          {/if}
        </button>
        <input
          bind:this={fileInput}
          type="file"
          accept="image/png,image/jpeg,image/webp,image/gif"
          hidden
          onchange={(e) => upload(e.currentTarget.files?.[0])} />
        <div class="set-row">
          <button class="link" onclick={() => fileInput?.click()} disabled={uploading}>
            {#if uploading}<Loading compact label={t('Uploading avatar')} />{:else}{me.avatar ? t('change') : t('add a photo')}{/if}
          </button>
          {#if me.avatar}<button class="link" onclick={removeAvatar} disabled={uploading}>{t('remove photo')}</button>{/if}
        </div>
      </div>

      <div class="fields">
        <label class="field">
          <span class="name">{t('Email')}</span>
          <input class="input" value={me.email} readonly />
          <span class="help">{t('It is not changed from here: changing it means verifying the new one by email.')}</span>
        </label>
        <label class="field">
          <span class="name">{t('Display name')}</span>
          <span class="set-row">
            <input
              class="input grow"
              autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other"
              placeholder={me.email}
              bind:value={name}
              {@attach limited('users.display_name')}
              onkeydown={(e) => e.key === 'Enter' && saveName()} />
            <button
              class="btn btn-sm preset-filled-primary-500"
              onclick={saveName}
              disabled={savingName || name.trim() === (me.display_name ?? '')}>
              {#if savingName}<Loading compact label={t('Saving name')} />{:else}{t('Save')}{/if}
            </button>
          </span>
          <span class="help">{t('What you write is signed with it, and you are put in charge with it. Empty, your email is used.')}</span>
        </label>
        <p class="faint text-xs">
          {t('Role:')} <b>{me.role === 'lead' ? t('global lead') : 'member'}</b>
        </p>
        {#if nameMsg}<span class="set-ok">{nameMsg}</span>{/if}
        {#if nameErr}<p class="set-err" role="alert">{nameErr}</p>{/if}
        {#if avatarErr}<p class="set-err" role="alert">{avatarErr}</p>{/if}
      </div>
    </div>
  </div>

  <div class="set-card">
    <h3>{t('Language')}</h3>
    <div class="set-row">
      {#key myLang}
        <span class="lang-pick"><FilterPick items={[{ value: '-', label: t('Same as the instance') }, { value: 'en', label: t('English') }, { value: 'es', label: t('Spanish') }]}
          value={myLang || '-'} label={t('Language')} allowEmpty={false}
          onchange={async (v) => {
            const language = (v === 'en' || v === 'es' ? v : '') as '' | 'en' | 'es';
            if (language === myLang) return;
            myLang = language;
            // Saved FIRST: switching the language reloads the page, and a
            // reload before the write left the preference empty, so it came back.
            await api.setPrefs({ language });
            i18n.set(undefined, language);
          }} /></span>
      {/key}
    </div>
  </div>

  <!-- Which places show in the left column. Only those that exist for this
       person (by role, and the inventory by a lead's invitation) are listed. -->
  <div class="set-card">
    <h3>{t('Sidebar')}</h3>
    <div class="fields">
      <p class="help">{t('Everything, Inbox and Focus view are always there. Turn on the other places you want in the column; a hidden one still opens from its link and from search.')}</p>
      {#each sidebar.available as p (p.id)}
        <Switch checked={sidebar.shows(p.id)}
          onCheckedChange={(e: { checked: boolean }) => {
            sideErr = '';
            sidebar.set(p.id, e.checked).catch((err) => (sideErr = (err as Error).message));
          }}>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <Switch.Label><Icon of={p.face} tint /> {p.name}</Switch.Label>
          <Switch.HiddenInput />
        </Switch>
      {/each}
      {#if sideErr}<p class="set-err" role="alert">{sideErr}</p>{/if}
    </div>
  </div>

  <!-- The backdrop: a colour with grain, per team. Mixed into the theme's own
       background, so one pick works by day and by night (the two previews). -->
  <div class="set-card">
    <h3>{t('Appearance')}</h3>
    <div class="fields">
      <p class="help">{t('The background of the app, with its own colour and grain for each team. It follows the team you are in; only you see it.')}</p>
      {#if themeTeams.length > 1}
        <div class="bd-teams" role="tablist" aria-label={t('Team')}>
          {#each themeTeams as tm (tm.id)}
            <button type="button" role="tab" class="bd-team" class:on={themeTeam === tm.id} aria-selected={themeTeam === tm.id}
              onclick={() => (picked = tm.id)}>
              <span class="bd-dot" style={`background: ${backdrops.of(tm.id).color}`}></span>{tm.name}
            </button>
          {/each}
        </div>
      {/if}
      <div class="bd-previews" aria-hidden="true">
        {#each ['light', 'dark'] as m (m)}
          <div class="bd-prev {m}" style={toStyle(backdropVars(bd))}>
            <b>{m === 'light' ? t('Light') : t('Dark')}</b>
            <span class="t-muted">{t('Secondary text')}</span>
            <span class="t-faint">{t('A hint, the faintest')}</span>
          </div>
        {/each}
      </div>
      <div class="bd-swatches" role="radiogroup" aria-label={t('Colour')}>
        {#each PALETTE as c (c)}
          <button type="button" role="radio" class="bd-swatch" class:on={bd.color.toLowerCase() === c} aria-checked={bd.color.toLowerCase() === c}
            aria-label={c} style={`--c: ${c}`} onclick={() => setBd({ color: c })}></button>
        {/each}
        <label class="bd-custom" title={t('Any colour')}>
          <input type="color" value={bd.color} aria-label={t('Any colour')}
            oninput={(e) => setBd({ color: e.currentTarget.value }, false)}
            onchange={(e) => setBd({ color: e.currentTarget.value })} />
        </label>
      </div>
      <label class="bd-range">
        <span class="name">{t('Intensity')}</span>
        <input type="range" min="0" max="100" value={bd.intensity}
          oninput={(e) => setBd({ intensity: Number(e.currentTarget.value) }, false)}
          onchange={(e) => setBd({ intensity: Number(e.currentTarget.value) })} />
      </label>
      <label class="bd-range">
        <span class="name">{t('Grain')}</span>
        <input type="range" min="0" max="100" value={bd.grain}
          oninput={(e) => setBd({ grain: Number(e.currentTarget.value) }, false)}
          onchange={(e) => setBd({ grain: Number(e.currentTarget.value) })} />
      </label>
      <div class="set-row">
        <button class="btn btn-sm preset-tonal-surface" onclick={() => backdrops.reset(themeTeam).catch((e) => (themeErr = (e as Error).message))}>{t('Reset to default')}</button>
      </div>
      {#if themeErr}<p class="set-err" role="alert">{themeErr}</p>{/if}
    </div>
  </div>

  <SettingsSoul />

  <div class="set-card">
    <h3>{t('Calendar')}</h3>
    <div class="fields">
      <div class="field">
        <span class="name" id="week-start-label">{t('The week starts on')}</span>
        <div class="set-row">
          <FilterPick items={weekItems} value={String(weekStart.day)} label={t('The week starts on')} allowEmpty={false} onchange={saveWeek} />
          {#if weekMsg}<span class="set-ok">{weekMsg}</span>{/if}
        </div>
      </div>
      <p class="help">
        {t('Used by the roadmap (where each week starts and ends, and its number), the planner\'s calendar and the date pickers. With Monday, weeks are numbered as in ISO 8601; with another day, week 1 is the one holding January 1.')}
      </p>
      {#if weekErr}<p class="set-err" role="alert">{weekErr}</p>{/if}
    </div>
  </div>

  <div class="set-card">
    <h3>{t('Checkout')}</h3>
    {#if !co}
      <Loading compact label={t('Reading your checkout')} />
    {:else}
      <div class="fields">
        <div class="field">
          <span class="name">{t('Your Report is collected at')}</span>
          <div class="set-row">
            <input class="input co-time" type="time" value={co.own_time ?? co.team_time ?? ''} aria-label={t('Your checkout time')}
              onchange={(e) => e.currentTarget.value && e.currentTarget.value !== (co?.own_time ?? '') && setCo({ time: e.currentTarget.value })} />
            {#if co.own_time}
              <button class="btn btn-sm preset-tonal-surface" onclick={() => setCo({ time: '' })}>
                {co.team_time ? t("Follow my team's ({time})", { time: co.team_time }) : t("Follow my team's")}
              </button>
            {:else if co.team_time}
              <span class="faint text-sm">{t("your team's")}</span>
            {/if}
          </div>
        </div>
        <label class="field">
          <span class="name">{t('Time zone')}</span>
          <select class="select" value={co.tz} onchange={(e) => setCo({ tz: e.currentTarget.value })}>
            {#each zones(co.tz) as z (z)}<option value={z}>{z.replaceAll('_', ' ')}</option>{/each}
          </select>
        </label>
        <div class="set-row">
          <Switch checked={co.not_today} onCheckedChange={(e: { checked: boolean }) => setCo({ not_today: e.checked })}>
            <Switch.Control><Switch.Thumb /></Switch.Control>
            <Switch.Label>{t('Not today')}</Switch.Label>
            <Switch.HiddenInput />
          </Switch>
        </div>
        <p class="help">
          {#if !co.time}{t('No checkout is set: your Report is collected only when you run it.')}
          {:else if co.holiday}{t('Today is a holiday: nothing is collected.')} {#if nextCollect}{t('Next: {when}.', { when: nextCollect })}{/if}
          {:else if nextCollect}{t('Next: {when}.', { when: nextCollect })}{/if}
          {t('Your machines collect by themselves only where you turned it on: BubbleBar, or bw collect schedule auto. A machine asleep at the checkout collects the next morning.')}
        </p>
        {#if coErr}<p class="set-err" role="alert">{coErr}</p>{/if}
      </div>
    {/if}
  </div>

  <div class="set-card">
    <h3>{t('Welcome')}</h3>
    <div class="fields">
      <p class="help">{t('The screens shown to whoever comes in for the first time: what an idea, a thread and heat are.')}</p>
      <div class="set-row">
        <button class="btn btn-sm preset-tonal-surface" onclick={() => onboarding.replay()}>{t('See the welcome again')}</button>
        <button class="btn btn-sm preset-tonal-surface" onclick={() => releaseWelcome.replay()}>{t("See what's new in 2.0")}</button>
      </div>
    </div>
  </div>

  <form class="set-card" onsubmit={saveWhatsApp}>
    <h3>WhatsApp</h3>
    <div class="fields">
      <label class="field">
        <span class="name">{t('Your number')}</span>
        <input class="input" type="tel" autocomplete="tel" placeholder="+52 55 1234 5678" bind:value={wa} />
      </label>
      <p class="help">{t("With its country code. What you send to a team's WhatsApp is then signed by you, with your name on it, and what you sent before becomes yours too. Only you see the number.")}</p>
      <div class="set-row">
        <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={waBusy || wa.trim() === waSaved}>
          {#if waBusy}<Loading compact label={t('Saving')} />{:else}{t('Save')}{/if}
        </button>
        {#if waMsg}<span class="set-ok" role="status">{waMsg}</span>{/if}
      </div>
      {#if waErr}<p class="set-err" role="alert">{waErr}</p>{/if}
    </div>
  </form>

  <form class="set-card" onsubmit={savePass}>
    <h3>{t('Password')}</h3>
    <div class="fields">
      <label class="field">
        <span class="name">{t('Current')}</span>
        <input class="input" type="password" autocomplete="current-password" bind:value={oldPass} />
      </label>
      <label class="field">
        <span class="name">{t('New password')}</span>
        <input class="input" type="password" autocomplete="new-password" bind:value={newPass} />
      </label>
      <label class="field">
        <span class="name">{t('Again')}</span>
        <input class="input" type="password" autocomplete="new-password" bind:value={again} />
      </label>
      <p class="help">
        {t('Changing it closes all your open sessions, and also that of an agent using your session instead of a token of its own. The tokens in')} <b>{t('Tokens')}</b> {t('remain valid.')}
      </p>
      <div class="set-row">
        <button
          class="btn btn-sm preset-filled-primary-500"
          type="submit"
          disabled={savingPass || !oldPass || !newPass || newPass !== again || !!passProblem}>
          {#if savingPass}<Loading compact label={t('Changing password')} />{:else}{t('Change password')}{/if}
        </button>
        {#if passProblem}<span class="set-err">{passProblem}</span>{/if}
        {#if passMsg}<span class="set-ok">{passMsg}</span>{/if}
      </div>
      {#if passErr}<p class="set-err" role="alert">{passErr}</p>{/if}
    </div>
  </form>
</section>

<style>
  .lang-pick { display: block; width: min(20rem, 100%); }
  /* ---- appearance ---- */
  .bd-teams { display: flex; flex-wrap: wrap; gap: 0.4rem; }
  .bd-team {
    display: inline-flex; align-items: center; gap: 0.45rem;
    padding: 0.3rem 0.7rem; border: 1px solid var(--line); border-radius: 999px;
    background: transparent; font-size: 0.9rem; font-weight: 600; color: var(--muted);
  }
  .bd-team:hover { color: var(--text); background: var(--hover); }
  .bd-team.on { color: var(--text); background: var(--hover); border-color: color-mix(in oklab, var(--accent) 50%, var(--line)); }
  .bd-dot { width: 0.7rem; height: 0.7rem; border-radius: 50%; box-shadow: inset 0 0 0 1px color-mix(in oklab, black 15%, transparent); }

  /* The previews draw the backdrop exactly as app.css does, over each mode's
     own background. */
  .bd-previews { display: grid; grid-template-columns: 1fr 1fr; gap: 0.6rem; }
  .bd-prev {
    position: relative; isolation: isolate; overflow: hidden;
    height: 5.5rem; border-radius: 12px; border: 1px solid var(--line);
    background:
      radial-gradient(18rem 10rem at 8% -20%, color-mix(in oklab, var(--tint) calc(var(--pmix) * 1.4), transparent), transparent 62%),
      radial-gradient(16rem 9rem at 100% 120%, color-mix(in oklab, var(--tint) calc(var(--pmix) * 1.1), transparent), transparent 60%),
      color-mix(in oklab, var(--tint) var(--pmix), var(--pbg));
  }
  .bd-prev::before {
    content: ''; position: absolute; inset: 0; z-index: -1;
    background-image: var(--noise-light); background-size: 240px 240px;
    opacity: var(--pgrain); mix-blend-mode: multiply;
  }
  /* Each tile shows its own mode's mix, grain and text tones, whatever mode
     the app is in. */
  .bd-prev.light { --pbg: var(--color-surface-100); --pmix: var(--tint-mix-l); --pgrain: var(--grain-l); --pt: var(--ink-l); --pm: var(--ink-muted-l); --pf: var(--ink-faint-l); }
  .bd-prev.light::after {
    content: ''; position: absolute; inset: 0; z-index: -1;
    background-image: var(--noise-specks); background-size: 240px 240px; background-position: 120px 60px;
    opacity: var(--pgrain); mix-blend-mode: screen;
  }
  .bd-prev.dark::before { background-image: var(--noise); mix-blend-mode: soft-light; }
  .bd-prev.dark { --pbg: var(--color-surface-950); --pmix: var(--tint-mix-d); --pgrain: var(--grain-d); --pt: var(--ink-d); --pm: var(--ink-muted-d); --pf: var(--ink-faint-d); }
  .bd-prev { display: flex; flex-direction: column; justify-content: flex-end; gap: 0.1rem; padding: 0.6rem 0.75rem; color: var(--pt); }
  .bd-prev b { font-size: 0.9rem; }
  .bd-prev .t-muted { font-size: 0.8rem; color: var(--pm); }
  .bd-prev .t-faint { font-size: 0.78rem; color: var(--pf); }

  .bd-swatches { display: flex; flex-wrap: wrap; align-items: center; gap: 0.45rem; }
  .bd-swatch {
    width: 1.7rem; height: 1.7rem; border-radius: 50%;
    border: 2px solid transparent; background: var(--c);
    box-shadow: inset 0 0 0 1px color-mix(in oklab, black 18%, transparent);
    transition: transform 0.12s ease;
  }
  .bd-swatch:hover { transform: scale(1.08); }
  .bd-swatch.on { border-color: var(--surface-solid, white); box-shadow: 0 0 0 2px var(--c); }
  /* Any colour: the browser's picker inside a round, rainbow-ringed well. */
  .bd-custom {
    position: relative; display: grid; place-items: center;
    width: 1.7rem; height: 1.7rem; border-radius: 50%;
    background: conic-gradient(#ef4444, #eab308, #10b981, #06b6d4, #6d6af0, #ec4899, #ef4444);
    cursor: var(--cur-pointer) !important;
  }
  .bd-custom input { position: absolute; inset: 0; width: 100%; height: 100%; opacity: 0; border: 0; padding: 0; }

  .bd-range { display: grid; grid-template-columns: 6rem 1fr; align-items: center; gap: 0.8rem; }
  .bd-range input { width: 100%; accent-color: var(--accent); }
  .profile { display: flex; flex-wrap: wrap; gap: 1.5rem; }
  .avatar-col { display: flex; flex-direction: column; align-items: center; gap: 0.4rem; }
  .avatar {
    display: grid;
    place-content: center;
    width: 96px;
    height: 96px;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: 999px;
    background: var(--hover);
    color: var(--muted);
    font-size: 2.2rem;
    font-weight: 700;
    cursor: pointer;
  }
  .avatar img { width: 100%; height: 100%; object-fit: cover; }
  .avatar:hover { outline: 2px solid var(--line); }
  .link { color: var(--muted); font-size: 0.88rem; }
  .link:hover { color: var(--text); text-decoration: underline; }
  .fields { display: flex; flex: 1; flex-direction: column; gap: 0.85rem; min-width: 16rem; }
  .field { display: flex; flex-direction: column; gap: 0.3rem; }
  .name { font-size: 1rem; font-weight: 600; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .grow { flex: 1; min-width: 10rem; }
  input[readonly] { opacity: 0.75; }
  .co-time { width: 7.5rem; }
</style>
