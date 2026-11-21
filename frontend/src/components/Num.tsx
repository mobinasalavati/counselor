import { formatCount, formatPct } from '../lib/format';

/** A percentage; `null` (no data) is a dash. */
export function Pct({ value }: { value: number | null }) {
  return <bdi>{formatPct(value)}</bdi>;
}

/**
 * A test score in percent. `null` means no test was taken (a dash with an accessible name) and is
 * different from `0`; a negative score (wrong answers cost points) is marked with `num-negative`.
 */
export function Score({ value }: { value: number | null }) {
  if (value === null) {
    return (
      <bdi role="img" aria-label="تستی زده نشده">
        —
      </bdi>
    );
  }
  return <bdi className={value < 0 ? 'num-negative' : undefined}>{formatPct(value)}</bdi>;
}

export function Count({ value }: { value: number }) {
  return <bdi>{formatCount(value)}</bdi>;
}
