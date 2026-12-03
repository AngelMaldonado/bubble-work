// The version a person types at `just deploy`, and the deploy's words, as pure
// functions. version.sh still reads the commits, but only to suggest a number.

export type Semver = [number, number, number]

/** `2.0.1` or `v2.0.1`; anything else is not a version. */
export function parseVersion(s: string): Semver | undefined {
  const m = /^v?(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/.exec(s.trim())
  return m ? [Number(m[1]), Number(m[2]), Number(m[3])] : undefined
}

export const tagOf = (v: Semver) => `v${v.join('.')}`

export function compare(a: Semver, b: Semver): number {
  return a[0] - b[0] || a[1] - b[1] || a[2] - b[2]
}

/**
 * The tag a typed version names, or why it cannot be used: it must read as
 * X.Y.Z, come after the last release, and not be tagged already.
 */
export function checkVersion(input: string, last: string | undefined, taken: Iterable<string>): { tag: string } | { error: string } {
  const v = parseVersion(input)
  if (!v) return { error: 'a version reads X.Y.Z, like 2.0.1' }
  const tag = tagOf(v)
  if (new Set(taken).has(tag)) return { error: `${tag} is already tagged` }
  const prev = last ? parseVersion(last) : undefined
  if (prev && compare(v, prev) <= 0) return { error: `${tag} does not come after ${last}` }
  return { tag }
}

export type DeployArgs = { mode: 'deploy' | 'plan'; yes: boolean; version?: string }

/** `just deploy [plan | yes] [version]`, in any order; undefined when it is not that. */
export function deployArgs(argv: string[]): DeployArgs | undefined {
  const out: DeployArgs = { mode: 'deploy', yes: false }
  for (const a of argv) {
    if (a === 'plan' && out.mode === 'deploy' && !out.yes) out.mode = 'plan'
    else if (a === 'yes' && out.mode === 'deploy' && !out.yes) out.yes = true
    else if (parseVersion(a) && !out.version) out.version = a
    else return undefined
  }
  return out
}
