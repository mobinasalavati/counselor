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
import { StudyArtwork } from '../../components/StudyArtwork';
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
      <section className="counselor-welcome">
        <div className="counselor-welcome-copy">
          <p className="eyebrow"><AppIcon name="leaf" /> همراه هر قدم، تا رسیدن به هدف</p>
          <h1>داشبورد</h1>
          <p>نگاهی روشن به مسیر دانش‌آموزانتان.</p>
          <p className="counselor-welcome-hint">گزارش‌ها را مرور کنید و قدم بعدی هر برنامه را با اطمینان بردارید.</p>
          {dashboard.data?.students.length !== 0 ? (
            <Link className="btn counselor-welcome-action" to="/students/new">
              <AppIcon name="users" /> دانش‌آموز جدید
            </Link>
          ) : null}
        </div>
        <div className="counselor-welcome-art"><StudyArtwork /></div>
      </section>
      <QueryState query={dashboard}>
        {(data) =>
          data.students.length === 0 ? (
            <div className="page-status">
              <StudyArtwork />
              <p>هنوز دانش‌آموزی ثبت نکرده‌اید</p>
              <Link className="btn btn-primary" to="/students/new">
                افزودن دانش‌آموز
              </Link>
            </div>
          ) : (
            <>
              <div className="dashboard-section-head">
                <h2><AppIcon name="users" /> مسیر دانش‌آموزان</h2>
                <p className="dash-today"><AppIcon name="calendar" /> امروز: <JalaliDate iso={data.today} weekday /></p>
              </div>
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
              <aside className="dashboard-guide" aria-labelledby="dashboard-guide-title">
                <span className="dashboard-guide-icon"><AppIcon name="chart" /></span>
                <div>
                  <h2 id="dashboard-guide-title">راهنمای وضعیت برنامه‌ها</h2>
                  <p className="dash-legend muted" data-testid="dashboard-legend">
                    رنگ هر دانش‌آموز را سرور محاسبه می‌کند: «مطابق برنامه» یعنی پیشرفت کل دست‌کم
                    ۹۰٪ پیشرفت مورد انتظار تا امروز است، «کمی عقب» یعنی دست‌کم ۶۰٪ آن، و
                    «نیاز به توجه» یعنی کمتر از آن یا پایبندی کمتر از ۵۰٪ (پایبندی یعنی سهم
                    روزهایی که گزارش ثبت شده).
                  </p>
                </div>
              </aside>
            </>
          )
        }
      </QueryState>
    </>
  );
}
