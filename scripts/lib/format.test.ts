import { expect, test } from 'bun:test'
import { elapsed, lastClause } from './format'

test('elapsed', () => {
  expect(elapsed(450)).toBe('450ms')
  expect(elapsed(12_300)).toBe('12.3s')
  expect(elapsed(125_000)).toBe('2m 05s')
})

test('lastClause keeps what to fix, from the last line', () => {
  expect(lastClause('Error: upsert: password: Must be at least 8 character(s).\n')).toBe('Must be at least 8 character(s).')
  expect(lastClause('noise\nplain failure')).toBe('plain failure')
  expect(lastClause('')).toBe('')
})
