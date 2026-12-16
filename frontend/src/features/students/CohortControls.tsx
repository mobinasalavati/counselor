import { useSearchParams } from 'react-router';
import { formatCount, formatPct } from '../../lib/format';
import { cohortSummary, normalize, type CohortEntry, type CohortFilter } from './cohort';

export function useCohortFilter(metricsAvailable = true, allowNewest = true) {
  const [params, setParams] = useSearchParams();
  const validSorts = ['name', ...(allowNewest ? ['newest'] : []), ...(metricsAvailable ? ['attention', 'overdue', 'progress_asc', 'progress_desc'] : [])];
  const sort = params.get('sort') ?? 'name';
  const rawStatus = params.get('status') ?? 'all';
  const filter: CohortFilter = { track: params.get('track') ?? '', search: params.get('q') ?? '', sort: validSorts.includes(sort) ? sort : 'name', status: ['all', 'attention', 'overdue', 'ended_plan', 'no_plan'].includes(rawStatus) ? rawStatus : 'all' };
  function change(key: string, value: string) {
    setParams(old => { const next = new URLSearchParams(old); if (value) next.set(key, value); else next.delete(key); return next; }, { replace: true });
  }
  return { filter, change };
}

export function CohortControls({ entries, filter, change, metricsAvailable = true, allowNewest = true }: {
  entries: CohortEntry[]; filter: CohortFilter; change: (key: string, value: string) => void; metricsAvailable?: boolean; allowNewest?: boolean;
}) {
  const tracks = [...new Set(entries.map(entry => normalize(entry.track)).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'fa'));
  if (filter.track && !tracks.includes(normalize(filter.track))) tracks.push(normalize(filter.track));
  return <div className="cohort-controls">
    <div className="field"><label htmlFor="cohort-search">جست‌وجوی دانش‌آموز</label><input id="cohort-search" type="search" value={filter.search} onChange={event => change('q', event.target.value)} /></div>
    <div className="field"><label htmlFor="cohort-track">رشته</label><select id="cohort-track" value={normalize(filter.track)} onChange={event => change('track', event.target.value)}><option value="">همهٔ رشته‌ها</option>{tracks.map(track => <option key={track} value={track}>{track}</option>)}</select></div>
    <div className="field"><label htmlFor="cohort-sort">مرتب‌سازی</label><select id="cohort-sort" value={filter.sort} onChange={event => change('sort', event.target.value)}><option value="name">نام دانش‌آموز</option>{allowNewest && <option value="newest">جدیدترین‌ها</option>}{metricsAvailable && <><option value="attention">نیازمند پیگیری در ابتدا</option><option value="overdue">بیشترین گزارش معوق</option><option value="progress_desc">بیشترین پیشرفت برنامه</option><option value="progress_asc">کمترین پیشرفت برنامه</option></>}</select></div>
    {metricsAvailable && <div className="field"><label htmlFor="cohort-status">وضعیت پیگیری</label><select id="cohort-status" value={filter.status} onChange={event => change('status', event.target.value)}><option value="all">همه</option><option value="attention">نیازمند پیگیری</option><option value="overdue">دارای گزارش معوق</option><option value="ended_plan">برنامهٔ پایان‌یافته و هنوز فعال</option><option value="no_plan">بدون برنامهٔ فعال</option></select></div>}
  </div>;
}

export function CohortSummary({ entries, today, metricsAvailable = true }: { entries: CohortEntry[]; today: string; metricsAvailable?: boolean }) {
  const summary = cohortSummary(entries, today, metricsAvailable);
  return <section aria-label="خلاصهٔ گروه" className="cohort-summary">
    <dl className="card"><dt>دانش‌آموزان این فهرست</dt><dd>{formatCount(summary.count)} نفر</dd></dl>
    <dl className="card"><dt>نیازمند پیگیری</dt><dd>{summary.attention === null ? 'نامشخص' : `${formatCount(summary.attention)} نفر`}</dd><small>اطلاعات {formatCount(summary.attentionKnown)} نفر</small></dl>
    <dl className="card"><dt>گزارش‌های معوق</dt><dd>{summary.overdue === null ? 'نامشخص' : `${formatCount(summary.overdue)} روز`}</dd><small>اطلاعات {formatCount(summary.overdueKnown)} نفر</small></dl>
    <dl className="card"><dt>میانگین پیشرفت برنامه‌ها</dt><dd>{summary.meanProgress === null ? 'نامشخص' : formatPct(summary.meanProgress)}</dd><small>{formatCount(summary.started)} برنامهٔ شروع‌شده</small></dl>
  </section>;
}
