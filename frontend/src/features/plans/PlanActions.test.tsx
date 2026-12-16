import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { aNextPlan, anAnalysis, aTaskProgress } from '../../test/fixtures';
import { apiError } from '../../test/mockApi';
import { aPlanDetail, holdRequests, SUBJECTS, setupPlanPage, writes } from './planTestSetup';

const TASK = aTaskProgress({ id: 11, plan_id: 5, subject_id: 9, title: 'حل تمرین مشتق' });
const CREATED = 'پیش‌نویس برنامهٔ بعدی ساخته شد؛ آن را بازبینی و تأیید کنید.';
const EXISTED = 'این دانش‌آموز از قبل یک پیش‌نویس داشت؛ همان باز شد.';
const NO_TASKS = 'هیچ تسکی کپی نشد (درس‌ها بایگانی شده‌اند)؛ پیش از تأیید تسک اضافه کنید.';
const EMPTY_DRAFT = 'این پیش‌نویس هنوز تسکی ندارد؛ پیش از تأیید تسک اضافه کنید.';
const AI_OK = 'هدف تسک‌های «پیشنهاد AI» را پیش از تأیید بازبینی کنید.';
const AI_FAILED = 'پیشنهاد هوش مصنوعی در دسترس نبود؛ هدف‌ها از برنامهٔ قبلی کپی شدند.';
const REPLACE_TEXT =
  'برنامهٔ فعال فعلی بسته می‌شود: اگر شروع شده باشد تا روز پیش از شروع این برنامه بسته و تحلیلش ذخیره می‌شود، و اگر هنوز شروع نشده باشد لغو می‌شود.';

/** The route notice, found by the text it starts with (the loading state is a status too). */
function findNotice(start: string): Promise<HTMLElement> {
  return screen.findByText((text, el) => el?.classList.contains('notice') === true && text.startsWith(start));
}

function location(): string {
  return screen.getByTestId('location').textContent ?? '';
}

/** Mocks for the next draft (plan 9) that generate-next lands on. */
function nextDraftRoutes(tasks = [aTaskProgress({ id: 30, plan_id: 9 })]) {
  const next = aPlanDetail({ id: 9, status: 'draft', previous_plan_id: 5, tasks });
  return { next, routes: { 'GET /plans/9': { json: next } } };
}

describe('PlanActions — draft', () => {
  it('approves and shows the refreshed plan as active', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { tasks: [TASK] } },
      {
        'POST /plans/5/approve': () => {
          state.plan = { ...state.plan, status: 'active' };
          return { json: state.plan };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'تأیید و فعال‌سازی' }));
    expect(await screen.findByText('فعال')).toBeInTheDocument();
    expect(writes(api)).toEqual([{ method: 'POST', path: '/plans/5/approve', url: '/api/v1/plans/5/approve', body: undefined }]);
    expect(screen.getByRole('button', { name: 'بستن برنامه و ساخت تحلیل' })).toBeInTheDocument();
    expect(await screen.findByRole('heading', { name: 'افزودن تسک' })).toBeInTheDocument();
  });

  it('asks to replace the active plan on 409 active_plan_exists and resends with replace_active', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { tasks: [TASK] } },
      {
        'POST /plans/5/approve': ({ body }) => {
          if (body === undefined) return apiError(409, 'active_plan_exists');
          state.plan = { ...state.plan, status: 'active' };
          return { json: state.plan };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'تأیید و فعال‌سازی' }));
    const dialog = await screen.findByRole('dialog', { name: 'جایگزینی برنامهٔ فعال' });
    expect(dialog).toHaveTextContent(REPLACE_TEXT);
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'تأیید جایگزینی' }));
    expect(await screen.findByText('فعال')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(writes(api)).toEqual([
      { method: 'POST', path: '/plans/5/approve', url: '/api/v1/plans/5/approve', body: undefined },
      { method: 'POST', path: '/plans/5/approve', url: '/api/v1/plans/5/approve', body: { replace_active: true } },
    ]);
  });

  it('sends nothing more when the replace dialog is cancelled', async () => {
    const { api, user } = setupPlanPage(
      { plan: { tasks: [TASK] } },
      { 'POST /plans/5/approve': apiError(409, 'active_plan_exists') },
    );
    await user.click(await screen.findByRole('button', { name: 'تأیید و فعال‌سازی' }));
    const dialog = await screen.findByRole('dialog', { name: 'جایگزینی برنامهٔ فعال' });
    await user.click(within(dialog).getByRole('button', { name: 'انصراف' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(writes(api)).toHaveLength(1);
    expect(screen.getByText('پیش‌نویس')).toBeInTheDocument();
  });

  it('shows 409 plan_empty inline', async () => {
    const { user } = setupPlanPage({}, { 'POST /plans/5/approve': apiError(409, 'plan_empty') });
    await user.click(await screen.findByRole('button', { name: 'تأیید و فعال‌سازی' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'برنامهٔ بدون تسک را نمی‌توان تأیید کرد؛ ابتدا تسک اضافه کنید.',
    );
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('cancels after a confirmation and then offers no action', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { tasks: [TASK] } },
      {
        'POST /plans/5/cancel': () => {
          state.plan = { ...state.plan, status: 'cancelled' };
          return { json: state.plan };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'لغو برنامه' }));
    const dialog = await screen.findByRole('dialog', { name: 'لغو برنامه' });
    expect(writes(api)).toHaveLength(0);
    await user.click(within(dialog).getByRole('button', { name: 'تأیید لغو' }));
    expect(await screen.findByText('لغوشده')).toBeInTheDocument();
    expect(writes(api)).toEqual([{ method: 'POST', path: '/plans/5/cancel', url: '/api/v1/plans/5/cancel', body: undefined }]);
    for (const name of ['تأیید و فعال‌سازی', 'لغو برنامه', 'حذف پیش‌نویس', 'ویرایش تاریخ‌ها']) {
      expect(screen.queryByRole('button', { name })).not.toBeInTheDocument();
    }
    expect(screen.queryByRole('heading', { name: 'افزودن تسک' })).not.toBeInTheDocument();
  });

  it('deletes after a danger confirmation and lands on the student page with a notice', async () => {
    const { api, user } = setupPlanPage(
      {},
      {
        'DELETE /plans/5': { status: 204 },
        'GET /students/4/plans': { json: { plans: [] } },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'حذف پیش‌نویس' }));
    const dialog = await screen.findByRole('dialog', { name: 'حذف پیش‌نویس' });
    await user.click(within(dialog).getByRole('button', { name: 'تأیید حذف' }));
    expect(await screen.findByText('پیش‌نویس حذف شد')).toBeInTheDocument();
    expect(location()).toBe('/students/4/plans');
    expect(await screen.findByText('هنوز برنامه‌ای ساخته نشده است')).toBeInTheDocument();
    expect(writes(api)).toEqual([{ method: 'DELETE', path: '/plans/5', url: '/api/v1/plans/5', body: undefined }]);
    expect(api.calls.filter((c) => c.path === '/plans/5' && c.method === 'GET')).toHaveLength(1);
  });

  it('shows 409 plan_referenced on delete and stays on the plan', async () => {
    const { user } = setupPlanPage({}, { 'DELETE /plans/5': apiError(409, 'plan_referenced') });
    await user.click(await screen.findByRole('button', { name: 'حذف پیش‌نویس' }));
    const dialog = await screen.findByRole('dialog', { name: 'حذف پیش‌نویس' });
    await user.click(within(dialog).getByRole('button', { name: 'تأیید حذف' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'برنامهٔ بعدی بر پایهٔ این برنامه ساخته شده و حذف نمی‌شود؛ آن را لغو کنید.',
    );
    expect(location()).toBe('/plans/5');
  });

  it('keeps only cancel and delete for an archived student', async () => {
    setupPlanPage({ plan: { tasks: [TASK] }, student: { is_archived: true } });
    expect(await screen.findByText('دانش‌آموز بایگانی شده است')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'تأیید و فعال‌سازی' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'لغو برنامه' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'حذف پیش‌نویس' })).toBeInTheDocument();
  });
});

describe('PlanActions — active', () => {
  it('sends exactly one complete on a double click and lands on the analysis with a notice', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { status: 'active', tasks: [TASK] } },
      {
        // Read by the analysis page this test lands on.
        'GET /plans/5/analysis': { json: anAnalysis() },
        'POST /plans/5/complete': () => {
          state.plan = { ...state.plan, status: 'completed' };
          return { json: { plan: state.plan, analysis: anAnalysis() } };
        },
      },
    );
    const gate = holdRequests('POST /plans/5/complete');
    await user.click(await screen.findByRole('button', { name: 'بستن برنامه و ساخت تحلیل' }));
    const dialog = await screen.findByRole('dialog', { name: 'بستن برنامه' });
    expect(dialog).toHaveTextContent(
      'اگر پایان برنامه نرسیده، تاریخ پایان امروز ثبت می‌شود و پس از بستن، دانش‌آموز دیگر نمی‌تواند برای این برنامه گزارش ثبت کند.',
    );
    const confirm = within(dialog).getByRole('button', { name: 'تأیید بستن' });
    await user.dblClick(confirm);
    await waitFor(() => expect(confirm).toBeDisabled());
    expect(gate.held()).toBe(1);
    expect(screen.getByRole('button', { name: 'لغو برنامه' })).toBeDisabled();

    gate.release();
    expect(await screen.findByText('برنامه بسته شد و تحلیل ذخیره شد')).toBeInTheDocument();
    expect(location()).toBe('/plans/5/analysis');
    expect(writes(api)).toEqual([{ method: 'POST', path: '/plans/5/complete', url: '/api/v1/plans/5/complete', body: undefined }]);
  });

  it('shows the closing-and-analysing text and disables every action while complete runs', async () => {
    const { state, user } = setupPlanPage(
      { plan: { status: 'active', tasks: [TASK] } },
      {
        'GET /plans/5/analysis': { json: anAnalysis() },
        'POST /plans/5/complete': () => {
          state.plan = { ...state.plan, status: 'completed' };
          return { json: { plan: state.plan, analysis: anAnalysis() } };
        },
      },
    );
    const gate = holdRequests('POST /plans/5/complete');
    await user.click(await screen.findByRole('button', { name: 'بستن برنامه و ساخت تحلیل' }));
    const dialog = await screen.findByRole('dialog', { name: 'بستن برنامه' });
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بستن' }));
    expect(await within(dialog).findByRole('status')).toHaveTextContent(
      'در حال بستن برنامه و تولید تحلیل… (تا ۹۰ ثانیه)',
    );
    expect(within(dialog).getByRole('button', { name: 'تأیید بستن' })).toBeDisabled();
    for (const button of within(screen.getByRole('region', { name: 'اقدام‌ها' })).getAllByRole('button')) {
      expect(button).toBeDisabled();
    }

    gate.release();
    expect(await screen.findByText('برنامه بسته شد و تحلیل ذخیره شد')).toBeInTheDocument();
  });

  it('drops the analysing and 90-second wording from the closing text when AI is off', async () => {
    const { state, user } = setupPlanPage(
      { plan: { status: 'active', tasks: [TASK] }, counselor: { ai_enabled: false } },
      {
        'GET /plans/5/analysis': { json: anAnalysis() },
        'POST /plans/5/complete': () => {
          state.plan = { ...state.plan, status: 'completed' };
          return { json: { plan: state.plan, analysis: anAnalysis() } };
        },
      },
    );
    const gate = holdRequests('POST /plans/5/complete');
    await user.click(await screen.findByRole('button', { name: 'بستن برنامه و ساخت تحلیل' }));
    const dialog = await screen.findByRole('dialog', { name: 'بستن برنامه' });
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بستن' }));
    const status = await within(dialog).findByRole('status');
    expect(status).toHaveTextContent('در حال بستن برنامه…');
    expect(status).not.toHaveTextContent('۹۰');
    expect(status).not.toHaveTextContent('تولید تحلیل');

    gate.release();
    expect(await screen.findByText('برنامه بسته شد و تحلیل ذخیره شد')).toBeInTheDocument();
  });

  it('shows 409 plan_not_started in the dialog', async () => {
    const { user } = setupPlanPage(
      { plan: { status: 'active', tasks: [TASK] } },
      { 'POST /plans/5/complete': apiError(409, 'plan_not_started') },
    );
    await user.click(await screen.findByRole('button', { name: 'بستن برنامه و ساخت تحلیل' }));
    const dialog = await screen.findByRole('dialog', { name: 'بستن برنامه' });
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بستن' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'این برنامه هنوز شروع نشده؛ به‌جای بستن، آن را لغو کنید.',
    );
    expect(location()).toBe('/plans/5');
  });
});

describe('PlanActions — completed', () => {
  it('creates the next draft and opens it with the created notice', async () => {
    const { next, routes } = nextDraftRoutes();
    const { api, user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: { ...next, already_existed: false } },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(CREATED);
    expect(notice).not.toHaveTextContent(NO_TASKS);
    expect(location()).toBe('/plans/9');
    expect(await screen.findByRole('heading', { name: 'افزودن تسک' })).toBeInTheDocument();
    expect(writes(api)).toEqual([
      { method: 'POST', path: '/plans/5/generate-next', url: '/api/v1/plans/5/generate-next', body: undefined },
    ]);
  });

  it('opens the existing draft with the existed notice and no error on 200 already_existed', async () => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 200, json: { ...next, already_existed: true } },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    expect(await findNotice(EXISTED)).toHaveAttribute('role', 'status');
    expect(location()).toBe('/plans/9');
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('adds the no-tasks hint when the new draft has no tasks', async () => {
    const { next, routes } = nextDraftRoutes([]);
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] }, subjects: SUBJECTS },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: { ...next, already_existed: false } },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(CREATED);
    expect(notice).toHaveTextContent(NO_TASKS);
  });

  it('adds the empty-draft hint, not the archived reason, when an existing draft has no tasks', async () => {
    const { next, routes } = nextDraftRoutes([]);
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] }, subjects: SUBJECTS },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 200, json: { ...next, already_existed: true } },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(EXISTED);
    expect(notice).toHaveTextContent(EMPTY_DRAFT);
    expect(notice).not.toHaveTextContent(NO_TASKS);
  });

  it('no longer warns about the draft length after an early close (the draft follows the planned length)', async () => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK], planned_end_date: '2026-10-30' } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: aNextPlan({ ...next, ai_status: 'skipped' }) },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(CREATED);
    expect(notice).not.toHaveTextContent('طول این پیش‌نویس برابر اجرای واقعی');
  });

  it.each([
    ['ok', AI_OK, AI_FAILED],
    ['failed', AI_FAILED, AI_OK],
  ] as const)('adds the %s AI outcome to the created notice', async (aiStatus, shown, hidden) => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: aNextPlan({ ...next, ai_status: aiStatus }) },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(CREATED);
    expect(notice).toHaveTextContent(shown);
    expect(notice).not.toHaveTextContent(hidden);
  });

  it('adds no AI outcome when the AI was skipped', async () => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: aNextPlan({ ...next, ai_status: 'skipped' }) },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const notice = await findNotice(CREATED);
    expect(notice).not.toHaveTextContent(AI_OK);
    expect(notice).not.toHaveTextContent(AI_FAILED);
  });

  it('shows the pending text and disables every action while generate-next runs', async () => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: aNextPlan({ ...next, ai_status: 'ok' }) },
      },
    );
    const gate = holdRequests('POST /plans/5/generate-next');
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const section = screen.getByRole('region', { name: 'اقدام‌ها' });
    expect(await within(section).findByRole('status')).toHaveTextContent(
      'در حال تولید پیشنهاد… (تا ۹۰ ثانیه)',
    );
    const buttons = within(section).getAllByRole('button');
    expect(buttons.length).toBeGreaterThan(0);
    for (const button of buttons) expect(button).toBeDisabled();

    gate.release();
    expect(await findNotice(CREATED)).toBeInTheDocument();
    expect(location()).toBe('/plans/9');
  });

  it('drops the 90-second wording from the generate-next pending text when AI is off', async () => {
    const { next, routes } = nextDraftRoutes();
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] }, counselor: { ai_enabled: false } },
      {
        ...routes,
        'POST /plans/5/generate-next': { status: 201, json: aNextPlan({ ...next, ai_status: 'skipped' }) },
      },
    );
    const gate = holdRequests('POST /plans/5/generate-next');
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    const section = screen.getByRole('region', { name: 'اقدام‌ها' });
    const status = await within(section).findByRole('status');
    expect(status).toHaveTextContent('در حال تولید برنامهٔ بعدی…');
    expect(status).not.toHaveTextContent('۹۰');
    expect(screen.queryByText('در حال تولید پیشنهاد… (تا ۹۰ ثانیه)')).not.toBeInTheDocument();

    gate.release();
    expect(await findNotice(CREATED)).toBeInTheDocument();
  });

  it('shows 429 rate_limited inline and re-enables the button', async () => {
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      { 'POST /plans/5/generate-next': apiError(429, 'rate_limited', { retry_after_seconds: 30 }) },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('تعداد درخواست‌ها زیاد است');
    expect(location()).toBe('/plans/5');
    expect(screen.getByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' })).toBeEnabled();
    expect(screen.queryByText('در حال تولید پیشنهاد… (تا ۹۰ ثانیه)')).not.toBeInTheDocument();
  });

  it('shows 409 plan_not_latest inline', async () => {
    const { user } = setupPlanPage(
      { plan: { status: 'completed', tasks: [TASK] } },
      { 'POST /plans/5/generate-next': apiError(409, 'plan_not_latest') },
    );
    await user.click(await screen.findByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'فقط از آخرین برنامهٔ بسته‌شده می‌توان برنامهٔ بعدی ساخت.',
    );
    expect(location()).toBe('/plans/5');
  });

  it('hides generate-next for an archived student', async () => {
    setupPlanPage({ plan: { status: 'completed', tasks: [TASK] }, student: { is_archived: true } });
    expect(await screen.findByText('دانش‌آموز بایگانی شده است')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'ساخت پیش‌نویس برنامهٔ بعدی' }),
    ).not.toBeInTheDocument();
  });
});
