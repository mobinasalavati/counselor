import type { Report, ReportEntry, TaskType, Unit } from '../api/types';
import { formatCount, formatMinutes, formatNumber } from '../lib/format';
import { UNIT_LABEL } from '../lib/labels';
import { StudentReportFeedback } from '../components/ReportFeedback';

export interface ReportReadOnlyTask {
  id: number;
  title: string;
  subject_name: string;
  task_type: TaskType;
  unit: Unit;
}

function count(value: number | null): string {
  return value === null ? '—' : formatCount(value);
}

function valueText(entry: ReportEntry, task: ReportReadOnlyTask): string {
  if (task.task_type === 'test') {
    return `درست ${count(entry.correct)} · غلط ${count(entry.wrong)} · نزده ${count(entry.blank)}`;
  }
  return entry.amount === null ? '—' : `${formatNumber(entry.amount)} ${UNIT_LABEL[task.unit]}`;
}

/**
 * A saved report with no form controls: the note and one line per reported task. A legacy entry
 * without minutes reads «زمان: ثبت نشده», never zero.
 */
export function ReportReadOnly({
  report,
  tasks,
}: {
  report: Report;
  tasks: ReportReadOnlyTask[];
}) {
  const byId = new Map(tasks.map((t) => [t.id, t]));
  const hasNote = report.note !== null && report.note !== '';
  return (
    <div className="card student-report-readonly-card">
      <StudentReportFeedback planId={report.plan_id} date={report.report_date} feedback={report.feedback} />
      {hasNote ? <p className="report-note">{report.note}</p> : null}
      {report.entries.length === 0 ? (
        <p className="muted">{report.activity_kind === 'no_study' ? 'این روز مطالعه نداشتم؛ زمان مطالعه: صفر.' : report.activity_kind === 'unassigned' ? 'مطالعه خارج از تسک‌ها؛ زمان مطالعه ثبت نشده است.' : 'برای این روز موردی ثبت نشده است.'}</p>
      ) : (
        <ul className="student-report-readonly">
          {report.entries.map((entry) => {
            const task = byId.get(entry.task_id);
            return (
              <li key={entry.task_id}>
                <span className="entry-title">
                  {task === undefined ? 'تسک حذف‌شده' : `${task.subject_name} — ${task.title}`}
                </span>
                {': '}
                {task !== undefined ? <bdi>{valueText(entry, task)}</bdi> : null}
                {task !== undefined ? ' · ' : null}
                <span>{`زمان: ${formatMinutes(entry.minutes)}`}</span>
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
