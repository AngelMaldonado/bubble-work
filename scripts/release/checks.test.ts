import { describe, expect, test } from 'bun:test'
import { checksLine, clip, currentStep, elapsed, failedSteps, runIdOf, sortChecks } from './checks'

describe('sortChecks', () => {
  test('a cancelled check stops the release like a failed one; a skipped one passes', () => {
    const c = sortChecks([
      { bucket: 'pass', name: 'a', link: '' },
      { bucket: 'skipping', name: 'b', link: '' },
      { bucket: 'pending', name: 'c', link: '' },
      { bucket: 'fail', name: 'd', link: '' },
      { bucket: 'cancel', name: 'e', link: '' },
    ])
    expect(c.passed.map((x) => x.name)).toEqual(['a', 'b'])
    expect(c.pending.map((x) => x.name)).toEqual(['c'])
    expect(c.failed.map((x) => x.name)).toEqual(['d', 'e'])
  })

  test('checksLine names what is still running', () => {
    expect(checksLine(sortChecks([{ bucket: 'pass', name: 'a', link: '' }]))).toBe('1 passed')
    expect(checksLine(sortChecks([{ bucket: 'pending', name: 'check', link: '' }]))).toBe('0 passed · 1 running: check')
  })
})

test('runIdOf reads the run from an Actions link, and nothing from another link', () => {
  expect(runIdOf('https://github.com/o/r/actions/runs/123456/job/789')).toBe('123456')
  expect(runIdOf('https://example.com/status')).toBeUndefined()
})

test('failedSteps names each failing step and the job link', () => {
  expect(
    failedSteps([
      { name: 'ok', url: 'u0', conclusion: 'success', steps: [] },
      {
        name: 'check',
        url: 'u1',
        conclusion: 'failure',
        steps: [
          { name: 'setup', conclusion: 'success' },
          { name: 'Run scripts/check.sh all', conclusion: 'failure' },
        ],
      },
    ]),
  ).toEqual(['check › Run scripts/check.sh all', 'u1'])
})

test('currentStep is the running step of the running job', () => {
  expect(
    currentStep([
      { name: 'bubblebar', url: '', status: 'completed', conclusion: 'success' },
      {
        name: 'release',
        url: '',
        status: 'in_progress',
        conclusion: '',
        steps: [
          { name: 'checkout', status: 'completed', conclusion: 'success' },
          { name: 'build', status: 'in_progress', conclusion: '' },
        ],
      },
    ]),
  ).toBe('release › build')
  expect(currentStep([])).toBeUndefined()
})

test('clip keeps the first lines and counts the rest', () => {
  expect(clip('a\nb\nc\n', 2)).toEqual({ lines: ['a', 'b'], more: 1 })
  expect(clip('a', 5)).toEqual({ lines: ['a'], more: 0 })
})

test('elapsed', () => {
  expect(elapsed(450)).toBe('450ms')
  expect(elapsed(12_300)).toBe('12.3s')
  expect(elapsed(125_000)).toBe('2m 05s')
})
