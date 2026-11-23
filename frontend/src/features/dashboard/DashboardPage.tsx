import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { getDashboard } from '../../api/analytics';
import { qk } from '../../api/queryKeys';
import { listStudents } from '../../api/students';
import type { StudentListItem } from '../../api/types';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { AppIcon } from '../../components/AppIcon';
import { DashboardCard } from './DashboardCard';

/** Ids of students whose PIN is locked right now (`Date.now()`, never a calendar-date parse). */
function lockedStudentIds(students: StudentListItem[] | undefined): Set<number> {
  const now = Date.now();
  const ids = new Set<number>();
  for (const s of students ?? []) {
    if (s.pin_locked_until === null) continue;
    const until = Date.parse(s.pin_locked_until);
    if (Number.isFinite(until) && until > now) ids.add(s.id);
  }
  return ids;
}

export function DashboardPage() {
  useDocumentTitle('داشبورد');
  const dashboard = useQuery({
    queryKey: qk.dashboard,
    queryFn: getDashboard,
    refetchInterval: 60_000,
  });
  // The PIN lock badge is an extra: a failure here leaves the badges out and never breaks the page.
  const students = useQuery({
    queryKey: qk.students(false),
    queryFn: () => listStudents(false),
  });
  const locked = lockedStudentIds(students.data);

  return (
    <>
      <div className="counselor-page-intro"><span className="intro-icon"><AppIcon name="chart" /></span><div><p className="eyebrow">یک نگاه، برای همراهی بهتر</p><h1>داشبورد</h1><p className="muted">وضعیت دانش‌آموزان و قدم بعدی هر برنامه را مرور کنید.</p></div></div>
      <QueryState query={dashboard}>
        {(data) =>
          data.students.length === 0 ? (
            <div className="page-status">
              <p>هنوز دانش‌آموزی ثبت نکرده‌اید</p>
              <Link className="btn btn-primary" to="/students/new">
                افزودن دانش‌آموز
              </Link>
            </div>
          ) : (
            <>
              <p className="dash-today">
                امروز: <JalaliDate iso={data.today} weekday />
              </p>
              <p className="dash-legend muted" data-testid="dashboard-legend">
                رنگ هر دانش‌آموز را سرور محاسبه می‌کند: «مطابق برنامه» یعنی پیشرفت کل دست‌کم
                ۹۰٪ پیشرفت مورد انتظار تا امروز است، «کمی عقب» یعنی دست‌کم ۶۰٪ آن، و
                «نیاز به توجه» یعنی کمتر از آن یا پایبندی کمتر از ۵۰٪ (پایبندی یعنی سهم
                روزهایی که گزارش ثبت شده).
              </p>
              <ul className="dash-grid">
                {data.students.map((card) => (
                  <DashboardCard
                    key={card.student_id}
                    card={card}
                    today={data.today}
                    pinLocked={locked.has(card.student_id)}
                  />
                ))}
              </ul>
            </>
          )
        }
      </QueryState>
    </>
  );
}
