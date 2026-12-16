import { describe, expect, it } from 'vitest';
import { anActivePlanStatus } from '../../test/fixtures';
import { describeActivePlan } from './cardView';

const TODAY = '2026-10-08';

describe('describeActivePlan', () => {
  it('is no_plan without an active plan', () => {
    expect(describeActivePlan(null, TODAY)).toEqual({ kind: 'no_plan' });
  });

  it('is not_started when no day has elapsed', () => {
    const plan = anActivePlanStatus({
      elapsed_days: 0,
      start_date: '2026-10-10',
      adherence_pct: null,
      status_color: null,
      last_report_date: null,
    });
    expect(describeActivePlan(plan, TODAY)).toEqual({
      kind: 'not_started',
      startsOn: '2026-10-10',
    });
  });

  it('is ready_to_close with the end date', () => {
    const plan = anActivePlanStatus({ ready_to_close: true, end_date: '2026-10-07' });
    expect(describeActivePlan(plan, TODAY)).toEqual({
      kind: 'ready_to_close',
      endedOn: '2026-10-07',
    });
  });

  it('is running with the elapsed day and plan length', () => {
    const plan = anActivePlanStatus({
      elapsed_days: 8,
      plan_days: 14,
      reported_days: 6,
      last_report_date: TODAY,
    });
    expect(describeActivePlan(plan, TODAY)).toEqual({
      kind: 'running',
      day: 8,
      planDays: 14,
      todayPending: false,
      firstDayWithoutReport: false,
    });
  });

  it('is not pending when today already has a report', () => {
    const view = describeActivePlan(anActivePlanStatus({ last_report_date: TODAY }), TODAY);
    expect(view).toMatchObject({ kind: 'running', todayPending: false });
  });

  it('is pending when the last report was yesterday', () => {
    const view = describeActivePlan(
      anActivePlanStatus({ last_report_date: '2026-10-07' }),
      TODAY,
    );
    expect(view).toMatchObject({ kind: 'running', todayPending: true });
  });

  it('is pending when there is no report at all', () => {
    const view = describeActivePlan(anActivePlanStatus({ last_report_date: null }), TODAY);
    expect(view).toMatchObject({ kind: 'running', todayPending: true });
  });

  it('flags only day 1 without any report as firstDayWithoutReport', () => {
    const day1 = anActivePlanStatus({
      elapsed_days: 1,
      reported_days: 0,
      last_report_date: null,
    });
    expect(describeActivePlan(day1, TODAY)).toMatchObject({ firstDayWithoutReport: true });
    expect(
      describeActivePlan({ ...day1, reported_days: 1, last_report_date: TODAY }, TODAY),
    ).toMatchObject({ firstDayWithoutReport: false });
    expect(
      describeActivePlan({ ...day1, elapsed_days: 2 }, TODAY),
    ).toMatchObject({ firstDayWithoutReport: false });
  });

  it('lets ready_to_close win over a pending report', () => {
    const plan = anActivePlanStatus({ ready_to_close: true, last_report_date: null });
    expect(describeActivePlan(plan, TODAY).kind).toBe('ready_to_close');
  });

  it('lets not_started win over ready_to_close', () => {
    const plan = anActivePlanStatus({ elapsed_days: 0, ready_to_close: true });
    expect(describeActivePlan(plan, TODAY).kind).toBe('not_started');
  });
});
it('distinguishes an ended plan awaiting report settlement from a running last day', () => {
  const plan = anActivePlanStatus({ ready_to_close: false, end_date: '2026-10-07' });
  expect(describeActivePlan(plan, TODAY).kind).toBe('ended');
});
