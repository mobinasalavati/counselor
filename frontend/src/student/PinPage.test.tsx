import { act, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { sqk } from '../api/student';
import { apiError, mockApi } from '../test/mockApi';
import { ACCESS_TOKEN, aStudentPlan, aStudentProfile } from '../test/fixtures';
import { renderStudentApp } from '../test/render';

const VERIFY = `POST /s/${ACCESS_TOKEN}/verify-pin`;
const VERIFY_URL = `/s/${ACCESS_TOKEN}/verify-pin`;

function location(): string {
  return screen.getByTestId('location').textContent ?? '';
}

function pinInput(): HTMLInputElement {
  return screen.getByLabelText('PIN چهاررقمی') as HTMLInputElement;
}

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('PinPage', () => {
  it('labels a numeric password input and verifies the normalized PIN once, then goes to /me', async () => {
    let meCalls = 0;
    const api = mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return meCalls === 1 ? apiError(401, 'unauthenticated') : { json: aStudentProfile() };
      },
      [VERIFY]: { status: 204 },
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);

    expect(await screen.findByRole('heading', { level: 1, name: 'ورود به برنامهٔ مطالعه' })).toBeInTheDocument();
    const input = pinInput();
    expect(input).toHaveAttribute('type', 'password');
    expect(input).toHaveAttribute('inputmode', 'numeric');
    expect(input).toHaveAttribute('autocomplete', 'off');
    expect(input).toHaveAttribute('maxlength', '4');
    expect(
      screen.getByText('پس از ۵ تلاش نادرست، ورود به مدت ۱۵ دقیقه قفل می‌شود.'),
    ).toBeInTheDocument();

    await user.type(input, '۱۲۳۴');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    await waitFor(() => expect(location()).toBe('/me'));
    const verifies = api.calls.filter((c) => c.url === VERIFY_URL);
    expect(verifies).toHaveLength(1);
    expect(verifies[0]?.body).toEqual({ pin: '1234' });
  });

  it.each(['123', '12a4'])('rejects the malformed PIN %s without a request', async (pin) => {
    const api = mockApi({ 'GET /s/me': apiError(401, 'unauthenticated') });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), pin);
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByText('PIN باید ۴ رقم باشد')).toBeInTheDocument();
    expect(pinInput()).toHaveAttribute('aria-invalid', 'true');
    expect(api.calls.filter((c) => c.url === VERIFY_URL)).toHaveLength(0);
  });

  it('shows the invalid-credentials text, empties the PIN and refocuses the input', async () => {
    mockApi({
      'GET /s/me': apiError(401, 'unauthenticated'),
      [VERIFY]: apiError(401, 'invalid_credentials'),
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('PIN یا لینک نامعتبر است.');
    expect(pinInput()).toHaveValue('');
    expect(pinInput()).toHaveFocus();
    expect(location()).toBe(`/s/${ACCESS_TOKEN}`);
  });

  it.each([
    ['pin_locked', 429],
    ['rate_limited', 429],
  ])('counts a %s lock down second by second and then re-enables the button', async (code, status) => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    mockApi({
      'GET /s/me': apiError(401, 'unauthenticated'),
      [VERIFY]: apiError(status, code, { retry_after_seconds: 3 }),
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('۳ ثانیه');
    expect(screen.getByText('زمان باقی‌مانده: ۳ ثانیه')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ورود' })).toBeDisabled();

    act(() => {
      vi.advanceTimersByTime(1000);
    });
    expect(screen.getByText('زمان باقی‌مانده: ۲ ثانیه')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ورود' })).toBeDisabled();

    act(() => {
      vi.advanceTimersByTime(2000);
    });
    expect(screen.getByRole('button', { name: 'ورود' })).toBeEnabled();
    expect(screen.queryByText(/زمان باقی‌مانده/)).not.toBeInTheDocument();
  });

  it('sends no second request while the first one is pending', async () => {
    mockApi({
      'GET /s/me': apiError(401, 'unauthenticated'),
      [VERIFY]: apiError(401, 'invalid_credentials'),
    });
    const inner = globalThis.fetch;
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    const gated = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/verify-pin')) await gate;
      return inner(input, init);
    });
    vi.stubGlobal('fetch', gated);
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('button', { name: 'در حال بررسی…' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'در حال بررسی…' }));
    await user.type(pinInput(), '{Enter}');
    release();
    expect(await screen.findByRole('alert')).toHaveTextContent('PIN یا لینک نامعتبر است.');
    const verifies = gated.mock.calls.filter(([u]) => String(u).endsWith('/verify-pin'));
    expect(verifies).toHaveLength(1);
  });

  it('shows only the invalid-link text for a malformed token', async () => {
    const api = mockApi({ 'GET /s/me': apiError(401, 'unauthenticated') });
    renderStudentApp('/s/short');
    expect(
      await screen.findByText('این لینک معتبر نیست؛ لینک را دوباره از مشاورتان بگیرید.'),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText('PIN چهاررقمی')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ورود' })).not.toBeInTheDocument();
    expect(api.calls.every((c) => c.method === 'GET' && c.path === '/s/me')).toBe(true);
  });

  it('offers to continue an existing session above the form, and a new sign-in drops the cached data', async () => {
    let meCalls = 0;
    mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return { json: aStudentProfile({ name: meCalls === 1 ? 'مریم' : 'سارا' }) };
      },
      [VERIFY]: { status: 204 },
    });
    const { user, queryClient } = renderStudentApp(`/s/${ACCESS_TOKEN}`);

    expect(await screen.findByText('شما با نام مریم وارد شده‌اید.')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'ادامه' })).toHaveAttribute('href', '/me');
    expect(screen.getByLabelText('PIN چهاررقمی')).toBeInTheDocument();

    queryClient.setQueryData(sqk.plan, aStudentPlan());
    await user.type(pinInput(), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    await waitFor(() => expect(location()).toBe('/me'));
    expect(queryClient.getQueryData(sqk.plan)).toBeUndefined();
    expect(await screen.findByText('سارا')).toBeInTheDocument();
  });

  it('drops the previous student from the page when the PIN is accepted but the profile read fails', async () => {
    let meCalls = 0;
    mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return meCalls === 1 ? { json: aStudentProfile({ name: 'مریم' }) } : apiError(500, 'internal_error');
      },
      [VERIFY]: { status: 204 },
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);

    expect(await screen.findByText('شما با نام مریم وارد شده‌اید.')).toBeInTheDocument();
    await user.type(pinInput(), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.');
    expect(screen.queryByText(/شما با نام/)).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'ادامه' })).not.toBeInTheDocument();
    expect(location()).toBe(`/s/${ACCESS_TOKEN}`);
    expect(pinInput()).toHaveValue('');
  });

  it('settles the status from the initial read when a verify fails before that read has answered', async () => {
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile({ name: 'مریم' }) },
      [VERIFY]: apiError(401, 'invalid_credentials'),
    });
    const inner = globalThis.fetch;
    let release: () => void = () => {};
    const gate = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        if (String(input).endsWith('/s/me')) await gate;
        return inner(input, init);
      }),
    );
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);

    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    await user.click(screen.getByRole('button', { name: 'ورود' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('PIN یا لینک نامعتبر است.');
    expect(api.calls.filter((c) => c.url === VERIFY_URL)).toHaveLength(1);

    release();
    expect(await screen.findByText('شما با نام مریم وارد شده‌اید.')).toBeInTheDocument();
  });

  it('writes nothing to web storage and never adds a query string', async () => {
    const setItem = vi.spyOn(Storage.prototype, 'setItem');
    let meCalls = 0;
    mockApi({
      'GET /s/me': () => {
        meCalls += 1;
        return meCalls === 1 ? apiError(401, 'unauthenticated') : { json: aStudentProfile() };
      },
      [VERIFY]: { status: 204 },
    });
    const { user } = renderStudentApp(`/s/${ACCESS_TOKEN}`);
    await user.type(await screen.findByLabelText('PIN چهاررقمی'), '1234');
    expect(location()).not.toContain('?');
    await user.click(screen.getByRole('button', { name: 'ورود' }));
    await waitFor(() => expect(location()).toBe('/me'));
    expect(setItem).not.toHaveBeenCalled();
    expect(location()).not.toContain('?');
  });
});
