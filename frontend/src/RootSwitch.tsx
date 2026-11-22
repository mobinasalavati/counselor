import { Suspense, lazy } from 'react';
import { useLocation } from 'react-router';
import { isStudentPath } from './student/paths';

const StudentApp = lazy(() =>
  import('./student/StudentApp').then((m) => ({ default: m.StudentApp })),
);
const CounselorApp = lazy(() =>
  import('./app/CounselorApp').then((m) => ({ default: m.CounselorApp })),
);

/**
 * One bundle, two lazy apps: a plain conditional (not two routes), so `StudentApp` stays mounted while
 * the student moves from `/s/<token>` to `/me`, and a counselor never downloads the student code.
 */
export function RootSwitch() {
  const { pathname } = useLocation();
  return (
    <Suspense
      fallback={
        <div className="page-status" role="status">
          در حال بارگذاری…
        </div>
      }
    >
      {isStudentPath(pathname) ? <StudentApp /> : <CounselorApp />}
    </Suspense>
  );
}
