// Provisioning a collector over USB (Web Serial): the browser, signed in,
// claims the device and hands it, in one line, the Wi-Fi it joins and how it
// logs in to the instance's broker. The device answers on a line of its own.
// Lines are prefixed `BW:` because the same serial port carries the
// firmware's log.

export type Provision = {
  ssid: string;
  pass: string;
  id: string;
  secret: string;
  host: string;
  port: number;
  ca?: string;
};

export type Reply = { ok: boolean; error?: string; firmware?: string };

export const PREFIX = 'BW:';

/** The line the browser writes. */
export function provisionLine(p: Provision): string {
  return PREFIX + JSON.stringify({ cmd: 'provision', ...p }) + '\n';
}

/** The device's answer in a line it printed, or null if the line is the log. */
export function parseReply(line: string): Reply | null {
  const i = line.indexOf(PREFIX);
  if (i < 0) return null;
  try {
    const v = JSON.parse(line.slice(i + PREFIX.length).trim()) as Partial<Reply>;
    return typeof v.ok === 'boolean' ? (v as Reply) : null;
  } catch {
    return null;
  }
}

/** Splits what arrived into whole lines, keeping the unfinished rest. */
export function splitLines(buffer: string): { lines: string[]; rest: string } {
  const parts = buffer.split(/\r?\n/);
  const rest = parts.pop() ?? '';
  return { lines: parts, rest };
}
