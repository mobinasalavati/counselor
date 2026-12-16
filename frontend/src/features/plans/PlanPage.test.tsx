import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { aCounselor, aTaskProgress } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';
import { setupPlanPage, writes } from './planTestSetup';

const MATH_TASK = aTaskProgress({
  id: 11,
  plan_id: 5,
  subject_id: 9,
  subject_name: 'ریاضی',
  title: 'حل تمرین مشتق',
  task_type: 'study',
  unit: 'page',
  target_value: 40,
  weight: 1,
  done_so_far: 0,
  progress_pct: 0,
});

function addRow(i: number): HTMLElement {
  return screen.getByRole('group', { name: `ردیف ${'۰۱۲۳۴۵۶۷۸۹'[i + 1]}` });
}

function optionTexts(select: HTMLElement): string[] {
  return Array.from(select.querySelectorAll('option'), (o) => o.textContent ?? '');
}

/** The table row whose inline editor is open. */
function editRow(): HTMLElement {
  return within(screen.getByRole('table', { name: 'تسک‌های برنامه' }))
    .getByRole('button', { name: /^ذخیره/ })
    .closest('tr') as HTMLElement;
}

describe('PlanPage', () => {
  it('shows a draft with the breadcrumb, the empty task table and the editor', async () => {
    setupPlanPage();
    expect(await screen.findByRole('heading', { level: 2, name: 'افزودن تسک' })).toBeInTheDocument();
    expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1);
    expect(screen.getByRole('link', { name: 'سارا احمدی' })).toHaveAttribute('href', '/students/4');
    expect(screen.getByText('هنوز تسکی اضافه نشده است')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'گزارش‌های روزانه' })).toHaveAttribute(
      'href',
      '/plans/5/reports',
    );
    expect(screen.queryByRole('link', { name: 'تحلیل برنامه' })).not.toBeInTheDocument();
    expect(screen.getByText('پیش‌نویس')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ویرایش تاریخ‌ها' })).toBeInTheDocument();
    expect(document.title).toContain('سارا احمدی');
  });

  it('sends two new rows as one POST with Latin numbers and refetches the plan', async () => {
    const { api, state, user } = setupPlanPage(
      {},
      {
        'POST /plans/5/tasks': () => {
          state.plan = { ...state.plan, tasks: [MATH_TASK] };
          return { status: 201, json: { tasks: [] } };
        },
      },
    );
    await screen.findByRole('heading', { name: 'افزودن تسک' });
    const first = addRow(0);
    await user.selectOptions(within(first).getByLabelText('درس'), 'ریاضی');
    await user.type(within(first).getByLabelText('عنوان'), 'تست مشتق');
    await user.selectOptions(within(first).getByLabelText('نوع'), 'تست');
    await user.type(within(first).getByLabelText('هدف'), '۶۰');
    await user.clear(within(first).getByLabelText('وزن'));
    await user.type(within(first).getByLabelText('وزن'), '2');

    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    const second = addRow(1);
    await user.selectOptions(within(second).getByLabelText('درس'), 'فیزیک');
    await user.type(within(second).getByLabelText('عنوان'), 'خواندن فصل دو');
    await user.selectOptions(within(second).getByLabelText('واحد'), 'فصل');
    await user.type(within(second).getByLabelText('هدف'), '5');

    await user.click(screen.getByRole('button', { name: 'افزودن تسک‌ها' }));

    expect(
      await screen.findByRole('button', { name: 'ویرایش حل تمرین مشتق' }),
    ).toBeInTheDocument();
    expect(writes(api)).toEqual([
      {
        method: 'POST',
        path: '/plans/5/tasks',
        url: '/api/v1/plans/5/tasks',
        body: [
          {
            subject_id: 9,
            title: 'تست مشتق',
            task_type: 'test',
            target_value: 60,
            unit: 'question',
            weight: 2,
          },
          {
            subject_id: 12,
            title: 'خواندن فصل دو',
            task_type: 'study',
            target_value: 5,
            unit: 'chapter',
            weight: 1,
          },
        ],
      },
    ]);
    // The form is back to one empty row.
    expect(screen.getAllByRole('group', { name: /^ردیف/ })).toHaveLength(1);
    expect(within(addRow(0)).getByLabelText('عنوان')).toHaveValue('');
  });

  it('limits the unit to the task type and resets it when the type changes', async () => {
    const { user } = setupPlanPage();
    await screen.findByRole('heading', { name: 'افزودن تسک' });
    const row = addRow(0);
    const unit = within(row).getByLabelText('واحد');
    expect(optionTexts(unit)).toEqual(['صفحه', 'جلسه', 'فصل', 'مورد']);
    await user.selectOptions(unit, 'فصل');

    await user.selectOptions(within(row).getByLabelText('نوع'), 'تست');
    expect(optionTexts(within(row).getByLabelText('واحد'))).toEqual(['سؤال']);
    expect(within(row).getByLabelText('واحد')).toHaveDisplayValue('سؤال');

    await user.selectOptions(within(row).getByLabelText('نوع'), 'مطالعه');
    expect(optionTexts(within(row).getByLabelText('واحد'))).toEqual([
      'صفحه',
      'جلسه',
      'فصل',
      'مورد',
    ]);
    expect(within(row).getByLabelText('واحد')).toHaveDisplayValue('صفحه');
  });

  it('marks only the failing row of a 400 batch', async () => {
    const { user } = setupPlanPage(
      {},
      {
        'POST /plans/5/tasks': apiError(400, 'validation_failed', {
          fields: { 'tasks[1].target_value': 'must_be_positive' },
        }),
      },
    );
    await screen.findByRole('heading', { name: 'افزودن تسک' });
    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    for (const i of [0, 1]) {
      const row = addRow(i);
      await user.selectOptions(within(row).getByLabelText('درس'), 'ریاضی');
      await user.type(within(row).getByLabelText('عنوان'), `تسک ${i}`);
      await user.type(within(row).getByLabelText('هدف'), '3');
    }
    await user.click(screen.getByRole('button', { name: 'افزودن تسک‌ها' }));

    const message = await screen.findByText('باید بزرگ‌تر از صفر باشد');
    const second = addRow(1);
    expect(second).toContainElement(message);
    const target = within(second).getByLabelText('هدف');
    expect(target).toHaveAttribute('aria-invalid', 'true');
    expect(target).toHaveAttribute('aria-describedby', message.id);
    expect(within(addRow(0)).getByLabelText('هدف')).toHaveAttribute('aria-invalid', 'false');
    expect(screen.getAllByText('باید بزرگ‌تر از صفر باشد')).toHaveLength(1);

    // Removing the first row moves the error with its row (it is cleared, since indices changed).
    await user.click(screen.getByRole('button', { name: 'حذف ردیف ۱' }));
    expect(screen.queryByText('باید بزرگ‌تر از صفر باشد')).not.toBeInTheDocument();
    expect(within(addRow(0)).getByLabelText('عنوان')).toHaveValue('تسک 1');
  });

  it('blocks a row with an invalid target or weight before sending', async () => {
    const { api, user } = setupPlanPage();
    await screen.findByRole('heading', { name: 'افزودن تسک' });
    const row = addRow(0);
    await user.type(within(row).getByLabelText('عنوان'), 'تسک');
    await user.type(within(row).getByLabelText('هدف'), 'abc');
    await user.clear(within(row).getByLabelText('وزن'));
    await user.type(within(row).getByLabelText('وزن'), '۱۰۱');
    await user.click(screen.getByRole('button', { name: 'افزودن تسک‌ها' }));
    expect(within(row).getByText('درس را انتخاب کنید')).toBeInTheDocument();
    expect(within(row).getByText('عدد معتبر وارد کنید')).toBeInTheDocument();
    expect(within(row).getByText('عدد صحیح بین ۱ تا ۱۰۰ وارد کنید')).toBeInTheDocument();
    expect(within(row).getByLabelText('وزن')).toHaveAttribute('aria-invalid', 'true');
    expect(writes(api)).toHaveLength(0);
  });

  it('edits a task title inline and sends only the title', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { tasks: [MATH_TASK] } },
      {
        'PATCH /tasks/11': () => {
          state.plan = { ...state.plan, tasks: [{ ...MATH_TASK, title: 'حل تمرین انتگرال' }] };
          return { json: state.plan.tasks[0] };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش حل تمرین مشتق' }));
    const title = within(editRow()).getByLabelText('عنوان');
    await user.clear(title);
    await user.type(title, 'حل تمرین انتگرال');
    await user.click(within(editRow()).getByRole('button', { name: /^ذخیره/ }));

    expect(
      await screen.findByRole('button', { name: 'ویرایش حل تمرین انتگرال' }),
    ).toBeInTheDocument();
    expect(writes(api)).toEqual([
      { method: 'PATCH', path: '/tasks/11', url: '/api/v1/tasks/11', body: { title: 'حل تمرین انتگرال' } },
    ]);
  });

  it('asks before deleting a task, then sends DELETE', async () => {
    const { api, state, user } = setupPlanPage(
      { plan: { tasks: [MATH_TASK] } },
      {
        'DELETE /tasks/11': () => {
          state.plan = { ...state.plan, tasks: [] };
          return { status: 204 };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'حذف حل تمرین مشتق' }));
    const dialog = await screen.findByRole('dialog', { name: 'حذف تسک' });
    expect(dialog).toHaveTextContent('حل تمرین مشتق');
    expect(writes(api)).toHaveLength(0);
    await user.click(within(dialog).getByRole('button', { name: 'تأیید حذف' }));
    expect(await screen.findByText('هنوز تسکی اضافه نشده است')).toBeInTheDocument();
    expect(writes(api)).toEqual([{ method: 'DELETE', path: '/tasks/11', url: '/api/v1/tasks/11', body: undefined }]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('shows an active plan with editing controls and the live columns from the API', async () => {
    setupPlanPage({
      plan: {
        status: 'active',
        activated_at: '2026-10-01T08:00:00Z',
        tasks: [
          { ...MATH_TASK, done_so_far: 24, progress_pct: 60 },
          aTaskProgress({
            id: 12,
            subject_id: 12,
            subject_name: 'فیزیک',
            title: 'تست حرکت',
            task_type: 'test',
            unit: 'question',
            target_value: 50,
            done_so_far: 20,
            progress_pct: 40,
            attempted: 20,
            score_pct: 0,
          }),
          aTaskProgress({
            id: 13,
            subject_id: 12,
            subject_name: 'فیزیک',
            title: 'تست نیرو',
            task_type: 'test',
            unit: 'question',
            target_value: 50,
            done_so_far: 5,
            progress_pct: 10,
            attempted: 5,
            score_pct: -20,
          }),
        ],
      },
    });
    const study = (await screen.findByRole('rowheader', { name: 'حل تمرین مشتق' })).closest('tr') as HTMLElement;
    expect(screen.getByRole('table')).toHaveAccessibleName('تسک‌های برنامه');
    expect(within(study).getByText('۶۰٪')).toBeInTheDocument();
    expect(within(study).getByText('۲۴ صفحه')).toBeInTheDocument();
    expect(within(study).getByText('۴۰ صفحه')).toBeInTheDocument();
    expect(within(study).getByLabelText('تستی زده نشده')).toHaveTextContent('—');

    const zero = screen.getByRole('rowheader', { name: 'تست حرکت' }).closest('tr') as HTMLElement;
    expect(within(zero).getByText('۰٪')).not.toHaveClass('num-negative');
    expect(within(zero).queryByLabelText('تستی زده نشده')).not.toBeInTheDocument();

    const negative = screen.getByRole('rowheader', { name: 'تست نیرو' }).closest('tr') as HTMLElement;
    expect(within(negative).getByText('−۲۰٪')).toHaveClass('num-negative');

    expect(await screen.findByRole('heading', { name: 'افزودن تسک' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /^ویرایش حل/ })).toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: 'منبع' })).not.toBeInTheDocument();
    expect(screen.getByText('فعال')).toBeInTheDocument();
  });

  it('saves an active task edit and retains its live progress', async () => {
    const task = { ...MATH_TASK, done_so_far: 10, progress_pct: 25 };
    const { api, state, user } = setupPlanPage(
      { plan: { status: 'active', tasks: [task] } },
      { 'PATCH /tasks/11': ({ body }) => {
        state.plan = { ...state.plan, tasks: [{ ...task, ...(body as object), progress_pct: 50 }] };
        return { json: state.plan.tasks[0] };
      } },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش حل تمرین مشتق' }));
    const target = within(editRow()).getByLabelText('هدف');
    await user.clear(target);
    await user.type(target, '20');
    await user.click(within(editRow()).getByRole('button', { name: /^ذخیره/ }));
    const row = (await screen.findByRole('button', { name: 'ویرایش حل تمرین مشتق' })).closest('tr') as HTMLElement;
    expect(within(row).getByText('۱۰ صفحه')).toBeInTheDocument();
    expect(within(row).getByText('۵۰٪')).toBeInTheDocument();
    expect(writes(api)[0]?.body).toEqual({ target_value: 20 });
    expect(screen.getByText('فعال')).toBeInTheDocument();
  });

  it.each(['completed', 'cancelled', 'archived'] as const)('keeps task editing hidden for %s', async (state) => {
    setupPlanPage({
      plan: { status: state === 'archived' ? 'active' : state, tasks: [MATH_TASK] },
      student: { is_archived: state === 'archived' },
    });
    await screen.findByText('حل تمرین مشتق');
    expect(screen.queryByRole('button', { name: 'ویرایش حل تمرین مشتق' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'افزودن تسک' })).not.toBeInTheDocument();
  });

  it('offers the copy message panel for an active plan only, without asking the server on open', async () => {
    const { api } = setupPlanPage({ plan: { status: 'active', tasks: [MATH_TASK] } });
    expect(await screen.findByRole('button', { name: 'ساخت پیام برای دانش‌آموز' })).toBeInTheDocument();
    expect(api.calls.some((c) => c.path.includes('copy-message'))).toBe(false);
  });

  it.each(['draft', 'completed'] as const)('has no copy message panel for a %s plan', async (status) => {
    setupPlanPage({ plan: { status, tasks: [MATH_TASK] } });
    await screen.findByRole('heading', { name: 'تسک‌ها' });
    expect(screen.queryByRole('button', { name: 'ساخت پیام برای دانش‌آموز' })).not.toBeInTheDocument();
  });

  it('shows the source column only when a task came from AI', async () => {
    setupPlanPage({
      plan: { status: 'active', tasks: [MATH_TASK, { ...MATH_TASK, id: 14, title: 'مرور', source: 'ai' }] },
    });
    await screen.findByRole('rowheader', { name: 'مرور' });
    expect(screen.getByRole('columnheader', { name: 'منبع' })).toBeInTheDocument();
    const row = screen.getByRole('rowheader', { name: 'مرور' }).closest('tr') as HTMLElement;
    expect(within(row).getByText('هوش مصنوعی')).toBeInTheDocument();
  });

  it('shows the actual and planned end of a plan closed early, and the analysis link', async () => {
    setupPlanPage({
      plan: {
        status: 'completed',
        start_date: '2026-10-01',
        end_date: '2026-10-08',
        planned_end_date: '2026-10-14',
        previous_plan_id: 3,
      },
    });
    expect(await screen.findByText(/پایان واقعی/)).toHaveTextContent(
      'پایان واقعی: ۱۶ مهر ۱۴۰۵ — پایان برنامه‌ریزی‌شده: ۲۲ مهر ۱۴۰۵',
    );
    expect(screen.getByRole('link', { name: 'تحلیل برنامه' })).toHaveAttribute(
      'href',
      '/plans/5/analysis',
    );
    expect(screen.getByRole('link', { name: 'برنامهٔ قبلی' })).toHaveAttribute('href', '/plans/3');
    expect(screen.queryByRole('button', { name: 'ویرایش تاریخ‌ها' })).not.toBeInTheDocument();
  });

  it('edits the dates of an active plan and shows a 409 reports_outside_range', async () => {
    const { api, user } = setupPlanPage(
      { plan: { status: 'active', tasks: [MATH_TASK] } },
      { 'PATCH /plans/5': apiError(409, 'reports_outside_range') },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش تاریخ‌ها' }));
    const endGroup = screen.getByRole('group', { name: 'تاریخ پایان' });
    await user.click(within(endGroup).getByRole('button', { name: 'تاریخ پایان' }));
    await user.click(screen.getByRole('button', { name: 'دوشنبه ۲۰ مهر ۱۴۰۵' }));
    await user.click(screen.getByRole('button', { name: 'ذخیرهٔ تاریخ‌ها' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'با این تغییر، گزارش‌های ثبت‌شده بیرون از بازهٔ برنامه می‌افتند.',
    );
    expect(writes(api)).toEqual([
      {
        method: 'PATCH',
        path: '/plans/5',
        url: '/api/v1/plans/5',
        body: { start_date: '2026-10-01', end_date: '2026-10-12' },
      },
    ]);
    // The form stays open with the chosen dates.
    expect(within(endGroup).getByRole('button', { name: 'تاریخ پایان' })).toHaveTextContent('۲۰ مهر ۱۴۰۵');
  });

  it('saves new dates and closes the form', async () => {
    const { state, user } = setupPlanPage(
      {},
      {
        'PATCH /plans/5': ({ body }) => {
          state.plan = { ...state.plan, ...(body as object) };
          return { json: state.plan };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش تاریخ‌ها' }));
    const endGroup = screen.getByRole('group', { name: 'تاریخ پایان' });
    await user.click(within(endGroup).getByRole('button', { name: 'تاریخ پایان' }));
    await user.click(screen.getByRole('button', { name: 'دوشنبه ۲۰ مهر ۱۴۰۵' }));
    await user.click(screen.getByRole('button', { name: 'ذخیرهٔ تاریخ‌ها' }));
    expect(await screen.findByRole('button', { name: 'ویرایش تاریخ‌ها' })).toBeInTheDocument();
    expect(screen.getByText('۲۰ مهر ۱۴۰۵')).toBeInTheDocument();
    expect(screen.getByText('۱۲ روز')).toBeInTheDocument();
  });

  it('shows the not-found state when the plan answers 404', async () => {
    mockApi({
      'GET /auth/me': { json: aCounselor() },
      'GET /plans/5': apiError(404, 'not_found'),
    });
    renderApp('/plans/5');
    expect(await screen.findByText(/موردی پیدا نشد/)).toBeInTheDocument();
  });

  it('shows the not-found page for a non-numeric id without asking for a plan', async () => {
    const api = mockApi({ 'GET /auth/me': { json: aCounselor() } });
    renderApp('/plans/x');
    expect(
      await screen.findByRole('heading', { level: 1, name: 'صفحه پیدا نشد' }),
    ).toBeInTheDocument();
    expect(api.calls.map((c) => c.path)).toEqual(['/auth/me']);
  });
});
