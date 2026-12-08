import { expect, test } from 'bun:test'
import { extractTunnelUrl, formatTunnelBanner, indentBlock, qrPaneArgs } from './qr'

test('extractTunnelUrl returns the last trycloudflare URL in pane output', () => {
  const log = [
    '2026-12-08 INF +------------------------------------------------------------+',
    '2026-12-08 INF |  https://first-one-1234.trycloudflare.com                  |',
    '2026-12-08 INF |  https://happy-elephant-dance.trycloudflare.com            |',
  ].join('\n')
  expect(extractTunnelUrl(log)).toBe('https://happy-elephant-dance.trycloudflare.com')
  expect(extractTunnelUrl('no url here yet')).toBeNull()
})

test('indentBlock prefixes non-empty lines and preserves blank lines', () => {
  expect(indentBlock('██\n\n▄▄', '   ')).toBe('   ██\n\n   ▄▄')
})

test('qrPaneArgs picks side-by-side when wide and stacked when narrow', () => {
  expect(qrPaneArgs(140, 40)).toEqual(['-h', '-b', '-l', '62'])
  expect(qrPaneArgs(90, 32)).toEqual(['-v', '-b', '-l', '75%'])
  expect(qrPaneArgs(80, 24)).toEqual(['-v', '-b', '-l', '70%'])
})

test('formatTunnelBanner renders URL, QR code and fallback hint', () => {
  const withQr = formatTunnelBanner('https://a-b.trycloudflare.com', '██\n▄▄', 'http://localhost:5173/', false)
  expect(withQr).toContain('https://a-b.trycloudflare.com')
  expect(withQr).toContain('  ██\n  ▄▄')
  expect(withQr).toContain('UI http://localhost:5173/')

  const withoutQr = formatTunnelBanner('https://a-b.trycloudflare.com', null, undefined, false)
  expect(withoutQr).toContain('brew install qrencode')
})
