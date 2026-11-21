import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';

export function SubjectHistoryPage() {
  const studentId = useIdParam('studentId');
  const subjectId = useIdParam('subjectId');
  if (studentId === null || subjectId === null) return <NotFoundPage />;
  return <HistoryView />;
}

function HistoryView() {
  useDocumentTitle('تاریخچهٔ درس');
  return <h1>تاریخچهٔ درس</h1>;
}
