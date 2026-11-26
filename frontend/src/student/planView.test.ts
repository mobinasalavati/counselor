import { describe, expect, it } from 'vitest';
import { aReport, aStudentPlan } from '../test/fixtures';
import { dayLabel, isReportable, planPhase, reportFor, reportableDays } from './planView';

describe('reportableDays', () => {
  it('lists earliest..latest newest first', () => {
    expect(reportableDays(aStudentPlan({ earliest_report_date: '2026-10-01' }))).toEqual([
      '2026-10-08',
      '2026-10-07',
      '2026-10-06',
      '2026-10-05',
      '2026-10-04',
      '2026-10-03',
      '2026-10-02',
      '2026-10-01',
    ]);
  });

  it('is empty when either bound is null', () => {
    expect(reportableDays(aStudentPlan({ earliest_report_date: null }))).toEqual([]);
    expect(reportableDays(aStudentPlan({ latest_report_date: null }))).toEqual([]);
  });
});

describe('isReportable', () => {
  const p = aStudentPlan({ earliest_report_date: '2026-10-01' });

  it('accepts the bounds and everything between', () => {
    expect(isReportable(p, '2026-10-08')).toBe(true);
    expect(isReportable(p, '2026-10-01')).toBe(true);
    expect(isReportable(p, '2026-10-05')).toBe(true);
  });

  it.each(['2026-10-09', '2026-09-30', '2026-02-30', 'x'])('rejects %s', (date) => {
    expect(isReportable(p, date)).toBe(false);
  });

  it('rejects everything when a bound is null', () => {
    expect(isReportable(aStudentPlan({ earliest_report_date: null }), '2026-10-05')).toBe(false);
  });
});

describe('reportFor', () => {
  it('ignores a report of the same date but another plan', () => {
    const other = aReport({ plan_id: 6, report_date: '2026-10-07' });
    const mine = aReport({ plan_id: 7, report_date: '2026-10-07' });
    expect(reportFor([other], 7, '2026-10-07')).toBeUndefined();
    expect(reportFor([other, mine], 7, '2026-10-07')).toBe(mine);
    expect(reportFor([mine], 7, '2026-10-06')).toBeUndefined();
  });
});

describe('dayLabel', () => {
  it('names today and yesterday, else the weekday and Jalali date', () => {
    expect(dayLabel('2026-10-08', '2026-10-08')).toBe('امروز');
    expect(dayLabel('2026-10-07', '2026-10-08')).toBe('دیروز');
    expect(dayLabel('2026-10-06', '2026-10-08')).toBe('سه‌شنبه ۱۴ مهر ۱۴۰۵');
  });
});

describe('planPhase', () => {
  it('is open when both bounds are set', () => {
    expect(planPhase(aStudentPlan())).toBe('open');
  });

  it('is not_started before the start date and closed after the window', () => {
    const none = { earliest_report_date: null, latest_report_date: null };
    const before = aStudentPlan({
      ...none,
      plan: { ...aStudentPlan().plan, start_date: '2026-10-10' },
    });
    const after = aStudentPlan({
      ...none,
      plan: { ...aStudentPlan().plan, end_date: '2026-09-20' },
    });
    expect(planPhase(before)).toBe('not_started');
    expect(planPhase(after)).toBe('closed');
  });
});
