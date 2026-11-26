import { screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { sqk } from '../api/student';
import type { StudentPlan } from '../api/types';
import {
  aReport,
  aStudentPlan,
  aStudentPlanTask,
  aStudentProfile,
} from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

const REPORTS = { reports: [aReport({ plan_id: 7, report_date: '2026-10-07' })] };

function mockToday(plan: StudentPlan | ReturnType<typeof apiError> = aStudentPlan()) {
  return mockApi({
    'GET /s/me': { json: aStudentProfile() },
    'GET /s/me/plan': 'plan' in plan ? { json: plan } : plan,
    'GET /s/me/reports': { json: REPORTS },
  });
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('TodayPage', () => {
  it('offers a clear current-day action using the server date', async () => {
    mockToday();
    renderStudentApp('/me');
    const action = await screen.findByRole('region', { name: 'گزارش امروز' });
    expect(within(action).getByRole('link', { name: 'ثبت گزارش امروز' }))
      .toHaveAttribute('href', '/me/report/2026-10-08');
  });

  it('offers editing in the current-day action when today is already reported', async () => {
    mockToday(aStudentPlan({ today: '2026-10-07' }));
    renderStudentApp('/me');
    const action = await screen.findByRole('region', { name: 'گزارش امروز' });
    expect(within(action).getByRole('link', { name: 'ویرایش گزارش امروز' }))
      .toHaveAttribute('href', '/me/report/2026-10-07');
  });

  it('links to the archive of the whole plan', async () => {
    mockToday();
    renderStudentApp('/me');
    expect(await screen.findByRole('link', { name: 'همهٔ گزارش‌های این برنامه' }))
      .toHaveAttribute('href', '/me/plans/7');
  });

  it('does not offer a current-day action before a plan starts', async () => {
    mockToday(aStudentPlan({ today: '2026-09-30', earliest_report_date: null, latest_report_date: null }));
    renderStudentApp('/me');
    await screen.findByText(/^برنامهٔ شما از/);
    expect(screen.queryByRole('region', { name: 'گزارش امروز' })).not.toBeInTheDocument();
  });

  it('shows the heading, the range and the server date', async () => {
    mockToday();
    renderStudentApp('/me');

    expect(await screen.findByRole('heading', { level: 1, name: 'برنامهٔ من' })).toBeInTheDocument();
    expect(await screen.findByText(/^امروز:/)).toHaveTextContent('امروز: پنجشنبه ۱۶ مهر ۱۴۰۵');
    expect(screen.getByText(/^از /)).toHaveTextContent('از ۹ مهر ۱۴۰۵ تا ۲۲ مهر ۱۴۰۵');
  });

  it('uses the server date, never the browser clock', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date('2026-10-20T12:00:00Z'));
    mockToday(aStudentPlan({ earliest_report_date: '2026-10-01' }));
    renderStudentApp('/me');

    expect(await screen.findByText(/^امروز:/)).toHaveTextContent('امروز: پنجشنبه ۱۶ مهر ۱۴۰۵');
    const rows = within(screen.getByRole('list', { name: 'روزهای گزارش' })).getAllByRole('listitem');
    expect(rows).toHaveLength(8);
  });

  it('lists the reportable days newest first with their report status', async () => {
    mockToday(aStudentPlan({ earliest_report_date: '2026-10-01' }));
    renderStudentApp('/me');

    const list = await screen.findByRole('list', { name: 'روزهای گزارش' });
    const rows = within(list).getAllByRole('listitem');
    expect(rows).toHaveLength(8);

    const [today, yesterday, third] = rows as [HTMLElement, HTMLElement, HTMLElement];
    expect(within(today).getByText('امروز')).toBeInTheDocument();
    expect(within(today).getByText('ثبت نشده')).toBeInTheDocument();
    const add = within(today).getByRole('link', { name: 'ثبت گزارش' });
    expect(add).toHaveAttribute('href', '/me/report/2026-10-08');
    expect(add).not.toHaveClass('btn-primary');

    expect(within(yesterday).getByText('دیروز')).toBeInTheDocument();
    expect(within(yesterday).getByText('ثبت شده')).toBeInTheDocument();
    const edit = within(yesterday).getByRole('link', { name: 'ویرایش گزارش' });
    expect(edit).toHaveAttribute('href', '/me/report/2026-10-07');
    expect(edit).not.toHaveClass('btn-primary');

    expect(within(third).getByText('سه‌شنبه ۱۴ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(within(third).getByText('ثبت نشده')).toBeInTheDocument();
  });

  it('shows the API progress of the study and the test task as sent', async () => {
    mockToday();
    renderStudentApp('/me');

    const tasks = await screen.findByRole('list', { name: 'پیشرفت تسک‌ها' });
    const [study, test] = within(tasks).getAllByRole('listitem') as [HTMLElement, HTMLElement];

    expect(within(study).getByText('ریاضی — فصل ۲ مشتق')).toBeInTheDocument();
    expect(within(study).getByText('۲۵٪')).toBeInTheDocument();
    expect(within(study).getByText('۳۰ از ۱۲۰ صفحه')).toBeInTheDocument();
    const bar = within(study).getByRole('progressbar', { name: 'پیشرفت فصل ۲ مشتق' });
    expect(bar).toHaveAttribute('value', '25');
    expect(bar).toHaveAttribute('max', '100');
    expect(within(study).queryByText(/درست/)).not.toBeInTheDocument();

    expect(within(test).getByText('درست ۳۰ · غلط ۱۵ · نزده ۵')).toBeInTheDocument();
    expect(within(test).getByText('۵۰ از ۲۰۰ سؤال')).toBeInTheDocument();
    expect(within(test).queryByText('—')).not.toBeInTheDocument();
  });

  it('does not cap done_so_far or recompute the percentage', async () => {
    mockToday(
      aStudentPlan({
        tasks: [
          aStudentPlanTask({ done_so_far: 150, target_value: 120, progress_pct: 100 }),
          aStudentPlanTask({ id: 102, title: 'فصل ۳', done_so_far: 40, progress_pct: 0 }),
        ],
      }),
    );
    renderStudentApp('/me');

    expect(await screen.findByText('۱۵۰ از ۱۲۰ صفحه')).toBeInTheDocument();
    expect(screen.getByText('۱۰۰٪')).toBeInTheDocument();
    expect(screen.getByText('۰٪')).toBeInTheDocument();
  });

  it('shows the empty state, not an error, for a 409 plan_not_active', async () => {
    mockToday(apiError(409, 'plan_not_active'));
    renderStudentApp('/me');

    expect(await screen.findByText('هنوز برنامهٔ فعالی برای شما ثبت نشده است.')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: 'برنامهٔ من' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'گزارش امروز' })).not.toBeInTheDocument();
  });

  it('drops a cached plan for the empty state when the plan closes while the page is open, with no counselor text', async () => {
    let closed = false;
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': () => (closed ? apiError(409, 'plan_not_active') : { json: aStudentPlan() }),
      'GET /s/me/reports': { json: REPORTS },
    });
    const { queryClient } = renderStudentApp('/me');
    expect(await screen.findByRole('list', { name: 'روزهای گزارش' })).toBeInTheDocument();

    closed = true;
    await queryClient.invalidateQueries({ queryKey: sqk.plan });

    expect(await screen.findByText('هنوز برنامهٔ فعالی برای شما ثبت نشده است.')).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'روزهای گزارش' })).not.toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'پیشرفت تسک‌ها' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ویرایش گزارش' })).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByText('فقط برنامهٔ فعال را می‌توان بست.')).not.toBeInTheDocument();
  });

  it.each([
    [500, 'internal_error', 'خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.'],
    [403, 'student_archived', 'حساب شما غیرفعال شده است؛ با مشاورتان تماس بگیرید.'],
  ])(
    'keeps the task progress and words a failed reports query (%i %s) for the student',
    async (status, code, text) => {
      mockApi({
        'GET /s/me': { json: aStudentProfile() },
        'GET /s/me/plan': { json: aStudentPlan() },
        'GET /s/me/reports': apiError(status, code),
      });
      renderStudentApp('/me');

      expect(await screen.findByRole('list', { name: 'پیشرفت تسک‌ها' })).toBeInTheDocument();
      expect(await screen.findByRole('alert')).toHaveTextContent(text);
      expect(screen.getByRole('button', { name: 'تلاش دوباره' })).toBeInTheDocument();
      expect(screen.queryByRole('list', { name: 'روزهای گزارش' })).not.toBeInTheDocument();
    },
  );

  it('says when the plan has not started yet and lists no days', async () => {
    mockToday(
      aStudentPlan({
        plan: { ...aStudentPlan().plan, start_date: '2026-10-10' },
        earliest_report_date: null,
        latest_report_date: null,
      }),
    );
    renderStudentApp('/me');

    expect(
      await screen.findByText(
        'برنامهٔ شما از شنبه ۱۸ مهر ۱۴۰۵ شروع می‌شود؛ از همان روز می‌توانید گزارش ثبت کنید.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'روزهای گزارش' })).not.toBeInTheDocument();
  });

  it('says when the reporting window has closed and lists no days', async () => {
    mockToday(
      aStudentPlan({
        plan: { ...aStudentPlan().plan, end_date: '2026-09-20' },
        earliest_report_date: null,
        latest_report_date: null,
      }),
    );
    renderStudentApp('/me');

    expect(
      await screen.findByText('مهلت ثبت گزارش برای این برنامه تمام شده است.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'روزهای گزارش' })).not.toBeInTheDocument();
  });

  it('shows an alert with a retry button on a server error and renders after retrying', async () => {
    let calls = 0;
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': () => {
        calls += 1;
        return calls === 1 ? apiError(500, 'internal') : { json: aStudentPlan() };
      },
      'GET /s/me/reports': { json: REPORTS },
    });
    const { user } = renderStudentApp('/me');

    expect(await screen.findByRole('alert')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'تلاش دوباره' }));

    expect(await screen.findByRole('list', { name: 'پیشرفت تسک‌ها' })).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });
});
