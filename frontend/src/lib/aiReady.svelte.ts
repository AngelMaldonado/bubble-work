// Whether the instance's AI is set up, asked once per session: the "Edit with
// AI" bar is only drawn when it is (a bar that can only fail is worse than
// none).
import { api } from './api';

export const ai = $state({ ready: false });

let asked = false;

/** Asks the server once; later calls do nothing. */
export function checkAi() {
  if (asked) return;
  asked = true;
  api.aiConfig().then((c) => (ai.ready = !!c.configured)).catch(() => {});
}
