import { api } from './api';
import { RELEASE } from './release';

// The welcome: opens ONCE, for whoever has no `onboarded_at` in their
// preferences. Whoever already existed when it shipped was marked by the
// migration 1788546000_onboarded, so only people who arrive later see it.
//
// Read with `strict`: if the read fails, it does not open. A bad network is no
// reason to explain everything again to someone every morning.
class Onboarding {
  open = $state(false);
  /** Seen again from Settings: nothing is blocked and no token is created by itself. */
  replaying = $state(false);
  owner = '';
  async check() {
    const owner = api.me?.id ?? '';
    if (!owner || this.owner === owner) return;
    this.owner = owner;
    try {
      const prefs = await api.prefs(true);
      if (api.me?.id === owner) {
        this.replaying = false;
        this.open = !prefs.onboarded_at;
      }
    } catch {
      this.open = false;
    }
  }
  /** Finishing or skipping it is the same: they have seen it. Someone new
   *  has also seen this release, as it is now: its "what's new" is not for
   *  them (lib/releaseWelcome). A replay marks nothing new. */
  async done() {
    const first = !this.replaying;
    this.open = false;
    await api
      .setPrefs(first ? { onboarded_at: new Date().toISOString(), seen_release: RELEASE } : { onboarded_at: new Date().toISOString() })
      .catch(() => {});
  }
  /** Volver a verla, desde Ajustes → Yo. */
  replay() {
    this.replaying = true;
    this.open = true;
  }
}
export const onboarding = new Onboarding();
