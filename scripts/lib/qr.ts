// Terminal QR codes and Cloudflare quick-tunnel helpers shared by `just dev`
// and `just dev tunnel`. Zero external dependencies so `scripts/check.sh` can
// test the pure parts without installing scripts/node_modules.
import { styleText } from 'node:util'

const TUNNEL_URL = /https:\/\/[a-z0-9-]+\.trycloudflare\.com/g

/** Last trycloudflare quick-tunnel URL printed in `output`, or null. */
export function extractTunnelUrl(output: string): string | null {
  const matches = output.match(TUNNEL_URL)
  return matches?.at(-1) ?? null
}

/** Indents every non-empty line in a multi-line block (such as a QR code). */
export function indentBlock(block: string, prefix = '  '): string {
  return block
    .split('\n')
    .map((line) => (line.length > 0 ? `${prefix}${line}` : line))
    .join('\n')
}

/**
 * Picks `tmux split-window` geometry for the QR banner pane in the `tunnel`
 * window: side-by-side on wide terminals, stacked on narrow ones.
 */
export function qrPaneArgs(cols: number, rows: number): string[] {
  if (cols >= 110) return ['-h', '-b', '-l', '62']
  if (rows >= 28) return ['-v', '-b', '-l', '75%']
  return ['-v', '-b', '-l', '70%']
}

/** Banner displayed in the `tunnel` tmux pane alongside cloudflared logs. */
export function formatTunnelBanner(url: string, qr: string | null, uiUrl?: string, color = true): string {
  const c = (style: 'bold' | 'cyan' | 'dim', text: string) => (color ? styleText(style, text) : text)
  const out = ['', `  ${c('bold', 'Bubble Work · dev tunnel')}`, '', `  ${c('cyan', url)}`, '']
  if (qr) {
    out.push(indentBlock(qr, '  '), '', `  ${c('dim', 'Scan to open on your phone')}`)
  } else {
    out.push(`  ${c('dim', 'Install qrencode for a QR code: brew install qrencode')}`)
  }
  const footer = [uiUrl ? `UI ${uiUrl}` : '', 'stop: just dev tunnel stop'].filter(Boolean).join('  ·  ')
  out.push(`  ${c('dim', footer)}`, '')
  return out.join('\n')
}

// Fallback when `qrencode` is not installed: Python's `qrcode` package, emitting
// the same black-on-white ANSI half-block layout as `qrencode -t ANSIUTF8 -m 2`.
const PY_QR = `
import sys, qrcode
q = qrcode.QRCode(border=2)
q.add_data(sys.argv[1])
q.make(fit=True)
m = q.get_matrix()
if len(m) % 2:
    m.append([False] * len(m[0]))
for i in range(0, len(m), 2):
    row = ''.join(
        ' ' if (a and b) else '▄' if (a and not b) else '▀' if (not a and b) else '█'
        for a, b in zip(m[i], m[i + 1])
    )
    print(f'\\x1b[40;37;1m{row}\\x1b[0m')
`.trim()

async function capture(cmd: string[]): Promise<string | null> {
  const proc = Bun.spawn(cmd, { stdout: 'pipe', stderr: 'pipe' })
  const [code, out] = await Promise.all([proc.exited, new Response(proc.stdout).text()])
  if (code !== 0) return null
  const trimmed = out.replace(/\n+$/, '')
  return trimmed.length > 0 ? trimmed : null
}

/** Renders `text` as a compact high-contrast ANSI UTF-8 QR code, or null. */
export async function renderQr(text: string): Promise<string | null> {
  if (Bun.which('qrencode')) {
    const qr = await capture(['qrencode', '-t', 'ANSIUTF8', '-m', '2', text])
    if (qr) return qr
  }
  if (Bun.which('python3')) {
    const qr = await capture(['python3', '-c', PY_QR, text])
    if (qr) return qr
  }
  return null
}

if (import.meta.main) {
  const args = process.argv.slice(2)
  let banner = false
  let hold = false
  const pos: string[] = []
  for (const a of args) {
    if (a === '--banner') banner = true
    else if (a === '--hold') hold = true
    else pos.push(a)
  }
  const [url, uiUrl] = pos
  if (!url) {
    console.error('usage: bun scripts/lib/qr.ts [--banner] [--hold] <url> [ui-url]')
    process.exit(2)
  }
  const qr = await renderQr(url)
  if (banner) {
    process.stdout.write(`${formatTunnelBanner(url, qr, uiUrl, Boolean(process.stdout.isTTY))}\n`)
  } else if (qr) {
    process.stdout.write(`${qr}\n`)
  } else {
    process.exit(1)
  }
  if (hold) {
    const done = () => process.exit(0)
    process.on('SIGINT', done)
    process.on('SIGTERM', done)
    process.on('SIGHUP', done)
    await new Promise(() => {})
  }
}
