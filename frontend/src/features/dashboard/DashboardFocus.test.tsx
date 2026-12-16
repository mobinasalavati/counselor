import { act, screen, waitFor, within } from '@testing-library/react';
import { expect, it, vi } from 'vitest';
import { qk } from '../../api/queryKeys';
import type { DashboardCard } from '../../api/types';
import { aCounselor, aDashboardCard, aStudent, anActivePlanStatus, TODAY } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

const cards: DashboardCard[] = [
  aDashboardCard({ student_id: 1, name: 'سارا', track: 'ریاضی', overdue_reports: 3, active_plan: anActivePlanStatus({ status_color: 'green' }) }),
  aDashboardCard({ student_id: 2, name: 'علی', track: 'تجربی', overdue_reports: 0, active_plan: anActivePlanStatus({ plan_id: 12, end_date: '2026-10-07', ready_to_close: true, status_color: 'green' }) }),
  aDashboardCard({ student_id: 3, name: 'مینا', track: 'ریاضی', overdue_reports: 0, active_plan: anActivePlanStatus({ status_color: 'red' }) }),
];
const students = cards.map(c => ({ ...aStudent({ id: c.student_id, name: c.name, track: c.track }), active_plan: c.active_plan ? { id: c.active_plan.plan_id, start_date: c.active_plan.start_date, end_date: c.active_plan.end_date, activated_at: '2026-09-30T08:00:00Z' } : null }));
function routes() { return { 'GET /auth/me': { json: aCounselor() }, 'GET /dashboard': { json: { today: TODAY, students: cards } }, 'GET /students': { json: { students } } }; }

it('keeps every detailed card and global totals while removing only legacy dashboard filter keys', async () => {
  mockApi(routes()); renderApp('/?track=تجربی&q=علی&status=overdue&sort=name&keep=1');
  await screen.findByRole('link', { name: 'سارا' });
  expect(screen.getAllByRole('heading', { level: 3 }).map(h => h.textContent)).toEqual(['سارا', 'علی', 'مینا']);
  expect(screen.queryByLabelText('جست‌وجوی دانش‌آموز')).not.toBeInTheDocument();
  expect(screen.queryByLabelText('مرتب‌سازی')).not.toBeInTheDocument();
  const summary = screen.getByRole('region', { name: 'خلاصهٔ داشبورد' });
  expect(within(summary).getByRole('link', { name: /دارای گزارش معوق/ })).toHaveTextContent('۱ نفر');
  expect(within(summary).getByRole('link', { name: /دارای گزارش معوق/ })).toHaveAttribute('href', '/students?status=overdue');
  expect(within(summary).getByRole('link', { name: /نیازمند پیگیری/ })).toHaveTextContent('۳ نفر');
  expect(within(summary).getByRole('link', { name: /برنامهٔ پایان‌یافته/ })).toHaveTextContent('۱ نفر');
  await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/?keep=1'));
});

it('opens the ended-plan summary as an actionable Students filter', async () => {
  mockApi(routes()); const { user } = renderApp('/');
  await user.click(await screen.findByRole('link', { name: /برنامهٔ پایان‌یافته/ }));
  expect(await screen.findByLabelText('وضعیت پیگیری')).toHaveValue('ended_plan');
  expect(await screen.findByRole('link', { name: 'علی' })).toHaveAttribute('href', '/students/2');
  expect(screen.queryByRole('link', { name: 'سارا' })).not.toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'بررسی و بستن برنامه' })).toHaveAttribute('href', '/plans/12');
});

it('keeps track, name search and progress sorting in Students and exposes a direct reporting action', async () => {
  mockApi(routes()); const { user } = renderApp('/students');
  await screen.findByRole('option', { name: 'بیشترین پیشرفت برنامه' });
  await user.selectOptions(screen.getByLabelText('مرتب‌سازی'), 'progress_desc');
  await user.selectOptions(screen.getByLabelText('رشته'), 'ریاضی');
  await user.type(screen.getByLabelText('جست‌وجوی دانش‌آموز'), 'سارا');
  expect(screen.queryByRole('link', { name: 'مینا' })).not.toBeInTheDocument();
  expect(screen.queryByRole('link', { name: 'علی' })).not.toBeInTheDocument();
  expect(screen.getByRole('link', { name: /۳ گزارش معوق/ })).toHaveAttribute('href', '/students/1/reports?settings=1');
  expect(screen.getByRole('link', { name: /مشاهدهٔ برنامه/ })).toHaveAttribute('href', '/plans/5');
});

it('does not claim a metric-filtered list is empty while the dashboard read is pending', async () => {
  mockApi(routes()); const original = globalThis.fetch; let release!: () => void;
  vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => { if (String(input).includes('/dashboard')) await new Promise<void>(resolve => { release = resolve; }); return original(input, init); });
  renderApp('/students?status=overdue');
  await screen.findByLabelText('جست‌وجوی دانش‌آموز');
  expect(screen.queryByText('دانش‌آموزی با این فیلترها پیدا نشد.')).not.toBeInTheDocument();
  expect(screen.getByText(/در حال دریافت اطلاعات این فیلتر/)).toBeInTheDocument();
  await act(async () => release());
  expect(await screen.findByRole('link', { name: 'سارا' })).toBeInTheDocument();
});

it('distinguishes failed or partial analytics from a verified empty filtered group', async () => {
  mockApi({ ...routes(), 'GET /dashboard': apiError(500, 'internal_error') });
  const { queryClient } = renderApp('/students?status=overdue');
  await screen.findByText(/اطلاعات روند فعلاً در دسترس نیست/);
  expect(screen.queryByText('دانش‌آموزی با این فیلترها پیدا نشد.')).not.toBeInTheDocument();
  await act(async () => { queryClient.setQueryData(qk.dashboard, { today: TODAY, students: [cards[1]] }); });
  expect(await screen.findByText(/اطلاعات این فیلتر برای ۲ نفر هنوز مشخص نیست/)).toBeInTheDocument();
  expect(screen.queryByText('دانش‌آموزی با این فیلترها پیدا نشد.')).not.toBeInTheDocument();
});

it('retains the latest matching Students rows on a failed background update', async () => {
  let failed = false;
  mockApi({ ...routes(), 'GET /dashboard': () => failed ? apiError(500, 'internal_error') : routes()['GET /dashboard'] });
  const { queryClient } = renderApp('/students?status=overdue');
  await screen.findByRole('link', { name: 'سارا' }); failed = true;
  await act(async () => { await queryClient.invalidateQueries({ queryKey: qk.dashboard }); });
  await screen.findByText(/اطلاعات روند فعلاً در دسترس نیست/);
  expect(screen.getByRole('link', { name: 'سارا' })).toBeInTheDocument();
});

it.each([false, true])('treats dashboard-only matches as incomplete even when the directory is empty=%s', async empty => {
  let synchronized = false;
  const api = mockApi({ ...routes(), 'GET /dashboard': { json: { today: TODAY, students: cards.slice(0, 2) } }, 'GET /students': () => ({ json: { students: synchronized ? students.slice(0, 2) : empty ? [] : [students[1]] } }) });
  const { user } = renderApp('/students?status=overdue');
  await screen.findByText(/اطلاعات این فیلتر برای ۱ نفر هنوز مشخص نیست/);
  expect(screen.queryByText('دانش‌آموزی با این فیلترها پیدا نشد.')).not.toBeInTheDocument();
  expect(screen.queryByText('دانش‌آموزی یافت نشد')).not.toBeInTheDocument();
  synchronized = true;
  await user.click(screen.getByRole('button', { name: 'هماهنگ‌سازی فهرست' }));
  expect(await screen.findByRole('link', { name: 'سارا' })).toBeInTheDocument();
  expect(api.calls.filter(c => c.path.startsWith('/students?')).length).toBeGreaterThan(1);
  expect(api.calls.filter(c => c.path === '/dashboard').length).toBeGreaterThan(1);
});

it('ignores active-report filters on a direct archived URL while keeping name and track filters', async () => {
  mockApi({ ...routes(), 'GET /students': { json: { students: students.map(s => ({ ...s, is_archived: true })) } } });
  renderApp('/students?archived=1&status=ended_plan&track=ریاضی&q=سارا');
  expect(await screen.findByRole('link', { name: 'سارا' })).toBeInTheDocument();
  expect(screen.queryByRole('link', { name: 'علی' })).not.toBeInTheDocument();
  expect(screen.getByLabelText('جست‌وجوی دانش‌آموز')).toHaveValue('سارا');
  expect(screen.queryByText('دانش‌آموزی با این فیلترها پیدا نشد.')).not.toBeInTheDocument();
});
