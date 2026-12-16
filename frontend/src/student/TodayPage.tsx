import { useQuery } from '@tanstack/react-query';
import { Link, useLocation } from 'react-router';
import { isApiError } from '../api/errors';
import { getMyPlan, listMyReports, sqk } from '../api/student';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { JalaliDate } from '../components/JalaliDate';
import { AppIcon } from '../components/AppIcon';
import { StudyArtwork } from '../components/StudyArtwork';
import { QueryState } from '../components/QueryState';
import { formatJalali } from '../lib/jalali';
import { DayList } from './DayList';
import { TaskProgressList } from './TaskProgressList';
import { isReportable, planPhase, reportableDays, reportFor } from './planView';
import { planArchivePath, reportPath } from './paths';
import { useStudentSession } from './StudentSession';
import { studentErrorMessage } from './studentErrors';
import { MotivationPanel } from './MotivationPanel';
import { ReportSummary } from './ReportSummary';
import { StudentPlanExplanation } from '../components/PlanExplanation';
import type { Report } from '../api/types';
import { deadlineLabel } from '../api/accountability';
import { useReportingStatus } from './ReportingStatusContext';
import { LatestReportFeedback } from './LatestReportFeedback';

const HOME = { to: '/me', label: 'بازگشت به برنامه' };

export function TodayPage() {
  const location = useLocation();
  const receipt = (location.state as { reportReceipt?: Report } | null)?.reportReceipt;
  const { profile } = useStudentSession();
  useDocumentTitle('برنامهٔ من', STUDENT_APP_NAME);
  const plan = useQuery({ queryKey: sqk.plan, queryFn: getMyPlan });
  const reports = useQuery({ queryKey: sqk.reports, queryFn: listMyReports });
  const status = useReportingStatus();
  const p = !plan.isError ? plan.data : undefined;
  const list = !reports.isError ? reports.data : undefined;
  const showToday = !!p && !!list && planPhase(p) === 'open' && isReportable(p, p.today);
  const todayReport = p && list ? reportFor(list, p.plan.id, p.today) : undefined;
  const duty = status?.today === p?.today ? status?.obligations.find(item => item.report_date === p?.today && item.plan_id === p?.plan.id && item.state !== 'cancelled') : undefined;
  const submitted = !!todayReport || !!duty && (duty.submitted_at !== null || duty.state === 'on_time' || duty.state === 'late');
  const finalized = !!duty && (duty.state === 'late' || !!status && Date.parse(duty.due_at) <= Date.parse(status.server_time));
  const serverToday = status?.today ?? p?.today;
  const latest = list ? [...list].filter(report => !serverToday || report.report_date <= serverToday).sort((a, b) => b.report_date.localeCompare(a.report_date) || Number(b.plan_id === p?.plan.id) - Number(a.plan_id === p?.plan.id) || b.updated_at.localeCompare(a.updated_at))[0] : undefined;

  // No active plan is a normal state for a student, not a failure. It wins over any cached plan: a
  // plan that closed while the student was using the app must not stay on screen.
  const noPlan = isApiError(plan.error, 'plan_not_active') && plan.error.status === 409;

  return (
    <>
      <section className="student-welcome">
        <div className="student-welcome-copy">
          <p className="eyebrow">
            <AppIcon name="spark" /> برای خودت، برای آینده‌ات
          </p>
          <h1>برنامهٔ من</h1>
          <p className="welcome-name">
            {profile?.name ? `سلام ${profile.name}، خوش اومدی!` : 'خوش اومدی!'}
          </p>
          <p className="muted">هر روز یک قدم؛ با ریتم خودت جلو برو.</p>
        </div>
        <StudyArtwork variant="student" className="welcome-photo" />
      </section>
      {receipt && <ReportSummary report={receipt} tasks={plan.data?.tasks ?? []} />}
      {showToday && p && <section className="today-action" aria-labelledby="today-action-title">
        <span className="today-action-icon"><AppIcon name="edit" /></span>
        <div>
          <h2 id="today-action-title">گزارش امروز</h2>
          <p><JalaliDate iso={p.today} weekday /></p>
          <p>{duty?.state === 'waived' ? 'امروز از گزارش معافی.' : submitted ? 'گزارش امروزت ثبت شده؛ اگر لازم بود، می‌تونی مرورش کنی.' : 'امروزت هرطور گذشته، از همین‌جا ثبتش کن.'}</p>
          {duty && !['waived', 'cancelled'].includes(duty.state) ? <p className="today-deadline">مهلت این گزارش: ساعت <bdi>{deadlineLabel(duty.due_at)}</bdi> به وقت تهران</p> : !duty && status?.today === p.today && !status.current_policy.enabled ? <p className="muted">گزارش امروز اختیاریه.</p> : null}
        </div>
        {duty?.state !== 'waived' && <Link className="btn btn-primary" to={reportPath(p.today)}>{submitted ? finalized ? 'مشاهدهٔ گزارش امروز' : 'ویرایش گزارش امروز' : 'ثبت گزارش امروز'}<AppIcon name="arrow" /></Link>}
      </section>}
      {!showToday && status?.reminder && status.reminder.report_date === status.today && <p className="alert"><Link to={reportPath(status.reminder.report_date)}>ثبت گزارش امروز</Link></p>}
      {latest && <LatestReportFeedback key={`${latest.plan_id}/${latest.report_date}/${latest.revision ?? 0}`} report={latest} />}
      <MotivationPanel />
      {noPlan ? (
        <div className="page-status">
          <StudyArtwork variant="progress" />
          <p>هنوز برنامهٔ فعالی برای شما ثبت نشده است.</p>
        </div>
      ) : (
        <QueryState query={plan} home={HOME} errorText={studentErrorMessage}>
          {(p) => {
            const phase = planPhase(p);
            return (
              <>
                <div className="student-plan-context">
                  <AppIcon name="calendar" />
                  <div>
                    <p className="student-range">
                      از <JalaliDate iso={p.plan.start_date} /> تا <JalaliDate iso={p.plan.end_date} />
                    </p>
                    <p className="student-today">
                      امروز: <JalaliDate iso={p.today} weekday />
                    </p>
                  </div>
                </div>

                <StudentPlanExplanation planId={p.plan.id} />

                <section className="student-section" aria-labelledby="student-days-title">
                  <div className="student-section-heading">
                    <h2 id="student-days-title"><AppIcon name="edit" /> گزارش روزانه</h2>
                    <span>فرصتی برای مرور روزت</span>
                  </div>
                  {phase === 'open' ? (
                    <QueryState query={reports} home={HOME} errorText={studentErrorMessage}>
                      {(list) => (
                        <>
                          <DayList
                            days={reportableDays(p)}
                            today={p.today}
                            planId={p.plan.id}
                            reports={list}
                            todayActionElsewhere={showToday}
                          />
                        </>
                      )}
                    </QueryState>
                  ) : phase === 'not_started' ? (
                    <p>
                      {`برنامهٔ شما از ${formatJalali(p.plan.start_date, { weekday: true })} شروع می‌شود؛ از همان روز می‌توانید گزارش ثبت کنید.`}
                    </p>
                  ) : (
                    <p>مهلت ثبت گزارش برای این برنامه تمام شده است.</p>
                  )}
                </section>

                <section className="student-section" aria-labelledby="student-tasks-title">
                  <div className="student-section-heading">
                    <h2 id="student-tasks-title"><AppIcon name="chart" /> پیشرفت تسک‌ها</h2>
                    <span>نگاهی به مسیر مطالعه‌ات</span>
                  </div>
                  <TaskProgressList tasks={p.tasks} />
                </section>

                <p>
                  <Link to={planArchivePath(p.plan.id)}>همهٔ گزارش‌های این برنامه</Link>
                </p>
              </>
            );
          }}
        </QueryState>
      )}
    </>
  );
}
