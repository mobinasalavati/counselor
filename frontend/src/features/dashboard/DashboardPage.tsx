import { useQuery } from '@tanstack/react-query';
import { useEffect } from 'react';
import { Link, useSearchParams } from 'react-router';
import { getDashboard } from '../../api/analytics';
import { qk } from '../../api/queryKeys';
import { listStudents } from '../../api/students';
import type { Dashboard, StudentListItem } from '../../api/types';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { AppIcon } from '../../components/AppIcon';
import { StudyArtwork } from '../../components/StudyArtwork';
import { DashboardCard } from './DashboardCard';
import { DashboardSummary } from './DashboardSummary';
import { CounselorSpotlight } from '../../components/CounselorSpotlight';
import { dashboardEntries, type CohortEntry } from '../students/cohort';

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
  const [params, setParams] = useSearchParams();
  useEffect(() => {
    if (!['q', 'track', 'status', 'sort'].some(key => params.has(key))) return;
    setParams(old => { const next = new URLSearchParams(old); for (const key of ['q', 'track', 'status', 'sort']) next.delete(key); return next; }, { replace: true });
  }, [params, setParams]);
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
            <Link data-tour="counselor-add-student" className="btn counselor-welcome-action" to="/students/new">
              <AppIcon name="users" /> دانش‌آموز جدید
            </Link>
          ) : null}
        </div>
        <div className="counselor-welcome-art"><StudyArtwork variant="counselor" /></div>
      </section>
      <QueryState query={dashboard}>
        {(data) => <>
          <CounselorSpotlight id="counselor-start" title="راهنمای شروع مشاور" autoShow={data.students.length === 0} steps={[
            { id: 'start', target: '[data-tour="counselor-empty"]', title: 'از اینجا شروع کن', body: 'کار با پنج قدم راه می‌افته: ثبت دانش‌آموز، افزودن درس‌ها، ساخت و فعال‌سازی برنامه، تنظیم مهلت گزارش شبانه و هر روز یک نگاه به داشبورد. اول دانش‌آموز اولت رو ثبت کن.' },
            { id: 'add', target: '[data-tour="counselor-add-student"]', title: 'افزودن دانش‌آموز', body: 'پروندهٔ تازه با این دکمه ساخته می‌شه. بعد از ثبت، لینک و PIN ورود دانش‌آموز نمایش داده می‌شه؛ PIN فقط یک‌بار دیده می‌شه، پس همون موقع فقط به خود دانش‌آموز بده. بعدش درس‌ها رو اضافه کن و برنامه بساز.' },
            { id: 'students', target: '[data-tour="counselor-students"]', title: 'دانش‌آموزان', body: 'پرونده‌ها همین‌جاست. داخل هر پرونده برای درس‌ها، برنامه، گزارش و دسترسی دانش‌آموز یک راهنمای جدا هم هست که مرحله‌های ناتمام رو نشون می‌ده.' },
            { id: 'summary', target: '[data-tour="counselor-summary"]', title: 'خلاصهٔ وضعیت', body: 'اینجا تعداد دانش‌آموزان فعال رو می‌بینی. با کلیک روی این کارت، فهرستشون باز می‌شه.' },
            { id: 'status', target: '[data-tour="counselor-legend"]', title: 'رنگ وضعیت‌ها', body: 'هر روز اول ببین کی «نیاز به توجه» داره. رنگ‌ها رو سرور از پیشرفت واقعی و پایبندی به گزارش حساب می‌کنه؛ توضیح دقیقش همین‌جاست.' },
          ]} />
          {
          data.students.length === 0 ? (
            <div className="page-status" data-tour="counselor-empty">
              <StudyArtwork variant="progress" />
              <p>دانش‌آموز فعالی ندارید</p>
              <Link data-tour="counselor-add-student" className="btn btn-primary" to="/students/new">
                افزودن دانش‌آموز
              </Link>
            </div>
          ) : (
            <>
              <div className="dashboard-section-head">
                <h2><AppIcon name="users" /> مسیر دانش‌آموزان</h2>
                <p className="dash-today"><AppIcon name="calendar" /> امروز: <JalaliDate iso={data.today} weekday /></p>
              </div>
              <DashboardCohort data={data} students={students.data} locked={locked} />
              <aside className="dashboard-guide" data-tour="counselor-legend" aria-labelledby="dashboard-guide-title">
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
          )}</>
        }
      </QueryState>
    </>
  );
}

function DashboardCohort({ data, students, locked }: { data: Dashboard; students: StudentListItem[] | undefined; locked: Set<number> }) {
  const dates = new Map(students?.map(student => [student.id, student.created_at]));
  const entries: CohortEntry[] = data.students.map(card => ({ id: card.student_id, name: card.name, track: card.track, createdAt: dates.get(card.student_id), card }));
  const visible = dashboardEntries(entries, data.today);
  return <>
    <DashboardSummary entries={entries} today={data.today} />
    <p><Link className="btn btn-quiet" to="/students">همهٔ دانش‌آموزان و جست‌وجو<AppIcon name="users" /></Link></p>
    <ul className="dash-grid">{visible.map(entry => entry.card && <DashboardCard key={entry.id} card={entry.card} today={data.today} pinLocked={locked.has(entry.id)} />)}</ul>
  </>;
}
