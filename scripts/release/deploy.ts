// `just deploy`: publish what is on wip, as a terminal pipeline (Bombshell's
// @clack/prompts; see scripts/lib/cli-pipeline.ts).
//
//   just deploy [version]       ask the version (the commits suggest one), show
//                               what goes out, ask to go, then: push wip, open
//                               (or reuse) the PR wip → main and wait for its
//                               checks. Green: tag the version on the tested
//                               commit, fast-forward main to it, wait for the
//                               release workflow. Red: name the failing steps
//                               and stop; the PR stays open and the next run
//                               reuses it.
//   just deploy yes <version>   the same without asking (no terminal: agents)
//   just deploy plan [version]  read-only: the same guards, the version and
//                               notes, and what the deploy would do on GitHub;
//                               touches nothing but a `git fetch`
//
// A person picks the number. The deploy hands it to CI by pushing the tag
// BEFORE main moves: release.yml then finds HEAD tagged without a release and
// publishes that one (its resume path) instead of counting its own.
//
// `just deploy hotfix start|ship` is scripts/release/hotfix.sh (deploy.sh
// routes it there).
//
// main only ever fast-forwards to wip, so history stays linear and wip never
// diverges from main. The merge happens here, not in GitHub's button: every
// GitHub merge method writes a new commit. What CI then publishes is a
// release (release.yml, a GitHub release, the image), hence the directory.
//
// The version and notes come from version.sh and notes.sh, which CI runs too.
// The plan and the deploy share preflight() and whatGoesOut(), so they cannot
// disagree about whether a deploy would go ahead.
import { tmpdir } from 'node:os'
import { amber, bold, cyan, dim, green, main, type Pipeline, pipeline, run as runCmd } from '../lib/cli-pipeline'
import { type Check, checksLine, clip, currentStep, failedSteps, type Job, runIdOf, sortChecks } from './checks'
import { checkVersion, deployArgs } from './version'
import { elapsed } from '../lib/format'

const run = (...cmd: string[]) => runCmd(cmd)
const git = (...a: string[]) => run('git', ...a)
const ok = async (...cmd: string[]) => (await run(...cmd)).ok

/** gh's JSON, or `fallback` when gh fails or prints nothing parseable. */
async function ghJson<T>(fallback: T, ...args: string[]): Promise<T> {
  const r = await run('gh', ...args)
  try {
    return r.out ? (JSON.parse(r.out) as T) : fallback
  } catch {
    return fallback
  }
}

const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
const short = (sha: string) => sha.slice(0, 7)

// ─── the runner ──────────────────────────────────────────────────────────────

// CI runs where the repository variable RUNS_ON says. On the self-hosted
// runner, a job waits forever if the runner is off, so say so up front.
/** `unknown` when GitHub could not be asked: a failed lookup is not a runner
 *  gone, and must not stop a deploy that is waiting on one. */
async function runner(repo: string): Promise<'github' | 'online' | 'offline' | 'unknown'> {
  // No RUNS_ON variable (the command fails) means GitHub's runners.
  const runsOn = (await run('gh', 'variable', 'get', 'RUNS_ON', '--repo', repo)).out
  if (!runsOn.includes('self-hosted')) return 'github'
  const runners = await ghJson<{ runners: { status: string }[] } | null>(null, 'api', `repos/${repo}/actions/runners`)
  if (!runners) return 'unknown'
  return runners.runners.some((r) => r.status === 'online') ? 'online' : 'offline'
}

async function explainFailure(p: Pipeline, repo: string, runId: string | undefined, link: string) {
  const jobs = runId ? (await ghJson<{ jobs: Job[] }>({ jobs: [] }, 'run', 'view', runId, '--repo', repo, '--json', 'jobs')).jobs : []
  const lines = failedSteps(jobs)
  p.error(lines.length ? lines.join('\n') : link)
}

// ─── shared by the deploy and the plan ───────────────────────────────────────

/** How a guard ends the run: the deploy fails, the plan says it would stop. */
type Stop = (message: string) => never

/** The guards: everything that must hold before anything leaves this machine. */
async function preflight(p: Pipeline, stop: Stop) {
  if (!Bun.which('gh')) stop('gh is not installed')
  if (!(await ok('gh', 'auth', 'status'))) stop('gh is not signed in: gh auth login')
  const branch = (await git('branch', '--show-current')).out
  if (branch !== 'wip') stop(`deploys go from wip; you are on ${branch || 'a detached HEAD'}`)
  if (!(await ok('git', 'diff', '--quiet')) || !(await ok('git', 'diff', '--cached', '--quiet')))
    stop('uncommitted changes: commit or stash them first')

  const { repo, fetched, state } = await p.wait(
    'Reading GitHub and fetching origin',
    async () => {
      const [repo, fetched] = await Promise.all([
        run('gh', 'repo', 'view', '--json', 'nameWithOwner', '-q', '.nameWithOwner').then((r) => r.out),
        // --tags: a version is free only if no tag anywhere has it.
        git('fetch', '-q', '--tags', 'origin'),
      ])
      return { repo, fetched, state: await runner(repo) }
    },
    ({ repo }) => (repo ? repo : { error: 'gh repo view answered nothing' }),
  )
  if (!repo) stop('could not tell which GitHub repository this is')
  if (!fetched.ok) stop(`git fetch failed: ${fetched.err}`)

  if (!(await ok('git', 'merge-base', '--is-ancestor', 'origin/main', 'HEAD')))
    stop('main has commits wip lacks: git merge origin/main (or merge the open main → wip PR) first')
  if ((await ok('git', 'rev-parse', '-q', '--verify', 'origin/wip')) && !(await ok('git', 'merge-base', '--is-ancestor', 'origin/wip', 'HEAD')))
    stop('origin/wip has commits this wip lacks: git pull first')
  const sha = (await git('rev-parse', 'HEAD')).out
  const main = (await git('rev-parse', 'origin/main')).out
  if (sha === main) stop('main is already at wip: nothing to deploy')
  p.ok(`wip at ${bold(short(sha))} · clean · contains origin/main`)

  if (state === 'offline') stop('the self-hosted runner is offline: start it on reko-3, or delete the RUNS_ON variable to use GitHub’s runners')
  p.ok(state === 'online' ? 'CI on the self-hosted runner, online'
    : state === 'unknown' ? 'CI on the self-hosted runner (GitHub did not say whether it is online)'
    : 'CI on GitHub’s runners')
  return { repo, sha, main }
}

/**
 * The version, how much goes into it, and its notes (all of them, or the first
 * `maxLines`). The version is `given`, or typed when `ask`; otherwise (the
 * plan) the commits' suggestion stands in for it.
 */
async function whatGoesOut(p: Pipeline, stop: Stop, o: { given?: string; ask: boolean; maxLines?: number }) {
  const suggested = (await run('scripts/release/version.sh')).out
  if (!suggested) stop('nothing to deploy: no feat, fix or perf commit since the last tag')
  const last = (await git('describe', '--tags', '--abbrev=0', '--match', 'v[0-9]*.[0-9]*.[0-9]*')).out || undefined
  const taken = (await git('tag', '--list', 'v*')).out.split('\n').filter(Boolean)
  const count = (await git('rev-list', '--count', last ? `${last}..HEAD` : 'HEAD')).out
  p.ok(`${count} commit${count === '1' ? '' : 's'} since ${last ?? 'the start'}  ${dim(`the commits suggest ${suggested}`)}`)

  const why = (v: string) => {
    const c = checkVersion(v, last, taken)
    return 'error' in c ? c.error : undefined
  }
  let next = suggested
  if (o.given) {
    const c = checkVersion(o.given, last, taken)
    if ('error' in c) stop(c.error)
    next = c.tag
  } else if (o.ask) {
    const typed = await p.ask('Version', suggested, why, 'just deploy yes <version>')
    next = (checkVersion(typed, last, taken) as { tag: string }).tag
  }
  p.ok(`${cyan(bold(next))}${o.given || o.ask ? '' : `  ${dim('a suggestion: the deploy asks for the version')}`}`)

  const notes = (await run('env', `RELEASE_VERSION=${next}`, 'scripts/release/notes.sh')).out
  if (o.maxLines === undefined) p.line(notes)
  else {
    const { lines, more } = clip(notes, o.maxLines)
    p.line(dim([...lines, ...(more ? [`… ${more} more lines: just deploy plan`] : [])].join('\n')))
  }
  return { next, notes }
}

type OpenPr = { number: number; url: string; headRefOid: string }
const openPr = async (repo: string) =>
  (await ghJson<OpenPr[]>([], 'pr', 'list', '--repo', repo, '--head', 'wip', '--base', 'main', '--state', 'open', '--json', 'number,url,headRefOid'))[0]

// ─── plan ────────────────────────────────────────────────────────────────────

async function plan(version?: string) {
  const p = pipeline('Bubble Work · deploy plan', { steps: 3, subtitle: 'touches nothing' })
  const stop: Stop = (m) => p.fail(`the deploy would stop here: ${m}`)

  p.step('Preflight')
  const { repo, sha, main } = await preflight(p, stop)

  p.step('What goes out')
  const { next } = await whatGoesOut(p, stop, { given: version, ask: false })

  p.step('What the deploy would do')
  const originWip = (await git('rev-parse', '-q', '--verify', 'origin/wip')).out
  p.info(
    originWip === sha
      ? `wip is already pushed at ${bold(short(sha))}`
      : `push wip ${bold(short(sha))}  ${dim(originWip ? `origin/wip is at ${short(originWip)}` : 'origin has no wip yet')}`,
  )

  const pr = await openPr(repo)
  if (!pr) p.info(`open the PR "release ${next}"  ${dim('wip → main, body from the notes')}`)
  else {
    p.info(`reuse PR #${pr.number}, retitled "release ${next}"  ${dim(pr.url)}`)
    if (pr.headRefOid !== sha) p.info(dim(`its checks run again for ${short(sha)} (they last ran on ${short(pr.headRefOid)})`))
    else {
      const c = sortChecks(await ghJson<Check[]>([], 'pr', 'checks', String(pr.number), '--repo', repo, '--json', 'bucket,name,link'))
      if (c.failed.length) p.warn(`its checks are red for ${short(sha)}: ${c.failed.map((x) => x.name).join(', ')}; the deploy would stop there`)
      else if (c.pending.length || c.passed.length) p.info(`its checks for ${short(sha)}: ${checksLine(c)}`)
      else p.info(dim(`no check has started on ${short(sha)} yet`))
    }
  }
  p.info(`wait for the checks, tag ${bold(next)} on ${short(sha)}, then fast-forward main ${short(main)} → ${bold(short(sha))}`)
  p.info(`release.yml: finds ${next} on main and publishes it: the GitHub release, the binaries, and the image :${next} and :stable`)

  p.done([version ? `just deploy ${next}` : 'just deploy'], green('Nothing touched'))
}

// ─── deploy ──────────────────────────────────────────────────────────────────

async function deploy(yes: boolean, version?: string) {
  const p = pipeline('Bubble Work · deploy', { steps: 5, subtitle: 'wip → main' })

  // 1. Guards: stop before anything leaves this machine.
  p.step('Preflight')
  const { repo, sha } = await preflight(p, p.fail)

  // 2. The version, what goes out, and the go-ahead.
  p.step('What goes out')
  const { next, notes } = await whatGoesOut(p, p.fail, { given: version, ask: !version, maxLines: 24 })
  if (!yes && !(await p.confirm(`Publish ${next}? This pushes wip, opens the PR to main, and tags ${next} and fast-forwards main when it is green`, `just deploy yes ${next}`)))
    p.stop('Nothing published')

  // 3. The pull request.
  p.step('Pull request')
  const pushed = await p.wait('Pushing wip', () => git('push', '-q', 'origin', 'HEAD:refs/heads/wip'), (r) =>
    r.ok ? `wip pushed at ${short(sha)}` : { error: 'push refused' },
  )
  if (!pushed.ok) p.fail(pushed.err || 'git push origin wip failed')

  const title = `release ${next}`
  const open = await openPr(repo)
  let pr: string
  if (open) {
    pr = String(open.number)
    const edited = await run('gh', 'pr', 'edit', pr, '--repo', repo, '--title', title, '--body', notes)
    if (!edited.ok) p.fail(`could not update PR #${pr}: ${edited.err}`)
    p.ok(`PR #${pr} reused  ${dim(open.url)}`)
  } else {
    const created = await run('gh', 'pr', 'create', '--repo', repo, '--base', 'main', '--head', 'wip', '--title', title, '--body', notes)
    if (!created.ok) p.fail(`could not open the PR: ${created.err}`)
    pr = created.out.split('/').at(-1) ?? ''
    p.ok(`PR #${pr} opened  ${dim(created.out)}`)
  }

  // 4. Wait for green or red. No time limit: the checks take as long as they
  // take (the race tests alone may run an hour). It stops only on a failed or
  // cancelled check, or the self-hosted runner gone offline.
  p.step('Checks')
  const checksUrl = `https://github.com/${repo}/pull/${pr}/checks`
  type Outcome = { kind: 'green'; passed: number } | { kind: 'red'; failed: Check[] } | { kind: 'stuck'; why: string }
  const outcome = await p.wait<Outcome>(
    `Waiting for the checks on PR #${pr}`,
    async (update) => {
      const start = Date.now()
      for (;;) {
        const secs = (Date.now() - start) / 1000
        // Until GitHub has seen the push, the PR still reports the previous head.
        const head = (await run('gh', 'pr', 'view', pr, '--repo', repo, '--json', 'headRefOid', '-q', '.headRefOid')).out
        const checks = head === sha ? await ghJson<Check[]>([], 'pr', 'checks', pr, '--repo', repo, '--json', 'bucket,name,link') : []
        const took = elapsed(Date.now() - start)
        if (!checks.length) {
          update(`Waiting for GitHub to start the checks on PR #${pr} · ${took}`)
        } else {
          const c = sortChecks(checks)
          if (c.failed.length) return { kind: 'red', failed: c.failed }
          if (!c.pending.length) return { kind: 'green', passed: c.passed.length }
          update(`PR #${pr} · ${checksLine(c)} · ${took}`)
        }
        if (secs > 60 && (await runner(repo)) === 'offline')
          return { kind: 'stuck', why: `the self-hosted runner went offline; PR #${pr} stays open: ${checksUrl}` }
        await sleep(10_000)
      }
    },
    (o) => (o.kind === 'green' ? green(`${o.passed} checks green`) : { error: o.kind === 'red' ? 'red' : 'stuck' }),
  )
  if (outcome.kind === 'stuck') p.fail(outcome.why)
  if (outcome.kind === 'red') {
    for (const c of outcome.failed) await explainFailure(p, repo, runIdOf(c.link), c.link)
    p.fail(`fix it on wip and run just deploy again; PR #${pr} stays open`)
  }

  // 5. Tag, fast-forward main, then wait for the release.
  p.step('Release')
  // The tag goes first: once main moves, release.yml counts the version itself
  // unless HEAD already carries one.
  const notesFile = `${tmpdir()}/bubble-work-deploy-${next}.md`
  await Bun.write(notesFile, notes)
  const tagged = await git('tag', '-a', next, '-F', notesFile, sha)
  if (!tagged.ok) p.fail(`could not tag ${next}: ${tagged.err}`)
  const pushedTag = await git('push', '-q', 'origin', `refs/tags/${next}`)
  if (!pushedTag.ok) {
    await git('tag', '-d', next)
    p.fail(`could not push the tag ${next}: ${pushedTag.err}`)
  }
  // A plain push: refused unless it is a fast-forward. GitHub then marks the
  // PR as merged on its own.
  const ff = await git('push', '-q', 'origin', `${sha}:refs/heads/main`)
  if (!ff.ok) {
    // Take the tag back, or the next deploy would find the number taken.
    await git('push', '-q', 'origin', `:refs/tags/${next}`)
    await git('tag', '-d', next)
    p.fail(`could not fast-forward main to ${short(sha)}, so ${next} is untagged again: ${ff.err}`)
  }
  p.ok(`${bold(next)} tagged · main is at ${bold(short(sha))}  ${dim(`PR #${pr} merged`)}`)

  type Wf = { status: string; conclusion: string; jobs: Job[] }
  const result = await p.wait<{ runId?: string; wf?: Wf }>(
    'Waiting for the release workflow to start',
    async (update) => {
      // No time limit here either: it waits for release.yml to start and to
      // end, and stops early only if the self-hosted runner goes offline.
      const start = Date.now()
      let runId: string | undefined
      while (!runId) {
        const runs = await ghJson<{ databaseId: number }[]>([], 'run', 'list', '--repo', repo, '--workflow', 'release.yml', '--commit', sha, '--json', 'databaseId')
        runId = runs[0] ? String(runs[0].databaseId) : undefined
        if (runId) break
        if (Date.now() - start > 60_000 && (await runner(repo)) === 'offline') return {}
        update(`Waiting for the release workflow to start · ${elapsed(Date.now() - start)}`)
        await sleep(5000)
      }
      for (;;) {
        const wf = await ghJson<Wf | undefined>(undefined, 'run', 'view', runId, '--repo', repo, '--json', 'status,conclusion,jobs')
        if (wf?.status === 'completed') return { runId, wf }
        const now = wf ? currentStep(wf.jobs) : undefined
        update(`release.yml · ${now ?? 'queued'} · ${elapsed(Date.now() - start)}`)
        await sleep(10_000)
      }
    },
    ({ runId, wf }) => (!runId ? { error: 'no release run started' } : wf?.conclusion === 'success' ? green('release.yml passed') : { error: `release.yml ${wf?.conclusion}` }),
  )
  if (!result.runId) p.fail(`main moved but the self-hosted runner went offline before release.yml started: https://github.com/${repo}/actions`)
  if (result.wf?.conclusion !== 'success') {
    p.error(failedSteps(result.wf?.jobs ?? []).join('\n') || `https://github.com/${repo}/actions/runs/${result.runId}`)
    p.fail(`main is at ${short(sha)} and ${next} is not published; fix forward on wip and run just deploy again`)
  }

  const url = (await run('gh', 'release', 'view', next, '--repo', repo, '--json', 'url', '-q', '.url')).out
  p.done(url ? [url] : [], green(`Released ${bold(next)}`))
}

// ─── the door ────────────────────────────────────────────────────────────────

await main(async () => {
  const a = deployArgs(process.argv.slice(2))
  if (!a) {
    console.error('usage: just deploy [version] | yes <version> | plan [version] | hotfix start|ship')
    return 2
  }
  return a.mode === 'plan' ? plan(a.version) : deploy(a.yes, a.version)
})
