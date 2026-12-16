import { act, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { getMyPlan, sqk } from '../api/student';
import { apiError, mockApi } from '../test/mockApi';
import { ACCESS_TOKEN, aStudentProfile } from '../test/fixtures';
import { renderStudentApp } from '../test/render';

function location(): string {
  return screen.getByTestId('location').textContent ?? '';
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('StudentApp', () => {
  it('shows the session-ended page when /me has no session and no token is known', async () => {
    mockApi({ 'GET /s/me': apiError(401, 'unauthenticated') });
    renderStudentApp('/me');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'نشست شما پایان یافته است' }),
    ).toBeInTheDocument();
    expect(
      screen.getByText('برای ورود دوباره، لینک اختصاصی‌ای را که مشاورتان فرستاده باز کنید.'),
    ).toBeInTheDocument();
  });

  it('shows the layout and the today placeholder for a signed-in student', async () => {
    mockApi({ 'GET /s/me': { json: aStudentProfile() } });
    renderStudentApp('/me');
    expect(await screen.findByText('سارا احمدی')).toBeInTheDocument();
    expect(screen.getByText('برنامهٔ مطالعهٔ من')).toBeInTheDocument();
    expect(await screen.findByRole('heading', { level: 1, name: 'برنامهٔ من' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'پرش به محتوای اصلی' })).toHaveAttribute(
      'href',
      '#main',
    );
  });

  it('offers the section navigation to the plan and the previous plans', async () => {
    mockApi({ 'GET /s/me': { json: aStudentProfile() } });
    renderStudentApp('/me');
    const nav = await screen.findByRole('navigation', { name: 'بخش‌ها' });
    expect(within(nav).getByRole('link', { name: 'برنامهٔ من' })).toHaveAttribute('href', '/me');
    expect(within(nav).getByRole('link', { name: 'برنامه‌های قبلی' })).toHaveAttribute(
      'href',
      '/me/plans',
    );
  });

  it.each([
    ['succeeds', { status: 204 }],
    ['answers 500', apiError(500, 'internal_error')],
  ])('signs out once with POST /s/logout when the server %s', async (_name, reply) => {
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'POST /s/logout': reply,
    });
    const { user } = renderStudentApp('/me');
    await user.click(await screen.findByRole('button', { name: 'خروج' }));

    expect(
      await screen.findByRole('heading', { level: 1, name: 'از حساب خارج شدید' }),
    ).toBeInTheDocument();
    expect(
      screen.getByText('برای ورود دوباره، لینک اختصاصی‌ای را که مشاورتان فرستاده باز کنید.'),
    ).toBeInTheDocument();
    const logouts = api.calls.filter((c) => c.method === 'POST' && c.url === '/s/logout');
    expect(logouts).toHaveLength(1);
  });

  it('goes back to the PIN page with a notice and an empty cache when the session is lost and the token is known', async () => {
    let meCalls = 0;
    mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return meCalls === 1 ? apiError(401, 'unauthenticated') : { json: aStudentProfile() };
      },
      [`POST /s/${ACCESS_TOKEN}/verify-pin`]: { status: 204 },
      'GET /s/me/plan': apiError(401, 'unauthenticated'),
    });
    const { user, queryClient } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));
    await waitFor(() => expect(location()).toBe('/me'));
    await screen.findByText('سارا احمدی');

    await act(async () => {
      await queryClient
        .fetchQuery({ queryKey: sqk.plan, queryFn: getMyPlan })
        .catch(() => undefined);
    });

    await waitFor(() => expect(location()).toBe(`/s/${ACCESS_TOKEN}`));
    expect(
      await screen.findByText('نشست شما پایان یافته است؛ دوباره PIN را وارد کنید.'),
    ).toBeInTheDocument();
    expect(queryClient.getQueryCache().getAll()).toHaveLength(0);
  });

  it('returns to the PIN page with the signed-out notice after a logout when the token is known', async () => {
    let meCalls = 0;
    mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return meCalls === 1 ? apiError(401, 'unauthenticated') : { json: aStudentProfile() };
      },
      [`POST /s/${ACCESS_TOKEN}/verify-pin`]: { status: 204 },
      'POST /s/logout': { status: 204 },
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));
    await user.click(await screen.findByRole('button', { name: 'خروج' }));

    await waitFor(() => expect(location()).toBe(`/s/${ACCESS_TOKEN}`));
    expect(await screen.findByText('از حساب خارج شدید.')).toBeInTheDocument();
  });

  it('shows a not-found page with a link back to /me', async () => {
    mockApi({ 'GET /s/me': { json: aStudentProfile() } });
    renderStudentApp('/me/nope');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'صفحه پیدا نشد' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute('href', '/me');
  });

  it('titles the PIN page with the student app name', async () => {
    mockApi({ 'GET /s/me': apiError(401, 'unauthenticated') });
    renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await screen.findByRole('heading', { level: 1, name: 'ورود به برنامهٔ مطالعه' });
    await waitFor(() => expect(document.title.endsWith('| برنامهٔ مطالعهٔ من')).toBe(true));
  });
});
