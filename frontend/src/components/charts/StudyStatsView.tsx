import type { DayEntry, Stats } from '../../api/types';
import { formatCount, formatMinutes, formatNumber, formatPct } from '../../lib/format';
import { UNIT_LABEL } from '../../lib/labels';
import { DailyMinutesChart } from './DailyMinutesChart';
import { DailyScoreChart } from './DailyScoreChart';
import { SubjectTimeChart } from './SubjectTimeChart';

/** «۱۲٫۵ صفحه» or «۱۰ درست، ۲ غلط، ۱ نزده» — what the task's entry holds, as the API stored it. */
function entryDetail(entry: DayEntry): string | null {
  if (entry.task_type === 'test') {
    const { correct, wrong, blank } = entry;
    if (correct === null || wrong === null || blank === null) return null;
    return `${formatCount(correct)} درست، ${formatCount(wrong)} غلط، ${formatCount(blank)} نزده`;
  }
  return entry.amount === null ? null : `${formatNumber(entry.amount)} ${UNIT_LABEL[entry.unit]}`;
}

function Entries({ entries }: { entries: DayEntry[] }) {
  if (entries.length === 0) return <p className="muted">در این روز کاری ثبت نشده است.</p>;
  return (
    <ul className="stats-entries" aria-label="کارهای این روز">
      {entries.map((entry) => {
        const detail = entryDetail(entry);
        return (
          <li key={entry.task_id} className="stats-entry">
            <strong>{entry.title}</strong>
            <span className="muted">{entry.subject_name}</span>
            {detail !== null && <span>{detail}</span>}
            <span>{formatMinutes(entry.minutes)}</span>
          </li>
        );
      })}
    </ul>
  );
}

/**
 * The statistics of one range as the API returned them: a summary, the daily bars and test line (not
 * for a single day), the per-subject time and, for a single day, its entries. Nothing here is computed
 * from the days; every figure is a field of the payload.
 */
export function StudyStatsView({ stats }: { stats: Stats }) {
  const single = stats.scale === 'day';
  return (
    <div className="stats-view">
      <section className="card section stats-summary" aria-label="خلاصهٔ بازه">
        <dl className="stats-figures">
          <div>
            <dt>روزهای گزارش‌شده</dt>
            <dd>{`${formatCount(stats.recorded_days)} روز ثبت‌شده از ${formatCount(stats.plan_days)} روز`}</dd>
          </div>
          <div>
            <dt>جمع زمان مطالعه</dt>
            <dd>{formatMinutes(stats.total_minutes)}</dd>
          </div>
          <div>
            <dt>میانگین روزانه</dt>
            <dd>{formatMinutes(stats.avg_minutes)}</dd>
          </div>
          <div>
            <dt>سؤال کارشده</dt>
            <dd>{formatCount(stats.questions)}</dd>
          </div>
          <div>
            <dt>درصد تست</dt>
            <dd>{stats.score_pct === null ? 'تستی زده نشده' : formatPct(stats.score_pct)}</dd>
          </div>
          {stats.amounts.length > 0 && (
            <div>
              <dt>مقدار مطالعه</dt>
              <dd>
                {stats.amounts
                  .map((a) => `${formatNumber(a.amount)} ${UNIT_LABEL[a.unit]}`)
                  .join('، ')}
              </dd>
            </div>
          )}
        </dl>
      </section>
      {single ? (
        <section className="card section" aria-labelledby="stats-entries-heading">
          <h3 id="stats-entries-heading">کارهای این روز</h3>
          <Entries entries={stats.entries} />
        </section>
      ) : (
        <section className="card section" aria-labelledby="stats-minutes-heading">
          <h3 id="stats-minutes-heading">ساعت مطالعه در هر روز</h3>
          <DailyMinutesChart
            days={stats.days}
            totalMinutes={stats.total_minutes}
            timedDays={stats.timed_days}
          />
        </section>
      )}
      <section className="card section" aria-labelledby="stats-subjects-heading">
        <h3 id="stats-subjects-heading">زمان هر درس</h3>
        <SubjectTimeChart subjects={stats.subjects} />
      </section>
      {!single && (
        <section className="card section" aria-labelledby="stats-score-heading">
          <h3 id="stats-score-heading">درصد تست در هر روز</h3>
          <DailyScoreChart days={stats.days} />
        </section>
      )}
    </div>
  );
}
