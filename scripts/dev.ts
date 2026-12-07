// `just dev` with no sub-verb: build, sign-in accounts and the tmux session, as
// a terminal pipeline (Bombshell's @clack/prompts; see scripts/lib/cli-pipeline.ts).
// dev.sh sources env.sh first, so every BUBBLE_* value here is already settled
// (environment, then .env, then the defaults).
//
// tmux rather than a foreground process because of what v0 learned: the second
// process is the one nobody remembers, left running against a server that was
// rebuilt out from under it. Everything lives in one session, `just dev stop`
// takes the whole thing down, and reattaching shows all of it.
//
// Go has no hot reload: after a change to .go, `just dev` again. It rebuilds and
// replaces the running session rather than stacking a second one on the port.
import { existsSync } from 'node:fs'
import { bold, cyan, dim, green, interactive, main, pipeline, run } from './lib/cli-pipeline'
import { lastClause } from './lib/format'

const env = process.env
const HTTP = env.BUBBLE_HTTP ?? '127.0.0.1:8090'
const UI_PORT = env.BUBBLE_UI_PORT ?? '5173'
const DATA = env.BUBBLE_DATA ?? './pb_data'
const REPOS = env.BUBBLE_REPOS ?? './repos'
const BIN = env.BUBBLE_BIN ?? './dist/bubble'
const TMUX = env.BUBBLE_TMUX ?? 'bubble'
const SU_EMAIL = env.BUBBLE_DEV_SUPERUSER_EMAIL ?? ''
const SU_PASSWORD = env.BUBBLE_DEV_SUPERUSER_PASSWORD ?? ''
const WITH_DESKTOP = env.BUBBLE_DEV_DESKTOP === '1' && process.platform === 'darwin'

const tmux = (...a: string[]) => run(['tmux', ...a])
const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
const answers = async (url: string) => {
  try {
    return (await fetch(url, { signal: AbortSignal.timeout(2000) })).ok
  } catch {
    return false
  }
}

/** The people from `just dev seed agents` do not outlive the server that had them (scripts/seed/simulated.sh). */
const purgeSimulated = () => run(['bash', '-c', '. scripts/env.sh; . scripts/seed/simulated.sh; purge_simulated'])

// The server's own command line. When `serve` stops on its own (Ctrl-C in the
// pane, or a crash) it purges the simulated people before showing its last
// output. `trap : INT` keeps the shell alive through Ctrl-C: a handler, not an
// ignore, so `serve` still gets the signal.
const serveLine = `trap : INT; BUBBLE_DEV_DEMO=1 BUBBLE_HTTP=${HTTP} BUBBLE_REPOS=${REPOS} ${BIN} serve --http ${HTTP} --dir ${DATA} --dev; ${BIN} simulated purge --dir ${DATA}`

await main(async () => {
  const hasTmux = Boolean(Bun.which('tmux'))
  const p = pipeline('Bubble Work · dev', { steps: WITH_DESKTOP ? 4 : 3, subtitle: `${HTTP} · tmux ${TMUX}` })

  // 1. Build FIRST, outside tmux: a compile error belongs on the terminal you
  // are looking at, not buried in a pane you have to go find.
  p.step('Server')
  const built = await p.stream('Building the server', ['scripts/build.sh'], { success: `built ${BIN}`, failure: 'the build failed' })
  if (!built.ok) p.fail('fix the build and run just dev again')

  // 2. BubbleBar Dev, built here for the same reason, then run by the session's
  // `desktop` window, which rebuilds and relaunches it on every change. Unlike
  // the server, a failed build does not stop anything: the web app does not
  // need it.
  let desktop = false
  if (WITH_DESKTOP) {
    p.step('BubbleBar Dev')
    if (!Bun.which('swift')) p.warn('swift not found: BubbleBar Dev left out (xcode-select --install)')
    else {
      const app = await p.stream('Building BubbleBar Dev', ['scripts/desktop.sh', 'build'], { success: 'BubbleBar Dev built', failure: 'BubbleBar Dev did not build' })
      desktop = app.ok
      if (!app.ok) p.warn('starting without it: just dev desktop build to retry')
    }
  }

  // 3. The superuser is part of starting the session, not a nicety beside it:
  // without one there is no way into the dashboard, so a failure here ABORTS
  // rather than warns (a server nobody can sign in to once turned a one-line fix
  // into a debugging session). `upsert` creates or updates, so this is safe on
  // every start and is how a changed password in .env takes effect. Both blank
  // is the deliberate "I manage superusers myself" case.
  p.step('Accounts')
  if (SU_EMAIL && SU_PASSWORD) {
    const su = await run([BIN, 'superuser', 'upsert', SU_EMAIL, SU_PASSWORD, '--dir', DATA])
    if (!su.ok) {
      p.error(lastClause(su.err || su.out))
      p.fail('the superuser in .env was NOT created or updated, so nothing could sign in. Fix BUBBLE_DEV_SUPERUSER_* in .env, or clear both and use just dev superuser')
    }
    p.ok(`superuser  ${SU_EMAIL}  ${dim('from .env')}`)
    // And the PERSON, with the same credentials: two records in two
    // collections. The superuser operates the box; the person does the work and
    // is who a write is attributed to. Only the first left a fresh clone able to
    // reach the dashboard and unable to sign in to the UI at all.
    if ((await run(['scripts/person.sh', SU_EMAIL, SU_PASSWORD, 'lead'])).ok) p.ok(`person     ${SU_EMAIL}  ${dim('role: lead')}`)
    else p.warn(`the person ${SU_EMAIL} could not be created: just dev person to retry`)
  } else p.info(dim('no superuser in .env: manage them with just dev superuser'))

  const lines = [
    `UI         ${cyan(`http://localhost:${UI_PORT}/`)}   ${dim('← open this one (hot reload)')}`,
    `server     http://${HTTP}/   ${dim('the last built bundle')}`,
    `dashboard  http://${HTTP}/_/`,
    `data       ${DATA}   repos ${REPOS}`,
  ]

  // Without tmux it still works, in the foreground, and says so.
  if (!hasTmux) {
    p.warn('tmux not found: the server runs in the foreground; Ctrl-C stops it')
    p.done(lines, green('Serving'))
    process.on('SIGINT', () => {}) // serve gets it; this process stays to purge
    const serve = Bun.spawn([BIN, 'serve', '--http', HTTP, '--dir', DATA, '--dev'], {
      stdio: ['inherit', 'inherit', 'inherit'],
      env: { ...process.env, BUBBLE_DEV_DEMO: '1' },
    })
    await serve.exited
    await purgeSimulated()
    return 0
  }

  // 4. The session. A rebuild replaces the running services instead of racing
  // them for the port; the session that goes down takes its simulated people.
  p.step('Session')
  await tmux('kill-session', '-t', TMUX)
  await purgeSimulated()
  // --dev prints logs and SQL into the pane, the reason to look at one.
  // remain-on-exit keeps a crashed service's last output on screen.
  await tmux('new-session', '-d', '-s', TMUX, '-n', 'server', serveLine)
  await tmux('set-option', '-t', TMUX, '-w', 'remain-on-exit', 'on')
  const windows = ['server']

  // vite proxies /api and /mcp back to the server: one origin in development,
  // exactly as in production.
  const ui = existsSync('frontend/node_modules')
  if (ui) {
    await tmux('new-window', '-d', '-t', TMUX, '-n', 'ui', '-c', `${process.cwd()}/frontend`, `BUBBLE_DEV_BACKEND=http://${HTTP} bun run dev --port ${UI_PORT}`)
    await tmux('set-option', '-t', `${TMUX}:ui`, '-w', 'remain-on-exit', 'on')
    windows.push('ui')
  } else p.warn('frontend/node_modules is missing: no UI window (just dev install)')

  if (desktop) {
    // One BubbleBar Dev at a time: `just dev desktop`'s own session would be a second.
    await tmux('kill-session', '-t', `${TMUX}-desktop`)
    await tmux('new-window', '-d', '-t', TMUX, '-n', 'desktop', '-c', process.cwd(), 'scripts/desktop.sh watch')
    await tmux('set-option', '-t', `${TMUX}:desktop`, '-w', 'remain-on-exit', 'on')
    windows.push('desktop')
  }
  p.ok(`tmux ${bold(TMUX)}: ${windows.join(' · ')}`)

  const up = await p.wait(
    'Waiting for the server and the UI to answer',
    async (update) => {
      const t0 = Date.now()
      let server = false
      let vite = !ui
      while (Date.now() - t0 < 60_000 && !(server && vite)) {
        server ||= await answers(`http://${HTTP}/api/health`)
        vite ||= await answers(`http://localhost:${UI_PORT}/`)
        update(`Waiting for ${[server ? '' : 'the server', vite ? '' : 'the UI'].filter(Boolean).join(' and ')} to answer`)
        if (!(server && vite)) await sleep(500)
      }
      return { server, vite }
    },
    ({ server, vite }) => (server && vite ? 'everything answers' : { error: `${server ? '' : 'the server'}${!server && !vite ? ' and ' : ''}${vite ? '' : 'the UI'} did not answer within a minute` }),
  )
  if (!up.server || !up.vite) p.warn(`look at its window: tmux attach -t ${TMUX}`)

  p.done(
    [
      ...lines,
      ...(desktop ? [`desktop    BubbleBar Dev in the menu bar, rebuilt on every change`] : []),
      `tunnel     just dev tunnel   ${dim('a public https URL, for what must reach it from outside (GitHub webhooks)')}`,
      `session    ${TMUX}   ${dim('detach Ctrl-b d · stop just dev stop')}`,
    ],
    green('Bubble Work is running'),
  )

  // Attach only from a terminal, so this stays runnable from a script or CI.
  // Inside an existing tmux, attaching would nest one session in another:
  // switch instead.
  if (!interactive) console.log(dim('  not a terminal: the session keeps running detached\n'))
  else if (env.TMUX) await tmux('switch-client', '-t', TMUX)
  else await Bun.spawn(['tmux', 'attach-session', '-t', TMUX], { stdio: ['inherit', 'inherit', 'inherit'] }).exited
  return 0
})
