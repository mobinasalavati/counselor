import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';
import { getSubjectHistory } from '../../api/analytics';
import { qk } from '../../api/queryKeys';
import { getStudent } from '../../api/students';
import type { SubjectHistory } from '../../api/types';
import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { JalaliDate } from '../../components/JalaliDate';
import { Count, Pct, Score } from '../../components/Num';
import { QueryState } from '../../components/QueryState';
import { formatJalali } from '../../lib/jalali';
import { HistoryChart } from './HistoryChart';

export function SubjectHistoryPage() {
  const studentId = useIdParam('studentId');
  const subjectId = useIdParam('subjectId');
  if (studentId === null || subjectId === null) return <NotFoundPage />;
  return (
    <HistoryView key={`${studentId}-${subjectId}`} studentId={studentId} subjectId={subjectId} />
  );
}

function HistoryView({ studentId, subjectId }: { studentId: number; subjectId: number }) {
  const history = useQuery({
    queryKey: qk.history(studentId, subjectId),
    queryFn: () => getSubjectHistory(studentId, subjectId),
  });
  const student = useQuery({
    queryKey: qk.student(studentId),
    queryFn: () => getStudent(studentId),
  });
  const subjectName = history.data?.subject_name;
  const heading = subjectName === undefined ? 'روند درس' : `روند درس ${subjectName}`;
  useDocumentTitle(heading);

  return (
    <>
      <nav aria-label="مسیر" className="breadcrumb">
        <Link to={`/students/${studentId}`}>{student.data?.name ?? 'بازگشت به دانش‌آموز'}</Link>
      </nav>
      <h1>{heading}</h1>
      <QueryState
        query={history}
        isEmpty={(data) => data.points.length === 0}
        emptyText="هنوز برنامهٔ بسته‌شده‌ای با این درس وجود ندارد"
      >
        {(data) => <HistoryBody history={data} />}
      </QueryState>
    </>
  );
}

function HistoryBody({ history }: { history: SubjectHistory }) {
  return (
    <>
      <section aria-labelledby="chart-heading" className="card section">
        <h2 id="chart-heading">نمودار</h2>
        <HistoryChart points={history.points} />
      </section>
      <section aria-labelledby="table-heading" className="card section">
        <h2 id="table-heading">برنامه‌های بسته‌شده</h2>
        <div className="table-wrap">
          <table className="table">
            <caption className="sr-only">تکمیل و درصد تست این درس در برنامه‌های بسته‌شده</caption>
            <thead>
              <tr>
                <th scope="col">بازهٔ برنامه</th>
                <th scope="col">تکمیل</th>
                <th scope="col">درصد تست</th>
                <th scope="col">سؤال کارشده</th>
                <th scope="col">تحلیل</th>
              </tr>
            </thead>
            <tbody>
              {history.points.map((point) => (
                <tr key={point.plan_id}>
                  <th scope="row">
                    <JalaliDate iso={point.start_date} /> تا <JalaliDate iso={point.end_date} />
                  </th>
                  <td>
                    <Pct value={point.completion_pct} />
                  </td>
                  <td>
                    <Score value={point.score_pct} />
                  </td>
                  <td>
                    <Count value={point.attempted_total} />
                  </td>
                  <td>
                    <Link
                      to={`/plans/${point.plan_id}/analysis`}
                      aria-label={`مشاهدهٔ تحلیل برنامهٔ ${formatJalali(point.start_date)} تا ${formatJalali(point.end_date)}`}
                    >
                      مشاهدهٔ تحلیل
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </section>
    </>
  );
}
