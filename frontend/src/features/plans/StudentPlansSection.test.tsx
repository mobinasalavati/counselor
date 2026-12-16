import { screen, waitFor, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Plan } from '../../api/types';
import { addDays, tehranToday } from '../../lib/dates';
import { aPlan } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderWithProviders } from '../../test/render';
import { StudentPlansSection } from './StudentPlansSection';

const DRAFT = aPlan({
  id: 7,
  student_id: 4,
  status: 'draft',
  start_date: '2026-10-15',
  end_date: '2026-10-28',
});
const CLOSED_EARLY = aPlan({
  id: 5,
  student_id: 4,
  status: 'completed',
  start_date: '2026-10-01',
  end_date: '2026-10-08',
  planned_end_date: '2026-10-14',
});
const CANCELLED = aPlan({
  id: 2,
  student_id: 4,
  status: 'cancelled',
  start_date: '2026-09-10',
  end_date: '2026-09-23',
});

function setup(
  opts: { plans?: Plan[]; archivedStudent?: boolean } = {},
  extra: Parameters<typeof mockApi>[0] = {},
) {
  const api = mockApi({
    'GET /students/4/plans': { json: { plans: opts.plans ?? [CLOSED_EARLY, CANCELLED] } },
    ...extra,
  });
  const view = renderWithProviders(
    <StudentPlansSection studentId={4} archivedStudent={opts.archivedStudent ?? false} />,
    // A catch-all route, so following a plan link (to `/plans/<id>`) matches a route too.
    { path: '/students/4', route: '*' },
  );
  return { api, ...view };
}

function bodyRows(): HTMLElement[] {
  return within(screen.getByRole('table')).getAllByRole('row').slice(1);
}

async function openForm(user: ReturnType<typeof setup>['user']) {
  await user.click(await screen.findByRole('button', { name: 'برنامهٔ جدید' }));
  return screen.getByRole('form', { name: 'برنامهٔ جدید' });
}

describe('StudentPlansSection', () => {
  it('lists the plans in server order with status, Jalali range, length and links', async () => {
    setup({ plans: [DRAFT, CLOSED_EARLY, CANCELLED] });
    await screen.findByRole('table');
    const rows = bodyRows();
    expect(rows).toHaveLength(3);

    expect(within(rows[0] as HTMLElement).getByText('پیش‌نویس')).toBeInTheDocument();
    expect(rows[0]).toHaveTextContent('۲۳ مهر ۱۴۰۵ تا ۶ آبان ۱۴۰۵');
    expect(rows[0]).toHaveTextContent('۱۴ روز');
    expect(within(rows[0] as HTMLElement).getByRole('link')).toHaveAttribute('href', '/plans/7');

    expect(within(rows[1] as HTMLElement).getByText('بسته‌شده')).toBeInTheDocument();
    expect(rows[1]).toHaveTextContent('۹ مهر ۱۴۰۵ تا ۱۶ مهر ۱۴۰۵');
    expect(rows[1]).toHaveTextContent('۸ روز');
    expect(rows[1]).toHaveTextContent('پایان برنامه‌ریزی‌شده: ۲۲ مهر ۱۴۰۵');
    expect(within(rows[1] as HTMLElement).getByRole('link')).toHaveAttribute('href', '/plans/5');

    expect(within(rows[2] as HTMLElement).getByText('لغوشده')).toBeInTheDocument();
    expect(rows[2]).toHaveTextContent('۱۹ شهریور ۱۴۰۵ تا ۱ مهر ۱۴۰۵');
    expect(rows[2]).not.toHaveTextContent('پایان برنامه‌ریزی‌شده');
    expect(within(rows[2] as HTMLElement).getByRole('link')).toHaveAttribute('href', '/plans/2');
  });

  it('replaces «برنامهٔ جدید» with a link to the existing draft', async () => {
    setup({ plans: [DRAFT, CLOSED_EARLY] });
    expect(
      await screen.findByRole('link', { name: 'ادامهٔ ویرایش پیش‌نویس' }),
    ).toHaveAttribute('href', '/plans/7');
    expect(screen.queryByRole('button', { name: 'برنامهٔ جدید' })).not.toBeInTheDocument();
  });

  it('shows the empty state and no «برنامهٔ جدید» for an archived student', async () => {
    setup({ plans: [], archivedStudent: true });
    expect(await screen.findByText('هنوز برنامه‌ای ساخته نشده است')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'برنامهٔ جدید' })).not.toBeInTheDocument();
  });

  it('creates a draft with the default two-week range and opens it', async () => {
    const start = tehranToday();
    const end = addDays(start, 13);
    const { api, user } = setup(
      { plans: [] },
      {
        'POST /students/4/plans': {
          status: 201,
          json: aPlan({ id: 21, student_id: 4, start_date: start, end_date: end }),
        },
      },
    );
    const form = await openForm(user);
    expect(within(form).getByRole('group', { name: 'تاریخ شروع' })).toBeInTheDocument();
    expect(within(form).getByRole('group', { name: 'تاریخ پایان' })).toBeInTheDocument();
    expect(form).toHaveTextContent('۱۴ روز');

    await user.click(within(form).getByRole('button', { name: 'ساخت برنامه' }));

    await waitFor(() => expect(screen.getByTestId('location')).toHaveTextContent('/plans/21'));
    expect(writes(api)).toEqual([
      {
        method: 'POST',
        path: '/students/4/plans',
        url: '/api/v1/students/4/plans',
        body: { start_date: start, end_date: end },
      },
    ]);
  });

  it('updates the computed length when the end date changes', async () => {
    const { user } = setup({ plans: [] });
    const form = await openForm(user);
    const endGroup = within(form).getByRole('group', { name: 'تاریخ پایان' });
    await user.click(within(endGroup).getByRole('button', { name: 'تاریخ پایان' }));
    await user.click(screen.getByRole('button', { name: 'امروز' }));
    expect(form).toHaveTextContent('۱ روز');
  });

  it('shows a 409 draft_plan_exists message', async () => {
    const { user } = setup(
      { plans: [] },
      { 'POST /students/4/plans': apiError(409, 'draft_plan_exists') },
    );
    const form = await openForm(user);
    await user.click(within(form).getByRole('button', { name: 'ساخت برنامه' }));
    expect(await within(form).findByRole('alert')).toHaveTextContent(
      'این دانش‌آموز از قبل یک برنامهٔ پیش‌نویس دارد',
    );
  });

  it('shows a 400 end_date too_long under the end date', async () => {
    const { user } = setup(
      { plans: [] },
      {
        'POST /students/4/plans': apiError(400, 'validation_failed', {
          fields: { end_date: 'too_long' },
        }),
      },
    );
    const form = await openForm(user);
    await user.click(within(form).getByRole('button', { name: 'ساخت برنامه' }));
    const message = await within(form).findByText('طول برنامه حداکثر ۳۶۶ روز است');
    const endGroup = within(form).getByRole('group', { name: 'تاریخ پایان' });
    expect(endGroup).toContainElement(message);
    expect(within(endGroup).getByRole('button', { name: 'تاریخ پایان' })).toHaveAttribute('aria-invalid', 'true');
    const startGroup = within(form).getByRole('group', { name: 'تاریخ شروع' });
    expect(within(startGroup).getByRole('button', { name: 'تاریخ شروع' })).toHaveAttribute('aria-invalid', 'false');
  });

  it('asks for both dates before sending', async () => {
    const { api, user } = setup({ plans: [] });
    const form = await openForm(user);
    const endGroup = within(form).getByRole('group', { name: 'تاریخ پایان' });
    await user.click(within(endGroup).getByRole('button', { name: 'تاریخ پایان' }));
    await user.click(screen.getByRole('button', { name: 'پاک کردن تاریخ' }));
    await user.click(within(form).getByRole('button', { name: 'ساخت برنامه' }));
    expect(within(endGroup).getByText('این فیلد الزامی است')).toBeInTheDocument();
    expect(writes(api)).toHaveLength(0);
  });
});

function writes(api: ReturnType<typeof mockApi>) {
  return api.calls.filter((c) => c.method !== 'GET');
}
