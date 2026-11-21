import { NotFoundPage } from '../../app/NotFoundPage';
import { useDocumentTitle } from '../../app/useDocumentTitle';
import { useIdParam } from '../../app/useIdParam';

export function PlanPage() {
  const planId = useIdParam('planId');
  if (planId === null) return <NotFoundPage />;
  return <PlanDetail />;
}

function PlanDetail() {
  useDocumentTitle('برنامه');
  return <h1>برنامه</h1>;
}
