import { useQuery } from '@tanstack/react-query';
import { Link, useSearchParams } from 'react-router';
import { qk } from '../../api/queryKeys';
import { listStudents } from '../../api/students';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { JalaliDate } from '../../components/JalaliDate';
import { QueryState } from '../../components/QueryState';
import { AppIcon } from '../../components/AppIcon';
import { isPinLocked } from './studentUtils';

export function StudentsPage() {
  useDocumentTitle('دانش‌آموزان');
  const [params, setParams] = useSearchParams();
  const archived = params.get('archived') === '1';
  const students = useQuery({
    queryKey: qk.students(archived),
    queryFn: () => listStudents(archived),
  });

  function show(next: boolean) {
    setParams(next ? { archived: '1' } : {}, { replace: true });
  }

  return (
    <>
      <div className="page-head">
        <div className="counselor-list-title">
          <span className="intro-icon"><AppIcon name="users" /></span>
          <div><h1>دانش‌آموزان</h1><p className="muted">همراهان شما در مسیر یادگیری؛ اطلاعات و برنامهٔ هر نفر در یک نگاه.</p></div>
        </div>
        <Link className="btn btn-primary" to="/students/new">
          <AppIcon name="users" />دانش‌آموز جدید
        </Link>
      </div>
      <div className="toggle-group">
        <button
          type="button"
          className="btn btn-quiet"
          aria-pressed={!archived}
          onClick={() => show(false)}
        >
          فعال‌ها
        </button>
        <button
          type="button"
          className="btn btn-quiet"
          aria-pressed={archived}
          onClick={() => show(true)}
        >
          بایگانی‌شده‌ها
        </button>
      </div>
      <QueryState
        query={students}
        isEmpty={(list) => list.length === 0}
        emptyText="دانش‌آموزی یافت نشد"
      >
        {(list) => (
          <div className="table-wrap">
            <table className="table">
              <caption className="sr-only">
                {archived ? 'دانش‌آموزان بایگانی‌شده' : 'دانش‌آموزان فعال'}
              </caption>
              <thead>
                <tr>
                  <th scope="col">نام</th>
                  <th scope="col">رشته</th>
                  <th scope="col">پایه</th>
                  <th scope="col">برنامهٔ فعال</th>
                  <th scope="col">وضعیت</th>
                </tr>
              </thead>
              <tbody>
                {list.map((s) => (
                  <tr key={s.id}>
                    <th scope="row">
                      <Link to={`/students/${s.id}`}>{s.name}</Link>
                    </th>
                    <td>{s.track}</td>
                    <td>{s.grade}</td>
                    <td>
                      {s.active_plan === null ? (
                        <span className="muted">بدون برنامهٔ فعال</span>
                      ) : (
                        <>
                          <JalaliDate iso={s.active_plan.start_date} />
                          <span className="muted"> تا </span>
                          <JalaliDate iso={s.active_plan.end_date} />
                        </>
                      )}
                    </td>
                    <td>
                      {isPinLocked(s.pin_locked_until) ? (
                        <span className="badge badge-locked">PIN قفل است</span>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </QueryState>
    </>
  );
}
