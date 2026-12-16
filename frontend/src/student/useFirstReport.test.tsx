import { screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { ReportingStatus } from '../api/accountability';
import { aReport, aStudentPlanDetail, aStudentPlanItem } from '../test/fixtures';
import { mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import { ReportingStatusContext } from './ReportingStatusContext';
import { useFirstReport } from './useFirstReport';

const status = { blocked: false } as ReportingStatus;
function Evidence() { return <p>{useFirstReport(true) ? 'اولین گزارش تأیید شد' : 'راهنمای دستی'}</p>; }
it('checks full sole-plan history rather than an empty recent report window', async () => {
  const api = mockApi({ 'GET /s/me/plans': { json: { plans: [aStudentPlanItem()] } }, 'GET /s/me/plans/7': { json: aStudentPlanDetail({ plan: aStudentPlanItem(), reports: [aReport({ report_date: '2026-09-01' })] }) } });
  renderWithProviders(<ReportingStatusContext.Provider value={status}><Evidence /></ReportingStatusContext.Provider>);
  await screen.findByText('راهنمای دستی');
  await waitFor(() => expect(api.calls.some(call => call.path === '/s/me/plans/7')).toBe(true));
  expect(screen.queryByText('اولین گزارش تأیید شد')).not.toBeInTheDocument();
});
it('automatically guides a proven first report and makes no protected query during recovery', async () => {
  mockApi({ 'GET /s/me/plans': { json: { plans: [aStudentPlanItem()] } }, 'GET /s/me/plans/7': { json: aStudentPlanDetail({ plan: aStudentPlanItem(), reports: [] }) } });
  const view = renderWithProviders(<ReportingStatusContext.Provider value={status}><Evidence /></ReportingStatusContext.Provider>);
  expect(await screen.findByText('اولین گزارش تأیید شد')).toBeVisible();
  view.unmount();
  const api = mockApi({});
  renderWithProviders(<ReportingStatusContext.Provider value={{ ...status, blocked: true }}><Evidence /></ReportingStatusContext.Provider>);
  expect(screen.getByText('راهنمای دستی')).toBeVisible();
  expect(api.calls).toHaveLength(0);
});
