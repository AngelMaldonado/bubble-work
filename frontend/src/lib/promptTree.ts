import type { TreeNode } from '../components/SideTree.svelte';
import type { PromptInfo } from './api';

type PromptGroup = { id: PromptInfo['group']; name: string; face: string };

const faces: Record<string, string> = {
  agents_orientation: 'book', agents_guide: 'book', agents_guide_work: 'book', agents_guide_lean: 'book',
  agents_reference: 'book', markdown: 'document',
  connect: 'robot', grill: 'brain', ephemeral_markdown: 'document',
};
const agentFaces: Record<string, string> = {
  Dumper: 'dumper-asleep', Watcher: 'watcher-asleep', 'Grill Me': 'brain', Editing: 'document',
};

export function promptTree(list: PromptInfo[], groups: PromptGroup[], search: string): TreeNode[] {
  const query = search.trim().toLowerCase();
  const shown = list.filter((p) =>
    !query || [p.title, p.key, p.category_label, p.category].some((s) => s?.toLowerCase().includes(query)),
  );
  return groups.flatMap((group) => {
    const items = shown.filter((p) => p.group === group.id);
    if (!items.length) return [];
    const children: TreeNode[] = [];
    const byCategory = new Map<string, TreeNode>();
    for (const p of items) {
      const leaf: TreeNode = {
        id: p.key,
        name: p.title,
        face: p.group === 'agentes' ? (p.key.endsWith('planner') ? 'map' : 'tools')
          : p.group === 'tools' ? 'link' : p.group === 'skills' ? 'book' : (faces[p.key] ?? 'prompt'),
        mono: p.group === 'tools',
        dot: p.stale ? 'warn' : p.edited && p.group !== 'agentes' ? 'on' : undefined,
      };
      if (!p.category) {
        children.push(leaf);
        continue;
      }
      if (!byCategory.has(p.category)) {
        byCategory.set(p.category, {
          id: `category:${group.id}:${p.category}`,
          name: p.category_label ?? p.category,
          face: group.id === 'in_app' ? agentFaces[p.category] : undefined,
          children: [],
        });
      }
      byCategory.get(p.category)!.children!.push(leaf);
    }
    const categories = [...byCategory.entries()].sort(([a, av], [b, bv]) =>
      a === 'Delivery workflows' ? -1 : b === 'Delivery workflows' ? 1 : av.name.localeCompare(bv.name),
    );
    return [{ id: `group:${group.id}`, name: group.name, face: group.face, count: items.length,
      children: [...children, ...categories.map(([, node]) => node)] }];
  });
}
