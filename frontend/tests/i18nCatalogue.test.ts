import { expect, test } from 'bun:test';
import { readdirSync } from 'node:fs';
import { join } from 'node:path';

// The Spanish catalogue is split by area and merged by key. The same English
// text translated two ways in two files would silently lose one: make the
// English keys distinct instead.
test('no English key has two different Spanish translations', async () => {
  const dir = join(import.meta.dir, '../src/lib/i18n/es');
  const seen = new Map<string, { value: string; file: string }>();
  const conflicts: string[] = [];
  for (const file of readdirSync(dir).filter((f) => f.endsWith('.ts'))) {
    const mod = (await import(join(dir, file))) as { default: Record<string, string> };
    for (const [k, v] of Object.entries(mod.default)) {
      const prev = seen.get(k);
      if (prev && prev.value !== v) conflicts.push(`${k}: ${prev.file} «${prev.value}» vs ${file} «${v}»`);
      else seen.set(k, { value: v, file });
    }
  }
  expect(conflicts).toEqual([]);
});
