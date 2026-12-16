import type { ActivePlanStatus, ISODate } from '../../api/types';

/**
 * How a dashboard card presents the active plan. It only adds context to the API's numbers and color
 * (the backend owns every formula, spec §8-1); `today` is the server's own date from `GET /dashboard`.
 */
export type CardView =
  | { kind: 'no_plan' }
  | { kind: 'not_started'; startsOn: ISODate }
  | {
      kind: 'running';
      day: number;
      planDays: number;
      todayPending: boolean;
      firstDayWithoutReport: boolean;
    }
  | { kind: 'ready_to_close'; endedOn: ISODate }
  | { kind: 'ended'; endedOn: ISODate };

export function describeActivePlan(
  p: ActivePlanStatus | null,
  today: ISODate,
): CardView {
  if (p === null) return { kind: 'no_plan' };
  if (p.elapsed_days === 0) return { kind: 'not_started', startsOn: p.start_date };
  if (p.ready_to_close) return { kind: 'ready_to_close', endedOn: p.end_date };
  if (today > p.end_date) return { kind: 'ended', endedOn: p.end_date };
  return {
    kind: 'running',
    day: p.elapsed_days,
    planDays: p.plan_days,
    todayPending: p.last_report_date !== today,
    firstDayWithoutReport: p.elapsed_days === 1 && p.reported_days === 0,
  };
}
