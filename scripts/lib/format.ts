// Formatting shared by the terminal pipelines, as pure functions.

export function elapsed(ms: number): string {
  if (ms < 1000) return `${ms}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`
  const s = Math.round(ms / 1000)
  return `${Math.floor(s / 60)}m ${String(s % 60).padStart(2, '0')}s`
}

/**
 * The part of an error worth showing: after the last ": " of its last line.
 * PocketBase nests its reasons ("upsert: validation: password: Must be at least
 * 8 character(s)"), and only the last one says what to fix.
 */
export function lastClause(output: string): string {
  const line = output.trim().split('\n').filter(Boolean).at(-1) ?? ''
  const i = line.lastIndexOf(': ')
  return i < 0 ? line : line.slice(i + 2)
}
