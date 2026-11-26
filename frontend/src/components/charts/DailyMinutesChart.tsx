import type { StatsDay } from '../../api/types';
import { formatCount, formatMinutes, formatNumber } from '../../lib/format';
import {
  dayRowLabel,
  dayTick,
  dayX,
  GUTTER,
  HEIGHT,
  PAD_BOTTOM,
  PAD_END,
  PAD_TOP,
  PLOT_BOTTOM,
  PLOT_START,
  slotWidth,
  WIDTH,
} from './dayAxis';

const MAX_BAR_WIDTH = 36;

/** What the table says for a day: its time, or why it has none. */
function minutesCell(day: StatsDay): string {
  switch (day.status) {
    case 'future':
      return '—';
    case 'no_plan':
      return 'بدون برنامه';
    case 'missing':
      return 'گزارش نداده';
    case 'recorded':
      return formatMinutes(day.minutes);
  }
}

function summary(days: StatsDay[], totalMinutes?: number | null, timedDays?: number): string {
  if (totalMinutes === null) return 'ساعت مطالعهٔ روزانه: زمانی ثبت نشده است';
  // Without the server's own total, the days given are all there is to summarise.
  const known = days.flatMap((d) => (d.minutes === null ? [] : [d.minutes]));
  const total = totalMinutes ?? known.reduce((a, b) => a + b, 0);
  const count = timedDays ?? known.length;
  return `ساعت مطالعهٔ روزانه: جمع ${formatMinutes(total)} در ${formatCount(count)} روز با زمان ثبت‌شده`;
}

/**
 * Study time of each day as bars, in hours, as inline SVG (no chart library). The numbers are the
 * API's own; this only maps them to coordinates. The first day is at the right. A day without a known
 * time (not recorded, a missed report, a legacy report) has no bar, never a zero-height one; the table
 * under the chart says which of these it is. `totalMinutes` and `timedDays` are the payload's own
 * totals for the summary; without them the summary covers the days given.
 */
export function DailyMinutesChart({
  days,
  totalMinutes,
  timedDays,
}: {
  days: StatsDay[];
  totalMinutes?: number | null;
  timedDays?: number;
}) {
  const known = days.flatMap((d) => (d.minutes === null ? [] : [d.minutes]));
  const maxHours = Math.max(1, Math.ceil(Math.max(0, ...known) / 60));
  const yOf = (hours: number) => PLOT_BOTTOM - (hours / maxHours) * (PLOT_BOTTOM - PAD_TOP);
  const ticks = [0, maxHours / 2, maxHours];
  const barWidth = Math.min(MAX_BAR_WIDTH, slotWidth(days.length) * 0.6);

  return (
    <>
      <figure className="chart">
        <svg
          className="chart-svg"
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          role="img"
          aria-label={summary(days, totalMinutes, timedDays)}
          focusable="false"
        >
          {ticks.map((hours) => (
            <g key={hours}>
              <line
                className={hours === 0 ? 'chart-zero' : 'chart-grid'}
                x1={PAD_END}
                x2={PLOT_START + 8}
                y1={yOf(hours)}
                y2={yOf(hours)}
              />
              <text
                className="chart-label"
                x={WIDTH - GUTTER / 2 + 6}
                y={yOf(hours)}
                textAnchor="middle"
                dominantBaseline="middle"
              >
                {formatNumber(hours, 1)}
              </text>
            </g>
          ))}
          {days.map((day, i) => {
            const tick = dayTick(day.date, i, days.length);
            return tick === null ? null : (
              <text
                key={day.date}
                className="chart-label"
                x={dayX(i, days.length)}
                y={HEIGHT - PAD_BOTTOM / 2 + 4}
                textAnchor="middle"
              >
                {tick}
              </text>
            );
          })}
          {days.map((day, i) =>
            day.minutes === null ? null : (
              <rect
                key={day.date}
                className="chart-bar"
                data-date={day.date}
                x={(dayX(i, days.length) - barWidth / 2).toFixed(1)}
                y={yOf(day.minutes / 60).toFixed(1)}
                width={barWidth.toFixed(1)}
                height={(PLOT_BOTTOM - yOf(day.minutes / 60)).toFixed(1)}
              />
            ),
          )}
        </svg>
        <figcaption className="chart-caption">
          <span className="muted">
            محور افقی: روزهای بازه، از راست به چپ؛ محور عمودی: ساعت. روزی که زمانش ثبت نشده ستون ندارد.
            جزئیات در جدول زیر آمده است.
          </span>
        </figcaption>
      </figure>
      <div className="table-wrap">
        <table className="table">
          <caption className="sr-only">ساعت مطالعهٔ هر روز</caption>
          <thead>
            <tr>
              <th scope="col">روز</th>
              <th scope="col">زمان مطالعه</th>
            </tr>
          </thead>
          <tbody>
            {days.map((day) => (
              <tr key={day.date}>
                <th scope="row">{dayRowLabel(day.date)}</th>
                <td>{minutesCell(day)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
