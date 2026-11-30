import { expect, test } from 'bun:test';
import type { PromptInfo } from '../src/lib/api';
import { promptTree } from '../src/lib/promptTree';

function prompt(key: string, group: PromptInfo['group'], category?: string, category_label?: string): PromptInfo {
  return { key, title: key, group, category, category_label, hint: '', edited: false, stale: false };
}

test('prompt categories stay navigable without changing prompt addresses', () => {
  const groups = [
    { id: 'in_app', name: 'In-app agents', face: 'eyes' },
    { id: 'skills', name: 'Skills', face: 'book' },
    { id: 'tools', name: 'MCP tools', face: 'tools' },
  ] as const;
  const items = [
    prompt('watcher_wrap', 'in_app', 'Watcher'), prompt('skill/bubble-work', 'skills'),
    prompt('tool/document_edit', 'tools', 'Documents', 'Documentos'),
    prompt('tool/work_open', 'tools', 'Delivery workflows', 'Flujos de entrega'),
    prompt('tool/submit_review', 'tools', 'Delivery workflows', 'Flujos de entrega'),
  ];
  const [agents, skills, tools] = promptTree(items, [...groups], '');
  expect(agents.children?.[0]?.children?.[0]?.id).toBe('watcher_wrap');
  expect(skills.children?.[0]?.id).toBe('skill/bubble-work');
  expect(tools.count).toBe(3);
  expect(tools.children?.[0]?.children?.map((p) => p.id)).toEqual(['tool/work_open', 'tool/submit_review']);
  const [search] = promptTree(items, [...groups], 'documentos');
  expect(search.children?.[0]?.children?.map((p) => p.id)).toEqual(['tool/document_edit']);
});
