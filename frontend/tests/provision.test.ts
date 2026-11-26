import { expect, test } from 'bun:test';
import { parseReply, provisionLine, splitLines } from '../src/lib/provision';

test('the line carries everything, prefixed, on one line', () => {
  const l = provisionLine({ ssid: 'Casa', pass: 'p"w', id: 'dev1', secret: 'bwd_x', host: '192.168.1.5', port: 8883, ca: '-----BEGIN CERTIFICATE-----\nAB\n-----END CERTIFICATE-----\n' });
  expect(l.startsWith('BW:{"cmd":"provision"')).toBe(true);
  expect(l.endsWith('\n')).toBe(true);
  expect(l.slice(0, -1).includes('\n')).toBe(false);
  expect(JSON.parse(l.slice(3)).pass).toBe('p"w');
});

test('the reply is found among the log, and the log is ignored', () => {
  expect(parseReply('I (1234) collector: wifi connecting')).toBeNull();
  expect(parseReply('BW:{"ok":true,"firmware":"0.1.0"}')).toEqual({ ok: true, firmware: '0.1.0' });
  expect(parseReply('garbage BW:{"ok":false,"error":"no wifi"}')).toEqual({ ok: false, error: 'no wifi' });
  expect(parseReply('BW:{not json')).toBeNull();
});

test('lines split across reads come back whole', () => {
  expect(splitLines('a\r\nb\nc')).toEqual({ lines: ['a', 'b'], rest: 'c' });
});
