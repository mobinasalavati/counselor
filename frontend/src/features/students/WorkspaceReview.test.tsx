import { act, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { policyKey, type ReportingStatus } from '../../api/accountability';
import { aCounselor, aDashboardCard, aPlan, aStats, aStudentDetail, anActivePlanStatus } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp, renderWithProviders } from '../../test/render';
import { ReportingPolicySection } from './ReportingPolicySection';
import { cohortSummary } from './cohort';

afterEach(() => vi.useRealTimers());
const brief = { id: 5, start_date: '2026-10-01', end_date: '2026-10-07', activated_at: '2026-09-30T00:00:00Z' };
const state: ReportingStatus = { server_time: '2026-10-08T22:59:50+03:30', today: '2026-10-08', current_policy: { enabled: true, deadline_minutes: 1380, effective_date: '2026-10-01' }, pending_policy: null, obligations: [], blocked: false, overdue_count: 0, on_time_count: 0, due_count: 0, adherence_pct: null, reminder: null, next_check_at: null };
const duty = { id: 9, plan_id: 5, report_date: '2026-10-08', due_at: '2026-10-08T23:00:00+03:30', state: 'pending' as const, submitted_at: null, waiver_reason: null };
function routes(status = state): Parameters<typeof mockApi>[0] {
  return { 'GET /auth/me': { json: aCounselor() }, 'GET /students/4': { json: aStudentDetail({ id: 4, active_plan: brief }) }, 'GET /students/4/plans': { json: { plans: [] } }, 'GET /students/4/subjects': { json: { subjects: [] } }, 'GET /students/4/stats': { json: aStats() }, 'GET /students/4/reporting-status': { json: status }, 'GET /dashboard': { json: { today: '2026-10-08', students: [aDashboardCard({ student_id: 4, unsettled_reports: 0, overdue_reports: 0, active_plan: anActivePlanStatus({ plan_id: 5, end_date: '2026-10-07', ready_to_close: true }) })] } } };
}

it('keeps the personal deadline and earliest overdue date visible after today was submitted', async () => {
  mockApi(routes({ ...state, overdue_count: 2, obligations: [{ ...duty, id: 7, report_date: '2026-10-06', state: 'overdue' }, { ...duty, id: 8, report_date: '2026-10-07', state: 'overdue' }, { ...duty, state: 'on_time' }] }));
  renderApp('/students/4');
  await screen.findByText('گزارش امروز ثبت شده است');
  expect(screen.getByText(/مهلت گزارش امروز:/)).toHaveTextContent('۲۳:۰۰');
  expect(screen.getByText(/قدیمی‌ترین گزارش معوق:/)).toHaveTextContent('۱۴ مهر ۱۴۰۵');
});

it('offers closing a settled ended plan without telling the counselor to settle it again', async () => {
  mockApi(routes()); renderApp('/students/4');
  await screen.findByRole('heading', { name: 'وضعیت امروز' });
  expect(await screen.findByRole('link', { name: 'بررسی و بستن برنامه' })).toHaveAttribute('href', '/plans/5');
  expect(screen.queryByText(/پیش از بستن، گزارش‌های لازم/)).not.toBeInTheDocument();
});

it('selects the latest issuance rather than the future-most scheduled range', async () => {
  mockApi({ ...routes(), 'GET /students/4': { json: aStudentDetail({ id: 4, active_plan: null }) }, 'GET /students/4/plans': { json: { plans: [aPlan({ id: 10, activated_at: '2026-09-01T00:00:00Z', end_date: '2026-12-01', status: 'cancelled' }), aPlan({ id: 20, activated_at: '2026-10-01T00:00:00Z', status: 'completed' })] } } });
  renderApp('/students/4');
  expect(await screen.findByRole('link', { name: 'مشاهدهٔ آخرین برنامه' })).toHaveAttribute('href', '/plans/20');
});

it('refreshes pending to overdue exactly at the server transition', async () => {
  vi.useFakeTimers(); let transitioned = false;
  mockApi({ ...routes(), 'GET /students/4/reporting-status': () => ({ json: transitioned ? { ...state, server_time: duty.due_at, obligations: [{ ...duty, state: 'overdue' }], overdue_count: 1 } : { ...state, obligations: [duty], next_check_at: duty.due_at } }) });
  renderWithProviders(<ReportingPolicySection studentId={4} archived={false} />);
  await act(async () => { await vi.advanceTimersByTimeAsync(50); });
  expect(screen.getByRole('listitem')).toHaveTextContent('منتظر گزارش');
  transitioned = true;
  await act(async () => { await vi.advanceTimersByTimeAsync(10_050); });
  expect(screen.getByRole('listitem')).toHaveTextContent('معوق');
});

it('does not let an older status GET replace a successfully saved policy', async () => {
  const pending = { ...state, pending_policy: { enabled: true, deadline_minutes: 1380, effective_date: '2026-10-09' } };
  mockApi({ 'GET /students/4/reporting-status': { json: state }, 'PUT /students/4/reporting-policy': { json: pending } });
  const { user, queryClient } = renderWithProviders(<ReportingPolicySection studentId={4} archived={false} />);
  await screen.findByRole('button', { name: 'ذخیره تنظیمات گزارش' });
  let release!: (value: ReportingStatus) => void;
  const staleRead = queryClient.fetchQuery({ queryKey: policyKey(4), queryFn: () => new Promise<ReportingStatus>(resolve => { release = resolve; }), staleTime: 0 }).catch(() => undefined);
  await user.click(screen.getByRole('button', { name: 'ذخیره تنظیمات گزارش' }));
  await waitFor(() => expect(queryClient.getQueryData<ReportingStatus>(policyKey(4))?.pending_policy).not.toBeNull());
  await act(async () => { release(state); await staleRead; });
  expect(queryClient.getQueryData<ReportingStatus>(policyKey(4))?.pending_policy).toEqual(pending.pending_policy);
});

it('knows zero overdue/follow-up for an empty fully observed cohort', () => {
  expect(cohortSummary([], '2026-10-08', true)).toMatchObject({ count: 0, overdue: 0, attention: 0 });
});

it('waits for current-day evidence before calling an optional report missing', async () => {
  mockApi({ ...routes({ ...state, current_policy: { ...state.current_policy, enabled: false } }), 'GET /students/4': { json: aStudentDetail({ id: 4, active_plan: { ...brief, end_date: '2026-10-14' } }) }, 'GET /dashboard': { json: { today: state.today, students: [] } } });
  const original = globalThis.fetch;
  let resolveStats!: (reply: Response) => void;
  vi.stubGlobal('fetch', (input: RequestInfo | URL, init?: RequestInit) => String(input).includes('/students/4/stats') ? new Promise<Response>(resolve => { resolveStats = resolve; }) : original(input, init));
  renderApp('/students/4');
  await screen.findByText('در حال بررسی گزارش امروز…');
  expect(screen.queryByText(/هنوز گزارش نداده/)).not.toBeInTheDocument();
  await act(async () => { resolveStats(new Response(JSON.stringify(aStats({ days: [{ date: state.today, status: 'recorded', minutes: 20, questions: 0, score_pct: null }] })), { headers: { 'Content-Type': 'application/json' } })); });
  await screen.findByText('گزارش امروز ثبت شده است');
});

it('preserves a dirty deadline form when a pending policy becomes current', async () => {
  const initial = { ...state, pending_policy: { ...state.current_policy, effective_date: '2026-10-09' } };
  mockApi({ 'GET /students/4/reporting-status': { json: initial } });
  const { user, queryClient } = renderWithProviders(<ReportingPolicySection studentId={4} archived={false} />);
  const time = await screen.findByLabelText('آخرین ساعت ارسال گزارش');
  await user.clear(time); await user.type(time, '22:00');
  await act(async () => { queryClient.setQueryData(policyKey(4), { ...initial, today: '2026-10-09', current_policy: initial.pending_policy, pending_policy: null }); });
  expect(screen.getByLabelText('آخرین ساعت ارسال گزارش')).toHaveValue('22:00');
});

it('does not load another plan from a hidden reports panel on tab navigation', async () => {
  const api = mockApi({ ...routes(), 'GET /students/4/plans': { json: { plans: [aPlan({ id: 5, activated_at: '2026-10-01T00:00:00Z' }), aPlan({ id: 7, activated_at: '2026-09-01T00:00:00Z', status: 'completed' })] } }, 'GET /plans/7': { json: { ...aPlan({ id: 7, status: 'completed' }), tasks: [] } }, 'GET /plans/7/reports': { json: { reports: [] } } });
  const { user } = renderApp('/students/4/reports?plan=7');
  await screen.findByLabelText('برنامهٔ گزارش‌ها');
  await user.click(screen.getByRole('link', { name: 'درس‌ها' }));
  await screen.findByRole('heading', { name: 'درس‌ها' });
  expect(api.calls.some(call => call.path.startsWith('/plans/5'))).toBe(false);
});
