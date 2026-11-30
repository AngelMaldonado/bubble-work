<script lang="ts">
  import Icon from './Icon.svelte';
  // A due date, with Skeleton's calendar.
  //
  // A component and not a copy: Skeleton's `DatePicker` is assembled piece by
  // piece —control, trigger, positioner, table, header, cells— and it is fifty
  // lines of markup. Two copies of that diverge at the first fix, and the one
  // left behind is the one nobody looks at.
  //
  // A native `<input type="date">` does not work here for the same reason a
  // `<select>` did not in the filters: the OS draws its calendar, where no
  // stylesheet reaches.
  //
  // The value comes and goes as `2026-12-24`. Empty is "no date", which is an
  // answer and not a gap.
  import { DatePicker, parseDate } from '@skeletonlabs/skeleton-svelte';
  import { weekStart } from '../lib/weekStart.svelte';
  import { i18n, t } from '../lib/i18n';

  let {
    value = '',
    label = '',
    quiet = false,
    placeholder = t('no date'),
    onchange,
  }: {
    /** `2026-12-24`, or empty */
    value?: string;
    label?: string;
    /** no visible label (the caller writes it inline); it still names the field */
    quiet?: boolean;
    placeholder?: string;
    onchange?: (day: string) => void;
  } = $props();

  const picked = $derived.by(() => {
    if (!value) return [];
    try {
      return [parseDate(value.slice(0, 10))];
    } catch {
      // A value that is not a date —old data, free text— shows the empty
      // calendar instead of breaking the screen that holds it.
      return [];
    }
  });

  /** The chosen day, as `2026-12-24`.
   *
   *  NOT `valueAsString`: Zag formats it for the LOCALE, so with `es-MX` it
   *  returns `24/12/2026`, the server rejects it and the field goes back to
   *  "no date" on reload. A date with three numbers is the same in any
   *  language. */
  function isoDate(d?: { year: number; month: number; day: number }) {
    if (!d) return '';
    const pad = (n: number) => String(n).padStart(2, '0');
    return `${d.year}-${pad(d.month)}-${pad(d.day)}`;
  }
</script>

<DatePicker
  openOnClick
  value={picked}
  onValueChange={(e: { value: { year: number; month: number; day: number }[] }) =>
    onchange?.(isoDate(e.value?.[0]))}
  locale={i18n.lang === 'es' ? 'es-MX' : 'en-US'}
  startOfWeek={weekStart.day}>
  {#if label && !quiet}<DatePicker.Label class="cap">{label}</DatePicker.Label>{/if}
  <DatePicker.Control class="dp-control input">
    <DatePicker.Input {placeholder} aria-label={label || t('Date')} autocomplete="off" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
    <DatePicker.Trigger><Icon of="calendar" /></DatePicker.Trigger>
  </DatePicker.Control>
  <!-- NO portal, unlike the rest of the popups. A modal dialog turns off
       pointer events outside itself and gives them back layer by layer; a
       calendar that lands in the `body` is outside, so it drew fine and
       ignored every click. Inside the dialog it is part of the active layer,
       and Zag positions it `fixed` anyway, so nothing clips it. -->
  <DatePicker.Positioner>
    <DatePicker.Content class="dp-content">
      <DatePicker.View view="day">
        <DatePicker.Context>
          {#snippet children(dp)}
            <DatePicker.ViewControl class="dp-nav">
              <DatePicker.PrevTrigger>‹</DatePicker.PrevTrigger>
              <DatePicker.ViewTrigger>
                <DatePicker.RangeText />
              </DatePicker.ViewTrigger>
              <DatePicker.NextTrigger>›</DatePicker.NextTrigger>
            </DatePicker.ViewControl>
            <DatePicker.Table>
              <DatePicker.TableHead>
                <DatePicker.TableRow>
                  {#each dp().weekDays as d, i (i)}
                    <DatePicker.TableHeader>{d.short}</DatePicker.TableHeader>
                  {/each}
                </DatePicker.TableRow>
              </DatePicker.TableHead>
              <DatePicker.TableBody>
                {#each dp().weeks as week, i (i)}
                  <DatePicker.TableRow>
                    {#each week as day, j (j)}
                      <DatePicker.TableCell value={day}>
                        <DatePicker.TableCellTrigger>{day.day}</DatePicker.TableCellTrigger>
                      </DatePicker.TableCell>
                    {/each}
                  </DatePicker.TableRow>
                {/each}
              </DatePicker.TableBody>
            </DatePicker.Table>
          {/snippet}
        </DatePicker.Context>
      </DatePicker.View>
    </DatePicker.Content>
  </DatePicker.Positioner>
</DatePicker>
