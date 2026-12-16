import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { StudentDetail } from '../../api/types';
import { aCounselor, aStats, aStudentDetail } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

const OLD_TOKEN = 'tok_oldoldoldoldoldoldoldoldoldold00';

function setup(over: Partial<StudentDetail> = {}, extra: Parameters<typeof mockApi>[0] = {}, path = '/students/4') {
  const state = {
    failGet: false,
    student: aStudentDetail({
      id: 4,
      name: 'سارا احمدی',
      track: 'ریاضی',
      grade: 'دوازدهم',
      target_rank: 1200,
      exam_date: '2027-06-20',
      access_token: OLD_TOKEN,
      access_path: `/s/${OLD_TOKEN}`,
      ...over,
    }),
  };
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /students/4': () =>
      state.failGet ? apiError(500, 'internal_error') : { json: state.student },
    'PATCH /students/4': () => ({ json: state.student }),
    'GET /students/4/subjects': { json: { subjects: [] } },
    'GET /students/4/plans': { json: { plans: [] } },
    'GET /students/4/stats': { json: aStats() },
    'GET /dashboard': { json: { today: '2026-10-08', students: [] } },
    ...extra,
  });
  return { api, state, ...renderApp(path) };
}

function setupAccess(over: Partial<StudentDetail> = {}, extra: Parameters<typeof mockApi>[0] = {}) { return setup(over, extra, '/students/4/access'); }

function posts(api: ReturnType<typeof mockApi>) {
  return api.calls.filter((c) => c.method !== 'GET');
}

describe('StudentPage', () => {
  it('shows the profile in Persian digits with a Jalali exam date, and the section headings in order', async () => {
    setup();
    expect(
      await screen.findByRole('heading', { level: 1, name: 'سارا احمدی' }),
    ).toBeInTheDocument();
    expect(screen.getByText('ریاضی')).toBeInTheDocument();
    expect(screen.getByText('دوازدهم')).toBeInTheDocument();
    expect(screen.getByText('۱٬۲۰۰')).toBeInTheDocument();
    expect(screen.getByText('۳۰ خرداد ۱۴۰۶')).toBeInTheDocument();
    expect(screen.queryByText(/2027/)).not.toBeInTheDocument();
    expect(
      screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent),
    ).toEqual(['وضعیت امروز', 'آخرین برنامهٔ ارسال‌شده', 'مشخصات']);
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(document.title).toContain('سارا احمدی');
  });

  it('shows the not-found state for a 404', async () => {
    mockApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /students/4': apiError(404, 'not_found'),
    });
    renderApp('/students/4');
    expect(await screen.findByText(/موردی پیدا نشد/)).toBeInTheDocument();
  });

  it('edits the profile and sends only the changed fields, clearing the exam date as null', async () => {
    const { api, state, user } = setup();
    await user.click(await screen.findByRole('button', { name: 'ویرایش' }));
    const name = screen.getByLabelText('نام');
    expect(name).toHaveValue('سارا احمدی');
    expect(screen.getByLabelText('رتبهٔ هدف')).toHaveValue('۱۲۰۰');
    await user.clear(name);
    await user.type(name, ' سارا محمدی ');
    await user.click(screen.getByRole('button', { name: 'تاریخ کنکور' }));
    await user.click(screen.getByRole('button', { name: 'بدون تاریخ' }));

    state.student = { ...state.student, name: 'سارا محمدی', exam_date: null };
    api.calls.length = 0;
    await user.click(screen.getByRole('button', { name: 'ذخیره' }));

    expect(
      await screen.findByRole('heading', { level: 1, name: 'سارا محمدی' }),
    ).toBeInTheDocument();
    expect(posts(api)).toEqual([
      {
        method: 'PATCH',
        path: '/students/4',
        url: '/api/v1/students/4',
        body: { name: 'سارا محمدی', exam_date: null },
      },
    ]);
    // The form closed and the profile is shown again.
    expect(screen.queryByLabelText('نام')).not.toBeInTheDocument();
    expect(screen.queryByText('۳۰ خرداد ۱۴۰۶')).not.toBeInTheDocument();
  });

  it('sends a changed target rank as a Latin integer and blocks a non-integer one', async () => {
    const { api, user } = setup();
    await user.click(await screen.findByRole('button', { name: 'ویرایش' }));
    const rank = screen.getByLabelText('رتبهٔ هدف');
    await user.clear(rank);
    await user.type(rank, '۸۰.۵');
    await user.click(screen.getByRole('button', { name: 'ذخیره' }));
    expect(await screen.findByText('عدد صحیح وارد کنید')).toBeInTheDocument();
    expect(posts(api)).toHaveLength(0);

    await user.clear(rank);
    await user.type(rank, '۸۰۰');
    await user.click(screen.getByRole('button', { name: 'ذخیره' }));
    await screen.findByRole('button', { name: 'ویرایش' });
    expect(posts(api)[0]?.body).toEqual({ target_rank: 800 });
  });

  it('shows a 400 field error from the edit under its field', async () => {
    const { user } = setup(
      {},
      {
        'PATCH /students/4': apiError(400, 'validation_failed', {
          fields: { track: 'too_long' },
        }),
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش' }));
    await user.type(screen.getByLabelText('رشته'), 'x');
    await user.click(screen.getByRole('button', { name: 'ذخیره' }));
    expect(await screen.findByText('طولانی‌تر از حد مجاز است')).toBeInTheDocument();
    expect(screen.getByLabelText('رشته')).toHaveAttribute('aria-invalid', 'true');
  });

  it('shows the access link as origin + access_path with a copy button', async () => {
    setupAccess();
    expect(
      await screen.findByText(`http://localhost:3000/s/${OLD_TOKEN}`),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'کپی پیوند' })).toBeInTheDocument();
  });

  it('shows the PIN lock badge only while the lock is in the future', async () => {
    setupAccess({ pin_locked_until: new Date(Date.now() + 3_600_000).toISOString() });
    expect(await screen.findByText('PIN قفل است')).toBeInTheDocument();
  });

  it('confirms a random PIN, shows it once in a dialog and then forgets it', async () => {
    const { api, user, queryClient } = setupAccess(
      {},
      { 'POST /students/4/pin': { json: { generated: true, pin: '7391' } } },
    );
    await user.click(await screen.findByRole('button', { name: 'PIN تصادفی جدید' }));
    const confirm = await screen.findByRole('dialog');
    expect(confirm).toHaveTextContent(/نشست‌های دانش‌آموز بسته می‌شود/);
    expect(confirm).toHaveTextContent(/قفل PIN برداشته می‌شود/);
    expect(posts(api)).toHaveLength(0);

    await user.click(within(confirm).getByRole('button', { name: 'تأیید و ساخت PIN' }));
    const secret = await screen.findByRole('dialog', { name: 'PIN جدید دانش‌آموز' });
    expect(within(secret).getByText('7391')).toBeInTheDocument();
    expect(posts(api)).toEqual([{ method: 'POST', path: '/students/4/pin', url: '/api/v1/students/4/pin', body: {} }]);
    const cached = JSON.stringify([
      queryClient.getQueryCache().getAll().map((q) => q.state.data),
      queryClient.getMutationCache().getAll().map((m) => m.state),
    ]);
    expect(cached).not.toContain('7391');

    await user.click(within(secret).getByRole('button', { name: 'بستن' }));
    expect(screen.queryByText('7391')).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });

  it('keeps the one-time PIN dialog open when the refetch after the PIN fails', async () => {
    const { state, user } = setupAccess(
      {},
      { 'POST /students/4/pin': { json: { generated: true, pin: '7391' } } },
    );
    await user.click(await screen.findByRole('button', { name: 'PIN تصادفی جدید' }));
    state.failGet = true;
    await user.click(
      within(await screen.findByRole('dialog')).getByRole('button', { name: 'تأیید و ساخت PIN' }),
    );

    const secret = await screen.findByRole('dialog', { name: 'PIN جدید دانش‌آموز' });
    // The refetch failed: a banner shows, the page and the dialog stay.
    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
    expect(screen.getByRole('dialog', { name: 'PIN جدید دانش‌آموز' })).toBe(secret);
    expect(within(secret).getByText('7391')).toBeInTheDocument();
    expect(within(secret).getByRole('button', { name: 'کپی PIN' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'PIN تصادفی جدید' })).toBeInTheDocument();

    await user.click(within(secret).getByRole('button', { name: 'بستن' }));
    expect(screen.queryByText('7391')).not.toBeInTheDocument();
  });

  it('does not send anything when the random PIN confirmation is cancelled', async () => {
    const { api, user } = setupAccess();
    await user.click(await screen.findByRole('button', { name: 'PIN تصادفی جدید' }));
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: 'انصراف' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(posts(api)).toHaveLength(0);
  });

  it('validates a chosen PIN (Latin or Persian digits) before sending it', async () => {
    const { api, user, queryClient } = setupAccess(
      {},
      { 'POST /students/4/pin': { json: { generated: false } } },
    );
    const input = await screen.findByLabelText('PIN دلخواه');
    await user.type(input, '12a4');
    await user.click(screen.getByRole('button', { name: 'تعیین PIN' }));
    expect(await screen.findByText('PIN باید ۴ رقم باشد')).toBeInTheDocument();
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(posts(api)).toHaveLength(0);

    await user.clear(input);
    await user.type(input, '۱۲۳۴');
    await user.click(screen.getByRole('button', { name: 'تعیین PIN' }));
    expect(await screen.findByText('PIN تغییر کرد')).toBeInTheDocument();
    expect(posts(api)).toEqual([
      { method: 'POST', path: '/students/4/pin', url: '/api/v1/students/4/pin', body: { pin: '1234' } },
    ]);
    // The typed PIN is not kept in the field, nor anywhere else.
    expect(input).toHaveValue('');
    expect(screen.queryByText('1234')).not.toBeInTheDocument();
    // Neither the mutation variables nor anything else in the caches holds the PIN.
    const cached = JSON.stringify([
      queryClient.getQueryCache().getAll().map((q) => q.state.data),
      queryClient.getMutationCache().getAll().map((m) => m.state),
    ]);
    expect(cached).not.toContain('1234');
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });

  it('shows a server error of the chosen PIN inline', async () => {
    const { user } = setupAccess(
      {},
      {
        'POST /students/4/pin': apiError(400, 'validation_failed', {
          fields: { pin: 'must_be_4_digits' },
        }),
      },
    );
    await user.type(await screen.findByLabelText('PIN دلخواه'), '1234');
    await user.click(screen.getByRole('button', { name: 'تعیین PIN' }));
    expect(await screen.findByText('PIN باید ۴ رقم باشد')).toBeInTheDocument();
  });

  it('regenerates the link after a confirmation and replaces the old one', async () => {
    const { api, state, user } = setupAccess(
      {},
      { 'POST /students/4/regenerate-token': { json: { access_token: 'tok_brandnew' } } },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت لینک جدید' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent(/لینک قبلی دیگر کار نمی‌کند/);
    expect(dialog).toHaveTextContent(/نشست‌های دانش‌آموز بسته می‌شود/);
    expect(posts(api)).toHaveLength(0);

    state.student = {
      ...state.student,
      access_token: 'tok_brandnew',
      access_path: '/s/tok_brandnew',
    };
    await user.click(within(dialog).getByRole('button', { name: 'تأیید و ساخت لینک' }));
    expect(await screen.findByText('http://localhost:3000/s/tok_brandnew')).toBeInTheDocument();
    expect(screen.queryByText(`http://localhost:3000/s/${OLD_TOKEN}`)).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(posts(api)).toEqual([
      { method: 'POST', path: '/students/4/regenerate-token', url: '/api/v1/students/4/regenerate-token', body: undefined },
    ]);
  });

  it('shows the new link even before the student is refetched', async () => {
    const { user } = setupAccess(
      {},
      { 'POST /students/4/regenerate-token': { json: { access_token: 'tok_brandnew' } } },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت لینک جدید' }));
    await user.click(
      within(await screen.findByRole('dialog')).getByRole('button', { name: 'تأیید و ساخت لینک' }),
    );
    expect(await screen.findByText('http://localhost:3000/s/tok_brandnew')).toBeInTheDocument();
    expect(screen.queryByText(`http://localhost:3000/s/${OLD_TOKEN}`)).not.toBeInTheDocument();
  });

  it('keeps showing the new link when the refetch after regeneration fails', async () => {
    const { state, user } = setupAccess(
      {},
      { 'POST /students/4/regenerate-token': { json: { access_token: 'tok_brandnew' } } },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت لینک جدید' }));
    state.failGet = true;
    await user.click(
      within(await screen.findByRole('dialog')).getByRole('button', { name: 'تأیید و ساخت لینک' }),
    );
    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
    expect(screen.getByText('http://localhost:3000/s/tok_brandnew')).toBeInTheDocument();
  });

  it('shows a failed regeneration inside its dialog', async () => {
    const { user } = setupAccess({}, { 'POST /students/4/regenerate-token': apiError(500, 'internal_error') });
    await user.click(await screen.findByRole('button', { name: 'ساخت لینک جدید' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'تأیید و ساخت لینک' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
  });

  it('archives after a confirmation and then hides the edit, PIN and link actions', async () => {
    const { api, state, user } = setup(
      {},
      {
        'POST /students/4/archive': () => ({ json: { ...state.student, is_archived: true } }),
      },
    );
    await user.click(await screen.findByText('مدیریت دانش‌آموز'));
    await user.click(await screen.findByRole('button', { name: 'بایگانی دانش‌آموز' }));
    const dialog = await screen.findByRole('dialog');
    expect(posts(api)).toHaveLength(0);

    state.student = { ...state.student, is_archived: true };
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بایگانی' }));

    expect(await screen.findByText('بایگانی‌شده')).toBeInTheDocument();
    expect(posts(api)).toEqual([{ method: 'POST', path: '/students/4/archive', url: '/api/v1/students/4/archive', body: undefined }]);
    expect(screen.queryByRole('button', { name: 'ویرایش' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'PIN تصادفی جدید' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'تعیین PIN' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ساخت لینک جدید' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'کپی پیوند' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'بایگانی دانش‌آموز' })).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('shows a failed archive inside its dialog', async () => {
    const { user } = setup({}, { 'POST /students/4/archive': apiError(409, 'student_archived') });
    await user.click(await screen.findByText('مدیریت دانش‌آموز'));
    await user.click(await screen.findByRole('button', { name: 'بایگانی دانش‌آموز' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بایگانی' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'این دانش‌آموز بایگانی شده است.',
    );
  });

  it('opens an already archived student without any action', async () => {
    setup({ is_archived: true });
    expect(await screen.findByText('بایگانی‌شده')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ویرایش' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'تعیین PIN' })).not.toBeInTheDocument();
  });
});
