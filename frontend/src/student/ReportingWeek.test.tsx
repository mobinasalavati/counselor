import { screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import type { ReportingStatus } from '../api/accountability';
import { aStats } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import { ReportingStatusContext } from './ReportingStatusContext';
import { ReportingWeek } from './ReportingWeek';

const status: ReportingStatus = { server_time: '2026-10-08T12:00:00+03:30', today: '2026-10-08', current_policy: { enabled: true, deadline_minutes: 1380, effective_date: '2026-10-03' }, pending_policy: null, blocked: false, overdue_count: 1, on_time_count: 1, due_count: 3, adherence_pct: null, reminder: null, next_check_at: null, obligations: ['on_time', 'late', 'waived', 'overdue', 'pending'].map((state, index) => ({ id: index + 1, plan_id: 7, report_date: `2026-10-0${index + 3}`, due_at: '2026-10-08T23:00:00+03:30', state: state as ReportingStatus['obligations'][number]['state'], submitted_at: null, waiver_reason: null })) };
it('shows seven server-week dates and distinguishes real deadline states from future days', async () => {
  mockApi({ 'GET /s/me/stats': { json: aStats({ from: '2026-10-03', to: '2026-10-09', today: '2026-10-08', days: [{ date: '2026-10-08', status: 'recorded', minutes: 0, questions: 0, score_pct: null }] }) } });
  renderWithProviders(<ReportingStatusContext.Provider value={status}><ReportingWeek start="2026-10-03" today="2026-10-08" /></ReportingStatusContext.Provider>);
  expect(await screen.findByLabelText('پنجشنبه ۱۶ مهر ۱۴۰۵؛ ثبت شده')).toBeInTheDocument();
  for (const label of ['شنبه ۱۱ مهر ۱۴۰۵؛ به‌موقع', 'یکشنبه ۱۲ مهر ۱۴۰۵؛ با تأخیر', 'دوشنبه ۱۳ مهر ۱۴۰۵؛ معاف', 'سه‌شنبه ۱۴ مهر ۱۴۰۵؛ مهلت گذشته', 'چهارشنبه ۱۵ مهر ۱۴۰۵؛ هنوز فرصت داری', 'جمعه ۱۷ مهر ۱۴۰۵؛ روز آینده']) expect(screen.getByLabelText(label)).toBeInTheDocument();
});
it('does not infer missed required reports from unavailable stats or missing obligations', async () => {
  mockApi({ 'GET /s/me/stats': apiError(503, 'backend_unavailable') });
  renderWithProviders(<ReportingStatusContext.Provider value={{ ...status, obligations: [] }}><ReportingWeek start="2026-10-03" today="2026-10-08" /></ReportingStatusContext.Provider>);
  expect(await screen.findByLabelText('شنبه ۱۱ مهر ۱۴۰۵؛ اطلاعات در دسترس نیست')).toBeInTheDocument();
  expect(screen.queryByLabelText(/مهلت گذشته/)).not.toBeInTheDocument();
});
it('hides the old week when a newer server date arrives from stats', async () => {
  mockApi({ 'GET /s/me/stats': { json: aStats({ from: '2026-10-03', to: '2026-10-09', today: '2026-10-09' }) } });
  renderWithProviders(<ReportingStatusContext.Provider value={status}><ReportingWeek start="2026-10-03" today="2026-10-08" /></ReportingStatusContext.Provider>);
  expect(await screen.findByText('داریم روزهای هفته رو به‌روز می‌کنیم…')).toBeVisible();
  expect(screen.queryByRole('list', { name: 'مسیر گزارش‌های این هفته' })).not.toBeInTheDocument();
});
