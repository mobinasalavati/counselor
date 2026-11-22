import { useQuery } from '@tanstack/react-query';
import { isApiError } from '../api/errors';
import { getMyPlan, listMyReports, sqk } from '../api/student';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { JalaliDate } from '../components/JalaliDate';
import { QueryState } from '../components/QueryState';
import { formatJalali } from '../lib/jalali';
import { DayList } from './DayList';
import { TaskProgressList } from './TaskProgressList';
import { planPhase, reportableDays } from './planView';

const HOME = { to: '/me', label: 'بازگشت به برنامه' };

export function TodayPage() {
  useDocumentTitle('برنامهٔ من', STUDENT_APP_NAME);
  const plan = useQuery({ queryKey: sqk.plan, queryFn: getMyPlan });
  const reports = useQuery({ queryKey: sqk.reports, queryFn: listMyReports });

  // No active plan is a normal state for a student, not a failure.
  const noPlan =
    plan.data === undefined &&
    isApiError(plan.error) &&
    plan.error.status === 409 &&
    plan.error.code === 'plan_not_active';

  return (
    <>
      <h1>برنامهٔ من</h1>
      {noPlan ? (
        <p className="page-status">هنوز برنامهٔ فعالی برای شما ثبت نشده است.</p>
      ) : (
        <QueryState query={plan} home={HOME}>
          {(p) => {
            const phase = planPhase(p);
            return (
              <>
                <p className="student-range">
                  از <JalaliDate iso={p.plan.start_date} /> تا <JalaliDate iso={p.plan.end_date} />
                </p>
                <p className="student-today">
                  امروز: <JalaliDate iso={p.today} weekday />
                </p>

                <section className="student-section" aria-labelledby="student-days-title">
                  <h2 id="student-days-title">گزارش روزانه</h2>
                  {phase === 'open' ? (
                    <QueryState query={reports} home={HOME}>
                      {(list) => (
                        <DayList
                          days={reportableDays(p)}
                          today={p.today}
                          planId={p.plan.id}
                          reports={list}
                        />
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
                  <h2 id="student-tasks-title">پیشرفت تسک‌ها</h2>
                  <TaskProgressList tasks={p.tasks} />
                </section>
              </>
            );
          }}
        </QueryState>
      )}
    </>
  );
}
