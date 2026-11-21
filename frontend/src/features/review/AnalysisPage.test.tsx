import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router';
import { describe, expect, it } from 'vitest';
import type { PlanAnalysis, PlanDetail, SubjectAnalysis } from '../../api/types';
import { createQueryClient } from '../../app/queryClient';
import { AnalysisPage } from './AnalysisPage';
import { aCounselor, aPlan, anAnalysis } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

const MATH: SubjectAnalysis = {
  subject_id: 10,
  subject_name: 'ریاضی',
  baseline_level: 'medium',
  completion_pct: 86.67,
  score_pct: 50,
  attempted_total: 60,
  trend: 'improving',
  priority: 'low',
  ai_notes: null,
};

function completedPlan(over: Partial<PlanDetail> = {}): PlanDetail {
  return {
    ...aPlan({
      id: 5,
      student_id: 4,
      status: 'completed',
      start_date: '2026-10-01',
      end_date: '2026-10-03',
      completed_at: '2026-10-03T18:00:00Z',
    }),
    tasks: [],
    ...over,
  };
}

function setup(
  analysis: Partial<PlanAnalysis> = {},
  opts: { plan?: Partial<PlanDetail>; analysisReply?: ReturnType<typeof apiError> } = {},
) {
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /plans/5': { json: completedPlan(opts.plan) },
    'GET /plans/5/analysis': opts.analysisReply ?? {
      json: anAnalysis({
        overall_completion_pct: 86.67,
        adherence_pct: 100,
        reported_days: 3,
        plan_days: 3,
        subjects: [MATH],
        ...analysis,
      }),
    },
  });
  return { api, ...renderApp('/plans/5/analysis') };
}

function subjectRow(name: string): HTMLElement {
  return screen.getByRole('link', { name }).closest('tr') as HTMLElement;
}

describe('AnalysisPage', () => {
  it('shows the stored analysis numbers, labels and the plan range', async () => {
    const { api } = setup();
    expect(await screen.findByRole('heading', { level: 1, name: 'تحلیل برنامه' })).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    await screen.findByRole('link', { name: 'ریاضی' });
    const row = within(subjectRow('ریاضی'));
    expect(row.getByText('۸۶٫۶۷٪')).toBeInTheDocument();
    expect(row.getByText('۵۰٪')).toBeInTheDocument();
    expect(row.getByText('۶۰')).toBeInTheDocument();
    expect(row.getByText('رو به بهبود')).toBeInTheDocument();
    expect(row.getByText('پایین')).toBeInTheDocument();
    expect(row.getByText('متوسط')).toBeInTheDocument(); // the baseline level
    // The summary: «پیشرفت کل» and the adherence with its day count.
    expect(screen.getByText('پیشرفت کل').nextElementSibling).toHaveTextContent('۸۶٫۶۷٪');
    expect(screen.getByText('پایبندی به گزارش‌دهی').nextElementSibling).toHaveTextContent('۱۰۰٪');
    expect(screen.getByText('۳ از ۳ روز')).toBeInTheDocument();
    expect(screen.getByText('مطابق برنامه')).toHaveAttribute('data-color', 'green');
    // The range comes from GET /plans/5 (Gregorian 2026-10-01..03 = 9..11 Mehr 1405).
    expect(screen.getByText('۹ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(screen.getByText('۱۱ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(screen.queryByText(/پایان برنامه‌ریزی‌شده/)).not.toBeInTheDocument();
    expect(document.title).toContain('تحلیل برنامه');
    expect(api.unmatched).toEqual([]);
  });

  it('links the subject to its history and the page to the plan and its reports', async () => {
    setup();
    expect(await screen.findByRole('link', { name: 'ریاضی' })).toHaveAttribute(
      'href',
      '/students/4/subjects/10/history',
    );
    expect(screen.getByRole('link', { name: 'گزارش‌های روزانه' })).toHaveAttribute(
      'href',
      '/plans/5/reports',
    );
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute(
      'href',
      '/plans/5',
    );
  });

  it('tells no test (null) from zero and marks a negative score', async () => {
    setup({
      subjects: [
        { ...MATH, subject_id: 1, subject_name: 'فیزیک', score_pct: null, attempted_total: 0 },
        { ...MATH, subject_id: 2, subject_name: 'شیمی', score_pct: -33.33 },
        { ...MATH, subject_id: 3, subject_name: 'زیست', score_pct: 0 },
      ],
    });
    await screen.findByRole('link', { name: 'فیزیک' });
    const none = within(subjectRow('فیزیک')).getByRole('img', { name: 'تستی زده نشده' });
    expect(none).toHaveTextContent('—');
    const negative = within(subjectRow('شیمی')).getByText('−۳۳٫۳۳٪');
    expect(negative).toHaveClass('num-negative');
    const zero = within(subjectRow('زیست')).getByText('۰٪');
    expect(zero).not.toHaveClass('num-negative');
  });

  it('keeps the server order and marks a high priority with text, not color alone', async () => {
    setup({
      subjects: [
        { ...MATH, subject_id: 1, subject_name: 'فیزیک', priority: 'high' },
        { ...MATH, subject_id: 2, subject_name: 'شیمی', priority: 'medium', trend: 'declining' },
      ],
    });
    await screen.findByRole('link', { name: 'فیزیک' });
    const bodyRows = screen.getAllByRole('row').slice(1);
    expect(bodyRows[0]).toHaveTextContent('فیزیک');
    expect(bodyRows[1]).toHaveTextContent('شیمی');
    const high = within(subjectRow('فیزیک')).getByText('بالا');
    expect(high.closest('tr')).toHaveClass('row-priority-high');
    expect(within(subjectRow('فیزیک')).getByText('نیازمند توجه')).toBeInTheDocument();
    expect(within(subjectRow('شیمی')).queryByText('نیازمند توجه')).not.toBeInTheDocument();
    expect(within(subjectRow('شیمی')).getByText('رو به افت')).toBeInTheDocument();
  });

  it('notes an analysis that was not stored at closing', async () => {
    setup({ stored: false });
    expect(
      await screen.findByText(
        'این تحلیل هنگام بستن ذخیره نشده و اکنون از داده‌های خام محاسبه شده است؛ روزهای پس از پایان واقعی برنامه هم در شمار روزها آمده‌اند.',
      ),
    ).toBeInTheDocument();
  });

  it('does not show the stored note for a stored analysis', async () => {
    setup({ stored: true });
    await screen.findByRole('link', { name: 'ریاضی' });
    expect(screen.queryByText(/ذخیره نشده/)).not.toBeInTheDocument();
  });

  it('shows the AI summary and the subject notes as plain text when present', async () => {
    setup({
      ai_summary: 'پیشرفت خوب بود. <b>x</b>',
      subjects: [{ ...MATH, ai_notes: 'تمرین بیشتر لازم است' }],
    });
    expect(await screen.findByText('پیشرفت خوب بود. <b>x</b>')).toBeInTheDocument();
    expect(screen.queryByText('تحلیل کیفی هنوز در دسترس نیست')).not.toBeInTheDocument();
    expect(screen.getByText('تمرین بیشتر لازم است')).toBeInTheDocument();
    expect(within(screen.getByRole('main')).queryByRole('button')).not.toBeInTheDocument();
  });

  it('shows the muted line when there is no AI summary, and no retry button', async () => {
    setup({ ai_summary: null, ai_status: 'failed' });
    const line = await screen.findByText('تحلیل کیفی هنوز در دسترس نیست');
    expect(line).toHaveClass('muted');
    expect(within(screen.getByRole('main')).queryByRole('button')).not.toBeInTheDocument();
  });

  it('shows the real and the planned end of a plan closed early', async () => {
    setup(
      { planned_end_date: '2026-10-10' },
      { plan: { end_date: '2026-10-03', planned_end_date: '2026-10-10' } },
    );
    const line = await screen.findByText(/پایان برنامه‌ریزی‌شده/);
    expect(line).toHaveTextContent('پایان واقعی: ۱۱ مهر ۱۴۰۵');
    expect(line).toHaveTextContent('پایان برنامه‌ریزی‌شده: ۱۸ مهر ۱۴۰۵');
  });

  it('explains a plan that is not closed yet and links back to it', async () => {
    const { api } = setup({}, { analysisReply: apiError(409, 'plan_not_completed') });
    expect(await screen.findByRole('alert')).toHaveTextContent('این برنامه هنوز بسته نشده است.');
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute(
      'href',
      '/plans/5',
    );
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(api.unmatched).toEqual([]);
  });

  it('shows the not-found state on a 404', async () => {
    setup({}, { analysisReply: apiError(404, 'not_found') });
    expect(await screen.findByText(/موردی پیدا نشد/)).toBeInTheDocument();
  });

  it('shows the closing notice from the location state once', async () => {
    mockApi({
      'GET /plans/5': { json: completedPlan() },
      'GET /plans/5/analysis': { json: anAnalysis({ subjects: [MATH] }) },
    });
    render(
      <QueryClientProvider client={createQueryClient()}>
        <MemoryRouter
          initialEntries={[
            { pathname: '/plans/5/analysis', state: { notice: 'برنامه بسته شد و تحلیل ذخیره شد' } },
          ]}
        >
          <Routes>
            <Route path="/plans/:planId/analysis" element={<AnalysisPage />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>,
    );
    const notice = await screen.findByText('برنامه بسته شد و تحلیل ذخیره شد');
    expect(notice).toHaveClass('notice');
    await screen.findByRole('link', { name: 'ریاضی' });
    expect(screen.getAllByText('برنامه بسته شد و تحلیل ذخیره شد')).toHaveLength(1);
  });
});
