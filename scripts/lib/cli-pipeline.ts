// Terminal pipelines with Bombshell's @clack/prompts: an intro, numbered steps
// that report how long each took, ✔/▲/✗ lines, a confirm that refuses to guess
// without a terminal, and an outro that says what to do next. The same shape
// as asterion's `just deploy` and taxi's `just release`; used by `just dev` and
// `just deploy`.
//
//   await main(async () => {
//     const p = pipeline('Release', { steps: 3 })
//     p.step('Pull request')
//     p.ok('#42  wip → main')
//     if (!(await p.confirm('Publish?'))) p.stop('Nothing published')
//     p.done(['https://github.com/…'])
//   })
//
// Failing (p.fail) and declining (p.stop) end the run by throwing PipelineExit,
// which main() turns into the exit code.
import { styleText } from 'node:util'
import { cancel, confirm, intro, isCancel, log, outro, spinner, taskLog, text } from '@clack/prompts'
import { elapsed } from './format'

export type Run = { ok: boolean; out: string; err: string }

/** A command's exit and output, both streams captured and trimmed. */
export async function run(cmd: string[], env?: Record<string, string>): Promise<Run> {
  const p = Bun.spawn(cmd, { stdout: 'pipe', stderr: 'pipe', env: { ...process.env, ...env } })
  const [code, out, err] = await Promise.all([p.exited, new Response(p.stdout).text(), new Response(p.stderr).text()])
  return { ok: code === 0, out: out.trim(), err: err.trim() }
}

export const dim = (t: string) => styleText('dim', t)
export const bold = (t: string) => styleText('bold', t)
export const red = (t: string) => styleText('red', t)
export const amber = (t: string) => styleText('yellow', t)
export const green = (t: string) => styleText('green', t)
export const cyan = (t: string) => styleText('cyan', t)

export const interactive = Boolean(process.stdin.isTTY && process.stdout.isTTY)

export class PipelineExit extends Error {
  constructor(readonly code: number) {
    super(`exit ${code}`)
  }
}

export function pipeline(title: string, opts: { steps?: number; subtitle?: string } = {}) {
  const started = Date.now()
  let n = 0
  let stepStarted = 0
  intro(opts.subtitle ? `${bold(title)} ${dim('·')} ${opts.subtitle}` : bold(title))

  const closeStep = () => {
    if (n > 0 && stepStarted) log.message(dim(elapsed(Date.now() - stepStarted)), { symbol: dim('│') })
    stepStarted = 0
  }
  const total = () => dim(`${elapsed(Date.now() - started)} in total`)

  function fail(message: string): never {
    closeStep()
    log.error(red(message))
    cancel(total())
    throw new PipelineExit(1)
  }
  function stop(message: string): never {
    closeStep()
    cancel(`${message}  ${total()}`)
    throw new PipelineExit(0)
  }

  return {
    step(name: string) {
      closeStep()
      n++
      stepStarted = Date.now()
      log.step(bold(opts.steps ? `${n}/${opts.steps} · ${name}` : name))
    },
    ok: (t: string) => log.success(t),
    warn: (t: string) => log.warn(amber(t)),
    /** A ✗ line that does not end the run (p.fail does). */
    error: (t: string) => log.error(red(t)),
    info: (t: string) => log.info(t),
    /** Plain lines under the guide bar (multi-line text keeps its layout). */
    line: (t: string) => log.message(t, { symbol: dim('│') }),
    fail,
    stop,
    /** The end of a successful run: what to do next, one line per entry. */
    done(next: string[] = [], message?: string) {
      closeStep()
      const body = [message ?? green('Done'), ...next.map((l) => `${dim('›')} ${l}`)].join('\n   ')
      outro(`${body}\n   ${total()}`)
    },

    /** Without a terminal it fails, naming `orElse`: the word that answers yes up front. */
    async confirm(message: string, orElse: string): Promise<boolean> {
      if (!interactive) fail(`no terminal to ask "${message}" in: run ${orElse}`)
      const r = await confirm({ message, initialValue: false })
      if (isCancel(r)) stop('Cancelled')
      return r
    },

    /** A line of text, prefilled with `initial`; `check` says why an answer will not do. */
    async ask(message: string, initial: string, check: (v: string) => string | undefined, orElse: string): Promise<string> {
      if (!interactive) fail(`no terminal to ask "${message}" in: run ${orElse}`)
      const r = await text({ message, initialValue: initial, validate: (v) => check(v ?? '') })
      if (isCancel(r)) stop('Cancelled')
      return r.trim()
    },

    /**
     * Runs a command with its output scrolling in a task log: folded away on
     * success, kept on failure. Without a terminal nothing scrolls; the output
     * is printed only if it fails.
     */
    async stream(title: string, cmd: string[], o: { success?: string; failure?: string } = {}): Promise<{ ok: boolean; output: string }> {
      // No duration on its result line: the step that runs it reports one.
      const t = interactive ? taskLog({ title, retainLog: true }) : undefined
      if (!t) log.info(title)
      const proc = Bun.spawn(cmd, { stdout: 'pipe', stderr: 'pipe', env: process.env })
      let output = ''
      const pump = async (s: ReadableStream<Uint8Array>) => {
        const decoder = new TextDecoder()
        let buffered = ''
        for await (const chunk of s) {
          buffered += decoder.decode(chunk, { stream: true })
          const lines = buffered.split('\n')
          buffered = lines.pop() ?? ''
          for (const l of lines) {
            output += `${l}\n`
            t?.message(l)
          }
        }
        if (buffered) {
          output += buffered
          t?.message(buffered)
        }
      }
      await Promise.all([pump(proc.stdout), pump(proc.stderr)])
      const ok = (await proc.exited) === 0
      const end = ok ? (o.success ?? title) : (o.failure ?? `${title} failed`)
      if (t) {
        if (ok) t.success(end)
        else t.error(end)
      } else if (ok) log.success(end)
      else {
        log.message(output.trimEnd(), { symbol: dim('│') })
        log.error(red(end))
      }
      return { ok, output }
    },

    /**
     * A spinner with an elapsed timer around `work`. `done` names the result:
     * a string ends it ◇, `{ error }` ends it ▲ (the caller decides what next).
     */
    async wait<T>(
      message: string,
      work: (update: (m: string) => void) => Promise<T>,
      done: (r: T) => string | { error: string },
    ): Promise<T> {
      // Without a terminal (agents, CI logs) a spinner prints every frame:
      // say what is being waited for, then how it ended.
      if (!interactive) {
        const t0 = Date.now()
        log.info(message)
        const r = await work(() => {})
        const end = done(r)
        const took = dim(elapsed(Date.now() - t0))
        if (typeof end === 'string') log.success(`${end} ${took}`)
        else log.warn(amber(`${end.error} ${took}`))
        return r
      }
      const s = spinner({ indicator: 'timer' })
      s.start(message)
      try {
        const r = await work((m) => s.message(m))
        const end = done(r)
        if (typeof end === 'string') s.stop(end)
        else s.error(end.error)
        return r
      } catch (e) {
        s.error(message) // what failed; the caller or main() says why
        throw e
      }
    },
  }
}

export type Pipeline = ReturnType<typeof pipeline>

/** Runs a pipeline and exits with its code; an unexpected error ends it red. */
export async function main(run: () => Promise<unknown>): Promise<never> {
  try {
    const code = await run()
    process.exit(typeof code === 'number' ? code : 0)
  } catch (e) {
    if (e instanceof PipelineExit) process.exit(e.code)
    log.error(red((e as Error).message))
    cancel(dim('stopped'))
    process.exit(1)
  }
}
