import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { getPlanReports } from '../../api/analytics';
import { getPlan } from '../../api/plans';
import { qk } from '../../api/queryKeys';
import type { PlanDetail, Report, ReportEntry, TaskProgress } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { datesInRange, tehranToday } from '../../lib/dates';
import { formatCount, formatMinutes, formatNumber } from '../../lib/format';
import { amountText } from '../plans/TaskRow';
import { CounselorReportReview } from './CounselorReportReview';

export function ReportsPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <ReportsView key={planId} planId={planId} />;
}

function ReportsView({ planId }: { planId: number }) {
  useDocumentTitle('گزارش‌های برنامه');
  const plan = useQuery({ queryKey: qk.plan(planId), queryFn: () => getPlan(planId) });
  const reports = useQuery({
    queryKey: qk.reports(planId),
    queryFn: () => getPlanReports(planId),
  });

  return (
    <>
      <nav aria-label="مسیر" className="breadcrumb">
        <Link to={`/plans/${planId}`}>بازگشت به برنامه</Link>
      </nav>
      <h1>گزارش‌های برنامه</h1>
      <QueryState query={plan}>
        {(detail) => (
          <QueryState query={reports}>
            {(list) => <ReportDays plan={detail} reports={list} />}
          </QueryState>
        )}
      </QueryState>
    </>
  );
}

/** The days of the plan that have begun (start .. min(end, today in Tehran)), newest first. */
export function ReportDays({ plan, reports }: { plan: PlanDetail; reports: Report[] }) {
  if (plan.status === 'draft') {
    return <p className="page-status">این برنامه هنوز تأیید نشده است؛ گزارشی برای آن ثبت نمی‌شود.</p>;
  }
  const today = tehranToday();
  let last = plan.end_date;
  if (today < last) last = today;
  if (plan.start_date > last) {
    return <p className="page-status">برنامه هنوز شروع نشده است</p>;
  }
  const days = datesInRange(plan.start_date, last).reverse();
  const byDate = new Map(reports.map((r) => [r.report_date, r]));
  const reported = days.filter((d) => byDate.has(d)).length;
  const tasks = new Map(plan.tasks.map((t) => [t.id, t]));

  return (
    <>
      <p className="report-summary">
        <strong>
          {formatCount(reported)} روز گزارش از {formatCount(days.length)} روز
        </strong>
      </p>
      <div className="table-wrap">
        <table className="table">
          <caption className="sr-only">گزارش‌های روزانهٔ برنامه</caption>
          <thead>
            <tr>
              <th scope="col">روز</th>
              <th scope="col">گزارش</th>
            </tr>
          </thead>
          <tbody>
            {days.map((day) => {
              const report = byDate.get(day);
              return (
                <tr key={day}>
                  <th scope="row">
                    <JalaliDate iso={day} weekday />
                  </th>
                  <td>
                    {report ? (
                      <><ReportBody report={report} tasks={tasks} /><CounselorReportReview report={report} /></>
                    ) : (
                      <span className="muted">
                        {day === today ? 'امروز — هنوز گزارش نداده' : 'گزارش نداده'}
                      </span>
                    )}
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
    </>
  );
}

function ReportBody({ report, tasks }: { report: Report; tasks: Map<number, TaskProgress> }) {
  const hasNote = report.note !== null && report.note !== '';
  if (!hasNote && report.entries.length === 0) {
    return <span className="muted">گزارش بدون جزئیات</span>;
  }
  return (
    <>
      {hasNote && <p className="report-note">{report.note}</p>}
      {report.entries.length > 0 && (
        <ul className="report-entries">
          {report.entries.map((entry) => {
            const task = tasks.get(entry.task_id);
            return (
              <li key={entry.task_id}>
                <span className="entry-title">{task?.title ?? 'تسک حذف‌شده'}</span>:{' '}
                <bdi>{entryText(entry, task)}</bdi>
              </li>
            );
          })}
        </ul>
      )}
    </>
  );
}

function count(value: number | null): string {
  return value === null ? '—' : formatCount(value);
}

/** A test entry as «درست · غلط · نزده», a study entry as its amount with the task's unit. */
function entryText(entry: ReportEntry, task: TaskProgress | undefined): string {
  const isTest =
    task !== undefined
      ? task.task_type === 'test'
      : entry.correct !== null || entry.wrong !== null || entry.blank !== null;
  const time = ` · ${formatMinutes(entry.minutes)}`;
  if (isTest) {
    return `درست ${count(entry.correct)} · غلط ${count(entry.wrong)} · نزده ${count(entry.blank)}${time}`;
  }
  if (entry.amount === null) return `—${time}`;
  const amount =
    task !== undefined ? amountText(entry.amount, task.unit) : formatNumber(entry.amount);
  return `${amount}${time}`;
}
