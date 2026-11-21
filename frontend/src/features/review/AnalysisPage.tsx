import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';
import { RouteNotice } from '../../components/RouteNotice';

export function AnalysisPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <AnalysisView />;
}

function AnalysisView() {
  useDocumentTitle('تحلیل برنامه');
  return (
    <>
      <h1>تحلیل برنامه</h1>
      {/* The notice «برنامه بسته شد و تحلیل ذخیره شد» arrives here from closing a plan (Task 9). */}
      <RouteNotice />
    </>
  );
}
