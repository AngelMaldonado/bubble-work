<script lang="ts" module>
  import type { Component } from 'svelte';

  export type TreeNode = {
    id: string;
    name: string;
    /** A lucide component, not an emoji: the emoji alphabet belongs to the
        lifecycle, and spending it on furniture makes the signal harder to see. */
    icon?: Component<{ class?: string }>;
    /** or one of the house 3D icons (`Icon`), always in colour */
    face?: string;
    /** the name in monospace: identifiers, not titles */
    mono?: boolean;
    /** a dot at the end of the row: edited, outdated… */
    dot?: 'on' | 'warn';
    /** Shown right-aligned on the row: a relation type, a count, a hint. */
    badge?: string;
    /** How much was written in this file within the window. Two numbers, not
     *  one: «+120 −4» and «+124 −8» are two different afternoons. */
    churn?: { added: number; removed: number };
    href?: string;
    external?: boolean;
    /** Overrides the child count on a branch — a section with an add form still
        reports how many real things are in it. */
    count?: number;
    children?: TreeNode[];
  };
</script>

<script lang="ts">
  // The sidebar's contents, as a real tree.
  //
  // Skeleton's TreeView over Zag: arrow keys, typeahead, expand/collapse state
  // and the aria wiring come with it. A list of hand-rolled buttons looks the
  // same and is not the same — a keyboard reaches every node here, and the same
  // component will render the workspace's docs/ wiki without a second design.
  import { TreeView } from '@skeletonlabs/skeleton-svelte';
  import { collection as treeCollection } from '@zag-js/tree-view';
  import type { Snippet } from 'svelte';
  import Icon from './Icon.svelte';
  import { t } from '../lib/i18n';

  let {
    nodes,
    selected = '',
    defaultCollapsed = [],
    expandAll = false,
    onselect,
    branchActions,
    itemActions,
  }: {
    nodes: TreeNode[];
    /** the selected node's id, when the caller knows it (the address) */
    selected?: string;
    defaultCollapsed?: string[];
    expandAll?: boolean;
    onselect?: (node: TreeNode) => void;
    /** Rendered at the right of a branch's row — the section's "+" button. */
    branchActions?: Snippet<[TreeNode]>;
    /** Rendered at the right of a leaf's row — the row's "×" button. */
    itemActions?: Snippet<[TreeNode]>;
  } = $props();

  // `nodeToValue` is not optional in practice: the default reads `node.value`,
  // which none of these have, so every node would answer '' and share one
  // expansion and one selection with all the others.
  const coll = $derived(
    treeCollection<TreeNode>({
      nodeToValue: (n) => n.id,
      nodeToString: (n) => n.name,
      rootNode: { id: 'ROOT', name: '', children: nodes },
    }),
  );

  // Store manual changes rather than a snapshot of the open branches so that
  // branches that arrive later still follow their default.
  let overrides = $state<Record<string, boolean>>({});
  const branches = $derived(collectBranches(nodes));
  const expanded = $derived(branches.filter((id) => expandAll || (overrides[id] ?? !defaultCollapsed.includes(id))));
  function setExpanded(next: string[]) {
    if (expandAll) return;
    for (const id of branches) {
      const open = next.includes(id);
      if (open !== expanded.includes(id)) overrides[id] = open;
    }
  }
  function collectBranches(list: TreeNode[]): string[] {
    return list.flatMap((n) => (n.children?.length ? [n.id, ...collectBranches(n.children)] : []));
  }

  function open(node: TreeNode) {
    if (node.href && node.external) window.open(node.href, '_blank', 'noopener');
    else if (node.href) location.hash = node.href.replace(/^#/, '');
    onselect?.(node);
  }
</script>

{#snippet treeNode({ node, indexPath }: { node: TreeNode; indexPath: number[] })}
  <TreeView.NodeProvider value={{ node, indexPath }}>
    {#if node.children?.length}
      <TreeView.Branch>
        <TreeView.BranchControl>
          <TreeView.BranchIndicator>›</TreeView.BranchIndicator>
          <TreeView.BranchText>
            {#if node.face}<Icon of={node.face} tint />{:else if node.icon}{@const Lucide = node.icon}<Lucide class="size-4 shrink-0" />{/if}
            <span class="node-name">{node.name}</span>
          </TreeView.BranchText>
          <!-- The count lives on the branch, so a collapsed section still says
               how much is inside it. Collapsing hides detail, not information. -->
          <span class="count">{node.count ?? node.children.length}</span>
          {#if branchActions}
            <!-- The section's own button must not toggle the section. -->
            <span class="acts" role="none" onclick={(e) => e.stopPropagation()}>
              {@render branchActions(node)}
            </span>
          {/if}
        </TreeView.BranchControl>
        <TreeView.BranchContent>
          <TreeView.BranchIndentGuide />
          {#each node.children as child, i (child.id)}
            {@render treeNode({ node: child, indexPath: [...indexPath, i] })}
          {/each}
        </TreeView.BranchContent>
      </TreeView.Branch>
    {:else}
      <div class="row" class:tile={!!itemActions}>
        <TreeView.Item onclick={() => open(node)} title={node.href ?? node.name}>
          {#if node.face}<Icon of={node.face} tint />{:else if node.icon}{@const Lucide = node.icon}<Lucide class="size-4 shrink-0" />{/if}
          <span class="node-name" class:mono={node.mono}>{node.name}</span>
          {#if node.dot}<span class="dot" class:warn={node.dot === 'warn'}></span>{/if}
          {#if node.churn && (node.churn.added || node.churn.removed)}
            <span class="churn" title={t('in this heat window')}>
              {#if node.churn.added}<span class="plus">+{node.churn.added}</span>{/if}
              {#if node.churn.removed}<span class="minus">−{node.churn.removed}</span>{/if}
            </span>
          {/if}
          {#if node.badge}<span class="badge">{node.badge}</span>{/if}
        </TreeView.Item>
        {#if itemActions}
          <span class="acts">{@render itemActions(node)}</span>
        {/if}
      </div>
    {/if}
  </TreeView.NodeProvider>
{/snippet}

<div class="tree">
<TreeView
  collection={coll}
  selectedValue={selected ? [selected] : undefined}
  expandedValue={expanded}
  onExpandedChange={(e: { expandedValue: string[] }) => setExpanded(e.expandedValue)}>
  <TreeView.Tree>
    {#each nodes as node, i (node.id)}
      {@render treeNode({ node, indexPath: [i] })}
    {/each}
  </TreeView.Tree>
</TreeView>
</div>

<style>
  /* Skeleton ships the whole tree in `skeleton-common`, keyed on `--depth`,
     which Zag sets per node: indentation, the absolutely-positioned indent
     guide, the chevron's rotation, and hover/selected via preset-tonal /
     preset-filled — which read OUR palette, so there is nothing to re-theme.
     Overriding any of it is how the guide became one long line down the page.
     What is left here is only what Skeleton has no opinion about: the count, a
     row's own buttons, and a long name ending in an ellipsis. */
  /* Skeleton's tree root is `align-items: flex-start`, which makes every row as
     wide as its own text instead of as wide as the column — so nothing ever had
     a width to be too long FOR, and the ellipsis never fired. Stretch first. */
  .tree :global([data-part='root']) { align-items: stretch; }
  .tree { min-width: 0; }
  .tree :global([data-part='tree']),
  .tree :global([data-part='branch']),
  .tree :global([data-part='branch-content']) { min-width: 0; }

  /* Then every box between the row and the name has to be allowed to shrink: a
     flex item's default `min-width: auto` is its content, so one un-shrinkable
     ancestor is enough to push the name past the panel's edge. */
  .tree :global([data-part='item']),
  .tree :global([data-part='branch-control']),
  .tree :global([data-part='branch-text']) { min-width: 0; }
  .tree :global([data-part='branch-text']) { flex: 1; }
  /* Not `.label`: Skeleton owns that class (`width: 100%; display: block`). */
  .node-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* Skeleton marks the selected node with `preset-filled` — a solid block of
     ink in a column of quiet rows. The selection is a place you are, not an
     alarm; the same tonal fill hover uses, plus weight, says it. */
  .tree :global([data-part='item'][data-selected]),
  .tree :global([data-part='branch-control'][data-selected]) {
    background: var(--hover);
    color: var(--text);
    font-weight: 600;
  }

  /* The numbers sit at the edge, on the same band as the count — but without a
     background: two pills in a 200px row compete with the name, which is what
     is being read. */
  .churn {
    margin-left: auto;
    flex: none;
    display: flex;
    gap: 0.3rem;
    font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
    font-size: 0.66rem;
    font-variant-numeric: tabular-nums;
  }
  .plus { color: var(--ok, oklch(0.72 0.15 150)); }
  .minus { color: color-mix(in oklab, var(--p1, tomato) 80%, var(--muted)); }
  .churn + .badge { margin-left: 0.3rem; }

  .badge, .count {
    margin-left: auto; flex: none;
    font-size: 0.68rem; color: var(--faint);
    background: var(--hover); border-radius: 999px; padding: 0 0.4rem;
  }
  /* The row's buttons sit outside the Item, so a click on them is not a click
     on the node. */
  .row { display: flex; align-items: center; }
  .mono { font-family: var(--mono, ui-monospace, monospace); font-size: 0.86em; }
  .dot { flex: none; width: 7px; height: 7px; margin-left: auto; border-radius: 999px; background: var(--accent); }
  .dot.warn { background: #f59e0b; }
  .row :global([data-part='item']) { flex: 1; min-width: 0; }
  .acts { flex: none; display: flex; align-items: center; gap: 0.1rem; padding-right: 0.15rem; }
  /* A row with its own buttons is one tile, like the sidebar's projects: the
     hover and the selection cover the whole row, buttons included, instead of
     stopping where the name ends. */
  .row.tile { border-radius: var(--radius-base, 8px); transition: background 0.12s ease; }
  .row.tile:hover, .row.tile:focus-within { background: var(--hover); }
  .row.tile:has(:global([data-selected])) { background: var(--hover); box-shadow: inset 0 0 0 1px var(--line); font-weight: 600; }
  .row.tile :global([data-part='item']),
  .row.tile :global([data-part='item']:hover),
  .row.tile :global([data-part='item'][data-selected]) { background: transparent; box-shadow: none; }
</style>
