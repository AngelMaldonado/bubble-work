/**
 * A short tick under the finger when something is picked up.
 *
 * Android has the Vibration API. iOS has none, but Safari (17.4+) ticks when a
 * switch control (`<input type="checkbox" switch>`) toggles, so a hidden one is
 * toggled through its label. Silent wherever neither exists; never throws.
 */
export function tick() {
  try {
    if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') {
      navigator.vibrate(12);
      return;
    }
    if (typeof document === 'undefined') return;
    const label = document.createElement('label');
    label.ariaHidden = 'true';
    label.style.display = 'none';
    const input = document.createElement('input');
    input.type = 'checkbox';
    input.setAttribute('switch', '');
    label.append(input);
    document.head.append(label);
    label.click();
    label.remove();
  } catch {
    /* no haptics here */
  }
}
