import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';

export function StudentPage() {
  const studentId = useIdParam('studentId');
  if (studentId === null) return <NotFoundPage />;
  return <StudentDetail />;
}

function StudentDetail() {
  useDocumentTitle('دانش‌آموز');
  return <h1>دانش‌آموز</h1>;
}
