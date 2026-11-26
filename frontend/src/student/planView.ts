import type { ISODate, PlanStatus, Report, StudentPlan } from '../api/types';
import { addDays, datesInRange, isIsoDate } from '../lib/dates';
import { formatJalali } from '../lib/jalali';

/** The days the student may report on, newest first; none when the server sent no window. */
export function reportableDays(p: StudentPlan): ISODate[] {
  const { earliest_report_date: earliest, latest_report_date: latest } = p;
  if (earliest === null || latest === null) return [];
  return datesInRange(earliest, latest).reverse();
}

export function isReportable(p: StudentPlan, date: string): boolean {
  const { earliest_report_date: earliest, latest_report_date: latest } = p;
  if (earliest === null || latest === null) return false;
  return isIsoDate(date) && date >= earliest && date <= latest;
}

/** The report of one day of one plan (a report of another plan on the same date does not count). */
export function reportFor(reports: Report[], planId: number, date: ISODate): Report | undefined {
  return reports.find((r) => r.plan_id === planId && r.report_date === date);
}

/** «امروز», «دیروز», else the weekday and Jalali date. `today` is the server's, never the browser's. */
export function dayLabel(date: ISODate, today: ISODate): string {
  if (date === today) return 'امروز';
  if (date === addDays(today, -1)) return 'دیروز';
  return formatJalali(date, { weekday: true });
}

/** Where the plan stands: a reportable window exists (`open`), it has not begun yet, or it is over. */
export function planPhase(p: StudentPlan): 'not_started' | 'open' | 'closed' {
  if (p.earliest_report_date !== null && p.latest_report_date !== null) return 'open';
  return p.today < p.plan.start_date ? 'not_started' : 'closed';
}

/** The status chip text of a plan in the student's archive. */
export function planStatusLabel(p: { current: boolean; status: PlanStatus }): string {
  if (p.current) return 'برنامهٔ فعلی';
  return p.status === 'cancelled' ? 'لغوشده' : 'پایان‌یافته';
}
