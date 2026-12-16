import { Link } from 'react-router';
import { progressPath, reportingSettingsPath } from './paths';

export function StudentReportLinks({ studentId, planId, current }: {
  studentId: number;
  planId?: number;
  current?: 'progress' | 'reporting';
}) {
  return (
    <nav aria-label="گزارش‌های دانش‌آموز" className="row-actions student-report-actions">
      {current !== 'progress' && (
        <Link className="btn btn-primary" to={progressPath(studentId)}>گزارش‌ها و نمودارها</Link>
      )}
      {current !== 'reporting' && (
        <Link className="btn" to={reportingSettingsPath(studentId)}>تنظیم مهلت گزارش</Link>
      )}
      {planId !== undefined && (
        <Link className="btn btn-quiet" to={`/plans/${planId}/reports`}>گزارش‌های روزانه</Link>
      )}
    </nav>
  );
}
