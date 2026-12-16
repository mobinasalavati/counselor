import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect } from 'react';
import type { ReportObligation } from '../api/accountability';
import { reportingKey } from '../api/accountability';
import { motivationKey } from '../api/motivation';
import { getMyStats, sqk } from '../api/student';
import type { StatsDay } from '../api/types';
import { addDays } from '../lib/dates';
import { formatJalali, isoToJalali, weekdayName } from '../lib/jalali';
import { formatCount } from '../lib/format';
import { useReportingStatus } from './ReportingStatusContext';

const labels = {
  on_time: ['به‌موقع', '✓'], late: ['با تأخیر', '◷'], waived: ['معاف', '−'], overdue: ['مهلت گذشته', '!'],
  pending: ['هنوز فرصت داری', '○'], future: ['روز آینده', '·'], recorded: ['ثبت شده', '✓'],
  missing: ['گزارشی ثبت نشده', '○'], no_plan: ['بدون برنامه', '−'], cancelled: ['الزام لغو شده', '−'], unknown: ['اطلاعات در دسترس نیست', '؟'],
} as const;
export function reportingDayState(date: string, today: string, obligation?: ReportObligation, day?: StatsDay): keyof typeof labels {
  if (obligation?.state === 'waived' || obligation?.state === 'cancelled') return obligation.state;
  if (date > today) return 'future';
  if (obligation) return obligation.state === 'reminder' ? 'pending' : obligation.state;
  if (day?.status === 'recorded') return 'recorded';
  if (day?.status === 'no_plan') return 'no_plan';
  if (day?.status === 'missing') return 'missing';
  return 'unknown';
}
export function ReportingWeek({ start, today }: { start: string; today: string }) {
  const status = useReportingStatus();
  const client = useQueryClient();
  const stats = useQuery({ queryKey: sqk.stats('week', start), queryFn: () => getMyStats('week', start), retry: false, staleTime: 0 });
  const newerToday = !stats.isError && stats.data && stats.data.today > today ? stats.data.today : undefined;
  useEffect(() => { if (newerToday) { void client.invalidateQueries({ queryKey: reportingKey }); void client.invalidateQueries({ queryKey: motivationKey }); } }, [client, newerToday]);
  if (newerToday || (status && status.today !== today)) return <p className="muted">داریم روزهای هفته رو به‌روز می‌کنیم…</p>;
  const statsMatch = !stats.isError && stats.data?.from === start && stats.data.to === addDays(start, 6) && stats.data.today === today;
  const duties = status?.today === today ? status.obligations : [];
  return <div className="reporting-week">
    <ol aria-label="مسیر گزارش‌های این هفته" className="reporting-week-days">{Array.from({ length: 7 }, (_, index) => {
      const date = addDays(start, index);
      const state = reportingDayState(date, today, duties.find(duty => duty.report_date === date), statsMatch ? stats.data?.days.find(day => day.date === date) : undefined);
      const [label, glyph] = labels[state];
      return <li key={date} className={`week-day week-day-${state}`} aria-label={`${formatJalali(date, { weekday: true })}؛ ${label}`} aria-current={date === today ? 'date' : undefined} title={`${formatJalali(date)}: ${label}`}>
        <span className="week-weekday">{weekdayName(date)}</span><strong>{formatCount(isoToJalali(date).jd)}</strong><span className="week-state-glyph" aria-hidden="true">{glyph}</span><span className="sr-only">{label}</span>
      </li>;
    })}</ol>
    <details className="week-legend"><summary>وضعیت روزها</summary><ul>{Object.entries(labels).map(([state, [label, glyph]]) => <li key={state}><span aria-hidden="true">{glyph}</span> {label}</li>)}</ul></details>
  </div>;
}
