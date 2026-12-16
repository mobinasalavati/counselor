import { useQuery } from '@tanstack/react-query';
import { getExplanation } from '../api/motivation';
import { ExplanationReceipt } from '../features/plans/PlanExplanationEditor';

export function StudentPlanExplanation({ planId }: { planId: number }) {
  const query = useQuery({ queryKey: ['student', 'plan-explanation', planId], queryFn: () => getExplanation(planId, true), retry: false, staleTime: 0 });
  return query.data?.explanation ? <section className="card section" aria-label="توضیح مشاور دربارهٔ برنامه"><h2>توضیح مشاور دربارهٔ برنامه</h2><ExplanationReceipt value={query.data} /></section> : null;
}
