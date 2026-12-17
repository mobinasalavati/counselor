import { screen, within } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { ActivePlanStatus, DashboardCard } from '../../api/types';
import {
  TODAY,
  aCounselor,
  aDashboardCard,
  aStudent,
  anActivePlanStatus,
} from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

type StudentsReply = { json: unknown } | ReturnType<typeof apiError>;

function setup(
  cards: DashboardCard[],
  opts: { students?: StudentsReply; dashboard?: ReturnType<typeof apiError> } = {},
) {
  const api = mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /dashboard': opts.dashboard ?? { json: { today: TODAY, students: cards } },
    'GET /students': opts.students ?? { json: { students: [] } },
  });
  return { api, ...renderApp('/') };
}

function cardFor(plan: Partial<ActivePlanStatus> | null, over: Partial<DashboardCard> = {}) {
  return aDashboardCard({
    active_plan: plan === null ? null : anActivePlanStatus(plan),
    ...over,
  });
}

async function theCard() {
  const items = await screen.findAllByRole('listitem');
  return within(items[0] as HTMLElement);
}

const DAY2: Partial<ActivePlanStatus> = {
  elapsed_days: 2,
  plan_days: 14,
  reported_days: 1,
  overall_completion_pct: 7.14,
  expected_pct: 14.29,
  adherence_pct: 50,
  status_color: 'red',
  last_report_date: '2026-10-07',
  days_to_end: 12,
};

afterEach(() => {
  vi.useRealTimers();
});

describe('DashboardPage', () => {
  it('shows one h1, the loading status, then the Jalali date with weekday', async () => {
    setup([cardFor(null)]);
    expect(screen.getByRole('status')).toHaveTextContent('در حال بارگذاری…');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'داشبورد' }),
    ).toBeInTheDocument();
    expect(await screen.findByText('پنجشنبه ۱۶ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
  });

  it('shows the API numbers and color on day 2 plus the pending-report note', async () => {
    setup([cardFor(DAY2)]);
    const card = await theCard();
    expect(card.getByText('۷٫۱۴٪')).toBeInTheDocument();
    expect(card.getByText('۱۴٫۲۹٪')).toBeInTheDocument();
    expect(card.getByText('۵۰٪')).toBeInTheDocument();
    expect(card.getByText('نیاز به توجه')).toBeInTheDocument();
    expect(card.getByText('۱ از ۲ روز گزارش داده')).toBeInTheDocument();
    expect(card.getByText('۱۲ روز تا پایان برنامه')).toBeInTheDocument();
    expect(card.getByText('گزارش امروز هنوز ثبت نشده')).toBeInTheDocument();
    expect(
      card.getByText('رنگ پس از ثبت گزارش امروز دوباره محاسبه می‌شود'),
    ).toBeInTheDocument();
    expect(card.getByRole('link', { name: 'مشاهدهٔ برنامه' })).toHaveAttribute(
      'href',
      '/plans/5',
    );
  });

  it('shows no pending badge once today has a report', async () => {
    setup([cardFor({ ...DAY2, last_report_date: TODAY, status_color: 'green' })]);
    const card = await theCard();
    expect(card.getByText('مطابق برنامه')).toBeInTheDocument();
    expect(card.queryByText('گزارش امروز هنوز ثبت نشده')).not.toBeInTheDocument();
    expect(card.queryByText(/دوباره محاسبه می‌شود/)).not.toBeInTheDocument();
  });

  it('shows the pending badge without the recalculation line for a green plan', async () => {
    setup([cardFor({ ...DAY2, last_report_date: '2026-10-07', status_color: 'green' })]);
    const card = await theCard();
    expect(card.getByText('گزارش امروز هنوز ثبت نشده')).toBeInTheDocument();
    expect(card.queryByText(/دوباره محاسبه می‌شود/)).not.toBeInTheDocument();
  });

  it('explains day 1 without a report next to ۰٪', async () => {
    setup([
      cardFor({
        elapsed_days: 1,
        reported_days: 0,
        overall_completion_pct: 0,
        expected_pct: 7.14,
        adherence_pct: 0,
        status_color: 'red',
        last_report_date: null,
      }),
    ]);
    const card = await theCard();
    expect(card.getByText('پایبندی:').closest('p')).toHaveTextContent('پایبندی: ۰٪');
    expect(card.getByText('روز اول — هنوز گزارشی ثبت نشده')).toBeInTheDocument();
  });

  it('shows a not-started plan as «شروع نشده» with its start date and no percentages', async () => {
    setup([
      cardFor({
        elapsed_days: 0,
        start_date: '2026-10-10',
        days_to_end: 14,
        reported_days: 0,
        overall_completion_pct: 0,
        expected_pct: 0,
        adherence_pct: null,
        status_color: null,
        last_report_date: null,
      }),
    ]);
    const card = await theCard();
    expect(card.getByText('شروع نشده')).toBeInTheDocument();
    expect(card.getByText(/^آغاز:/)).toHaveTextContent('آغاز: ۱۸ مهر ۱۴۰۵');
    expect(card.queryByText(/٪/)).not.toBeInTheDocument();
    expect(card.queryByText('گزارش امروز هنوز ثبت نشده')).not.toBeInTheDocument();
  });

  it('marks a finished plan «آمادهٔ بستن» with a link to the plan', async () => {
    setup([cardFor({ ready_to_close: true, end_date: '2026-10-07', last_report_date: null })]);
    const card = await theCard();
    expect(card.getByRole('link', { name: 'آمادهٔ بستن' })).toHaveAttribute(
      'href',
      '/plans/5',
    );
    expect(card.queryByText('گزارش امروز هنوز ثبت نشده')).not.toBeInTheDocument();
  });

  it('says a student without an active plan has none and links to the student', async () => {
    setup([cardFor(null, { student_id: 7, name: 'علی رضایی' })]);
    const card = await theCard();
    expect(card.getByText('برنامهٔ فعالی ندارد')).toBeInTheDocument();
    expect(card.getByRole('link', { name: 'علی رضایی' })).toHaveAttribute('href', '/students/7');
    expect(card.getByRole('link', { name: 'ساخت برنامه' })).toHaveAttribute('href', '/students/7/plans');
  });

  it('links each student name to the student page and keeps the status readable as text', async () => {
    setup([
      cardFor({ status_color: 'yellow' }, { student_id: 3, name: 'مینا کاظمی' }),
      cardFor({ status_color: 'green' }, { student_id: 4, name: 'رضا نوری' }),
    ]);
    expect(await screen.findByRole('link', { name: 'مینا کاظمی' })).toHaveAttribute(
      'href',
      '/students/3',
    );
    expect(screen.getByRole('link', { name: 'رضا نوری' })).toHaveAttribute(
      'href',
      '/students/4',
    );
    const items = screen.getAllByRole('listitem');
    expect(items).toHaveLength(2);
    expect(within(screen.getByRole('link', { name: 'مینا کاظمی' }).closest('li') as HTMLElement).getByText('کمی عقب')).toBeInTheDocument();
    expect(within(screen.getByRole('link', { name: 'رضا نوری' }).closest('li') as HTMLElement).getByText('مطابق برنامه')).toBeInTheDocument();
  });

  it.each([
    [123, '۱۲۳ روز تا کنکور'],
    [-5, 'کنکور برگزار شده است'],
  ])('shows the exam countdown for days_to_exam %i', async (days, text) => {
    setup([cardFor(null, { days_to_exam: days })]);
    const card = await theCard();
    expect(card.getByText(text)).toBeInTheDocument();
  });

  it('shows no exam countdown without an exam date', async () => {
    setup([cardFor(null, { days_to_exam: null, exam_date: null })]);
    const card = await theCard();
    expect(card.queryByText(/کنکور/)).not.toBeInTheDocument();
  });

  it('shows the PIN lock badge while pin_locked_until is in the future', async () => {
    vi.useFakeTimers({ toFake: ['Date'] });
    vi.setSystemTime(new Date('2026-10-08T10:00:00Z'));
    setup([cardFor(null, { student_id: 1 }), cardFor(null, { student_id: 2, name: 'رضا نوری' })], {
      students: {
        json: {
          students: [
            { ...aStudent({ id: 1, pin_locked_until: '2026-10-08T11:00:00Z' }), active_plan: null },
            { ...aStudent({ id: 2, pin_locked_until: '2026-10-08T09:00:00Z' }), active_plan: null },
          ],
        },
      },
    });
    await screen.findAllByRole('listitem');
    await within(screen.getByRole('link', { name: 'سارا احمدی' }).closest('li') as HTMLElement).findByText('PIN قفل است');
    expect(within(screen.getByRole('link', { name: 'رضا نوری' }).closest('li') as HTMLElement).queryByText('PIN قفل است')).not.toBeInTheDocument();
  });

  it('still renders the dashboard, without an error banner, when GET /students fails', async () => {
    setup([cardFor(null)], { students: apiError(500, 'internal_error') });
    const card = await theCard();
    expect(card.getByText('برنامهٔ فعالی ندارد')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByText('PIN قفل است')).not.toBeInTheDocument();
  });

  it('shows an empty state with a link to add the first student', async () => {
    setup([]);
    expect(await screen.findByText('دانش‌آموز فعالی ندارید')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'افزودن دانش‌آموز' })).toHaveAttribute(
      'href',
      '/students/new',
    );
    expect(screen.queryByRole('button', { name: /نمایش راهنما/ })).not.toBeInTheDocument();
    expect(screen.getAllByRole('link').filter((link) => link.getAttribute('href') === '/students/new'))
      .toHaveLength(1);
  });

  it('the first-login guide walks a new counselor through the whole workflow, in order', async () => {
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 30, y: 80, left: 30, top: 80, right: 150, bottom: 120, width: 120, height: 40, toJSON() {} });
    const { user } = setup([]);
    expect(await screen.findByText(/کار با پنج قدم راه می‌افته/)).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'بعدی' }));
    expect(screen.getByText(/PIN فقط یک‌بار دیده می‌شه/)).toBeVisible();
    await user.click(screen.getByRole('button', { name: 'بعدی' }));
    expect(screen.getByText(/راهنمای جدا هم هست/)).toBeVisible();
  });

  it('with students on the page the guide opens by itself and also explains the summary and the status colours', async () => {
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 30, y: 80, left: 30, top: 80, right: 150, bottom: 120, width: 120, height: 40, toJSON() {} });
    const { user } = setup([cardFor(null)]);
    await theCard();
    // It opens by itself on the first visit, with no button to press.
    expect(await screen.findByText(/PIN فقط یک‌بار دیده می‌شه/)).toBeVisible();
    expect(screen.queryByText(/کار با پنج قدم راه می‌افته/)).not.toBeInTheDocument();
    for (let n = 0; n < 3; n++) await user.click(screen.getByRole('button', { name: 'بعدی' }));
    expect(screen.getByText(/توضیح دقیقش همین‌جاست/)).toBeVisible();
  });

  it('shows an alert with a working retry when the dashboard fails', async () => {
    let failing = true;
    mockApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /dashboard': () =>
        failing
          ? apiError(500, 'internal_error')
          : { json: { today: TODAY, students: [cardFor(null)] } },
      'GET /students': { json: { students: [] } },
    });
    const { user } = renderApp('/');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.');
    failing = false;
    await user.click(screen.getByRole('button', { name: 'تلاش دوباره' }));
    expect(await screen.findByText('برنامهٔ فعالی ندارد')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('explains the color thresholds in a legend', async () => {
    setup([cardFor(null)]);
    const legend = await screen.findByTestId('dashboard-legend');
    expect(legend).toHaveTextContent('۹۰٪');
    expect(legend).toHaveTextContent('۶۰٪');
    expect(legend).toHaveTextContent('پایبندی کمتر از ۵۰٪');
  });
});
