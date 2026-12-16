import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { StudentListItem } from '../../api/types';
import { tehranToday } from '../../lib/dates';
import { formatJalali, isoToJalali, jalaliToIso } from '../../lib/jalali';
import { aCounselor, aStats, aStudent, aStudentDetail } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

function item(over: Partial<StudentListItem> = {}): StudentListItem {
  return { ...aStudent(), active_plan: null, ...over };
}

const HOUR = 3_600_000;

function mockStudentApi(routes: Parameters<typeof mockApi>[0]) {
  return mockApi({ 'GET /dashboard': { json: { today: '2026-10-08', students: [] } }, 'GET /students/9/stats': { json: aStats() }, ...routes });
}

describe('StudentsPage', () => {
  it('lists students linked to their page with track, grade, plan range and the PIN lock', async () => {
    const api = mockStudentApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /students': {
        json: {
          students: [
            item({
              id: 1,
              name: 'سارا احمدی',
              track: 'ریاضی',
              grade: 'دوازدهم',
              active_plan: {
                id: 5,
                start_date: '2026-10-01',
                end_date: '2026-10-14',
                activated_at: '2026-09-30T08:00:00Z',
              },
            }),
            item({
              id: 2,
              name: 'علی رضایی',
              track: 'تجربی',
              grade: 'یازدهم',
              pin_locked_until: new Date(Date.now() + HOUR).toISOString(),
            }),
            item({
              id: 3,
              name: 'نیلوفر کاظمی',
              pin_locked_until: new Date(Date.now() - HOUR).toISOString(),
            }),
          ],
        },
      },
    });
    renderApp('/students');

    expect(
      await screen.findByRole('heading', { level: 1, name: 'دانش‌آموزان' }),
    ).toBeInTheDocument();
    const sara = await screen.findByRole('link', { name: 'سارا احمدی' });
    expect(sara).toHaveAttribute('href', '/students/1');
    expect(screen.getByRole('link', { name: 'علی رضایی' })).toHaveAttribute(
      'href',
      '/students/2',
    );

    const rows = screen.getAllByRole('row');
    const saraRow = within(rows.find((r) => within(r).queryByText('سارا احمدی')) as HTMLElement);
    expect(saraRow.getByText('ریاضی')).toBeInTheDocument();
    expect(saraRow.getByText('دوازدهم')).toBeInTheDocument();
    expect(saraRow.getByText('۹ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(saraRow.getByText('۲۲ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(saraRow.queryByText('PIN قفل است')).not.toBeInTheDocument();

    const aliRow = within(rows.find((r) => within(r).queryByText('علی رضایی')) as HTMLElement);
    expect(aliRow.getByText('بدون برنامهٔ فعال')).toBeInTheDocument();
    expect(aliRow.getByText('PIN قفل است')).toBeInTheDocument();

    // An expired lock is not shown.
    expect(screen.getAllByText('PIN قفل است')).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'دانش‌آموز جدید' })).toHaveAttribute(
      'href',
      '/students/new',
    );
    expect(api.calls.map((c) => c.path)).toContain('/students?archived=false');
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
  });

  it('fetches the archived students from the «بایگانی‌شده‌ها» toggle', async () => {
    const api = mockStudentApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /students': ({ url }) =>
        url.searchParams.get('archived') === 'true'
          ? { json: { students: [item({ id: 7, name: 'مهسا نوری', is_archived: true })] } }
          : { json: { students: [item({ id: 1, name: 'سارا احمدی' })] } },
    });
    const { user } = renderApp('/students');
    await screen.findByRole('link', { name: 'سارا احمدی' });

    await user.click(screen.getByRole('button', { name: 'بایگانی‌شده‌ها' }));
    expect(await screen.findByRole('link', { name: 'مهسا نوری' })).toHaveAttribute(
      'href',
      '/students/7',
    );
    expect(screen.queryByRole('link', { name: 'سارا احمدی' })).not.toBeInTheDocument();
    expect(api.calls.map((c) => c.path)).toContain('/students?archived=true');
    expect(screen.getByRole('button', { name: 'بایگانی‌شده‌ها' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
  });

  it('shows an explicit empty state and still offers the new-student link', async () => {
    mockStudentApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /students': { json: { students: [] } },
    });
    renderApp('/students');
    expect(await screen.findByText('دانش‌آموزی یافت نشد')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'دانش‌آموز جدید' })).toBeInTheDocument();
  });

  it('shows a retryable error when the list fails', async () => {
    mockStudentApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /students': apiError(500, 'internal_error'),
    });
    renderApp('/students');
    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
    expect(screen.getByRole('button', { name: 'تلاش دوباره' })).toBeInTheDocument();
  });
});

describe('NewStudentPage', () => {
  function setup(reply: ReturnType<typeof apiError> | { status: number; json: unknown }) {
    const api = mockStudentApi({
      'GET /auth/me': { json: aCounselor() },
      'POST /students': reply,
      'GET /students/9': { json: aStudentDetail({ id: 9, name: 'سارا احمدی' }) },
      'GET /students/9/subjects': { json: { subjects: [] } },
      'GET /students/9/plans': { json: { plans: [] } },
      'GET /students':{ json: { students: [] } },
      'GET /dashboard': { json: { today: '2026-10-08', students: [] } },
    });
    return { api, ...renderApp('/students/new') };
  }

  const created = {
    status: 201,
    json: {
      student: aStudent({ id: 9 }),
      pin: '0427',
      access_token: 'tok_new',
      access_path: '/s/tok_new',
    },
  };

  function posts(api: ReturnType<typeof mockApi>) {
    return api.calls.filter((c) => c.method === 'POST');
  }

  it('submits trimmed text with null rank and date', async () => {
    const { api, user } = setup(created);
    expect(
      await screen.findByRole('heading', { level: 1, name: 'دانش‌آموز جدید' }),
    ).toBeInTheDocument();
    await user.type(screen.getByLabelText('نام'), '  سارا احمدی ');
    await user.type(screen.getByLabelText('رشته'), 'ریاضی');
    await user.type(screen.getByLabelText('پایه'), 'دوازدهم ');
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));

    await screen.findByRole('dialog');
    expect(posts(api)).toEqual([
      {
        method: 'POST',
        path: '/students',
        url: '/api/v1/students',
        body: {
          name: 'سارا احمدی',
          track: 'ریاضی',
          grade: 'دوازدهم',
          target_rank: null,
          exam_date: null,
        },
      },
    ]);
  });

  it('sends a Latin integer for a Persian-digit target rank', async () => {
    const { api, user } = setup(created);
    await user.type(await screen.findByLabelText('نام'), 'سارا');
    expect(screen.getByLabelText('رتبهٔ هدف')).toHaveAttribute('inputmode', 'numeric');
    await user.type(screen.getByLabelText('رتبهٔ هدف'), '۱۲۰۰');
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));
    await screen.findByRole('dialog');
    expect(posts(api)[0]?.body).toMatchObject({ target_rank: 1200 });
  });

  it('rejects a non-integer target rank without sending', async () => {
    const { api, user } = setup(created);
    await user.type(await screen.findByLabelText('نام'), 'سارا');
    await user.type(screen.getByLabelText('رتبهٔ هدف'), '۱۲٫۵');
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));
    expect(await screen.findByText('عدد صحیح وارد کنید')).toBeInTheDocument();
    expect(screen.getByLabelText('رتبهٔ هدف')).toHaveAttribute('aria-invalid', 'true');
    expect(posts(api)).toHaveLength(0);
  });

  it('sends the chosen exam date as an ISO string', async () => {
    const { api, user } = setup(created);
    await user.type(await screen.findByLabelText('نام'), 'سارا');
    const nextYear = isoToJalali(tehranToday()).jy + 1;
    await user.click(screen.getByRole('button', { name: 'تاریخ کنکور' }));
    await user.selectOptions(screen.getByLabelText('سال تقویم'), String(nextYear));
    await user.selectOptions(screen.getByLabelText('ماه تقویم'), '1');
    await user.click(screen.getByRole('button', { name: formatJalali(jalaliToIso({ jy: nextYear, jm: 1, jd: 1 }), { weekday: true }) }));
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));
    await screen.findByRole('dialog');
    expect(posts(api)[0]?.body).toMatchObject({
      exam_date: jalaliToIso({ jy: nextYear, jm: 1, jd: 1 }),
    });
  });

  it('shows a server field error under its field', async () => {
    const { user } = setup(apiError(400, 'validation_failed', { fields: { name: 'too_long' } }));
    await user.type(await screen.findByLabelText('نام'), 'سارا');
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));
    const message = await screen.findByText('طولانی‌تر از حد مجاز است');
    const input = screen.getByLabelText('نام');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input.getAttribute('aria-describedby')).toBe(message.id);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('shows the PIN and link once, then navigates to the student and leaves nothing behind', async () => {
    const { user, queryClient } = setup(created);
    await user.type(await screen.findByLabelText('نام'), 'سارا');
    await user.click(screen.getByRole('button', { name: 'ثبت دانش‌آموز' }));

    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('0427')).toBeInTheDocument();
    expect(within(dialog).getByText('http://localhost:3000/s/tok_new')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'کپی PIN' })).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'کپی پیوند' })).toBeInTheDocument();

    // The PIN is neither in the query cache nor the mutation cache.
    const cached = JSON.stringify([
      queryClient.getQueryCache().getAll().map((q) => q.state.data),
      queryClient.getMutationCache().getAll().map((m) => m.state),
    ]);
    expect(cached).not.toContain('0427');

    await user.click(within(dialog).getByRole('button', { name: 'بستن' }));
    expect(await screen.findByTestId('location')).toHaveTextContent('/students/9');
    expect(await screen.findByRole('heading', { level: 1, name: 'سارا احمدی' })).toBeInTheDocument();
    expect(screen.queryByText('0427')).not.toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(localStorage.length).toBe(0);
    expect(sessionStorage.length).toBe(0);
  });
});
