import { screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { TODAY, aCounselor, aPlan, anAnalysis } from '../test/fixtures';
import { apiError, mockApi } from '../test/mockApi';
import { renderApp } from '../test/render';

const counselor = aCounselor();
const emptyDashboard = {
  'GET /dashboard': { json: { today: TODAY, students: [] } },
  'GET /students': { json: { students: [] } },
};

describe('LoginPage', () => {
  let setItem: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    setItem = vi.spyOn(Storage.prototype, 'setItem');
  });

  afterEach(() => {
    expect(setItem).not.toHaveBeenCalled();
    setItem.mockRestore();
  });

  async function openLogin(extra: Parameters<typeof mockApi>[0] = {}) {
    const api = mockApi({
      'GET /auth/me': apiError(401, 'unauthenticated'),
      ...extra,
    });
    const view = renderApp('/login?next=%2Fplans%2F7');
    await screen.findByLabelText('ایمیل');
    return { api, ...view };
  }

  it('has labelled email and password fields with the right input hints', async () => {
    await openLogin();
    const email = screen.getByLabelText('ایمیل');
    expect(email).toHaveAttribute('type', 'email');
    expect(email).toHaveAttribute('autocomplete', 'username');
    const password = screen.getByLabelText('رمز عبور');
    expect(password).toHaveAttribute('type', 'password');
    expect(password).toHaveAttribute('autocomplete', 'current-password');
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
  });

  it('posts the credentials and goes to the validated next path on success', async () => {
    let signedIn = false;
    const { api, user } = await openLogin({
      // After the login the session profile is read from /auth/me (it carries ai_enabled).
      'GET /auth/me': () => (signedIn ? { json: counselor } : apiError(401, 'unauthenticated')),
      'POST /auth/login': () => {
        signedIn = true;
        return { json: counselor };
      },
      // The plan page loads its plan; this test only checks where the login went.
      'GET /plans/7': apiError(404, 'not_found'),
    });
    await user.type(screen.getByLabelText('ایمیل'), 'maryam@example.com');
    await user.type(screen.getByLabelText('رمز عبور'), 'secret-pass');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(
      await screen.findByRole('heading', { level: 1, name: 'برنامه' }),
    ).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('/plans/7');
    expect(api.calls.filter((c) => c.method === 'POST')).toEqual([
      {
        method: 'POST',
        path: '/auth/login',
        url: '/api/v1/auth/login',
        body: { email: 'maryam@example.com', password: 'secret-pass' },
      },
    ]);
    expect(api.unmatched).toEqual([]);
  });

  it('takes the session profile, including ai_enabled, from /auth/me after the login (the login reply has no flag)', async () => {
    let signedIn = false;
    const { ai_enabled: _flag, ...loginReply } = aCounselor({ ai_enabled: false });
    mockApi({
      'GET /auth/me': () =>
        signedIn ? { json: aCounselor({ ai_enabled: false }) } : apiError(401, 'unauthenticated'),
      'POST /auth/login': () => {
        signedIn = true;
        return { json: loginReply };
      },
      'GET /plans/5': {
        json: { ...aPlan({ id: 5, student_id: 4, status: 'completed' }), tasks: [] },
      },
      'GET /plans/5/analysis': { json: anAnalysis({ ai_status: 'skipped', ai_summary: null }) },
    });
    const { user } = renderApp('/login?next=%2Fplans%2F5%2Fanalysis');
    await screen.findByLabelText('ایمیل');
    await user.type(screen.getByLabelText('ایمیل'), 'maryam@example.com');
    await user.type(screen.getByLabelText('رمز عبور'), 'secret-pass');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(
      await screen.findByText('تحلیل کیفی خاموش است؛ سرویس هوش مصنوعی تنظیم نشده.'),
    ).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ساخت تحلیل کیفی' })).not.toBeInTheDocument();
  });

  it('shows the invalid-credentials message in an alert and keeps the typed email', async () => {
    const { user } = await openLogin({
      'POST /auth/login': apiError(401, 'invalid_credentials'),
    });
    await user.type(screen.getByLabelText('ایمیل'), 'maryam@example.com');
    await user.type(screen.getByLabelText('رمز عبور'), 'wrong');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'ایمیل یا رمز عبور نادرست است.',
    );
    expect(screen.getByLabelText('ایمیل')).toHaveValue('maryam@example.com');
    expect(screen.getByRole('button', { name: 'ورود' })).toBeEnabled();
  });

  it('shows the retry message on 429 rate_limited', async () => {
    const { user } = await openLogin({
      'POST /auth/login': apiError(429, 'rate_limited', {
        retry_after_seconds: 30,
      }),
    });
    await user.type(screen.getByLabelText('ایمیل'), 'maryam@example.com');
    await user.type(screen.getByLabelText('رمز عبور'), 'x');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'تعداد درخواست‌ها زیاد است؛ ۳۰ ثانیه دیگر دوباره تلاش کنید.',
    );
  });

  it('disables the submit button while pending so a second click sends nothing', async () => {
    let releaseLogin: (res: Response) => void = () => {};
    const loginResponse = new Promise<Response>((resolve) => {
      releaseLogin = resolve;
    });
    const loginCalls: string[] = [];
    let loginReleased = false;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const path = String(input);
        if (path === '/api/v1/auth/me') {
          // 401 until the login reply has been released, then the signed-in profile.
          return loginReleased
            ? new Response(JSON.stringify(counselor), {
                status: 200,
                headers: { 'Content-Type': 'application/json' },
              })
            : new Response(
                JSON.stringify({
                  error: { code: 'unauthenticated', message: 'x', details: {} },
                }),
                { status: 401, headers: { 'Content-Type': 'application/json' } },
              );
        }
        if (path === '/api/v1/auth/login' && init?.method === 'POST') {
          loginCalls.push(path);
          return loginResponse;
        }
        throw new Error(`unmocked: ${path}`);
      }),
    );
    const { user } = renderApp('/login');
    await screen.findByLabelText('ایمیل');
    await user.type(screen.getByLabelText('ایمیل'), 'maryam@example.com');
    await user.type(screen.getByLabelText('رمز عبور'), 'secret-pass');

    const button = screen.getByRole('button', { name: 'ورود' });
    await user.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    await user.click(button);
    expect(loginCalls).toHaveLength(1);

    loginReleased = true;
    releaseLogin(
      new Response(JSON.stringify(counselor), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
    expect(
      await screen.findByRole('heading', { level: 1, name: 'داشبورد' }),
    ).toBeInTheDocument();
    expect(loginCalls).toHaveLength(1);
  });

  it('sends an already authenticated visitor straight to the next path', async () => {
    mockApi({ 'GET /auth/me': { json: counselor }, ...emptyDashboard });
    renderApp('/login?next=%2Fstudents');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'دانش‌آموزان' }),
    ).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent('/students');
  });

  it('ignores an unsafe next and goes to the dashboard', async () => {
    mockApi({ 'GET /auth/me': { json: counselor } , ...emptyDashboard });
    renderApp('/login?next=%2F%2Fevil.example');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'داشبورد' }),
    ).toBeInTheDocument();
    expect(screen.getByTestId('location')).toHaveTextContent(/^\/$/);
  });
});
