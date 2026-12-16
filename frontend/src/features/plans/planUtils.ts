import type { QueryClient } from '@tanstack/react-query';
import { qk } from '../../api/queryKeys';
import type { ISODate } from '../../api/types';
import { daysInclusive } from '../../lib/dates';
import { formatCount } from '../../lib/format';

/** Every plan mutation shares this key, so any of them disables the plan's lifecycle buttons. */
export function planMutationKey(planId: number): readonly unknown[] {
  return ['planMutation', planId];
}

/**
 * The Task 3 invalidation rule for a plan or task mutation: the plan (unless `skipPlan`, for a plan
 * that is gone), the student's plans, the student, the student lists and the dashboard; a completion
 * also invalidates the plan's analysis.
 */
export function invalidatePlan(
  queryClient: QueryClient,
  planId: number,
  studentId: number,
  opts: { analysis?: boolean; skipPlan?: boolean } = {},
): Promise<unknown> {
  const keys: ReadonlyArray<readonly unknown[]> = [
    ...(opts.skipPlan ? [] : [qk.plan(planId)]),
    qk.studentPlans(studentId),
    qk.student(studentId),
    ['studentStats', studentId],
    ['students'],
    qk.dashboard,
    ...(opts.analysis ? [qk.analysis(planId)] : []),
  ];
  return Promise.all(keys.map((queryKey) => queryClient.invalidateQueries({ queryKey })));
}

/** «<n> روز» for a range, both ends included. */
export function daysText(start: ISODate, end: ISODate): string {
  return `${formatCount(daysInclusive(start, end))} روز`;
}
