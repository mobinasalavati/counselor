import { screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aReport, aStudentPlanDetail, aStudentPlanTask, aStudentProfile } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

afterEach(() => {
  vi.restoreAllMocks();
});

describe('PlanArchivePage', () => {
  it('shows the plan range, the tasks with progress and every report read-only', async () => {
    const detail = aStudentPlanDetail({
      tasks: [aStudentPlanTask({ id: 100, title: 'فصل ۲ مشتق', progress_pct: 25 })],
      reports: [
        aReport({
          plan_id: 5,
          report_date: '2026-09-02',
          note: 'روز اول',
          entries: [
            { task_id: 100, amount: 10, correct: null, wrong: null, blank: null, minutes: 30 },
          ],
        }),
        aReport({
          plan_id: 5,
          report_date: '2026-09-04',
          note: null,
          entries: [
            { task_id: 100, amount: 4, correct: null, wrong: null, blank: null, minutes: null },
          ],
        }),
      ],
    });
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plans/5': { json: detail },
    });
    renderStudentApp('/me/plans/5');

    expect(await screen.findByRole('heading', { level: 1, name: 'برنامهٔ قبلی' })).toBeInTheDocument();
    expect(screen.getByText(/^از /)).toHaveTextContent('از ۱۰ شهریور ۱۴۰۵ تا ۲۳ شهریور ۱۴۰۵');
    expect(screen.getByText('پایان‌یافته')).toBeInTheDocument();

    const tasks = screen.getByRole('list', { name: 'پیشرفت تسک‌ها' });
    expect(within(tasks).getByText('ریاضی — فصل ۲ مشتق')).toBeInTheDocument();

    const reports = screen.getByRole('region', { name: 'گزارش‌های این برنامه' });
    expect(within(reports).getAllByRole('heading', { level: 3 })).toHaveLength(2);
    expect(within(reports).getByText('روز اول')).toBeInTheDocument();
    expect(within(reports).getByText('زمان: ۳۰ دقیقه')).toBeInTheDocument();
    expect(within(reports).getByText('زمان: ثبت نشده')).toBeInTheDocument();
  });

  it('has no form control and no save or edit action', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plans/5': { json: aStudentPlanDetail() },
    });
    renderStudentApp('/me/plans/5');
    await screen.findByRole('heading', { level: 1, name: 'برنامهٔ قبلی' });

    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('spinbutton')).not.toBeInTheDocument();
    for (const button of screen.queryAllByRole('button')) {
      expect(button).not.toHaveTextContent(/ثبت|ویرایش/);
    }
    for (const link of screen.queryAllByRole('link')) {
      expect(link).not.toHaveTextContent(/ثبت گزارش|ویرایش/);
    }
  });

  it('says so when the plan has no reports', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plans/5': { json: aStudentPlanDetail({ reports: [] }) },
    });
    renderStudentApp('/me/plans/5');
    expect(await screen.findByText('برای این برنامه گزارشی ثبت نشده است.')).toBeInTheDocument();
  });

  it('shows the not-found message, linking back to the plans, for a 404', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plans/99': apiError(404, 'not_found'),
    });
    renderStudentApp('/me/plans/99');
    expect(
      await screen.findByText('موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.'),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه‌های قبلی' })).toHaveAttribute(
      'href',
      '/me/plans',
    );
  });

  it('treats a non-numeric id as not found without calling the API', async () => {
    const api = mockApi({ 'GET /s/me': { json: aStudentProfile() } });
    renderStudentApp('/me/plans/abc');
    expect(await screen.findByText('برنامهٔ موردنظر پیدا نشد.')).toBeInTheDocument();
    expect(api.calls.filter((c) => c.path.startsWith('/s/me/plans'))).toHaveLength(0);
  });
});
