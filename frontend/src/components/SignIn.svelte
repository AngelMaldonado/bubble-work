<script lang="ts">
  import Loading from './Loading.svelte';
  // The door. It is the first thing anybody sees, and until now it said the
  // product's name in a box with two fields — true, and indistinguishable from
  // every other login.
  //
  // What it says instead: the claim, in the app's own face, over bubbles doing
  // the one thing the product is about. The bubbles are decoration and are
  // marked as such (`aria-hidden`, and gone under reduced motion): a screen
  // reader gets a form, not a lava lamp.
  import { ApiError, api } from '../lib/api';
  import BrandOrb from './BrandOrb.svelte';
  import RisingBubbles from './RisingBubbles.svelte';
  import { t } from '../lib/i18n';

  let { onDone }: { onDone: () => void } = $props();
  let identity = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);


  async function submit(e: Event) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      await api.signIn(identity, password);
      onDone();
    } catch (err) {
      // What the door says when it does not open: that it did not open.
      //
      // It used to guess WHY — "there is nobody on this server yet, create one
      // with `just dev person`" — from an unauthenticated count of `users`, which
      // the collection's own rule hides from anonymous callers. The count came
      // back empty because it is not allowed to be seen, not because the server
      // is, and the screen sent people to set up a database that was already
      // there. A guess dressed as a diagnosis is worse than no diagnosis.
      const msg = (err as Error).message;
      error = err instanceof ApiError && err.status === 400
        ? t('Could not sign in. Check the email and the password.')
        : msg;
    } finally {
      busy = false;
    }
  }
</script>

<div class="door">
  <RisingBubbles />

  <form class="card glass sheet" onsubmit={submit}>
    <div class="wordmark">
      <BrandOrb size={30} />
      <h1 class="display text-2xl">bubble.work</h1>
    </div>
    <!-- The claim, not a tagline: it is the sentence the whole model follows
         from, and somebody who reads it once understands the board. -->
    <p class="claim">{t('Attention behaves like buoyancy.')}<br />
      <span class="faint">{t('What produces rises; what goes quiet sinks.')}</span></p>

    <label class="field">
      <span class="muted">{t('Email')}</span>
      <input
        class="input mt-1"
        type="email" bind:value={identity} autocomplete="username" required />
    </label>
    <label class="field">
      <span class="muted">{t('Password')}</span>
      <input
        class="input mt-1"
        type="password" bind:value={password} autocomplete="current-password" required />
    </label>

    {#if error}
      <p class="mb-3 text-sm text-error-500">{error}</p>
    {/if}

    <!-- The app's accent, not Skeleton's `primary`: primary is a cyan nothing
         else on any screen uses, and the one button on the first screen should
         be the colour the product actually is. -->
    <button class="enter" disabled={busy}>{#if busy}<Loading compact label={t('Signing in')} />{:else}{t('Sign in')}{/if}</button>
  </form>
</div>

<style>
  .door {
    position: relative;
    display: grid;
    place-items: center;
    min-height: 100vh;
    padding: 1.5rem;
    overflow: hidden;
  }

  .sheet {
    position: relative;
    width: 100%;
    max-width: 24rem;
    padding: 2rem 1.75rem;
  }
  /* `wordmark`, not `mark`: Skeleton owns `.mark` (its highlight utility —
     tertiary background, contrast text), so the logo row came out as an orange
     bar with white lettering. Third time this bites: `.card` and `.label` were
     the first two. */
  .wordmark { display: flex; align-items: center; gap: 0.6rem; }
  .claim {
    margin: 0.75rem 0 1.5rem;
    font-size: 0.9rem;
    line-height: 1.45;
    color: var(--muted);
  }
  .field { display: block; margin-bottom: 0.9rem; font-size: 0.875rem; }
  .field:last-of-type { margin-bottom: 1.25rem; }
  .enter {
    width: 100%;
    padding: 0.55rem 1rem;
    border-radius: 10px;
    border: 1px solid color-mix(in oklab, var(--hot) 70%, black);
    background: var(--hot);
    color: oklch(0.99 0 0);
    font-weight: 650;
    transition: filter 0.15s ease, transform 0.1s ease;
  }
  .enter:hover:not(:disabled) { filter: brightness(1.06); }
  .enter:active:not(:disabled) { transform: translateY(1px); }
  .enter:disabled { opacity: 0.6; }

</style>
