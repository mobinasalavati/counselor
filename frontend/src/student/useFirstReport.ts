import { useQuery } from '@tanstack/react-query';
import { getMyPlanDetail, listMyPlans, sqk } from '../api/student';
import { useReportingStatus } from './ReportingStatusContext';

/** A short recent-report list is not proof of first use. Check the sole plan's full history. */
export function useFirstReport(candidate: boolean): boolean {
  const status = useReportingStatus();
  const allowed = candidate && status?.blocked === false;
  const plans = useQuery({ queryKey: sqk.plans, queryFn: listMyPlans, enabled: allowed, retry: false });
  const only = !plans.isError && plans.data?.length === 1 ? plans.data[0] : undefined;
  const detail = useQuery({ queryKey: sqk.planDetail(only?.id ?? 0), queryFn: () => getMyPlanDetail(only?.id ?? 0), enabled: allowed && only !== undefined, retry: false });
  return allowed && only !== undefined && !detail.isError && detail.data?.plan.id === only.id && detail.data.reports.length === 0;
}
