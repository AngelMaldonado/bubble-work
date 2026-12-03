import { expect, test } from 'bun:test'
import { checkVersion, deployArgs, parseVersion } from './version'

test('a version reads X.Y.Z, with or without the v', () => {
  expect(parseVersion('2.0.1')).toEqual([2, 0, 1])
  expect(parseVersion(' v10.2.0 ')).toEqual([10, 2, 0])
  for (const bad of ['2.0', 'v2.0.1-rc.1', '02.0.1', 'latest', '']) expect(parseVersion(bad)).toBeUndefined()
})

test('the typed version must come after the last release and be free', () => {
  expect(checkVersion('2.0.1', 'v2.0.0', [])).toEqual({ tag: 'v2.0.1' })
  expect(checkVersion('v3.0.0', 'v2.9.9', [])).toEqual({ tag: 'v3.0.0' })
  expect(checkVersion('2.0.0', 'v2.0.0', [])).toEqual({ error: 'v2.0.0 does not come after v2.0.0' })
  expect(checkVersion('1.9.0', 'v2.0.0', [])).toEqual({ error: 'v1.9.0 does not come after v2.0.0' })
  expect(checkVersion('2.0.1', 'v2.0.0', ['v2.0.1'])).toEqual({ error: 'v2.0.1 is already tagged' })
  expect(checkVersion('two', 'v2.0.0', [])).toEqual({ error: 'a version reads X.Y.Z, like 2.0.1' })
  expect(checkVersion('1.0.0', undefined, [])).toEqual({ tag: 'v1.0.0' })
})

test('just deploy [plan | yes] [version], in any order', () => {
  expect(deployArgs([])).toEqual({ mode: 'deploy', yes: false })
  expect(deployArgs(['yes', '2.0.1'])).toEqual({ mode: 'deploy', yes: true, version: '2.0.1' })
  expect(deployArgs(['v2.0.1', 'yes'])).toEqual({ mode: 'deploy', yes: true, version: 'v2.0.1' })
  expect(deployArgs(['plan', '2.0.1'])).toEqual({ mode: 'plan', yes: false, version: '2.0.1' })
  for (const bad of [['plan', 'yes'], ['yes', 'yes'], ['2.0.1', '2.0.2'], ['preview'], ['2.0']]) expect(deployArgs(bad)).toBeUndefined()
})
