import { act, screen } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import { ReportDraftProvider } from './ReportDrafts';
import { ReportingGate } from './ReportingGate';
import { useReportingStatus } from './ReportingStatusContext';

function Clock() { return <p>{useReportingStatus()?.today}</p>; }
it('refreshes an open student session at midnight even when enforcement is off and next_check_at is null', async () => {
  vi.useFakeTimers();
  let crossed = false;
  const status = { server_time: '2026-10-09T23:59:59+03:30', today: '2026-10-09', current_policy: { enabled: false, deadline_minutes: 1380, effective_date: '' }, pending_policy: null, blocked: false, obligations: [], overdue_count: 0, on_time_count: 0, due_count: 0, adherence_pct: null, reminder: null, next_check_at: null };
  mockApi({ 'GET /s/me/reporting-status': () => ({ json: crossed ? { ...status, server_time: '2026-10-10T00:00:00+03:30', today: '2026-10-10' } : status }) });
  const view = renderWithProviders(<ReportDraftProvider><ReportingGate><Clock /></ReportingGate></ReportDraftProvider>);
  try {
    await act(() => vi.advanceTimersByTimeAsync(10));
    expect(screen.getByText('2026-10-09')).toBeVisible();
    crossed = true;
    await act(() => vi.advanceTimersByTimeAsync(1100));
    expect(screen.getByText('2026-10-10')).toBeVisible();
  } finally { view.unmount(); vi.useRealTimers(); }
});
