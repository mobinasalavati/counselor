import { expect, it } from 'vitest';
import { aDashboardCard, anActivePlanStatus } from '../../test/fixtures';
import { cohortSummary, dashboardSummary, dashboardEntries, matchesCohortStatus, selectCohort, type CohortEntry } from './cohort';

const entries: CohortEntry[] = [
  { id: 1, name: 'سارا', track: 'رياضي', card: aDashboardCard({ student_id: 1, overdue_reports: 2, active_plan: anActivePlanStatus({ overall_completion_pct: 20, elapsed_days: 2, status_color: 'red' }) }) },
  { id: 2, name: 'علی', track: 'تجربی', card: aDashboardCard({ student_id: 2, overdue_reports: 0, active_plan: anActivePlanStatus({ overall_completion_pct: 80, elapsed_days: 3 }) }) },
  { id: 3, name: 'مینا', track: 'ریاضی', card: aDashboardCard({ student_id: 3, overdue_reports: 0, active_plan: null }) },
  { id: 4, name: 'نیما', track: 'ریاضی', card: aDashboardCard({ student_id: 4, overdue_reports: 0, active_plan: anActivePlanStatus({ overall_completion_pct: 0, elapsed_days: 0 }) }) },
];

it('filters a cohort by normalized track and keeps missing progress last in both sort directions', () => {
  const selected = selectCohort(entries, { track: 'ریاضی', sort: 'progress_desc', search: '', status: 'all' }, '2026-10-08');
  expect(selected.map(e => e.id)).toEqual([1, 3, 4]);
  const asc = selectCohort(entries, { track: '', sort: 'progress_asc', search: '', status: 'all' }, '2026-10-08');
  expect(asc.map(e => e.id)).toEqual([1, 2, 3, 4]);
});

it('averages only started current plans and does not invent metrics when unavailable', () => {
  const summary = cohortSummary(entries, '2026-10-08');
  expect(summary).toMatchObject({ count: 4, overdue: 2, started: 2, meanProgress: 50 });
  expect(cohortSummary([{ id: 9, name: 'تازه', track: 'ریاضی' }], '2026-10-08')).toMatchObject({ meanProgress: null, overdue: null });
});

it('searches by name and selects known overdue students without classifying unknown students as healthy', () => {
  expect(selectCohort(entries, { track: '', search: 'سارا', sort: 'name', status: 'overdue' }, '2026-10-08').map(e => e.id)).toEqual([1]);
});

it('counts people rather than report days and shares exact summary membership with filters', () => {
  const data = [...entries, { id: 5, name: 'پایان', track: 'ریاضی', card: aDashboardCard({ overdue_reports: 0, active_plan: anActivePlanStatus({ end_date: '2026-10-07', ready_to_close: true }) }) }];
  const summary = dashboardSummary(data, '2026-10-08');
  expect(summary.overdue).toEqual({ count: 1, known: 5 });
  for (const [status, value] of [['attention', summary.attention], ['overdue', summary.overdue], ['ended_plan', summary.ended]] as const) {
    expect(selectCohort(data, { track: '', search: '', sort: 'name', status }, '2026-10-08')).toHaveLength(value.count);
  }
  expect(matchesCohortStatus(data[4], 'ended_plan', '2026-10-07')).toBe(false);
  expect(matchesCohortStatus(data[4], 'ended_plan', '2026-10-08')).toBe(true);
  expect(matchesCohortStatus({ id: 8, name: 'نامشخص', track: '' }, 'overdue', '2026-10-08')).toBeUndefined();
});

it('orders dashboard cards by overdue, ended, red, then others with deterministic ties', () => {
  const ended = { id: 5, name: 'آغاز', track: '', card: aDashboardCard({ overdue_reports: 0, active_plan: anActivePlanStatus({ end_date: '2026-10-07' }) }) };
  const red = { ...entries[1], card: aDashboardCard({ overdue_reports: 0, active_plan: anActivePlanStatus({ status_color: 'red' }) }) };
  expect(dashboardEntries([entries[2], red, ended, entries[0]], '2026-10-08').map(e => e.id)).toEqual([1, 5, 2, 3]);
  expect(dashboardSummary([{ id: 8, name: 'نامشخص', track: '' }], '2026-10-08').overdue).toEqual({ count: 0, known: 0 });
});
