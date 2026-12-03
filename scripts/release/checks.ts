// What `just deploy` reads from GitHub, as pure functions: no gh, no terminal.

export function elapsed(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  const s = Math.round(ms / 1000)
  return `${Math.floor(s / 60)}m ${String(s % 60).padStart(2, '0')}s`
}

/** One row of `gh pr checks --json bucket,name,link`. */
export type Check = { bucket: string; name: string; link: string }

export type Checks = {
  passed: Check[]
  pending: Check[]
  /** Failed or cancelled: either one stops the release. */
  failed: Check[]
}

export function sortChecks(checks: Check[]): Checks {
  return {
    passed: checks.filter((c) => c.bucket === 'pass' || c.bucket === 'skipping'),
    pending: checks.filter((c) => c.bucket === 'pending'),
    failed: checks.filter((c) => c.bucket === 'fail' || c.bucket === 'cancel'),
  }
}

/** "2 passed · 1 running: check" for the spinner. */
export function checksLine(c: Checks): string {
  const parts = [`${c.passed.length} passed`]
  if (c.pending.length) parts.push(`${c.pending.length} running: ${c.pending.map((x) => x.name).join(', ')}`)
  return parts.join(' · ')
}

/** The workflow run a check link points at, if it is an Actions run. */
export function runIdOf(link: string): string | undefined {
  return /\/runs\/(\d+)/.exec(link)?.[1]
}

/** One job of `gh run view <id> --json jobs`. */
export type Job = {
  name: string
  url: string
  status?: string
  conclusion: string
  steps?: { name: string; status?: string; conclusion: string }[]
}

/** "job › step" for every failing step, and the job's link. */
export function failedSteps(jobs: Job[]): string[] {
  return jobs
    .filter((j) => j.conclusion === 'failure')
    .flatMap((j) => [
      ...(j.steps ?? []).filter((s) => s.conclusion === 'failure').map((s) => `${j.name} › ${s.name}`),
      j.url,
    ])
}

/** "job › step" for what a running workflow is doing now, for the spinner. */
export function currentStep(jobs: Job[]): string | undefined {
  const job = jobs.find((j) => j.status === 'in_progress')
  if (!job) return undefined
  const step = job.steps?.find((s) => s.status === 'in_progress')
  return step ? `${job.name} › ${step.name}` : job.name
}

/** At most `max` lines of `text`, and how many were left out. */
export function clip(text: string, max: number): { lines: string[]; more: number } {
  const all = text.trimEnd().split('\n')
  return { lines: all.slice(0, max), more: Math.max(0, all.length - max) }
}
