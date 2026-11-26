<script lang="ts">
  // Your devices: the ESP collector, which beeps when your Report waits for
  // answers. Claiming one happens here, over USB: the browser (signed in, in
  // Chrome or Edge) claims it and hands it, through Web Serial, the Wi-Fi it
  // joins and how it logs in to this instance. Its secret only travels from
  // here to the device; the instance keeps its hash.
  import { api, type Device } from '../lib/api';
  import { resource } from '../lib/resource.svelte';
  import { PREFIX, parseReply, provisionLine, splitLines, type Reply } from '../lib/provision';
  import { ago } from '../lib/when';
  import { t } from '../lib/i18n';
  import Loading from './Loading.svelte';

  // Web Serial is not in every browser, nor in TypeScript's DOM types.
  type SerialPortLike = {
    open(o: { baudRate: number }): Promise<void>;
    close(): Promise<void>;
    readable: ReadableStream<Uint8Array> | null;
    writable: WritableStream<Uint8Array> | null;
  };
  const serial = (navigator as unknown as { serial?: { requestPort(): Promise<SerialPortLike> } }).serial;

  const status = resource(() => api.deviceStatus(), { initial: { enabled: false } as { enabled: boolean; mqtt_host?: string; mqtt_port?: number } });
  const list = resource(() => api.devices(), { initial: [] as Device[], every: 5_000, keep: true });

  let name = $state('');
  let ssid = $state('');
  let pass = $state('');
  let step = $state('');
  let error = $state('');
  let busy = $state(false);

  async function claim(e: SubmitEvent) {
    e.preventDefault();
    if (!serial) return;
    error = '';
    busy = true;
    let port: SerialPortLike | null = null;
    let claimed = '';
    try {
      step = t('Choose the collector’s port…');
      port = await serial.requestPort();
      try {
        await port.open({ baudRate: 115200 });
      } catch {
        // Another tab or program has it (ESP Build after flashing, a monitor).
        port = null;
        throw new Error(t('That port is busy: close the other tab or program using it (ESP Build, a serial monitor), then claim again.'));
      }
      step = t('Claiming it…');
      const c = await api.claimDevice(name.trim() || t('Collector'));
      claimed = c.id;
      step = t('Sending it the Wi-Fi and its login…');
      const writer = port.writable!.getWriter();
      await writer.write(new TextEncoder().encode(provisionLine({ ssid, pass, id: c.id, secret: c.secret, host: c.mqtt_host, port: c.mqtt_port, ca: c.ca_pem })));
      writer.releaseLock();
      const reply = await readReply(port, 45_000);
      if (!reply.ok) throw new Error(reply.error || t('The collector did not accept it.'));
      claimed = '';
      step = t('Claimed. Waiting for it to come online…');
      await list.reload();
    } catch (err) {
      error = (err as Error).message;
      step = '';
      // A claim the device never took is undone.
      if (claimed) await api.deleteDevice(claimed).catch(() => {});
    } finally {
      try { await port?.close(); } catch { /* already closed */ }
      busy = false;
    }
  }

  /** Reads lines until the device answers (its log comes on the same port). */
  async function readReply(port: SerialPortLike, ms: number): Promise<Reply> {
    const reader = port.readable!.getReader();
    const decoder = new TextDecoder();
    let buf = '';
    const timer = setTimeout(() => reader.cancel().catch(() => {}), ms);
    try {
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        buf += decoder.decode(value, { stream: true });
        const { lines, rest } = splitLines(buf);
        buf = rest;
        for (const l of lines) {
          const r = parseReply(l);
          if (r) return r;
        }
      }
    } finally {
      clearTimeout(timer);
      reader.releaseLock();
    }
    throw new Error(t('The collector did not answer: is it running the Bubble firmware? It answers lines that start with {prefix}', { prefix: PREFIX }));
  }

  async function remove(d: Device) {
    try {
      await api.deleteDevice(d.id);
      await list.reload();
    } catch (err) {
      error = (err as Error).message;
    }
  }
</script>

<section class="set-section">
  <p class="set-lead">{t('A collector is a small device on your desk that beeps when your Report waits for your answers. It is yours: it hears only about your Reports.')}</p>
  {#if error}<p class="set-err" role="alert">{error}</p>{/if}

  <div class="set-card">
    <h3>{t('My devices')}</h3>
    {#if !list.data.length}
      <p class="faint text-sm">{t('None yet.')}</p>
    {:else}
      <ul class="devs">
        {#each list.data as d (d.id)}
          <li>
            <span class="dot" class:on={d.online} aria-label={d.online ? t('online') : t('offline')}></span>
            <span class="grow">
              <strong>{d.name}</strong>
              <span class="faint">{d.online ? t('online') : d.last_seen_at ? t('seen {ago}', { ago: ago(d.last_seen_at) }) : t('never connected')}{d.firmware ? ` · ${d.firmware}` : ''}</span>
            </span>
            <button class="btn btn-sm preset-tonal-surface" onclick={() => remove(d)}>{t('Remove')}</button>
          </li>
        {/each}
      </ul>
    {/if}
  </div>

  <form class="set-card claim" onsubmit={claim}>
    <h3>{t('Claim a collector')}</h3>
    {#if !status.data.enabled}
      <p class="faint text-sm">{t('This instance does not serve devices yet: its administrator sets BUBBLE_MQTT_ADDR.')}</p>
    {:else if !serial}
      <p class="faint text-sm">{t('Claiming one needs Chrome or Edge on a computer: they can talk to it over USB.')}</p>
    {:else}
      <p class="help">{t('Plug it in by USB, fill in the Wi-Fi it joins, and choose its port when the browser asks.')}</p>
      <label class="field">
        <span>{t('Name')}</span>
        <input class="input" placeholder={t('Its name, e.g. Desk')} maxlength="80" bind:value={name} autocomplete="off" />
      </label>
      <div class="pair">
        <label class="field">
          <span>{t('Wi-Fi name')}</span>
          <input class="input" bind:value={ssid} autocomplete="off" required />
        </label>
        <label class="field">
          <span>{t('Wi-Fi password')}</span>
          <input class="input" type="password" bind:value={pass} autocomplete="off" data-1p-ignore />
        </label>
      </div>
      <small class="help">{t('A 2.4 GHz network that reaches {host}:{port}.', { host: status.data.mqtt_host ?? '?', port: String(status.data.mqtt_port ?? '') })}</small>
      <div class="set-row actions">
        <button class="btn btn-sm preset-filled-primary-500" type="submit" disabled={busy || !ssid.trim()}>
          {#if busy}<Loading compact label={step} />{:else}{t('Claim over USB')}{/if}
        </button>
        {#if step && !busy}<span class="help">{step}</span>{/if}
      </div>
    {/if}
  </form>
</section>

<style>
  /* The settings' form rhythm (as in AI): a label above each field, help under. */
  .claim { display: grid; gap: 0.9rem; }
  .claim h3 { margin-bottom: 0; }
  .field { display: flex; flex-direction: column; gap: 0.3rem; font-size: 0.92rem; color: var(--muted); }
  .pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); gap: 0.9rem; }
  .help { margin: 0; color: var(--faint); font-size: 0.88rem; line-height: 1.45; }
  .actions { padding-top: 0.2rem; }
  .devs { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; }
  .devs li { display: flex; align-items: center; gap: 0.7rem; }
  .grow { flex: 1; min-width: 0; display: grid; }
  .dot { width: 0.6rem; height: 0.6rem; border-radius: 999px; background: var(--muted); flex: none; }
  .dot.on { background: var(--color-success-500, #2a9d55); }
</style>
