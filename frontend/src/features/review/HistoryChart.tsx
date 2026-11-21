import type { HistoryPoint } from '../../api/types';
import { formatCount, formatPct } from '../../lib/format';

// Drawing geometry in SVG user units (the viewBox scales it to the container).
const WIDTH = 640;
const HEIGHT = 300;
const GUTTER = 56; // the y-axis label column, on the inline-start (right) side
const PAD_TOP = 16;
const PAD_BOTTOM = 40; // the plan-number labels
const PAD_END = 16;
const MIN_TICK_GAP = 14; // the least vertical distance between two tick labels

type Series = 'completion' | 'score';

type Plotted = { x: number; y: number };

/** The contiguous runs of non-null values: a `null` ends the current run (the line is broken there). */
function segments(values: Array<Plotted | null>): Plotted[][] {
  const runs: Plotted[][] = [];
  let run: Plotted[] = [];
  for (const point of values) {
    if (point === null) {
      if (run.length > 0) runs.push(run);
      run = [];
    } else {
      run.push(point);
    }
  }
  if (run.length > 0) runs.push(run);
  return runs;
}

function polylinePoints(run: Plotted[]): string {
  return run.map((p) => `${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ');
}

/** «آخرین برنامه: تکمیل …٪، درصد تست …٪» — the last point as text, for the chart's accessible name. */
function summary(last: HistoryPoint): string {
  const score = last.score_pct === null ? 'تستی زده نشده' : formatPct(last.score_pct);
  return `آخرین برنامه: تکمیل ${formatPct(last.completion_pct)}، درصد تست ${score}`;
}

/**
 * Completion and test score of one subject across the student's closed plans, as inline SVG (no chart
 * library). The numbers are the API's own; this only maps them to coordinates. The x axis is plan order
 * (oldest first, flowing from the right as the page reads); the y axis runs from `min(0, lowest score)`
 * to 100 with a zero line. A `null` score is a gap, never a zero. The table beside the chart carries the
 * same data as text.
 */
export function HistoryChart({ points }: { points: HistoryPoint[] }) {
  const last = points[points.length - 1];
  if (last === undefined) return null;

  const scores = points.flatMap((p) => (p.score_pct === null ? [] : [p.score_pct]));
  const yMin = Math.min(0, ...scores);
  const yMax = 100;
  const plotTop = PAD_TOP;
  const plotBottom = HEIGHT - PAD_BOTTOM;
  const plotStart = WIDTH - GUTTER; // right edge of the plot (where the first plan sits)
  const plotEnd = PAD_END; // left edge
  const yOf = (value: number) =>
    plotBottom - ((value - yMin) / (yMax - yMin)) * (plotBottom - plotTop);
  const step = points.length > 1 ? (plotStart - plotEnd) / (points.length - 1) : 0;
  const xOf = (i: number) => (points.length > 1 ? plotStart - i * step : (plotStart + plotEnd) / 2);

  const zeroY = yOf(0);
  const tickValues = [100, 50, 0].filter((v) => v >= yMin);
  if (yMin < 0 && Math.abs(yOf(yMin) - zeroY) >= MIN_TICK_GAP) tickValues.push(yMin);

  const completion = points.map((p, i) => ({ x: xOf(i), y: yOf(p.completion_pct) }));
  const score = points.map((p, i) =>
    p.score_pct === null ? null : { x: xOf(i), y: yOf(p.score_pct) },
  );

  // The x of a point is unique per plan, so it keys the dots and the line runs.
  const dots = (series: Series, plotted: Array<Plotted | null>) =>
    plotted.map((p) =>
      p === null ? null : (
        <circle
          key={`${series}-${p.x}`}
          className={`chart-dot chart-dot-${series}`}
          data-series={series}
          cx={p.x.toFixed(1)}
          cy={p.y.toFixed(1)}
          r={4.5}
        />
      ),
    );

  return (
    <figure className="chart">
      <svg
        className="chart-svg"
        viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
        role="img"
        aria-label={summary(last)}
        focusable="false"
      >
        {tickValues.map((value) => (
          <g key={value}>
            <line
              className={value === 0 ? 'chart-zero' : 'chart-grid'}
              x1={plotEnd}
              x2={plotStart + 8}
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
        {points.map((p, i) => (
          <text
            key={p.plan_id}
            className="chart-label"
            x={xOf(i)}
            y={HEIGHT - PAD_BOTTOM / 2 + 4}
            textAnchor="middle"
          >
            {formatCount(i + 1)}
          </text>
        ))}
        {segments(completion).map((run) => (
          <polyline
            key={`completion-${run[0]?.x}`}
            className="chart-line chart-line-completion"
            data-series="completion"
            points={polylinePoints(run)}
          />
        ))}
        {segments(score).map((run) => (
          <polyline
            key={`score-${run[0]?.x}`}
            className="chart-line chart-line-score"
            data-series="score"
            points={polylinePoints(run)}
          />
        ))}
        {dots('completion', completion)}
        {dots('score', score)}
      </svg>
      <figcaption className="chart-caption">
        <ul className="chart-legend">
          <li>
            <span className="chart-key chart-key-completion" aria-hidden="true" /> درصد تکمیل
          </li>
          <li>
            <span className="chart-key chart-key-score" aria-hidden="true" /> درصد تست
          </li>
        </ul>
        <span className="muted">
          محور افقی: شمارهٔ برنامه‌ها از قدیمی به جدید؛ محور عمودی: درصد. جزئیات در جدول زیر آمده است.
        </span>
      </figcaption>
    </figure>
  );
}
