<script lang="ts">
  // A 3D icon: clay at rest, colour under the pointer. The colour lights up on
  // hover of the CONTROL carrying it (button, link), not only of the drawing,
  // since that is what the hand points at; and with `lit`, for what is chosen.
  // Without an icon for what was asked, the text is drawn as is.
  import { iconFor, iconSrc } from '../lib/icons';

  let {
    of,
    size = '1.25em',
    label = '',
    lit = false,
    tint = false,
    clay = false,
    danger = false,
    glow = 'color',
  }: {
    /** a name (`fire`) or an emoji (`🔥`) */
    of: string;
    /** CSS: `1.25em` follows the text; `28px` is fixed */
    size?: string;
    /** if the icon is the only thing saying something, what it would say aloud */
    label?: string;
    lit?: boolean;
    /** always in colour, with the object's natural colours */
    tint?: boolean;
    /** A contextual dock is white while empty, even under the pointer. */
    clay?: boolean;
    /** Destructive actions keep the theme's danger color, including hover. */
    danger?: boolean;
    /** What the clay turns into on hover: the brand gradient (`color`) or the
     *  object's natural colours (`tint`), for a control whose "on" is tint. */
    glow?: 'color' | 'tint';
  } = $props();

  const filterId = $props.id();
  const name = $derived(iconFor(of));
  // A missing file is not a broken image: the emoji from before is drawn.
  let broken = $state(false);
  // No natural variant yet: the colour one in its place.
  let tintSrc = $state<'tint' | 'color'>('tint');
</script>

{#if name && !broken && danger}
  <span class="icon tinted danger" data-icon={name} style:--icon-size={size}
    role={label ? 'img' : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : 'true'}>
    <svg class="filter-def" width="0" height="0" aria-hidden="true" focusable="false">
      <defs>
        <filter id={filterId} color-interpolation-filters="sRGB">
          <feFlood flood-color="var(--color-error-500)" result="danger-color" />
          <feBlend in="SourceGraphic" in2="danger-color" mode="multiply" result="shaded" />
          <feComposite in="shaded" in2="SourceAlpha" operator="in" />
        </filter>
      </defs>
    </svg>
    <img src={iconSrc(name, 'clay')} alt="" loading="lazy" decoding="async"
      style:filter={`url(#${filterId})`} onerror={() => (broken = true)} />
  </span>
{:else if name && !broken && tint}
  <span class="icon tinted" data-icon={name} style:--icon-size={size}
    role={label ? 'img' : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : 'true'}>
    <img src={iconSrc(name, tintSrc)} alt="" loading="lazy" decoding="async"
      onerror={() => (tintSrc === 'tint' ? (tintSrc = 'color') : (broken = true))} />
  </span>
{:else if name && !broken && clay}
  <span class="icon tinted" data-icon={name} style:--icon-size={size} aria-hidden={label ? undefined : 'true'} aria-label={label || undefined}>
    <img src={iconSrc(name, 'clay')} alt="" loading="lazy" decoding="async" onerror={() => (broken = true)} />
  </span>
{:else if name && !broken}
  <span class="icon" class:lit data-icon={name} style:--icon-size={size}
    role={label ? 'img' : undefined} aria-label={label || undefined} aria-hidden={label ? undefined : 'true'}>
    <img class="still" src={iconSrc(name, 'clay')} alt="" loading="lazy" decoding="async" onerror={() => (broken = true)} />
    <img class="glow" src={iconSrc(name, glow)} alt="" loading="lazy" decoding="async" />
  </span>
{:else}
  <span aria-hidden={label ? undefined : 'true'} aria-label={label || undefined}>{of}</span>
{/if}

<style>
  .filter-def { position: absolute; width: 0; height: 0; pointer-events: none; }
</style>
