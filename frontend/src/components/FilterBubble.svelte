<script lang="ts">
  // The board's filters in Blobs and 3D: the round button beside the view's
  // zoom pill (PopButton), opening its panel (search, size, color, highlight).
  // It says when something is filtered.
  import EncodingPanel from './EncodingPanel.svelte';
  import PopButton from './PopButton.svelte';
  import { t } from '../lib/i18n';
  import type { Encoding } from '../lib/encoding';

  let { value = $bindable(), level, filtering = false, shown = 0, changed = false }: {
    value: Encoding;
    level: 'bubbles' | 'threads';
    /** a filter (highlight or search) is on */
    filtering?: boolean;
    /** how many pass it */
    shown?: number;
    /** size or color say something other than the default */
    changed?: boolean;
  } = $props();
</script>

<PopButton label={filtering ? t('Filters: {n} shown', { n: shown }) : t('Size, color and filters')}
  active={filtering || changed} badge={filtering ? shown : ''} dot={changed}>
  {#snippet children(close)}<EncodingPanel bind:value {level} onclose={close} />{/snippet}
</PopButton>
