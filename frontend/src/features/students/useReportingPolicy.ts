import { useEffect } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { getReportingPolicy, policyKey } from '../../api/accountability';
import { tehranToday } from '../../lib/dates';

/** Follow the server's next deadline/midnight transition without remounting edited forms. */
export function useReportingPolicy(studentId: number, active = true) {
  const client = useQueryClient();
  const query = useQuery({ queryKey: policyKey(studentId), queryFn: () => getReportingPolicy(studentId), enabled: active, staleTime: 0, refetchOnWindowFocus: 'always' });
  const next = query.data?.next_check_at;
  const serverTime = query.data?.server_time;
  const updatedAt = query.dataUpdatedAt;
  const failed = query.isError;
  useEffect(() => {
    if (!active || failed || !serverTime) return;
    const start = Date.parse(serverTime);
    if (!Number.isFinite(start)) return;
    // The server may omit next_check_at when enforcement is off; today still changes at midnight.
    const day = tehranToday(new Date(start));
    let low = start, high = start + 36 * 3_600_000;
    while (high - low > 1) { const middle = Math.floor((low + high) / 2); if (tehranToday(new Date(middle)) === day) low = middle; else high = middle; }
    const transition = next ? Math.min(Date.parse(next), high) : high;
    const remaining = transition - start - (Date.now() - updatedAt);
    const timer = window.setTimeout(() => { void client.invalidateQueries({ queryKey: policyKey(studentId) }); }, Math.max(20, Math.min(remaining + 20, 2_147_000_000)));
    return () => window.clearTimeout(timer);
  }, [active, failed, client, studentId, next, serverTime, updatedAt]);
  return query;
}
