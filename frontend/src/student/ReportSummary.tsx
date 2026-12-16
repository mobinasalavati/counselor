import type { Report } from '../api/types';
import { formatMinutes } from '../lib/format';
import type { ReportReadOnlyTask } from './ReportReadOnly';

export function ReportSummary({ report, tasks }: { report: Report; tasks: ReportReadOnlyTask[] }) {
  const known = report.entries.filter(entry => entry.minutes !== null);
  const minutes = known.reduce((total, entry) => total + (entry.minutes ?? 0), 0);
  const byId = new Map(tasks.map(task => [task.id, task.subject_name]));
  const subjects = new Map<string, number>();
  for (const entry of known) { const subject = byId.get(entry.task_id); if (subject) subjects.set(subject, (subjects.get(subject) ?? 0) + (entry.minutes ?? 0)); }
  return <section aria-label="خلاصهٔ گزارش ثبت‌شده" className="report-receipt-summary">
    {report.activity_kind === 'no_study' ? <><p>گزارش صادقانهٔ این روز ثبت شده است.</p><p>این روز مطالعه نداشتم؛ زمان مطالعه: صفر.</p></> : <>
      <p>{known.length ? `زمان ثبت‌شده: ${formatMinutes(minutes)}` : 'زمان مطالعه نامشخص است؛ زمانی در این گزارش ثبت نشده است.'}</p>
      {known.length > 0 && known.length < report.entries.length && <p className="muted">زمان بعضی تسک‌ها ثبت نشده؛ جمع بالا فقط زمان‌های معلوم است.</p>}
      {subjects.size > 0 && <ul>{[...subjects].sort((a, b) => b[1] - a[1]).map(([name, value]) => <li key={name}>{name}: {formatMinutes(value)}</li>)}</ul>}
    </>}
  </section>;
}
