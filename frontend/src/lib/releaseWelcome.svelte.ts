import { api } from './api';
import { RELEASE, releaseDue } from './release';

// The 2.0 welcome (ReleaseWelcome): opens ONCE for people who were already
// here (`releaseDue`), and is remembered per person in `prefs.seen_release`,
// apart from the first-run welcome (lib/onboarding) and its `onboarded_at`.
//
// Read with `strict`: if the read fails, it does not open. A bad network is no
// reason to show it again, nor to keep anyone from their work.
class ReleaseWelcome {
  open = $state(false);
  /** Seen again (Settings → My user, the dev bubble): closing marks nothing. */
  replaying = $state(false);
  owner = '';
  async check() {
    const owner = api.me?.id ?? '';
    if (!owner || this.owner === owner) return;
    this.owner = owner;
    try {
      const prefs = await api.prefs(true);
      if (api.me?.id === owner && !this.open) {
        this.replaying = false;
        this.open = releaseDue(prefs);
      }
    } catch {
      /* stays closed */
    }
  }
  /** Skipping, finishing or closing it is the same: they have seen it. */
  async done() {
    const marks = !this.replaying;
    this.open = false;
    this.replaying = false;
    if (marks) await api.setPrefs({ seen_release: RELEASE }).catch(() => {});
  }
  replay() {
    this.replaying = true;
    this.open = true;
  }
}
export const releaseWelcome = new ReleaseWelcome();
