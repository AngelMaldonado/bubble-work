<script lang="ts">
  import { i18n, t } from '../lib/i18n';
  import Loading from './Loading.svelte';
  // My user: the name what I write is signed with, my face and my password. The
  // email is shown and not changed: doing it right means verifying the new one
  // by email, and this instance sends no email.
  import { api, avatarUrl, type Person } from '../lib/api';
  import { limited } from '../lib/limits.svelte';
  import FilterPick from './FilterPick.svelte';
  import { weekStart } from '../lib/weekStart.svelte';
  import { WEEKDAYS } from '../lib/week';
  import { onboarding } from '../lib/onboarding.svelte';

  let { me, onme }: { me: Person; onme?: (p: Person) => void } = $props();

  // ---- calendar ----
  // The day the week starts on: used by the roadmap (its weeks, its goals, the
  // week number), the planner's calendar and the date pickers.
  weekStart.load().catch(() => {});
  const dayItems = WEEKDAYS.map((d, i) => ({ value: String(i), label: d[0].toUpperCase() + d.slice(1) }));
  // Monday first, as a week is read here; Sunday last.
  const weekItems = [...dayItems.slice(1), dayItems[0]];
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
      <select class="lang" value={i18n.person}
        onchange={async (e) => {
          const language = e.currentTarget.value as '' | 'en' | 'es';
          i18n.set(undefined, language);
          await api.setPrefs({ language });
        }}>
        <option value="">{t('Same as the instance')}</option>
        <option value="en">{t('English')}</option>
        <option value="es">{t('Spanish')}</option>
      </select>
    </div>
  </div>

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
    <h3>{t('Welcome')}</h3>
    <div class="fields">
      <p class="help">{t('The screens shown to whoever comes in for the first time: what an idea, a thread and heat are.')}</p>
      <div class="set-row">
        <button class="btn btn-sm preset-tonal-surface" onclick={() => onboarding.replay()}>{t('See the welcome again')}</button>
      </div>
    </div>
  </div>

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
  select.lang { padding: 0.2rem 0.4rem; border: 1px solid var(--line); border-radius: 8px; background: var(--surface); }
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
  .link { color: var(--muted); font-size: 0.8rem; }
  .link:hover { color: var(--text); text-decoration: underline; }
  .fields { display: flex; flex: 1; flex-direction: column; gap: 0.85rem; min-width: 16rem; }
  .field { display: flex; flex-direction: column; gap: 0.3rem; }
  .name { font-size: 0.85rem; font-weight: 600; }
  .help { margin: 0; color: var(--faint); font-size: 0.8rem; line-height: 1.45; }
  .grow { flex: 1; min-width: 10rem; }
  input[readonly] { opacity: 0.75; }
</style>
