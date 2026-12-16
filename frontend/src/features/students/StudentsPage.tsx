import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import { qk } from '../../api/queryKeys';
import { getDashboard } from '../../api/analytics';
import type { StudentListItem } from '../../api/types';
import { listStudents } from '../../api/students';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { AppIcon } from '../../components/AppIcon';
import { isPinLocked } from './studentUtils';
import { CohortControls, CohortSummary, useCohortFilter } from './CohortControls';
import { selectCohort, progressOf, matchesCohortStatus, endedPlan, type CohortEntry } from './cohort';
import { formatCount, formatPct } from '../../lib/format';
import { StatusChip } from '../../components/StatusChip';

export function StudentsPage() {
  useDocumentTitle('دانش‌آموزان');
  const [params, setParams] = useSearchParams();
  const archived = params.get('archived') === '1';
  const students = useQuery({
    queryKey: qk.students(archived),
    queryFn: () => listStudents(archived),
  });

  function show(next: boolean) {
    setParams(old => { const result = new URLSearchParams(old); if (next) result.set('archived', '1'); else result.delete('archived'); result.delete('status'); if (!['name', 'newest'].includes(result.get('sort') ?? 'name')) result.delete('sort'); return result; }, { replace: true });
  }

  return (
    <>
      <div className="page-head">
        <div className="counselor-list-title">
          <span className="intro-icon"><AppIcon name="users" /></span>
          <div><h1>دانش‌آموزان</h1><p className="muted">همراهان شما در مسیر یادگیری؛ اطلاعات و برنامهٔ هر نفر در یک نگاه.</p></div>
        </div>
        <Link className="btn btn-primary" to="/students/new">
          <AppIcon name="users" />دانش‌آموز جدید
        </Link>
      </div>
      <div className="toggle-group">
        <button
          type="button"
          className="btn btn-quiet"
          aria-pressed={!archived}
          onClick={() => show(false)}
        >
          فعال‌ها
        </button>
        <button
          type="button"
          className="btn btn-quiet"
          aria-pressed={archived}
          onClick={() => show(true)}
        >
          بایگانی‌شده‌ها
        </button>
      </div>
      <QueryState
        query={students}
      >
        {(list) => <StudentDirectory list={list} archived={archived} />}
      </QueryState>
    </>
  );
}

function StudentDirectory({ list, archived }: { list: StudentListItem[]; archived: boolean }) {
  const client = useQueryClient();
  const dashboard = useQuery({ queryKey: qk.dashboard, queryFn: getDashboard, enabled: !archived });
  const available = !archived && dashboard.data !== undefined;
  const { filter: requestedFilter, change } = useCohortFilter(available);
  const filter = archived ? { ...requestedFilter, status: 'all' } : requestedFilter;
  const byId = new Map(dashboard.data?.students.map(card => [card.student_id, card]));
  const entries: CohortEntry[] = list.map(student => ({ id: student.id, name: student.name, track: student.track, createdAt: student.created_at, card: available ? byId.get(student.id) : undefined }));
  const visible = selectCohort(entries, filter, dashboard.data?.today ?? '');
  const candidates = selectCohort(entries, { ...filter, status: 'all' }, dashboard.data?.today ?? '');
  const listedIds = new Set(list.map(student => student.id));
  const dashboardOnly: CohortEntry[] = available ? (dashboard.data?.students ?? []).filter(card => !listedIds.has(card.student_id)).map(card => ({ id: card.student_id, name: card.name, track: card.track, card })) : [];
  const missingRows = selectCohort(dashboardOnly, { ...filter, status: 'all' }, dashboard.data?.today ?? '').filter(entry => matchesCohortStatus(entry, filter.status, dashboard.data?.today ?? '') !== false).length;
  const unknown = missingRows + (filter.status === 'all' ? 0 : candidates.filter(entry => matchesCohortStatus(entry, filter.status, dashboard.data?.today ?? '') === undefined).length);
  const unresolved = unknown > 0 || (!archived && !available && (filter.status !== 'all' || list.length === 0));
  function synchronize() { void client.invalidateQueries({ queryKey: qk.students(archived) }); void dashboard.refetch(); }
  const records = new Map(list.map(student => [student.id, student]));
  return <>
    <CohortControls entries={entries} filter={filter} change={change} metricsAvailable={available} />
    {!archived ? (!unresolved || visible.length > 0) && <CohortSummary entries={visible} today={dashboard.data?.today ?? ''} metricsAvailable={available && !unresolved} /> : <p className="muted">تعداد دانش‌آموزان این فهرست: {formatCount(visible.length)} نفر</p>}
    {unresolved && !archived && <div className="muted" role="status">{dashboard.isPending ? 'در حال دریافت اطلاعات این فیلتر…' : <>{unknown > 0 ? `اطلاعات این فیلتر برای ${formatCount(unknown)} نفر هنوز مشخص نیست؛ نتیجهٔ فعلی کامل نیست.` : 'اطلاعات لازم برای تکمیل این فیلتر در دسترس نیست.'}<button className="btn btn-quiet" type="button" disabled={dashboard.isFetching} onClick={synchronize}>هماهنگ‌سازی فهرست</button></>}</div>}
    {!available && filter.status !== 'all' && <p className="muted">برای این فیلتر، دریافت اطلاعات روند لازم است. <button className="btn btn-quiet" type="button" onClick={() => change('status', '')}>نمایش همهٔ وضعیت‌ها</button></p>}
    {dashboard.isError && !archived && <p className="muted">اطلاعات روند فعلاً در دسترس نیست؛ {available ? 'آخرین اطلاعات دریافت‌شده نمایش داده می‌شود.' : 'فهرست و مرتب‌سازی نام همچنان قابل استفاده است.'} <button className="btn btn-quiet" type="button" onClick={() => void dashboard.refetch()}>دریافت دوبارهٔ روند</button></p>}
    {archived && <p className="muted">آمار زندهٔ برنامه‌ها برای دانش‌آموزان فعال نمایش داده می‌شود.</p>}
    {visible.length === 0 ? !unresolved && <p className="page-status">{list.length === 0 ? 'دانش‌آموزی یافت نشد' : 'دانش‌آموزی با این فیلترها پیدا نشد.'}</p> : (
          <div className="table-wrap">
            <table className="table">
              <caption className="sr-only">
                {archived ? 'دانش‌آموزان بایگانی‌شده' : 'دانش‌آموزان فعال'}
              </caption>
              <thead>
                <tr>
                  <th scope="col">نام</th>
                  <th scope="col">رشته</th>
                  <th scope="col">پایه</th>
                  <th scope="col">برنامهٔ فعال</th>
                  <th scope="col">وضعیت</th>
                  {!archived && <><th scope="col">پیشرفت برنامه</th><th scope="col">آخرین گزارش برنامه</th><th scope="col">پیگیری</th></>}
                </tr>
              </thead>
              <tbody>
                {visible.map((entry) => { const s = records.get(entry.id) as StudentListItem; const card = entry.card; const progress = progressOf(entry); return (
                  <tr key={s.id}>
                    <th scope="row">
                      <Link to={`/students/${s.id}`}>{s.name}</Link>
                    </th>
                    <td>{s.track}</td>
                    <td>{s.grade}</td>
                    <td>
                      {s.active_plan === null ? (
                        <span className="muted">بدون برنامهٔ فعال</span>
                      ) : (
                        <Link to={`/plans/${s.active_plan.id}`} aria-label={`مشاهدهٔ برنامهٔ ${s.name}`}>
                          <JalaliDate iso={s.active_plan.start_date} />
                          <span className="muted"> تا </span>
                          <JalaliDate iso={s.active_plan.end_date} />
                        </Link>
                      )}
                    </td>
                    <td>
                      {isPinLocked(s.pin_locked_until) ? (
                        <span className="badge badge-locked">PIN قفل است</span>
                      ) : null}
                    </td>
                    {!archived && <>
                      <td>{progress === undefined ? 'نامشخص / شروع‌نشده' : formatPct(progress)}</td>
                      <td>{!card ? 'نامشخص' : card.active_plan?.last_report_date ? <JalaliDate iso={card.active_plan.last_report_date} /> : 'ثبت نشده'}</td>
                      <td className="student-followup-actions">{card?.active_plan && card.active_plan.elapsed_days > 0 && <StatusChip color={card.active_plan.status_color} />}{card?.overdue_reports !== undefined && card.overdue_reports > 0 && <Link className="badge badge-locked" to={`/students/${s.id}/reports?settings=1`}>{formatCount(card.overdue_reports)} گزارش معوق</Link>}{endedPlan(entry, dashboard.data?.today ?? '') && card?.active_plan && <Link to={card.active_plan.ready_to_close ? `/plans/${card.active_plan.plan_id}` : `/students/${s.id}/reports?settings=1`}>{card.active_plan.ready_to_close ? 'بررسی و بستن برنامه' : 'تعیین تکلیف گزارش‌ها'}</Link>}</td>
                    </>}
                  </tr>
                ); })}
              </tbody>
            </table>
          </div>
    )}
    {!archived && <p className="hint muted">درصد پیشرفت مربوط به برنامهٔ فعلی هر نفر است؛ برنامهٔ شروع‌نشده یا اطلاعات ناموجود صفر حساب نمی‌شود.</p>}
  </>;
}
