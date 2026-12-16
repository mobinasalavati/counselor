import { cleanup, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aCounselor, aStats, aStudentDetail } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';
import { progressPath } from './StudentProgressPage';

afterEach(() => {
  vi.restoreAllMocks();
});

function setup(path = '/students/3/progress', stats?: ReturnType<typeof apiError>) {
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /students/3': { json: aStudentDetail({ id: 3, name: 'سارا احمدی' }) },
    'GET /students/3/plans': { json: { plans: [] } },
    'GET /students/3/stats':
      stats ??
      (({ url }) => ({
        json: aStats({ scale: url.searchParams.get('scale') as 'day' | 'week' | 'month' }),
      })),
  });
  return { api, ...renderApp(path) };
}

function statsCalls(calls: Array<{ path: string }>): string[] {
  return calls.map((c) => c.path).filter((p) => p.startsWith('/students/3/stats'));
}

describe('progressPath', () => {
  it('builds the counselor route of a student', () => {
    expect(progressPath(3)).toBe('/students/3/reports');
  });
});

describe('StudentProgressPage', () => {
  it('shows the student name in the title and the same charts as the student page', async () => {
    const { api } = setup();
    expect(
      await screen.findByRole('heading', { level: 1, name: 'سارا احمدی' }),
    ).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(await screen.findByRole('img', { name: /ساعت مطالعهٔ روزانه/ })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /زمان مطالعهٔ هر درس/ })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /درصد تست روزانه/ })).toBeInTheDocument();
    expect(document.title).toContain('سارا احمدی');
    expect(statsCalls(api.calls)).toEqual(['/students/3/stats?scale=week']);
  });

  it('has the scale picker and links back to the student and to deadline settings', async () => {
    const { api, user } = setup();
    expect(await screen.findByRole('button', { name: 'هفته' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(screen.getByRole('link', { name: 'نمای کلی' })).toHaveAttribute(
      'href',
      '/students/3',
    );
    expect(screen.getByRole('button', { name: 'تنظیم مهلت گزارش' })).toHaveAttribute('aria-expanded', 'false');

    await user.click(screen.getByRole('button', { name: 'ماه' }));
    await waitFor(() =>
      expect(statsCalls(api.calls)).toContain('/students/3/stats?scale=month&date=2026-10-08'),
    );
    expect(screen.getByTestId('location')).toHaveTextContent(
      '/students/3/reports?scale=month&date=2026-10-08',
    );
  });

  it('requests exactly the scale and day named in the URL and ignores a bad scale or date', async () => {
    const first = setup('/students/3/progress?scale=day&date=2026-10-07');
    await screen.findByRole('button', { name: 'روز' });
    expect(statsCalls(first.api.calls)).toEqual(['/students/3/stats?scale=day&date=2026-10-07']);
    cleanup();

    const second = setup('/students/3/progress?scale=year&date=soon');
    await screen.findByRole('button', { name: 'هفته' });
    expect(statsCalls(second.api.calls)).toEqual(['/students/3/stats?scale=week']);
  });

  it('shows the not-found state when the student is not the counselor’s', async () => {
    setup('/students/3/progress', apiError(404, 'not_found'));
    expect(await screen.findByText(/موردی پیدا نشد/)).toBeInTheDocument();
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });

  it.each(['/students/abc/progress', '/students/03/progress'])(
    'renders the not-found page for the bad id in %s',
    async (path) => {
      mockApi({ 'GET /auth/me': { json: aCounselor() } });
      renderApp(path);
      expect(
        await screen.findByRole('heading', { level: 1, name: 'صفحه پیدا نشد' }),
      ).toBeInTheDocument();
    },
  );
});
