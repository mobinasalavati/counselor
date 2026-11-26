import type { ISODate, Stats, StatsScale } from '../../api/types';
import { addDays } from '../../lib/dates';
import { toFaDigits } from '../../lib/digits';
import { formatJalali, isoToJalali, JALALI_MONTHS } from '../../lib/jalali';

const SCALES: ReadonlyArray<{ scale: StatsScale; label: string }> = [
  { scale: 'day', label: 'روز' },
  { scale: 'week', label: 'هفته' },
  { scale: 'month', label: 'ماه' },
];

/** The range the statistics cover, as a heading: a day, a week's two ends, or the Jalali month. */
function rangeTitle(scale: StatsScale, stats: Stats): string {
  if (scale === 'day') return formatJalali(stats.from, { weekday: true });
  if (scale === 'week') return `${formatJalali(stats.from)} تا ${formatJalali(stats.to)}`;
  const { jy, jm } = isoToJalali(stats.from);
  return `${JALALI_MONTHS[jm - 1]} ${toFaDigits(String(jy))}`;
}

/**
 * Chooses the scale (day, week, month) and steps to the previous or next range. Dates are Gregorian
 * ISO on the way out; the server resolves the range holding the date it gets. Switching scale keeps
 * the latest day already shown that is not in the future.
 */
export function ScalePicker({
  scale,
  stats,
  onChange,
}: {
  scale: StatsScale;
  stats: Stats;
  onChange: (scale: StatsScale, date: ISODate) => void;
}) {
  let anchor = stats.today;
  if (stats.to < stats.today) anchor = stats.to;
  return (
    <div className="scale-picker">
      <fieldset className="scale-picker-scales">
        <legend className="sr-only">مقیاس نمایش</legend>
        {SCALES.map((s) => (
          <button
            key={s.scale}
            type="button"
            className="btn"
            aria-pressed={s.scale === scale}
            onClick={() => onChange(s.scale, anchor)}
          >
            {s.label}
          </button>
        ))}
      </fieldset>
      <div className="scale-picker-steps">
        <button type="button" className="btn" onClick={() => onChange(scale, addDays(stats.from, -1))}>
          قبلی
        </button>
        <h2 className="scale-picker-title">{rangeTitle(scale, stats)}</h2>
        <button
          type="button"
          className="btn"
          disabled={stats.to >= stats.today}
          onClick={() => onChange(scale, addDays(stats.to, 1))}
        >
          بعدی
        </button>
      </div>
    </div>
  );
}
