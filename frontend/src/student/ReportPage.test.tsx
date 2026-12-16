import { act, screen, waitFor, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { sqk } from '../api/student';
import type { Report } from '../api/types';
import {
  aReport,
  aStudentPlan,
  aStats,
  aStudentPlanDetail,
  aStudentPlanItem,
  aStudentProfile,
} from '../test/fixtures';
import { apiError, mockApi, type MockReply } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

const EXISTING = aReport({
  plan_id: 7,
  report_date: '2026-10-07',
  note: 'روز خوبی بود',
  entries: [
    { task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: 95 },
    { task_id: 101, amount: null, correct: 10, wrong: 2, blank: 0, minutes: 90 },
  ],
});

function mockReport(put: MockReply = { json: aReport({ plan_id: 7 }) }, reports = [EXISTING]) {
  return mockApi({
    'GET /s/me': { json: aStudentProfile() },
    'GET /s/me/plan': { json: aStudentPlan() },
    'GET /s/me/reports': { json: { reports } },
    'PUT /s/me/reports/2026-10-08': put,
    'PUT /s/me/reports/2026-10-07': put,
  });
}

function puts(api: ReturnType<typeof mockApi>) {
  return api.calls.filter((c) => c.method === 'PUT' && c.path.startsWith('/s/me/reports/'));
}

function location(): string {
  return screen.getByTestId('location').textContent ?? '';
}

const AMOUNT = 'مقدار این روز (صفحه)';

async function amountInput(): Promise<HTMLInputElement> {
  return (await screen.findByLabelText(AMOUNT)) as HTMLInputElement;
}

type User = ReturnType<typeof renderStudentApp>['user'];

/** The form starts at «0», so replace the text instead of appending to it. */
async function fill(user: User, input: HTMLElement, text: string) {
  await user.clear(input);
  await user.type(input, text);
}

const STUDY_GROUP = 'ریاضی — فصل ۲ مشتق';

it('clears a successfully saved draft before reopening a newer server report', async () => {
  let reports: Report[] = [];
  mockApi({ 'GET /s/me': { json: aStudentProfile() }, 'GET /s/me/plan': { json: aStudentPlan() }, 'GET /s/me/reports': () => ({ json: { reports } }), 'PUT /s/me/reports/2026-10-08': { json: aReport() } });
  const { user, queryClient } = renderStudentApp('/me/report/2026-10-08');
  await fill(user, await amountInput(), '3'); await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));
  await waitFor(() => expect(location()).toBe('/me'));
  reports = [aReport({ plan_id: 7, report_date: '2026-10-08', entries: [{ task_id: 100, amount: 11, correct: null, wrong: null, blank: null, minutes: 0 }] })];
  await queryClient.invalidateQueries({ queryKey: sqk.reports });
  await user.click(await screen.findByRole('link', { name: /ویرایش گزارش امروز/ }));
  expect(await amountInput()).toHaveValue('11');
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('ReportPage', () => {
  it('shows the day heading, the task fieldsets and the numeric inputs', async () => {
    mockReport();
    renderStudentApp('/me/report/2026-10-08');

    expect(
      await screen.findByRole('heading', { level: 1, name: 'گزارش امروز — پنجشنبه ۱۶ مهر ۱۴۰۵' }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/این روز قبلاً ثبت شده/)).not.toBeInTheDocument();

    const study = screen.getByRole('group', { name: 'ریاضی — فصل ۲ مشتق' });
    expect(within(study).getByText('هدف: ۱۲۰ صفحه · تا امروز: ۳۰')).toBeInTheDocument();
    const amount = within(study).getByLabelText(AMOUNT);
    expect(amount).toHaveAttribute('type', 'text');
    expect(amount).toHaveAttribute('inputmode', 'decimal');

    const test = screen.getByRole('group', { name: 'فیزیک — تست فصل ۱' });
    for (const label of ['درست', 'غلط', 'نزده']) {
      const input = within(test).getByLabelText(label);
      expect(input).toHaveAttribute('inputmode', 'numeric');
      expect(input).toHaveAttribute('type', 'text');
    }
    expect(screen.getByLabelText('یادداشت (اختیاری)')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ثبت گزارش' })).toBeEnabled();
  });

  it('shows an hours and a minutes input per task, prefilled with zero', async () => {
    mockReport();
    renderStudentApp('/me/report/2026-10-08');
    await amountInput();

    for (const name of [STUDY_GROUP, 'فیزیک — تست فصل ۱']) {
      const group = screen.getByRole('group', { name });
      expect(within(group).getByText('زمان مطالعه')).toBeInTheDocument();
      for (const label of ['ساعت', 'دقیقه']) {
        const input = within(group).getByLabelText(label);
        expect(input).toHaveAttribute('inputmode', 'numeric');
        expect(input).toHaveAttribute('type', 'text');
        expect(input).toHaveValue('0');
      }
    }
  });

  it('marks the cached previous-plans list and plan archives stale after a successful save', async () => {
    mockReport();
    const { user, queryClient } = renderStudentApp('/me/report/2026-10-08');
    queryClient.setQueryData(sqk.plans, [aStudentPlanItem()]);
    queryClient.setQueryData(sqk.planDetail(7), aStudentPlanDetail());
    queryClient.setQueryData(sqk.stats('week'), aStats());

    await fill(user, await amountInput(), '۱۵');
    const study = screen.getByRole('group', { name: STUDY_GROUP });
    await fill(user, within(study).getByLabelText('ساعت'), '۱');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));
    await waitFor(() => expect(location()).toBe('/me'));

    expect(queryClient.getQueryState(sqk.plans)?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(sqk.planDetail(7))?.isInvalidated).toBe(true);
    expect(queryClient.getQueryState(sqk.stats('week'))?.isInvalidated).toBe(true);
  });

  it('sends the typed amount and time once and returns to /me with a notice', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '۱۵');
    const study = screen.getByRole('group', { name: STUDY_GROUP });
    await fill(user, within(study).getByLabelText('ساعت'), '۱');
    await fill(user, within(study).getByLabelText('دقیقه'), '۳۰');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    await waitFor(() => expect(location()).toBe('/me'));
    expect(await screen.findByText('گزارش ۱۶ مهر ۱۴۰۵ ثبت شد.')).toBeInTheDocument();
    expect(puts(api)).toEqual([
      expect.objectContaining({
        path: '/s/me/reports/2026-10-08',
        body: { note: null, entries: [{ task_id: 100, amount: 15, minutes: 90 }], report_revision: 0 },
      }),
    ]);
    expect(api.calls.filter((c) => c.path === '/s/me/plan').length).toBeGreaterThanOrEqual(2);
    expect(api.calls.filter((c) => c.path === '/s/me/reports').length).toBeGreaterThanOrEqual(2);
  });

  it('keeps a task that has only a time and omits the all-zero task', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await amountInput();
    const study = screen.getByRole('group', { name: STUDY_GROUP });
    await fill(user, within(study).getByLabelText('دقیقه'), '20');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    await waitFor(() => expect(puts(api)).toHaveLength(1));
    expect(puts(api)[0]?.body).toEqual({
      note: null,
      entries: [{ task_id: 100, amount: 0, minutes: 20 }],
      report_revision: 0,
    });
  });

  it('shows the time errors under the minutes input and sends nothing', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '5');
    const study = screen.getByRole('group', { name: STUDY_GROUP });
    const minutes = within(study).getByLabelText('دقیقه');
    await fill(user, minutes, '60');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await within(study).findByText('دقیقه باید بین ۰ و ۵۹ باشد')).toBeInTheDocument();
    expect(minutes).toHaveAttribute('aria-invalid', 'true');
    expect(puts(api)).toHaveLength(0);
  });

  it('refuses a day that adds up to more than 24 hours', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '5');
    await fill(user, within(screen.getByRole('group', { name: STUDY_GROUP })).getByLabelText('ساعت'), '13');
    const test = screen.getByRole('group', { name: 'فیزیک — تست فصل ۱' });
    await fill(user, within(test).getByLabelText('درست'), '1');
    await fill(user, within(test).getByLabelText('ساعت'), '13');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'جمع زمان یک روز نمی‌تواند از ۲۴ ساعت بیشتر باشد',
    );
    expect(puts(api)).toHaveLength(0);
  });

  it('prefills an existing report and sends only the task that is still filled', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-07');

    const amount = await amountInput();
    expect(amount).toHaveValue('12.5');
    expect(screen.getByLabelText('درست')).toHaveValue('10');
    expect(screen.getByLabelText('غلط')).toHaveValue('2');
    expect(screen.getByLabelText('نزده')).toHaveValue('0');
    const study = screen.getByRole('group', { name: STUDY_GROUP });
    expect(within(study).getByLabelText('ساعت')).toHaveValue('1');
    expect(within(study).getByLabelText('دقیقه')).toHaveValue('35');
    expect(screen.getByLabelText('یادداشت (اختیاری)')).toHaveValue('روز خوبی بود');
    expect(
      screen.getByText('این روز قبلاً ثبت شده؛ با ذخیره، گزارش قبلی جایگزین می‌شود.'),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { level: 1, name: 'گزارش دیروز — چهارشنبه ۱۵ مهر ۱۴۰۵' }),
    ).toBeInTheDocument();

    await user.clear(amount);
    await user.clear(within(study).getByLabelText('ساعت'));
    await user.clear(within(study).getByLabelText('دقیقه'));
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    await waitFor(() => expect(puts(api)).toHaveLength(1));
    expect(puts(api)[0]?.body).toEqual({
      note: 'روز خوبی بود',
      entries: [{ task_id: 101, correct: 10, wrong: 2, blank: 0, minutes: 90 }],
      report_revision: 1,
    });
  });

  it('asks for the time of a legacy entry that has none and sends nothing until it is filled', async () => {
    const legacy = aReport({
      plan_id: 7,
      report_date: '2026-10-07',
      entries: [{ task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: null }],
    });
    const api = mockReport(undefined, [legacy]);
    const { user } = renderStudentApp('/me/report/2026-10-07');

    const study = within(await screen.findByRole('group', { name: STUDY_GROUP }));
    expect(study.getByLabelText('ساعت')).toHaveValue('');
    expect(study.getByLabelText('دقیقه')).toHaveValue('');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await study.findByText('زمان را وارد کنید (صفر هم مجاز است)')).toBeInTheDocument();
    expect(puts(api)).toHaveLength(0);

    await user.type(study.getByLabelText('دقیقه'), '40');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));
    await waitFor(() => expect(puts(api)).toHaveLength(1));
    expect(puts(api)[0]?.body).toEqual({
      note: null,
      entries: [{ task_id: 100, amount: 12.5, minutes: 40 }],
      report_revision: 1,
    });
  });

  it('shows a closed day with a report read-only: values, time, no form', async () => {
    const legacy = aReport({
      plan_id: 7,
      report_date: '2026-10-07',
      note: 'روز خوبی بود',
      entries: [
        { task_id: 100, amount: 12.5, correct: null, wrong: null, blank: null, minutes: 30 },
        { task_id: 101, amount: null, correct: 10, wrong: 2, blank: 0, minutes: null },
      ],
    });
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': { json: aStudentPlan({ earliest_report_date: '2026-10-08' }) },
      'GET /s/me/reports': { json: { reports: [legacy] } },
    });
    renderStudentApp('/me/report/2026-10-07');

    expect(await screen.findByText('مهلت ثبت این روز تمام شده است.')).toBeInTheDocument();
    expect(screen.getByText('ریاضی — فصل ۲ مشتق')).toBeInTheDocument();
    expect(screen.getByText('۱۲٫۵ صفحه')).toBeInTheDocument();
    expect(screen.getByText('زمان: ۳۰ دقیقه')).toBeInTheDocument();
    expect(screen.getByText('درست ۱۰ · غلط ۲ · نزده ۰')).toBeInTheDocument();
    // A legacy entry has no time: «ثبت نشده», never zero.
    expect(screen.getByText('زمان: ثبت نشده')).toBeInTheDocument();
    expect(screen.getByText('روز خوبی بود')).toBeInTheDocument();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
    expect(screen.queryByText('برای این روز نمی‌توان گزارش ثبت کرد.')).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute('href', '/me');
    expect(puts(api)).toHaveLength(0);
  });

  it('asks before saving a day with nothing filled; cancel sends nothing, confirm sends no entries', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');
    await amountInput();

    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));
    const dialog = await screen.findByRole('dialog', { name: 'ثبت روز بدون مطالعه' });
    expect(
      within(dialog).getByText('هیچ مقداری وارد نشده است. این روز به‌عنوان روز بدون مطالعه ثبت شود؟'),
    ).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'انصراف' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(puts(api)).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));
    await user.click(
      within(await screen.findByRole('dialog', { name: 'ثبت روز بدون مطالعه' })).getByRole('button', {
        name: 'ثبت',
      }),
    );
    await waitFor(() => expect(puts(api)).toHaveLength(1));
    expect(puts(api)[0]?.body).toEqual({ note: null, entries: [], report_revision: 0 });
    await waitFor(() => expect(location()).toBe('/me'));
  });

  it('does not ask when only a note was written', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await user.type(await screen.findByLabelText('یادداشت (اختیاری)'), 'استراحت');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    await waitFor(() => expect(puts(api)).toHaveLength(1));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(puts(api)[0]?.body).toEqual({ note: 'استراحت', entries: [], report_revision: 0 });
  });

  it('shows field errors without sending anything', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    const amount = await amountInput();
    await fill(user, amount, '12.345');
    await fill(user, screen.getByLabelText('درست'), '3');
    await user.clear(screen.getByLabelText('غلط'));
    await user.clear(screen.getByLabelText('نزده'));
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByText('حداکثر دو رقم اعشار مجاز است')).toBeInTheDocument();
    expect(amount).toHaveAttribute('aria-invalid', 'true');
    expect(amount).toHaveAccessibleDescription('حداکثر دو رقم اعشار مجاز است');
    expect(screen.getAllByText('هر سه مقدار را وارد کنید (صفر هم مجاز است)')).toHaveLength(2);
    expect(puts(api)).toHaveLength(0);
    await waitFor(() => expect(amount).toHaveFocus());
  });

  it('shows a date error from the server, keeps the typed value and refetches the plan', async () => {
    const api = mockReport(apiError(400, 'validation_failed', { fields: { date: 'too_old' } }));
    const { user } = renderStudentApp('/me/report/2026-10-08');

    const amount = await amountInput();
    await fill(user, amount, '15');
    const before = api.calls.filter((c) => c.path === '/s/me/plan').length;
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('مهلت ثبت این روز تمام شده است');
    expect(amount).toHaveValue('15');
    expect(location()).toBe('/me/report/2026-10-08');
    await waitFor(() =>
      expect(api.calls.filter((c) => c.path === '/s/me/plan').length).toBeGreaterThan(before),
    );
    expect(screen.getByRole('button', { name: 'ثبت گزارش' })).toBeEnabled();
  });

  it('keeps the «not saved» message when the refetched plan is a 409 and the form closes', async () => {
    let planCalls = 0;
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': () => {
        planCalls += 1;
        return planCalls === 1 ? { json: aStudentPlan() } : apiError(409, 'plan_not_active');
      },
      'GET /s/me/reports': { json: { reports: [] } },
      'PUT /s/me/reports/2026-10-08': apiError(409, 'plan_not_active'),
    });
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '15');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByText('هنوز برنامهٔ فعالی برای شما ثبت نشده است.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent(
      'در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.',
    );
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute('href', '/me');
    expect(planCalls).toBeGreaterThanOrEqual(2);
    expect(puts(api)).toHaveLength(1);
  });

  it('keeps the deadline message when the refetched window no longer holds the day', async () => {
    let planCalls = 0;
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': () => {
        planCalls += 1;
        return {
          json:
            planCalls === 1
              ? aStudentPlan()
              : aStudentPlan({ earliest_report_date: '2026-10-08' }),
        };
      },
      'GET /s/me/reports': { json: { reports: [] } },
      'PUT /s/me/reports/2026-10-07': apiError(400, 'validation_failed', {
        fields: { date: 'too_old' },
      }),
    });
    const { user } = renderStudentApp('/me/report/2026-10-07');

    await fill(user, await amountInput(), '15');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByText('برای این روز نمی‌توان گزارش ثبت کرد.')).toBeInTheDocument();
    expect(screen.getByRole('alert')).toHaveTextContent('مهلت ثبت این روز تمام شده است');
    expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute('href', '/me');
    expect(screen.queryByRole('button', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
    expect(puts(api)).toHaveLength(1);
  });

  it('maps an entry error of the server back to its task field', async () => {
    mockReport(
      apiError(400, 'validation_failed', { fields: { 'entries[1].correct': 'invalid_count' } }),
    );
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '15');
    const test = screen.getByRole('group', { name: 'فیزیک — تست فصل ۱' });
    await fill(user, within(test).getByLabelText('درست'), '3');
    await fill(user, within(test).getByLabelText('غلط'), '1');
    await fill(user, within(test).getByLabelText('نزده'), '0');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(
      await within(test).findByText('باید عدد صحیح بین ۰ و ۱٬۰۰۰٬۰۰۰ باشد'),
    ).toBeInTheDocument();
    expect(within(test).getByLabelText('درست')).toHaveAttribute('aria-invalid', 'true');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('shows the no-active-plan text for a 409 plan_not_active', async () => {
    mockReport(apiError(409, 'plan_not_active'));
    const { user } = renderStudentApp('/me/report/2026-10-08');

    const amount = await amountInput();
    await fill(user, amount, '15');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'در حال حاضر برنامهٔ فعالی ندارید؛ گزارش ثبت نشد.',
    );
    expect(amount).toHaveValue('15');
  });

  it('sends one PUT on a double click', async () => {
    const api = mockReport();
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '15');
    await user.dblClick(screen.getByRole('button', { name: 'ثبت گزارش' }));

    await waitFor(() => expect(location()).toBe('/me'));
    expect(puts(api)).toHaveLength(1);
  });

  it('shows «در حال ثبت…» and disables the button while the request is pending', async () => {
    let finish: ((r: Response) => void) | undefined;
    mockReport();
    const real = globalThis.fetch;
    vi.stubGlobal(
      'fetch',
      vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
        if ((init?.method ?? 'GET') === 'PUT') {
          return new Promise<Response>((resolve) => {
            finish = resolve;
          });
        }
        return real(input, init);
      }),
    );
    const { user } = renderStudentApp('/me/report/2026-10-08');

    await fill(user, await amountInput(), '15');
    await user.click(screen.getByRole('button', { name: 'ثبت گزارش' }));

    const busy = await screen.findByRole('button', { name: 'در حال ثبت…' });
    expect(busy).toBeDisabled();
    await act(async () => {
      finish?.(new Response(JSON.stringify(aReport({ plan_id: 7 })), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      }));
    });
    await waitFor(() => expect(location()).toBe('/me'));
  });

  it.each(['/me/report/2026-10-09', '/me/report/garbage'])(
    'refuses %s without a form',
    async (path) => {
      const api = mockReport();
      renderStudentApp(path);

      expect(await screen.findByText('برای این روز نمی‌توان گزارش ثبت کرد.')).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute('href', '/me');
      expect(screen.getByRole('heading', { level: 1 })).toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
      expect(puts(api)).toHaveLength(0);
    },
  );

  it('shows the no-plan empty state for a 409 plan_not_active on load', async () => {
    mockApi({
      'GET /s/me': { json: aStudentProfile() },
      'GET /s/me/plan': apiError(409, 'plan_not_active'),
      'GET /s/me/reports': { json: { reports: [] } },
    });
    renderStudentApp('/me/report/2026-10-08');

    // The back link at the top of the page (the section navigation has a link of the same name).
    const links = await screen.findAllByRole('link', { name: 'برنامهٔ من' });
    expect(links.length).toBeGreaterThan(0);
    for (const link of links) expect(link).toHaveAttribute('href', '/me');

    expect(await screen.findByText('هنوز برنامهٔ فعالی برای شما ثبت نشده است.')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ثبت گزارش' })).not.toBeInTheDocument();
  });

  it('keeps the typed values when the plan is refetched in the background', async () => {
    let planCalls = 0;
    const api = mockApi({
      'GET /s/me': { json: aStudentProfile() },
      // The second answer differs (progress moved), so a refetch really changes the cached data.
      'GET /s/me/plan': () => {
        planCalls += 1;
        const base = aStudentPlan();
        return planCalls === 1
          ? { json: base }
          : {
              json: {
                ...base,
                tasks: base.tasks.map((t) => ({ ...t, done_so_far: t.done_so_far + 5 })),
              },
            };
      },
      'GET /s/me/reports': { json: { reports: [EXISTING] } },
    });
    const { user, queryClient } = renderStudentApp('/me/report/2026-10-08');

    const amount = await amountInput();
    await fill(user, amount, '۱۵');
    await act(async () => {
      await queryClient.invalidateQueries({ queryKey: sqk.plan });
      await queryClient.invalidateQueries({ queryKey: sqk.reports });
    });

    expect(api.calls.filter((c) => c.path === '/s/me/plan').length).toBeGreaterThanOrEqual(2);
    expect(await screen.findByText('هدف: ۱۲۰ صفحه · تا امروز: ۳۵')).toBeInTheDocument();
    expect(amount).toHaveValue('۱۵');
  });
});
