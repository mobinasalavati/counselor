import { act, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { getDashboard } from '../api/analytics';
import { qk } from '../api/queryKeys';
import { TODAY, aCounselor } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderApp } from '../test/render';

const counselor = aCounselor();
const emptyDashboard = {
  'GET /dashboard': { json: { today: TODAY, students: [] } },
  'GET /students': { json: { students: [] } },
};

function locationParts() {
  const text = screen.getByTestId('location').textContent ?? '';
  const url = new URL(text, 'http://localhost');
  return { pathname: url.pathname, next: url.searchParams.get('next') };
}

describe('AppRoutes', () => {
  let setItem: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    setItem = vi.spyOn(Storage.prototype, 'setItem');
  });

  afterEach(() => {
    expect(setItem).not.toHaveBeenCalled();
    setItem.mockRestore();
  });

  it('sends an anonymous visitor to /login keeping the wanted path in next', async () => {
    mockApi({ 'GET /auth/me': apiError(401, 'unauthenticated') });
    renderApp('/plans/7');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }),
    ).toBeInTheDocument();
    expect(locationParts()).toEqual({ pathname: '/login', next: '/plans/7' });
  });

  it('shows a loading status while the session is being checked', async () => {
    mockApi({ 'GET /auth/me': { json: counselor }, ...emptyDashboard });
    renderApp('/');
    expect(screen.getByRole('status')).toHaveTextContent('در حال بارگذاری…');
    await screen.findByRole('heading', { level: 1, name: 'داشبورد' });
  });

  it('renders the layout with the counselor name and the dashboard page', async () => {
    mockApi({ 'GET /auth/me': { json: counselor }, ...emptyDashboard });
    renderApp('/');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'داشبورد' }),
    ).toBeInTheDocument();
    expect(screen.getByText(counselor.name)).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'پرش به محتوای اصلی' })).toHaveAttribute(
      'href',
      '#main',
    );
    expect(screen.getByRole('main')).toHaveAttribute('id', 'main');
    expect(screen.getByRole('link', { name: 'داشبورد' })).toHaveAttribute(
      'aria-current',
      'page',
    );
    expect(screen.getByRole('link', { name: 'دانش‌آموزان' })).not.toHaveAttribute(
      'aria-current',
    );
    expect(screen.getByRole('button', { name: 'خروج' })).toBeInTheDocument();
    expect(document.title).toBe('داشبورد | دستیار مشاور کنکور');
  });

  it('localizes the default Counselor placeholder while preserving the real-name slot', async () => {
    mockApi({ 'GET /auth/me': { json: { ...counselor, name: 'Counselor' } }, ...emptyDashboard });
    renderApp('/');
    await screen.findByRole('heading', { name: 'داشبورد' });
    expect(screen.getByText('مشاور')).toBeInTheDocument();
    expect(screen.queryByText('Counselor')).not.toBeInTheDocument();
  });

  it.each(['/students/abc', '/plans/0', '/students/01', '/students/1/subjects/x/history'])(
    'renders the not-found page for the bad id in %s',
    async (path) => {
      mockApi({ 'GET /auth/me': { json: counselor } });
      renderApp(path);
      expect(
        await screen.findByRole('heading', { level: 1, name: 'صفحه پیدا نشد' }),
      ).toBeInTheDocument();
    },
  );

  it.each([
    ['/students', 'دانش‌آموزان'],
    ['/students/new', 'دانش‌آموز جدید'],
    ['/students/3', 'دانش‌آموز'],
    ['/students/3/subjects/4/history', 'روند درس'],
    ['/plans/5', 'برنامه'],
    ['/plans/5/analysis', 'تحلیل برنامه'],
    ['/plans/5/reports', 'گزارش‌های برنامه'],
  ])('renders the page for %s', async (path, heading) => {
    mockApi({
      'GET /auth/me': { json: counselor },
      // What the pages load; only the heading matters here.
      'GET /students': { json: { students: [] } },
      'GET /students/3': apiError(404, 'not_found'),
      'GET /plans/5': apiError(404, 'not_found'),
      'GET /plans/5/analysis': apiError(404, 'not_found'),
      'GET /plans/5/reports': apiError(404, 'not_found'),
      'GET /students/3/subjects/4/history': apiError(404, 'not_found'),
    });
    renderApp(path);
    expect(
      await screen.findByRole('heading', { level: 1, name: heading }),
    ).toBeInTheDocument();
  });

  it('renders the not-found page for an unknown path with a link back to the dashboard', async () => {
    mockApi({ 'GET /auth/me': { json: counselor }, ...emptyDashboard });
    const { user } = renderApp('/no/such/page');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'صفحه پیدا نشد' }),
    ).toBeInTheDocument();
    await user.click(screen.getByRole('link', { name: 'بازگشت به داشبورد' }));
    expect(
      await screen.findByRole('heading', { level: 1, name: 'داشبورد' }),
    ).toBeInTheDocument();
  });

  it('logs out and shows the login page', async () => {
    const api = mockApi({
      'GET /auth/me': { json: counselor },
      ...emptyDashboard,
      'POST /auth/logout': { status: 204 },
    });
    const { user } = renderApp('/');
    await user.click(await screen.findByRole('button', { name: 'خروج' }));
    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }),
    ).toBeInTheDocument();
    expect(locationParts().pathname).toBe('/login');
    expect(api.calls.filter((c) => c.method === 'POST')).toEqual([
      { method: 'POST', path: '/auth/logout', url: '/api/v1/auth/logout', body: undefined },
    ]);
  });

  it('logs out from a deep path to exactly /login, without a next parameter', async () => {
    mockApi({
      'GET /auth/me': { json: counselor },
      'GET /students': { json: { students: [] } },
      'POST /auth/logout': { status: 204 },
    });
    const { user } = renderApp('/students');
    await user.click(await screen.findByRole('button', { name: 'خروج' }));
    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }),
    ).toBeInTheDocument();
    expect(screen.getByTestId('location').textContent).toBe('/login');
  });

  it('still shows the login page when logout answers 500', async () => {
    mockApi({
      'GET /auth/me': { json: counselor },
      ...emptyDashboard,
      'POST /auth/logout': apiError(500, 'internal_error'),
    });
    const { user, queryClient } = renderApp('/');
    await user.click(await screen.findByRole('button', { name: 'خروج' }));
    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }),
    ).toBeInTheDocument();
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
  });

  it('moves to /login?next=/ and empties the query cache on a later 401 unauthenticated', async () => {
    let dashboardCalls = 0;
    mockApi({
      'GET /auth/me': { json: counselor },
      ...emptyDashboard,
      // The page's own fetch succeeds; the later forced refetch finds the session gone.
      'GET /dashboard': () =>
        dashboardCalls++ === 0
          ? emptyDashboard['GET /dashboard']
          : apiError(401, 'unauthenticated'),
    });
    const { queryClient } = renderApp('/');
    await screen.findByRole('heading', { level: 1, name: 'داشبورد' });
    await screen.findByText('هنوز دانش‌آموزی ثبت نشده است');

    await act(async () => {
      await queryClient
        .fetchQuery({ queryKey: qk.dashboard, queryFn: getDashboard, staleTime: 0 })
        .catch(() => undefined);
    });

    expect(
      await screen.findByRole('heading', { level: 1, name: 'ورود' }),
    ).toBeInTheDocument();
    expect(locationParts()).toEqual({ pathname: '/login', next: '/' });
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
  });
});
