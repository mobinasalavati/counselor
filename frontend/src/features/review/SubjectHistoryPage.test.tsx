import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { HistoryPoint } from '../../api/types';
import { HistoryChart } from './HistoryChart';
import { aCounselor, aStudentDetail } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

function point(over: Partial<HistoryPoint>): HistoryPoint {
  return {
    plan_id: 1,
    start_date: '2026-09-01',
    end_date: '2026-09-14',
    completion_pct: 70,
    score_pct: 38,
    attempted_total: 40,
    ...over,
  };
}

const POINTS: HistoryPoint[] = [
  point({ plan_id: 1, completion_pct: 70, score_pct: 38, attempted_total: 40 }),
  point({
    plan_id: 2,
    start_date: '2026-09-15',
    end_date: '2026-09-28',
    completion_pct: 75,
    score_pct: null,
    attempted_total: 0,
  }),
  point({
    plan_id: 3,
    start_date: '2026-09-29',
    end_date: '2026-10-12',
    completion_pct: 86.67,
    score_pct: 50,
    attempted_total: 60,
  }),
];

function setup(points: HistoryPoint[], history?: ReturnType<typeof apiError>) {
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /students/4': { json: aStudentDetail({ id: 4, name: 'سارا احمدی' }) },
    'GET /students/4/subjects/9/history':
      history ?? { json: { subject_id: 9, subject_name: 'ریاضی', points } },
  });
  return { api, ...renderApp('/students/4/subjects/9/history') };
}

describe('SubjectHistoryPage', () => {
  it('shows the heading, the back link and one table row per closed plan', async () => {
    const { api } = setup(POINTS);
    expect(
      await screen.findByRole('heading', { level: 1, name: 'روند درس ریاضی' }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(await screen.findByRole('link', { name: 'سارا احمدی' })).toHaveAttribute(
      'href',
      '/students/4',
    );
    const rows = screen.getAllByRole('row').slice(1);
    expect(rows).toHaveLength(3);
    expect(within(rows[0] as HTMLElement).getByText('۳۸٪')).toBeInTheDocument();
    expect(within(rows[0] as HTMLElement).getByText('۷۰٪')).toBeInTheDocument();
    expect(within(rows[0] as HTMLElement).getByText('۴۰')).toBeInTheDocument();
    expect(
      within(rows[1] as HTMLElement).getByRole('img', { name: 'تستی زده نشده' }),
    ).toHaveTextContent('—');
    expect(within(rows[2] as HTMLElement).getByText('۵۰٪')).toBeInTheDocument();
    expect(within(rows[2] as HTMLElement).getByText('۸۶٫۶۷٪')).toBeInTheDocument();
    expect(within(rows[0] as HTMLElement).getByText('۱۰ شهریور ۱۴۰۵', { exact: false })).toBeInTheDocument();
    expect(document.title).toContain('ریاضی');
    expect(api.unmatched).toEqual([]);
  });

  it('links every row to its plan analysis with a distinct name', async () => {
    setup(POINTS);
    await screen.findByRole('table');
    const links = screen.getAllByRole('link', { name: /^مشاهدهٔ تحلیل/ });
    expect(links).toHaveLength(3);
    expect(links.map((l) => l.getAttribute('href'))).toEqual([
      '/plans/1/analysis',
      '/plans/2/analysis',
      '/plans/3/analysis',
    ]);
    expect(new Set(links.map((l) => l.getAttribute('aria-label'))).size).toBe(3);
  });

  it('draws 5 circles (3 completion + 2 score) and splits the score line at the null', async () => {
    setup(POINTS);
    await screen.findByRole('table');
    const chart = screen.getByRole('img', { name: /آخرین برنامه/ });
    expect(chart.querySelectorAll('circle')).toHaveLength(5);
    expect(chart.querySelectorAll('circle[data-series="completion"]')).toHaveLength(3);
    expect(chart.querySelectorAll('circle[data-series="score"]')).toHaveLength(2);
    expect(chart.querySelectorAll('polyline[data-series="completion"]')).toHaveLength(1);
    expect(chart.querySelectorAll('polyline[data-series="score"]')).toHaveLength(2);
    expect(chart).toHaveAccessibleName('آخرین برنامه: تکمیل ۸۶٫۶۷٪، درصد تست ۵۰٪');
    expect(screen.getByText('درصد تکمیل')).toBeInTheDocument();
    expect(screen.getByText('درصد تست', { selector: 'li' })).toBeInTheDocument();
  });

  it('shows the empty text and no chart without a closed plan', async () => {
    setup([]);
    expect(
      await screen.findByText('هنوز برنامهٔ بسته‌شده‌ای با این درس وجود ندارد'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('shows the not-found state on a 404', async () => {
    setup([], apiError(404, 'not_found'));
    expect(await screen.findByText(/موردی پیدا نشد/)).toBeInTheDocument();
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });
});

describe('HistoryChart', () => {
  it('extends the y axis below zero for a negative score, with a zero line and Persian labels', () => {
    const { container } = render(
      <HistoryChart points={[point({ score_pct: -33.33, completion_pct: 40 })]} />,
    );
    const labels = Array.from(container.querySelectorAll('text'), (t) => t.textContent ?? '');
    expect(labels).toContain('−۳۳٫۳۳٪');
    expect(labels).toContain('۰٪');
    expect(labels).toContain('۱۰۰٪');
    expect(labels.join('')).not.toMatch(/[0-9]/);
    expect(container.querySelector('.chart-zero')).not.toBeNull();
    expect(screen.getByRole('img')).toHaveAccessibleName(
      'آخرین برنامه: تکمیل ۴۰٪، درصد تست −۳۳٫۳۳٪',
    );
  });

  it('names a missing score on the last point and draws only the completion', () => {
    const { container } = render(
      <HistoryChart points={[point({ score_pct: null, completion_pct: 60 })]} />,
    );
    expect(screen.getByRole('img')).toHaveAccessibleName(
      'آخرین برنامه: تکمیل ۶۰٪، درصد تست تستی زده نشده',
    );
    expect(container.querySelectorAll('circle')).toHaveLength(1);
    expect(container.querySelectorAll('polyline[data-series="score"]')).toHaveLength(0);
  });

  it('renders nothing for no points', () => {
    const { container } = render(<HistoryChart points={[]} />);
    expect(container).toBeEmptyDOMElement();
  });
});
