import { api } from './api';
import { DEFAULT_WEEK_START, validWeekStart } from './week';

// The day the viewer's week starts on, kept in their preferences
// (`prefs.value.week_start`). Read by the roadmap, the planner's calendar and
// the date pickers. Until it loads, Monday as always.
class WeekStart {
  owner = '';
  day = $state(DEFAULT_WEEK_START);
  loaded = false;
  async load() {
    const owner = api.me?.id ?? '';
    if (!owner) return;
    if (this.owner === owner && this.loaded) return;
    if (this.owner !== owner) {
      this.owner = owner;
      this.day = DEFAULT_WEEK_START;
      this.loaded = false;
    }
    const prefs = await api.prefs(true);
    if (api.me?.id !== owner || this.owner !== owner) return;
    this.day = validWeekStart(prefs.week_start);
    this.loaded = true;
  }
  async set(day: number) {
    const owner = api.me?.id;
    if (!owner) return;
    const next = validWeekStart(day);
    await api.setPrefs({ week_start: next });
    if (api.me?.id === owner) this.day = next;
  }
}
export const weekStart = new WeekStart();
