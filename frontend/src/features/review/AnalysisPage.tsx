import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';

export function AnalysisPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <AnalysisView />;
}

function AnalysisView() {
  useDocumentTitle('تحلیل برنامه');
  return <h1>تحلیل برنامه</h1>;
}
