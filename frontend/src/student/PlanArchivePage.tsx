import { useQuery } from '@tanstack/react-query';
import { Link, useParams } from 'react-router';
import { getMyPlanDetail, sqk } from '../api/student';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { AppIcon } from '../components/AppIcon';
import { JalaliDate } from '../components/JalaliDate';
import { QueryState } from '../components/QueryState';
import { STUDENT_PLANS } from './paths';
import { planStatusLabel } from './planView';
import { ReportReadOnly } from './ReportReadOnly';
import { studentErrorMessage } from './studentErrors';
import { TaskProgressList } from './TaskProgressList';
import { StudentPlanExplanation } from '../components/PlanExplanation';

const HOME = { to: STUDENT_PLANS, label: 'بازگشت به برنامه‌های قبلی' };

/** A plan id is a positive integer without leading zeros, like the server's. */
function parsePlanId(raw: string | undefined): number | null {
  return raw !== undefined && /^[1-9][0-9]*$/.test(raw) ? Number(raw) : null;
}

/** One past or current plan with its tasks and every report, with no form control anywhere. */
export function PlanArchivePage() {
  const { planId } = useParams();
  const id = parsePlanId(planId);
  useDocumentTitle('برنامه‌های قبلی', STUDENT_APP_NAME);
  const detail = useQuery({
    queryKey: sqk.planDetail(id ?? 0),
    queryFn: () => getMyPlanDetail(id as number),
    enabled: id !== null,
  });

  return (
    <>
      <Link className="back-link" to={STUDENT_PLANS}>
        <AppIcon name="arrow" />برنامه‌های قبلی
      </Link>
      {id === null ? (
        <div className="page-status">
          <p>برنامهٔ موردنظر پیدا نشد.</p>
          <Link to={HOME.to}>{HOME.label}</Link>
        </div>
      ) : (
        <QueryState query={detail} home={HOME} errorText={studentErrorMessage}>
          {(d) => (
            <>
              <h1>برنامهٔ قبلی</h1>
              <div className="student-plan-context">
                <AppIcon name="calendar" />
                <div>
                  <p className="student-range">
                    از <JalaliDate iso={d.plan.start_date} /> تا <JalaliDate iso={d.plan.end_date} />
                  </p>
                  <span className={`chip ${d.plan.current ? 'chip-green' : 'chip-none'}`}>
                    {planStatusLabel(d.plan)}
                  </span>
                </div>
              </div>

              <StudentPlanExplanation planId={d.plan.id} />

              <section className="student-section" aria-labelledby="archive-tasks-title">
                <div className="student-section-heading">
                  <h2 id="archive-tasks-title"><AppIcon name="chart" /> پیشرفت تسک‌ها</h2>
                </div>
                <TaskProgressList tasks={d.tasks} />
              </section>

              <section className="student-section" aria-labelledby="archive-reports-title">
                <div className="student-section-heading">
                  <h2 id="archive-reports-title"><AppIcon name="edit" /> گزارش‌های این برنامه</h2>
                </div>
                {d.reports.length === 0 ? (
                  <p>برای این برنامه گزارشی ثبت نشده است.</p>
                ) : (
                  d.reports.map((r) => (
                    <div key={`${r.plan_id}-${r.report_date}`} className="student-archive-report">
                      <h3>
                        <JalaliDate iso={r.report_date} weekday />
                      </h3>
                      <ReportReadOnly report={r} tasks={d.tasks} />
                    </div>
                  ))
                )}
              </section>
            </>
          )}
        </QueryState>
      )}
    </>
  );
}
