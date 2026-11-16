<script lang="ts">
  import TeamPick from './TeamPick.svelte';
  import FilterPick from './FilterPick.svelte';
  // Channels: where what is not written in the app enters the inbox.
  //
  // Each channel is a server plugin; this screen shows the ones the binary
  // ships. Each TEAM connects its own —its own account, its own group— and what
  // comes in goes to that team's inbox: ideas stay in their context. WhatsApp
  // listens to ONE group: an account is linked (better a dedicated number), the
  // group is picked, and every message that arrives there enters the inbox and
  // gets 📥.
  import { Switch } from '@skeletonlabs/skeleton-svelte';
  import { api, type ChannelStatus } from '../lib/api';
  import Confirm, { type Doom } from './Confirm.svelte';
  import { untrack } from 'svelte';
  import { teams } from '../lib/teams.svelte';
  import { t } from '../lib/i18n';

  /** The teams you lead: those are the ones whose channel you connect. */
  const led = $derived(teams.list.filter((tm) => tm.role === 'lead'));
  let team = $state(untrack(() => (teams.leads(teams.current) ? teams.current : (teams.list.find((tm) => tm.role === 'lead')?.id ?? ''))));

  let rows = $state<ChannelStatus[]>([]);
  let error = $state('');
  let busy = $state(false);
  let doom = $state<Doom>(null);

  async function load() {
    try {
      rows = await api.channels(team);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  $effect(() => {
    void team;
    untrack(() => { rows = []; groups = []; phoneCode = ''; load(); });
  });

  const wa = $derived(rows.find((r) => r.kind === 'whatsapp'));
  const extra = (k: string) => String(wa?.extra?.[k] ?? '');
  // A primitive, on purpose: the effect below reloads `rows` every two
  // seconds, and depending on the object would fire it again on every reload.
  const waState = $derived(wa?.state ?? 'disabled');

  // While linking or connecting, the state changes by itself (the QR rotates
  // every ~20 s): ask every two seconds, and only then.
  let qrUrl = $state('');
  $effect(() => {
    const live = waState === 'pairing' || waState === 'connecting';
    if (!live) {
      qrUrl = '';
      return;
    }
    const tick = async () => {
      await load();
      if (rows.find((r) => r.kind === 'whatsapp')?.state === 'pairing' && !phoneCode) {
        const next = await api.channelQR('whatsapp', team);
        if (qrUrl) URL.revokeObjectURL(qrUrl);
        qrUrl = next;
      }
    };
    tick();
    const timer = setInterval(tick, 2000);
    return () => clearInterval(timer);
  });

  async function run<T>(p: Promise<T>): Promise<T | undefined> {
    busy = true;
    error = '';
    try {
      return await p;
    } catch (e) {
      error = (e as Error).message;
    } finally {
      busy = false;
      await load();
    }
  }

  // ---- linking ----
  // The capture reaction: the account's owner reacting with it, in any chat,
  // takes that message to the Dump.
  let emoji = $state('');
  // Only when the saved one changes: the status is polled, and resetting on
  // every poll would undo what is being typed.
  const savedEmoji = $derived(extra('react_emoji') || '💡');
  $effect(() => { emoji = savedEmoji; });
  const reactOn = $derived(wa?.extra?.react_capture !== false);
  async function saveReact(on: boolean) {
    await run(api.channelAction('whatsapp', 'react', { emoji: emoji.trim(), on }, team));
    await load();
  }

  let phone = $state('');
  let phoneCode = $state('');
  async function pairPhone() {
    const out = await run(api.channelAction<{ code: string }>('whatsapp', 'pair-phone', { phone }, team));
    if (out?.code) phoneCode = out.code;
  }

  // ---- group ----
  let groups = $state<{ id: string; name: string }[]>([]);
  // The dropdown: the account's groups; if they have not arrived yet, at least
  // the one being listened to, so it does not show up empty.
  const groupItems = $derived.by(() => {
    const out = groups.map((g) => ({ value: g.id, label: g.name || g.id }));
    const id = extra('group_id');
    if (id && !out.some((g) => g.value === id)) out.unshift({ value: id, label: extra('group_name') || id });
    return out;
  });
  async function loadGroups() {
    groups = (await run(api.channelAction<{ id: string; name: string }[]>('whatsapp', 'groups', {}, team))) ?? [];
  }
  $effect(() => {
    if (waState === 'connected' && untrack(() => !groups.length)) untrack(loadGroups);
  });
  function chooseGroup(body: { id?: string; name?: string }) {
    run(api.channelAction('whatsapp', 'group', body, team));
  }

  const stateText: Record<string, string> = {
    disabled: t('off'),
    unlinked: t('no linked account'),
    pairing: t('linking…'),
    connecting: t('connecting…'),
    connected: t('connected'),
    error: t('error'),
  };
</script>

<section class="set-section">
  <p class="set-lead">
    {t('Where what is not written in the app enters the Dump. Each team has its own channel, with its own account and its own group: what arrives goes to THAT team\'s Dump, in the name of whoever turns the channel on, and says who sent it.')}
  </p>
  {#if led.length > 1}
    <div class="set-row team-row">
      <span>{t('Team channel')}</span>
      <TeamPick teams={led} value={team} label={t('Team channel')} onchange={(id) => (team = id)} />
    </div>
  {:else if led.length === 1}
    <p class="faint text-sm">{t('Team channel')} <b>{led[0].name}</b>.</p>
  {/if}

  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  {#if wa}
    {@const account = extra('account')}
    <div class="set-card wa">
      <div class="set-row head">
        <span class="logo" aria-hidden="true"></span>
        <h3>WhatsApp</h3>
        <span class="state {wa.state}">{stateText[wa.state] ?? wa.state}</span>
        <Switch
          class="ml-auto"
          checked={wa.enabled}
          disabled={busy}
          onCheckedChange={(e: { checked: boolean }) => run(api.setChannel('whatsapp', e.checked, team))}>
          <Switch.Control><Switch.Thumb /></Switch.Control>
          <Switch.HiddenInput />
        </Switch>
      </div>

      <p class="help">
        {t('Listens to')} <b>{t('one group')}</b>{t(': every message that arrives there enters the Dump and gets the 📥 reaction. Use a dedicated number: the connection is not the official WhatsApp API, and an account that sends messages can be blocked. This channel only listens and reacts.')}
      </p>

      {#if wa.detail}<p class="detail">{wa.detail}</p>{/if}

      <!-- The number: when linked, it shows (and is not edited: to change it,
           unlink); if not, it says it is missing, plainly. -->
      <div class="block">
        <span class="label">{t('Linked number')}</span>
        {#if account}
          <div class="set-row">
            <input class="input grow" disabled value={extra('push_name') ? `${account} · ${extra('push_name')}` : account} aria-label={t('Linked number')} />
            {#if wa.enabled}
              <button
                class="btn btn-sm preset-tonal-surface"
                disabled={busy}
                onclick={() =>
                  (doom = {
                    title: t('Unlink WhatsApp?'),
                    body: t('This device\'s session on the account is closed. What comes from the group stops entering until you link again.'),
                    verb: t('Unlink channel'),
                    go: () => {
                      phoneCode = '';
                      groups = [];
                      run(api.channelAction('whatsapp', 'unlink', {}, team));
                    },
                  })}>
                {t('Unlink channel')}
              </button>
            {/if}
          </div>
        {:else}
          <p class="need" role="status">
            <b>{t('A number still has to be linked.')}</b>
            {wa.enabled ? t('Without a linked account nothing comes in: link it with the QR or with a code.') : t('Turn the channel on to link the account.')}
          </p>
          {#if wa.enabled && (wa.state === 'unlinked' || wa.state === 'pairing')}
            {#if wa.state === 'pairing' && qrUrl && !phoneCode}
              <img class="qr" src={qrUrl} alt={t('QR code to link WhatsApp')} />
              <p class="help">{t('WhatsApp → Settings → Linked devices → Link a device.')}</p>
            {:else if phoneCode}
              <p class="code">{phoneCode}</p>
              <p class="help">
                {t('WhatsApp → Linked devices → Link a device → “Link with phone number”, and type this code.')}
              </p>
            {:else}
              <div class="set-row">
                <button class="btn btn-sm preset-filled-primary-500" disabled={busy} onclick={() => run(api.channelAction('whatsapp', 'pair', {}, team))}>
                  {t('Link with QR')}
                </button>
                <span class="faint text-xs">{t('or')}</span>
                <input class="input phone" placeholder="52 55 1234 5678" bind:value={phone} aria-label={t('Number to request the code')} />
                <button class="btn btn-sm preset-tonal-surface" disabled={busy || !phone.trim()} onclick={pairPhone}>
                  {t('Request code')}
                </button>
              </div>
            {/if}
          {/if}
        {/if}
      </div>

      {#if account}
        <div class="block">
          <span class="label">{t('The group being listened to')}</span>
          {#if wa.enabled && wa.state === 'connected'}
            <div class="set-row">
              <span class="grow">
                <FilterPick items={groupItems} value={extra('group_id')} any={t('Pick the group…')} label={t('WhatsApp group')}
                  onchange={(id) => id && id !== extra('group_id') && chooseGroup({ id })} />
              </span>
              <button class="btn btn-sm preset-tonal-surface" disabled={busy} onclick={loadGroups}>{t('Refresh the list')}</button>
            </div>
            {#if !extra('group_id')}<p class="need">{t('No group yet: nothing comes in.')}</p>{/if}
          {:else if extra('group_id')}
            <p class="help">{t('“{group}” — listened to when the channel is on and connected.', { group: extra('group_name') })}</p>
          {:else}
            <p class="help">{t('Picked when the channel is on and connected.')}</p>
          {/if}
        </div>
        <div class="block">
          <span class="label">{t('Capture with a reaction')}</span>
          <div class="set-row">
            <label class="text-sm"><input type="checkbox" checked={reactOn} disabled={busy} onchange={(e) => saveReact(e.currentTarget.checked)} /> {t('On')}</label>
            <input class="input emoji" bind:value={emoji} maxlength="4" aria-label={t('Capture emoji')} disabled={busy || !reactOn} />
            <button class="btn btn-sm preset-tonal-surface" disabled={busy || !reactOn || !emoji.trim() || emoji.trim() === extra('react_emoji')} onclick={() => saveReact(true)}>{t('Save')}</button>
          </div>
          <p class="help">{t('When the linked account reacts with it to a message in ANY chat, that message goes to this team’s Dump, quietly (no 📥: it would replace the reaction). Removing the reaction takes it back out, unless it already became work. Only what arrived while the channel was connected, for two days, can be captured; voice notes are transcribed if the AI has a voice model.')}</p>
        </div>
      {/if}
    </div>
  {:else if !error}
    <p class="faint text-sm">{t('This server ships no channels.')}</p>
  {/if}
</section>

<Confirm bind:ask={doom} />

<style>
  .head h3 { margin: 0; }
  /* The WhatsApp logo (Simple Icons, a single shape) in its green. */
  .logo { width: 22px; height: 22px; flex: none; background: #25d366; -webkit-mask: url('/logos/whatsapp.svg') center / contain no-repeat; mask: url('/logos/whatsapp.svg') center / contain no-repeat; }
  .state { padding: 0.15rem 0.6rem; border-radius: 999px; background: var(--hover); color: var(--muted); font-size: 0.84rem; font-weight: 700; }
  .state.connected { background: color-mix(in oklab, var(--color-success-500) 22%, transparent); color: var(--text); }
  .state.error { background: color-mix(in oklab, var(--color-error-500) 18%, transparent); color: var(--text); }
  .help { margin: 0.4rem 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .detail { margin: 0.4rem 0; color: var(--muted); font-size: 0.9rem; }
  .block { display: flex; flex-direction: column; gap: 0.5rem; margin-top: 1.1rem; }
  .label { font-size: 0.92rem; font-weight: 700; }
  .block p { margin: 0; font-size: 0.92rem; }
  /* What is missing for the channel to work, said plainly. */
  .need { padding: 0.5rem 0.75rem; border-radius: 8px; background: color-mix(in oklab, var(--color-warning-500) 16%, transparent); color: var(--text); }
  .qr { width: 240px; height: 240px; border-radius: 10px; background: white; padding: 8px; image-rendering: pixelated; }
  .code { margin: 0; font-family: ui-monospace, monospace; font-size: 1.6rem; font-weight: 700; letter-spacing: 0.15em; }
  .phone { width: 12rem; }
  .grow { flex: 1; min-width: 12rem; }
  .team-row { gap: 0.6rem; align-items: center; margin-bottom: 0.75rem; }
  .emoji { width: 4rem; text-align: center; font-size: 1.1rem; }
</style>
