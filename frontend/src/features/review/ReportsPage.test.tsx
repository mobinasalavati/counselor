import { screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PlanDetail, Report } from '../../api/types';
import { aCounselor, aPlan, aReport, aTaskProgress } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

const STUDY = aTaskProgress({
  id: 100,
  plan_id: 5,
  subject_id: 10,
  title: 'مطالعهٔ فصل مشتق',
  task_type: 'study',
  unit: 'chapter',
});
const TEST = aTaskProgress({
  id: 101,
  plan_id: 5,
  subject_id: 10,
  title: 'تست مشتق',
  task_type: 'test',
  unit: 'question',
});

function plan(over: Partial<PlanDetail> = {}): PlanDetail {
  return {
    ...aPlan({
      id: 5,
      student_id: 4,
      status: 'active',
      start_date: '2026-10-05',
      end_date: '2026-10-14',
    }),
    tasks: [STUDY, TEST],
    ...over,
  };
}

const REPORTS: Report[] = [
  aReport({
    report_date: '2026-10-05',
    note: null,
    entries: [
      { task_id: 100, amount: 2.5, correct: null, wrong: null, blank: null, minutes: 45 },
    ],
  }),
  aReport({
    report_date: '2026-10-07',
    note: 'خسته بودم\nولی تمام شد <b>x</b>',
    entries: [
      { task_id: 101, amount: null, correct: 12, wrong: 6, blank: 3, minutes: 90 },
      { task_id: 100, amount: 1, correct: null, wrong: null, blank: null, minutes: null },
    ],
  }),
];

function setup(opts: { plan?: Partial<PlanDetail>; reports?: Report[] } = {}) {
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /plans/5': { json: plan(opts.plan) },
    'GET /plans/5/reports': { json: { reports: opts.reports ?? REPORTS } },
  });
  return { api, ...renderApp('/plans/5/reports') };
}

function dayRows(): HTMLElement[] {
  return screen.getAllByRole('row').slice(1);
}

beforeEach(() => {
  vi.useFakeTimers({ toFake: ['Date'] });
  vi.setSystemTime(new Date('2026-10-08T08:00:00Z'));
});

afterEach(() => {
  vi.useRealTimers();
});

describe('ReportsPage', () => {
  it('lists the days from the start to today, newest first, with no future days', async () => {
    const { api } = setup();
    expect(await screen.findByRole('heading', { level: 1, name: 'گزارش‌های برنامه' })).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    await screen.findByRole('table');
    const rows = dayRows();
    // 2026-10-08 .. 2026-10-05 = 16 .. 13 Mehr 1405.
    expect(rows).toHaveLength(4);
    expect(rows[0]).toHaveTextContent('۱۶ مهر ۱۴۰۵');
    expect(rows[1]).toHaveTextContent('۱۵ مهر ۱۴۰۵');
    expect(rows[2]).toHaveTextContent('۱۴ مهر ۱۴۰۵');
    expect(rows[3]).toHaveTextContent('۱۳ مهر ۱۴۰۵');
    expect(screen.getByRole('table')).toHaveAccessibleName(/گزارش/);
    expect(screen.getByText('۲ روز گزارش از ۴ روز')).toBeInTheDocument();
    expect(document.title).toContain('گزارش‌های برنامه');
    expect(api.unmatched).toEqual([]);
  });

  it('marks today and a past day without a report differently', async () => {
    setup();
    await screen.findByRole('table');
    const rows = dayRows();
    expect(within(rows[0] as HTMLElement).getByText('امروز — هنوز گزارش نداده')).toBeInTheDocument();
    expect(within(rows[2] as HTMLElement).getByText('گزارش نداده')).toBeInTheDocument();
    expect(screen.getAllByText('گزارش نداده')).toHaveLength(1);
  });

  it('shows the entries by task title and the note of a reported day', async () => {
    setup();
    await screen.findByRole('table');
    const row = within(dayRows()[1] as HTMLElement);
    expect(row.getByText('تست مشتق')).toBeInTheDocument();
    expect(row.getByText('درست ۱۲ · غلط ۶ · نزده ۳ · ۱ ساعت و ۳۰ دقیقه')).toBeInTheDocument();
    expect(row.getByText('مطالعهٔ فصل مشتق')).toBeInTheDocument();
    // A legacy entry has no time: «ثبت نشده», never zero.
    expect(row.getByText('۱ فصل · ثبت نشده')).toBeInTheDocument();
    const first = within(dayRows()[3] as HTMLElement);
    expect(first.getByText('۲٫۵ فصل · ۴۵ دقیقه')).toBeInTheDocument();
  });

  it('shows a note as literal text with its line breaks, never as HTML', async () => {
    setup();
    await screen.findByRole('table');
    const row = dayRows()[1] as HTMLElement;
    const note = within(row).getByText(/خسته بودم/);
    expect(note.textContent).toBe('خسته بودم\nولی تمام شد <b>x</b>');
    expect(row.querySelector('b')).toBeNull();
    expect(note).toHaveClass('report-note');
  });

  it('shows «برنامه هنوز شروع نشده است» for a plan that has not started', async () => {
    setup({ plan: { start_date: '2026-10-20', end_date: '2026-10-30' }, reports: [] });
    expect(await screen.findByText('برنامه هنوز شروع نشده است')).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows only the not-approved line for a draft plan that starts today', async () => {
    setup({
      plan: { status: 'draft', start_date: '2026-10-08', end_date: '2026-10-14' },
      reports: [],
    });
    const line = await screen.findByText(
      'این برنامه هنوز تأیید نشده است؛ گزارشی برای آن ثبت نمی‌شود.',
    );
    expect(line).toHaveClass('page-status');
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(screen.queryByText(/روز گزارش از/)).not.toBeInTheDocument();
  });

  it('stops at the end of a finished plan', async () => {
    setup({ plan: { start_date: '2026-10-01', end_date: '2026-10-03', status: 'completed' }, reports: [] });
    await screen.findByRole('table');
    expect(dayRows()).toHaveLength(3);
    expect(screen.getByText('۰ روز گزارش از ۳ روز')).toBeInTheDocument();
    expect(screen.getAllByText('گزارش نداده')).toHaveLength(3);
    expect(screen.queryByText('امروز — هنوز گزارش نداده')).not.toBeInTheDocument();
  });

  it('links back to the plan', async () => {
    setup();
    expect(await screen.findByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute(
      'href',
      '/plans/5',
    );
  });
});
