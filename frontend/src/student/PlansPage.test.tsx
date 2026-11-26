import { screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aStudentPlanItem, aStudentProfile } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

afterEach(() => {
  vi.restoreAllMocks();
});

function mockPlans(plans: ReturnType<typeof aStudentPlanItem>[]) {
  return mockApi({
    'GET /s/me': { json: aStudentProfile() },
    'GET /s/me/plans': { json: { plans } },
  });
}

describe('PlansPage', () => {
  it('lists each plan with its Jalali range, a status label and a link to its archive', async () => {
    mockPlans([
      aStudentPlanItem({ id: 9, start_date: '2026-10-01', end_date: '2026-10-14' }),
      aStudentPlanItem({
        id: 5,
        start_date: '2026-09-01',
        end_date: '2026-09-14',
        status: 'completed',
        current: false,
        completed_at: '2026-09-15T08:00:00Z',
      }),
      aStudentPlanItem({
        id: 3,
        start_date: '2026-08-01',
        end_date: '2026-08-14',
        status: 'cancelled',
        current: false,
      }),
    ]);
    renderStudentApp('/me/plans');

    const list = await screen.findByRole('list', { name: 'برنامه‌های قبلی' });
    const rows = within(list).getAllByRole('listitem');
    expect(rows).toHaveLength(3);

    expect(rows[0]).toHaveTextContent('۹ مهر ۱۴۰۵');
    expect(rows[0]).toHaveTextContent('۲۲ مهر ۱۴۰۵');
    expect(within(rows[0] as HTMLElement).getByText('برنامهٔ فعلی')).toBeInTheDocument();
    expect(within(rows[1] as HTMLElement).getByText('پایان‌یافته')).toBeInTheDocument();
    expect(within(rows[2] as HTMLElement).getByText('لغوشده')).toBeInTheDocument();

    const links = within(list).getAllByRole('link');
    expect(links.map((a) => a.getAttribute('href'))).toEqual([
      '/me/plans/9',
      '/me/plans/5',
      '/me/plans/3',
    ]);
  });

  it('says so when the student has no plan yet', async () => {
    mockPlans([]);
    renderStudentApp('/me/plans');
    expect(await screen.findByText('هنوز برنامه‌ای نداشته‌ای.')).toBeInTheDocument();
    expect(screen.queryByRole('list', { name: 'برنامه‌های قبلی' })).not.toBeInTheDocument();
  });

  it('shows a retryable error when the list cannot be loaded', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plans': apiError(500, 'internal_error'),
    });
    renderStudentApp('/me/plans');
    expect(await screen.findByRole('alert')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'تلاش دوباره' })).toBeInTheDocument();
  });

  it('sets the document title and offers the section navigation', async () => {
    mockPlans([]);
    renderStudentApp('/me/plans');
    await screen.findByText('هنوز برنامه‌ای نداشته‌ای.');
    expect(document.title).toContain('برنامه‌های قبلی');
    const nav = screen.getByRole('navigation', { name: 'بخش‌ها' });
    expect(within(nav).getByRole('link', { name: 'برنامهٔ من' })).toHaveAttribute('href', '/me');
    expect(within(nav).getByRole('link', { name: 'برنامه‌های قبلی' })).toHaveAttribute(
      'href',
      '/me/plans',
    );
  });
});
