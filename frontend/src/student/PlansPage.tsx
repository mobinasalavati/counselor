import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { listMyPlans, sqk } from '../api/student';
import { STUDENT_APP_NAME, useDocumentTitle } from '../app/useDocumentTitle';
import { AppIcon } from '../components/AppIcon';
import { JalaliDate } from '../components/JalaliDate';
import { QueryState } from '../components/QueryState';
import { planArchivePath, STUDENT_HOME } from './paths';
import { planStatusLabel } from './planView';
import { studentErrorMessage } from './studentErrors';

const HOME = { to: STUDENT_HOME, label: 'بازگشت به برنامه' };

/** The student's plans that were ever active, newest first, each leading to a read-only archive. */
export function PlansPage() {
  useDocumentTitle('برنامه‌های قبلی', STUDENT_APP_NAME);
  const plans = useQuery({ queryKey: sqk.plans, queryFn: listMyPlans });

  return (
    <>
      <h1>برنامه‌های قبلی</h1>
      <p className="muted">برنامه‌هایی که تا امروز داشته‌ای؛ فقط برای مرور.</p>
      <QueryState
        query={plans}
        home={HOME}
        errorText={studentErrorMessage}
        isEmpty={(list) => list.length === 0}
        emptyText="هنوز برنامه‌ای نداشته‌ای."
      >
        {(list) => (
          <ul className="student-plans" aria-label="برنامه‌های قبلی">
            {list.map((p) => (
              <li key={p.id} className="card student-plan-item">
                <p className="student-plan-range">
                  از <JalaliDate iso={p.start_date} /> تا <JalaliDate iso={p.end_date} />
                </p>
                <span className={`chip ${p.current ? 'chip-green' : 'chip-none'}`}>
                  {planStatusLabel(p)}
                </span>
                <Link className="btn" to={planArchivePath(p.id)}>
                  مرور برنامه
                  <AppIcon name="arrow" />
                </Link>
              </li>
            ))}
          </ul>
        )}
      </QueryState>
    </>
  );
}
