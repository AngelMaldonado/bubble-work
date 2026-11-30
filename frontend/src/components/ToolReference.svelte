<script lang="ts">
  import type { ToolSpec } from '../lib/api';
  import { t } from '../lib/i18n';
  import { toolCall, toolParameters } from '../lib/toolReference';

  let { name, spec }: { name: string; spec: ToolSpec } = $props();
  const parameters = $derived(toolParameters(spec.input_schema));
  const request = $derived(toolCall(name, spec.arguments));
  const result = $derived(typeof spec.result === 'string' ? spec.result : JSON.stringify(spec.result, null, 2));
</script>

<section class="reference" aria-label={t('Technical reference')}>
  <header>
    <h3>{t('Technical reference')}</h3>
    <span class="badge" class:destructive={spec.destructive}>
      {spec.destructive ? t('Can delete or replace') : spec.read_only ? t('read only') : t('Writes data')}
    </span>
  </header>
  <div class="examples">
    <div class="example">
      <h4>{t('Example call')} <code>POST /mcp</code></h4>
      <pre><code>{request}</code></pre>
    </div>
    <div class="example">
      <h4>{t('Example result')}</h4>
      <pre><code>{result}</code></pre>
      <p>
        {#if spec.format === 'image'}
          {t('The first block is text with a download command. For this image, the second block contains the image data.')}
        {:else if spec.format === 'protocol'}
          {t('The first block contains JSON as text. The second block contains the live protocol.')}
        {:else if spec.format === 'text'}
          {t('Text in')} <code>result.content[0].text</code>.
        {:else}
          {t('Decoded JSON from')} <code>result.content[0].text</code>.
        {/if}
        {t('Fictional example, abbreviated.')}
      </p>
    </div>
  </div>
  <h4>{t('Arguments')}</h4>
  {#if parameters.length}
    <dl>
      {#each parameters as field (field.name)}
        <div class="parameter">
          <dt><code>{field.name}</code> <span>{field.type}</span> {#if field.required}<small>{t('required field')}</small>{/if}</dt>
          {#if field.description}<dd>{field.description}</dd>{/if}
        </div>
      {/each}
    </dl>
    <details>
      <summary>{t('Input JSON Schema')}</summary>
      <pre><code>{JSON.stringify(spec.input_schema, null, 2)}</code></pre>
    </details>
  {:else}
    <p>{t('This tool takes no arguments.')}</p>
  {/if}
</section>

<style>
  .reference { max-width: 940px; margin: 1.25rem auto 0; padding-top: 1rem; border-top: 1px solid var(--line); }
  header { display: flex; align-items: center; justify-content: space-between; gap: 0.75rem; }
  h3 { margin: 0; font-size: 1.05rem; font-weight: 730; }
  h4 { margin: 0.85rem 0 0.45rem; font-size: 0.86rem; font-weight: 680; }
  h4 code { margin-inline-start: 0.35rem; color: var(--muted); font-weight: 450; }
  .badge { padding: 0.15rem 0.55rem; border: 1px solid var(--line); border-radius: 99px; font-size: 0.74rem; color: var(--muted); }
  .badge.destructive { color: var(--text); border-color: #d49a4e; }
  .examples { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 1rem; }
  pre { margin: 0; padding: 0.75rem; white-space: pre-wrap; overflow-wrap: anywhere; border: 1px solid var(--line); border-radius: 0.6rem; background: var(--surface); }
  code { font-size: 0.82rem; }
  p, dd, summary { color: var(--muted); font-size: 0.83rem; }
  p { margin: 0.5rem 0 0; }
  dl { margin: 0 0 0.7rem; border-top: 1px solid var(--line); }
  .parameter { padding: 0.45rem 0; border-bottom: 1px solid var(--line); }
  dt span, small { font-size: 0.78rem; color: var(--muted); }
  dt span { margin-inline: 0.3rem; }
  dd { margin: 0.2rem 0 0; }
  summary { margin-bottom: 0.45rem; cursor: pointer; }
  @media (max-width: 1050px) { .examples { grid-template-columns: minmax(0, 1fr); gap: 0.35rem; } }
</style>
