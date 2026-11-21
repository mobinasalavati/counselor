import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';

export function ReportsPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <ReportsView />;
}

function ReportsView() {
  useDocumentTitle('گزارش‌های برنامه');
  return <h1>گزارش‌های برنامه</h1>;
}
