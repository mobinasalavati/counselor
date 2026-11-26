import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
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

const HOME = { to: '/me', label: 'بازگشت به برنامه' };

export function TodayPage() {
  const { profile } = useStudentSession();
  useDocumentTitle('برنامهٔ من', STUDENT_APP_NAME);
  const plan = useQuery({ queryKey: sqk.plan, queryFn: getMyPlan });
  const reports = useQuery({ queryKey: sqk.reports, queryFn: listMyReports });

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
        <StudyArtwork variant="photo" className="welcome-photo" />
      </section>
      {noPlan ? (
        <div className="page-status">
          <StudyArtwork />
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

                <section className="student-section" aria-labelledby="student-days-title">
                  <div className="student-section-heading">
                    <h2 id="student-days-title"><AppIcon name="edit" /> گزارش روزانه</h2>
                    <span>فرصتی برای مرور روزت</span>
                  </div>
                  {phase === 'open' ? (
                    <QueryState query={reports} home={HOME} errorText={studentErrorMessage}>
                      {(list) => (
                        <>
                          {isReportable(p, p.today) ? (
                            <section className="today-action" aria-labelledby="today-action-title">
                              <span className="today-action-icon"><AppIcon name="edit" /></span>
                              <div>
                                <h3 id="today-action-title">گزارش امروز</h3>
                                <p>امروزت هرطور گذشته، از همین‌جا ثبتش کن.</p>
                              </div>
                              <Link className="btn btn-primary" to={reportPath(p.today)}>
                                {reportFor(list, p.plan.id, p.today)
                                  ? 'ویرایش گزارش امروز'
                                  : 'ثبت گزارش امروز'}
                                <AppIcon name="arrow" />
                              </Link>
                            </section>
                          ) : null}
                          <DayList
                            days={reportableDays(p)}
                            today={p.today}
                            planId={p.plan.id}
                            reports={list}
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
