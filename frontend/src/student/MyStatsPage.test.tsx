import { screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aStats, aStudentProfile } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

afterEach(() => {
  vi.restoreAllMocks();
});

function mockStats() {
  return mockApi({
    'GET /s/me': { json: aStudentProfile() },
    'GET /s/me/stats': ({ url }) => ({
      json: aStats({
        scale: url.searchParams.get('scale') as 'day' | 'week' | 'month',
      }),
    }),
  });
}

function statsCalls(calls: Array<{ path: string }>): string[] {
  return calls.map((c) => c.path).filter((p) => p.startsWith('/s/me/stats'));
}

describe('MyStatsPage', () => {
  it('loads the current week by default and shows the charts', async () => {
    const { calls } = mockStats();
    renderStudentApp('/me/stats');

    expect(await screen.findByRole('heading', { level: 1, name: 'گزارش‌های من' })).toBeInTheDocument();
    expect(await screen.findByRole('img', { name: /ساعت مطالعهٔ روزانه/ })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /زمان مطالعهٔ هر درس/ })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /درصد تست روزانه/ })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'هفته' })).toHaveAttribute('aria-pressed', 'true');
    expect(statsCalls(calls)).toEqual(['/s/me/stats?scale=week']);
    expect(document.title).toBe('گزارش‌های من | برنامهٔ مطالعهٔ من');
  });

  it('asks for the month and puts the scale and day in the URL when «ماه» is clicked', async () => {
    const { calls } = mockStats();
    const { user } = renderStudentApp('/me/stats');
    await user.click(await screen.findByRole('button', { name: 'ماه' }));

    await waitFor(() =>
      expect(statsCalls(calls)).toContain('/s/me/stats?scale=month&date=2026-10-08'),
    );
    expect(screen.getByTestId('location')).toHaveTextContent(
      '/me/stats?scale=month&date=2026-10-08',
    );
    await waitFor(() =>
      expect(screen.getByRole('button', { name: 'ماه' })).toHaveAttribute('aria-pressed', 'true'),
    );
  });

  it('requests exactly the scale and day named in the URL', async () => {
    const { calls } = mockStats();
    renderStudentApp('/me/stats?scale=day&date=2026-10-07');
    await screen.findByRole('button', { name: 'روز' });
    expect(statsCalls(calls)).toEqual(['/s/me/stats?scale=day&date=2026-10-07']);
  });

  it('falls back to the week for an unknown scale and ignores a malformed date', async () => {
    const { calls } = mockStats();
    renderStudentApp('/me/stats?scale=year&date=soon');
    await screen.findByRole('button', { name: 'هفته' });
    expect(statsCalls(calls)).toEqual(['/s/me/stats?scale=week']);
  });

  it('shows the student error message when the server refuses the request', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/stats': apiError(400, 'invalid_date'),
    });
    renderStudentApp('/me/stats?scale=week&date=2030-01-01');
    expect(await screen.findByRole('alert')).toHaveTextContent('پیام آزمایشی سرور');
  });

  it('is reachable from the student navigation and holds nothing for counselors', async () => {
    mockStats();
    renderStudentApp('/me/stats');
    const link = await screen.findByRole('link', { name: 'گزارش‌های من' });
    expect(link).toHaveAttribute('href', '/me/stats');
    await screen.findByRole('img', { name: /ساعت مطالعهٔ روزانه/ });
    expect(screen.queryByText(/پیشنهاد/)).not.toBeInTheDocument();
    expect(screen.queryByText(/سنگین‌تر/)).not.toBeInTheDocument();
  });
});
