import type { StatsDay } from '../../api/types';
import { formatCount, formatPct } from '../../lib/format';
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
  WIDTH,
} from './dayAxis';
import { type Plotted, polylinePoints, segments } from './geometry';

const MIN_TICK_GAP = 14; // the least vertical distance between two tick labels

/**
 * The test score of each day as a dashed line with a dot per day, as inline SVG (no chart library).
 * The numbers are the API's own; this only maps them to coordinates. The y axis runs from
 * `min(0, lowest score)` to 100 with a zero line, the first day is at the right. A day without a test
 * (`null`) breaks the line and has no dot, never a zero. The table says the same in text.
 */
export function DailyScoreChart({ days }: { days: StatsDay[] }) {
  const scores = days.flatMap((d) => (d.score_pct === null ? [] : [d.score_pct]));
  const last = scores[scores.length - 1];
  if (last === undefined) return <p className="muted">در این بازه تستی زده نشده است.</p>;

  const yMin = Math.min(0, ...scores);
  const yMax = 100;
  const yOf = (value: number) =>
    PLOT_BOTTOM - ((value - yMin) / (yMax - yMin)) * (PLOT_BOTTOM - PAD_TOP);
  const zeroY = yOf(0);
  const tickValues = [100, 50, 0].filter((v) => v >= yMin);
  if (yMin < 0 && Math.abs(yOf(yMin) - zeroY) >= MIN_TICK_GAP) tickValues.push(yMin);

  const plotted: Array<Plotted | null> = days.map((d, i) =>
    d.score_pct === null ? null : { x: dayX(i, days.length), y: yOf(d.score_pct) },
  );

  return (
    <>
      <figure className="chart">
        <svg
          className="chart-svg"
          viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
          role="img"
          aria-label={`درصد تست روزانه؛ آخرین روز: ${formatPct(last)}`}
          focusable="false"
        >
          {tickValues.map((value) => (
            <g key={value}>
              <line
                className={value === 0 ? 'chart-zero' : 'chart-grid'}
                x1={PAD_END}
                x2={PLOT_START + 8}
                y1={yOf(value)}
                y2={yOf(value)}
              />
              <text
                className="chart-label"
                x={WIDTH - GUTTER / 2 + 6}
                y={yOf(value)}
                textAnchor="middle"
                dominantBaseline="middle"
              >
                {formatPct(value)}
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
          {segments(plotted).map((run) => (
            <polyline
              key={`score-${run[0]?.x}`}
              className="chart-line chart-line-score"
              data-series="score"
              points={polylinePoints(run)}
            />
          ))}
          {plotted.map((p, i) =>
            p === null ? null : (
              <circle
                key={days[i]?.date}
                className="chart-dot chart-dot-score"
                data-series="score"
                cx={p.x.toFixed(1)}
                cy={p.y.toFixed(1)}
                r={4.5}
              />
            ),
          )}
        </svg>
        <figcaption className="chart-caption">
          <ul className="chart-legend">
            <li>
              <span className="chart-key chart-key-score" aria-hidden="true" /> درصد تست
            </li>
          </ul>
          <span className="muted">
            محور افقی: روزهای بازه، از راست به چپ؛ محور عمودی: درصد. روزی که تستی زده نشده نقطه
            ندارد. جزئیات در جدول زیر آمده است.
          </span>
        </figcaption>
      </figure>
      <div className="table-wrap">
        <table className="table">
          <caption className="sr-only">درصد تست هر روز</caption>
          <thead>
            <tr>
              <th scope="col">روز</th>
              <th scope="col">درصد تست</th>
              <th scope="col">سؤال کارشده</th>
            </tr>
          </thead>
          <tbody>
            {days.map((day) => (
              <tr key={day.date}>
                <th scope="row">{dayRowLabel(day.date)}</th>
                <td>{day.score_pct === null ? 'تستی زده نشده' : formatPct(day.score_pct)}</td>
                <td>{formatCount(day.questions)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
