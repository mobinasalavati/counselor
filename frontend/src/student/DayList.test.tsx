import { screen, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { ReportingStatus } from '../api/accountability';
import { renderWithProviders } from '../test/render';
import { DayList } from './DayList';
import { ReportingStatusContext } from './ReportingStatusContext';

it('labels a waived day honestly and opens finalized submissions for viewing', () => {
  const status = { today: '2026-10-08', server_time: '2026-10-08T12:00:00+03:30', obligations: [{ id: 1, plan_id: 7, report_date: '2026-10-07', due_at: '2026-10-07T23:00:00+03:30', state: 'waived', submitted_at: null, waiver_reason: 'هماهنگ شده' }, { id: 2, plan_id: 7, report_date: '2026-10-06', due_at: '2026-10-06T23:00:00+03:30', state: 'late', submitted_at: '2026-10-07T10:00:00Z', waiver_reason: null }] } as ReportingStatus;
  renderWithProviders(<ReportingStatusContext.Provider value={status}><DayList days={['2026-10-07', '2026-10-06']} today={status.today} planId={7} reports={[]} /></ReportingStatusContext.Provider>);
  const [waived, submitted] = screen.getAllByRole('listitem') as [HTMLElement, HTMLElement];
  expect(within(waived).getByText('معاف')).toBeVisible();
  expect(within(waived).queryByRole('link')).not.toBeInTheDocument();
  expect(within(submitted).getByRole('link', { name: 'مشاهدهٔ گزارش' })).toHaveAttribute('href', '/me/report/2026-10-06');
});
