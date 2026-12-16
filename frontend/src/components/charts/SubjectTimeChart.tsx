import type { SubjectTime } from '../../api/types';
import { formatMinutes, formatPct } from '../../lib/format';
import { PAD_END } from './dayAxis';

// Drawing geometry in SVG user units: one row per subject, names on the inline-start (right) side.
const WIDTH = 640;
const ROW_HEIGHT = 36;
const PAD_Y = 12;
const NAME_COLUMN = 150;
const VALUE_COLUMN = 130; // room for the time label at the end of the longest bar
const BAR_HEIGHT = 16;
const MAX_NAME_LENGTH = 18;

function shortName(name: string): string {
  return name.length > MAX_NAME_LENGTH ? `${name.slice(0, MAX_NAME_LENGTH - 1)}…` : name;
}

/** «ریاضی · ۱ ساعت و ۳۰ دقیقه · ۷۵٪» for one subject. */
function describe(subject: SubjectTime): string {
  return `${subject.subject_name} · ${formatMinutes(subject.minutes)} · ${formatPct(subject.share_pct)}`;
}

/**
 * Study time per subject as horizontal bars, as inline SVG (no chart library). The numbers are the
 * API's own; this only maps minutes to a bar length (the longest bar is the largest subject). A subject
 * without a known time has no bar and says «ثبت نشده», never zero. The table beside it carries the same
 * data as text.
 */
export function SubjectTimeChart({ subjects }: { subjects: SubjectTime[] }) {
  if (subjects.length === 0) return <p className="muted">زمانی ثبت نشده است.</p>;

  const known = subjects.flatMap((s) => (s.minutes === null ? [] : [s.minutes]));
  const maxMinutes = Math.max(0, ...known);
  const barRight = WIDTH - NAME_COLUMN;
  const longest = barRight - PAD_END - VALUE_COLUMN;
  const height = PAD_Y * 2 + subjects.length * ROW_HEIGHT;

  return (
    <>
      <figure className="chart">
        <svg
          className="chart-svg"
          direction="rtl"
          viewBox={`0 0 ${WIDTH} ${height}`}
          role="img"
          aria-label={`زمان مطالعهٔ هر درس: ${subjects.map(describe).join('؛ ')}`}
          focusable="false"
        >
          {subjects.map((subject, i) => {
            const middle = PAD_Y + i * ROW_HEIGHT + ROW_HEIGHT / 2;
            const length =
              subject.minutes === null || maxMinutes === 0
                ? 0
                : (subject.minutes / maxMinutes) * longest;
            return (
              <g key={subject.subject_id}>
                <text
                  className="chart-label chart-label-name"
                  x={WIDTH - 8}
                  y={middle}
                  textAnchor="start"
                  dominantBaseline="middle"
                >
                  {shortName(subject.subject_name)}
                </text>
                {length > 0 && (
                  <rect
                    className="chart-bar chart-bar-subject"
                    data-subject={subject.subject_id}
                    x={(barRight - length).toFixed(1)}
                    y={middle - BAR_HEIGHT / 2}
                    width={length.toFixed(1)}
                    height={BAR_HEIGHT}
                  />
                )}
                <text
                  className="chart-label"
                  x={barRight - length - 6}
                  y={middle}
                  textAnchor="start"
                  dominantBaseline="middle"
                >
                  {formatMinutes(subject.minutes)}
                </text>
              </g>
            );
          })}
        </svg>
        <figcaption className="chart-caption">
          <span className="muted">
            طول هر ستون نسبت به پرمطالعه‌ترین درس است. درسی که زمانش ثبت نشده ستون ندارد. جزئیات در
            جدول زیر آمده است.
          </span>
        </figcaption>
      </figure>
      <div className="table-wrap">
        <table className="table">
          <caption className="sr-only">زمان مطالعهٔ هر درس</caption>
          <thead>
            <tr>
              <th scope="col">درس</th>
              <th scope="col">زمان مطالعه</th>
              <th scope="col">سهم از کل</th>
            </tr>
          </thead>
          <tbody>
            {subjects.map((subject) => (
              <tr key={subject.subject_id}>
                <th scope="row">{subject.subject_name}</th>
                <td>{formatMinutes(subject.minutes)}</td>
                <td>{formatPct(subject.share_pct)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  );
}
