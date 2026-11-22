import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import type { Subject } from '../../api/types';
import { aSubject } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderWithProviders } from '../../test/render';
import { SubjectsSection } from './SubjectsSection';

function setup(
  opts: {
    active?: Subject[];
    archived?: Subject[];
    archivedStudent?: boolean;
  } = {},
  extra: Parameters<typeof mockApi>[0] = {},
) {
  const state = {
    active: opts.active ?? [aSubject({ id: 9, student_id: 4, name: 'ریاضی' })],
    archived: opts.archived ?? [],
  };
  const api = mockApi({
    'GET /students/4/subjects': ({ url }) => ({
      json: {
        subjects:
          url.searchParams.get('archived') === 'true' ? state.archived : state.active,
      },
    }),
    ...extra,
  });
  const view = renderWithProviders(
    <SubjectsSection studentId={4} archivedStudent={opts.archivedStudent ?? false} />,
    { path: '/students/4', route: '/students/:studentId' },
  );
  return { api, state, ...view };
}

/** The i-th row (fieldset) of the add form. */
function rowGroup(i: number): HTMLElement {
  const group = screen.getAllByRole('group')[i];
  if (group === undefined) throw new Error(`no add-form row ${i}`);
  return group;
}

function removeButton(i: number): HTMLElement {
  const button = screen.getAllByRole('button', { name: /^حذف ردیف/ })[i];
  if (button === undefined) throw new Error(`no remove button ${i}`);
  return button;
}

/** The table row whose inline editor is open. */
function editRow(): HTMLElement {
  return screen.getByRole('button', { name: 'ذخیره ریاضی' }).closest('tr') as HTMLElement;
}

function writes(api: ReturnType<typeof mockApi>) {
  return api.calls.filter((c) => c.method !== 'GET');
}

describe('SubjectsSection', () => {
  it('lists the active subjects with the baseline label, resource, note and a history link', async () => {
    setup({
      active: [
        aSubject({
          id: 9,
          student_id: 4,
          name: 'فیزیک',
          baseline_level: 'weak',
          resource: 'کتاب سبز',
          note: 'تمرین بیشتر',
        }),
      ],
    });
    const row = (await screen.findByRole('rowheader', { name: 'فیزیک' })).closest(
      'tr',
    ) as HTMLElement;
    expect(within(row).getByText('ضعیف')).toBeInTheDocument();
    expect(within(row).getByText('کتاب سبز')).toBeInTheDocument();
    expect(within(row).getByText('تمرین بیشتر')).toBeInTheDocument();
    expect(within(row).getByRole('link', { name: 'روند فیزیک' })).toHaveAttribute(
      'href',
      '/students/4/subjects/9/history',
    );
    expect(within(row).getByRole('button', { name: 'ویرایش فیزیک' })).toBeInTheDocument();
    expect(within(row).getByRole('button', { name: 'بایگانی فیزیک' })).toBeInTheDocument();
  });

  it('gives every row action an accessible name with its subject, distinct across rows', async () => {
    setup({
      active: [
        aSubject({ id: 9, student_id: 4, name: 'فیزیک' }),
        aSubject({ id: 10, student_id: 4, name: 'شیمی' }),
      ],
    });
    const physics = await screen.findByRole('button', { name: 'ویرایش فیزیک' });
    const chemistry = screen.getByRole('button', { name: 'ویرایش شیمی' });
    expect(physics).not.toBe(chemistry);
    expect(screen.getByRole('link', { name: 'روند فیزیک' })).not.toBe(
      screen.getByRole('link', { name: 'روند شیمی' }),
    );
    expect(screen.getByRole('button', { name: 'بایگانی شیمی' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /^ویرایش$/ })).not.toBeInTheDocument();
  });

  it('numbers the remove button of each add-form row for assistive technology', async () => {
    const { user } = setup({ active: [] });
    await screen.findByText('هنوز درسی تعریف نشده است');
    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    expect(screen.getByRole('button', { name: 'حذف ردیف ۱' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'حذف ردیف ۲' })).toBeInTheDocument();
  });

  it('shows the empty state and still offers the add form', async () => {
    setup({ active: [] });
    expect(await screen.findByText('هنوز درسی تعریف نشده است')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'افزودن ردیف' })).toBeInTheDocument();
  });

  it('shows a load error with a retry', async () => {
    mockApi({ 'GET /students/4/subjects': apiError(500, 'internal_error') });
    renderWithProviders(<SubjectsSection studentId={4} archivedStudent={false} />, {
      path: '/students/4',
      route: '/students/:studentId',
    });
    expect(await screen.findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
    expect(screen.getByRole('button', { name: 'تلاش دوباره' })).toBeInTheDocument();
  });

  it('sends two rows as one POST array with blank resource and note as null, then refetches', async () => {
    const { api, user } = setup(
      { active: [] },
      { 'POST /students/4/subjects': { status: 201, json: { subjects: [] } } },
    );
    await screen.findByText('هنوز درسی تعریف نشده است');
    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    expect(screen.getAllByRole('group')).toHaveLength(2);

    await user.type(within(rowGroup(0)).getByLabelText('نام درس'), ' فیزیک ');
    await user.selectOptions(within(rowGroup(0)).getByLabelText('سطح اولیه'), 'ضعیف');
    await user.type(within(rowGroup(0)).getByLabelText('منبع'), 'کتاب سبز');
    await user.type(within(rowGroup(1)).getByLabelText('نام درس'), 'شیمی');
    await user.type(within(rowGroup(1)).getByLabelText('توضیح'), '   ');

    api.calls.length = 0;
    await user.click(screen.getByRole('button', { name: 'افزودن درس‌ها' }));

    await screen.findByText('هنوز درسی تعریف نشده است');
    expect(writes(api)).toEqual([
      {
        method: 'POST',
        path: '/students/4/subjects',
        url: '/api/v1/students/4/subjects',
        body: [
          { name: 'فیزیک', baseline_level: 'weak', resource: 'کتاب سبز', note: null },
          { name: 'شیمی', baseline_level: 'medium', resource: null, note: null },
        ],
      },
    ]);
    expect(
      api.calls.filter((c) => c.method === 'GET' && c.path.endsWith('archived=false')),
    ).toHaveLength(1);
    // The form is reset to a single empty row.
    expect(screen.getAllByRole('group')).toHaveLength(1);
    expect(screen.getByLabelText('نام درس')).toHaveValue('');
  });

  it('removes a row but never the last one', async () => {
    const { user } = setup({ active: [] });
    await screen.findByText('هنوز درسی تعریف نشده است');
    expect(screen.getByRole('button', { name: 'حذف ردیف ۱' })).toBeDisabled();
    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    expect(removeButton(0)).toBeEnabled();
    await user.click(removeButton(0));
    expect(screen.getAllByRole('group')).toHaveLength(1);
  });

  it('marks only the failing row of a 400 batch', async () => {
    const { user } = setup(
      { active: [] },
      {
        'POST /students/4/subjects': apiError(400, 'validation_failed', {
          fields: { 'subjects[1].name': 'duplicate' },
        }),
      },
    );
    await screen.findByText('هنوز درسی تعریف نشده است');
    await user.click(screen.getByRole('button', { name: 'افزودن ردیف' }));
    await user.type(within(rowGroup(0)).getByLabelText('نام درس'), 'فیزیک');
    await user.type(within(rowGroup(1)).getByLabelText('نام درس'), 'فیزیک');
    await user.click(screen.getByRole('button', { name: 'افزودن درس‌ها' }));

    const message = await screen.findByText('تکراری است');
    const second = rowGroup(1);
    expect(second).toContainElement(message);
    const input = within(second).getByLabelText('نام درس');
    expect(input).toHaveAttribute('aria-invalid', 'true');
    expect(input).toHaveAttribute('aria-describedby', message.id);
    expect(within(rowGroup(0)).getByLabelText('نام درس')).toHaveAttribute(
      'aria-invalid',
      'false',
    );
    expect(screen.getAllByText('تکراری است')).toHaveLength(1);
    // The typed rows are kept.
    expect(input).toHaveValue('فیزیک');
  });

  it('shows the taken-name message with the archived-names hint on a 409', async () => {
    const { user } = setup(
      { active: [] },
      { 'POST /students/4/subjects': apiError(409, 'subject_name_taken') },
    );
    await screen.findByText('هنوز درسی تعریف نشده است');
    await user.type(screen.getByLabelText('نام درس'), 'ریاضی');
    await user.click(screen.getByRole('button', { name: 'افزودن درس‌ها' }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('درسی با این نام برای این دانش‌آموز وجود دارد');
    expect(alert).toHaveTextContent('نام درس‌های بایگانی‌شده هم رزرو است');
  });

  it('shows the too-many message of a body-level 400', async () => {
    const { user } = setup(
      { active: [] },
      {
        'POST /students/4/subjects': apiError(400, 'validation_failed', {
          fields: { body: 'too_many' },
        }),
      },
    );
    await screen.findByText('هنوز درسی تعریف نشده است');
    await user.type(screen.getByLabelText('نام درس'), 'ریاضی');
    await user.click(screen.getByRole('button', { name: 'افزودن درس‌ها' }));
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'تعداد موارد بیش از حد مجاز است',
    );
  });

  it('edits inline and sends only the changed fields, clearing the note as null', async () => {
    const subject = aSubject({
      id: 9,
      student_id: 4,
      name: 'ریاضی',
      resource: 'کتاب',
      note: 'یادداشت',
    });
    const { api, user } = setup(
      { active: [subject] },
      { 'PATCH /subjects/9': { json: subject } },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش ریاضی' }));
    const row = screen.getByDisplayValue('ریاضی').closest('tr') as HTMLElement;
    const name = within(row).getByLabelText('نام درس');
    await user.clear(name);
    await user.type(name, ' ریاضی ۲ ');
    await user.clear(within(row).getByLabelText('توضیح'));

    api.calls.length = 0;
    await user.click(within(row).getByRole('button', { name: 'ذخیره ریاضی' }));

    await screen.findByRole('button', { name: 'ویرایش ریاضی' });
    expect(writes(api)).toEqual([
      { method: 'PATCH', path: '/subjects/9', url: '/api/v1/subjects/9', body: { name: 'ریاضی ۲', note: null } },
    ]);
  });

  it('closes the editor without a request when nothing changed, and on cancel', async () => {
    const { api, user } = setup();
    await user.click(await screen.findByRole('button', { name: 'ویرایش ریاضی' }));
    await user.click(screen.getByRole('button', { name: 'ذخیره ریاضی' }));
    expect(screen.queryByRole('button', { name: 'ذخیره ریاضی' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'ویرایش ریاضی' }));
    await user.type(within(editRow()).getByLabelText('نام درس'), 'x');
    await user.click(screen.getByRole('button', { name: 'انصراف ریاضی' }));
    expect(screen.getByRole('rowheader', { name: 'ریاضی' })).toBeInTheDocument();
    expect(writes(api)).toHaveLength(0);
  });

  it('shows a server field error of the inline edit under its field', async () => {
    const { user } = setup(
      {},
      {
        'PATCH /subjects/9': apiError(400, 'validation_failed', {
          fields: { name: 'too_long' },
        }),
      },
    );
    await user.click(await screen.findByRole('button', { name: 'ویرایش ریاضی' }));
    await user.type(within(editRow()).getByLabelText('نام درس'), 'x');
    await user.click(screen.getByRole('button', { name: 'ذخیره ریاضی' }));
    expect(await screen.findByText('طولانی‌تر از حد مجاز است')).toBeInTheDocument();
    expect(within(editRow()).getByLabelText('نام درس')).toHaveAttribute('aria-invalid', 'true');
  });

  it('shows a taken name of the inline edit as an alert', async () => {
    const { user } = setup({}, { 'PATCH /subjects/9': apiError(409, 'subject_name_taken') });
    await user.click(await screen.findByRole('button', { name: 'ویرایش ریاضی' }));
    await user.type(within(editRow()).getByLabelText('نام درس'), 'x');
    await user.click(screen.getByRole('button', { name: 'ذخیره ریاضی' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('درسی با این نام');
  });

  it('archives after a confirmation and moves the subject to the archived list', async () => {
    const subject = aSubject({ id: 9, student_id: 4, name: 'ریاضی' });
    const { api, state, user } = setup(
      { active: [subject] },
      {
        'POST /subjects/9/archive': () => {
          state.active = [];
          state.archived = [{ ...subject, is_archived: true }];
          return { json: { ...subject, is_archived: true } };
        },
      },
    );
    await user.click(await screen.findByRole('button', { name: 'بایگانی ریاضی' }));
    const dialog = await screen.findByRole('dialog');
    expect(dialog).toHaveTextContent('نام آن برای این دانش‌آموز رزرو می‌ماند');
    expect(dialog).toHaveTextContent('سابقهٔ آن حفظ می‌شود');
    expect(writes(api)).toHaveLength(0);

    await user.click(within(dialog).getByRole('button', { name: 'تأیید بایگانی' }));
    expect(await screen.findByText('هنوز درسی تعریف نشده است')).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(writes(api)).toEqual([
      { method: 'POST', path: '/subjects/9/archive', url: '/api/v1/subjects/9/archive', body: undefined },
    ]);

    await user.click(screen.getByRole('checkbox', { name: 'نمایش درس‌های بایگانی‌شده' }));
    const row = (await screen.findByRole('rowheader', { name: 'ریاضی' })).closest(
      'tr',
    ) as HTMLElement;
    expect(within(row).getByRole('link', { name: 'روند ریاضی' })).toHaveAttribute(
      'href',
      '/students/4/subjects/9/history',
    );
    expect(within(row).queryByRole('button')).not.toBeInTheDocument();
  });

  it('shows a failed archive inside its dialog and keeps the subject', async () => {
    const { user } = setup({}, { 'POST /subjects/9/archive': apiError(500, 'internal_error') });
    await user.click(await screen.findByRole('button', { name: 'بایگانی ریاضی' }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: 'تأیید بایگانی' }));
    expect(await within(dialog).findByRole('alert')).toHaveTextContent('خطای داخلی سرور');
    await user.click(within(dialog).getByRole('button', { name: 'انصراف' }));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getByRole('rowheader', { name: 'ریاضی' })).toBeInTheDocument();
  });

  it('lists archived subjects read-only, with their own empty state', async () => {
    const { user } = setup({ archived: [] });
    await screen.findByRole('rowheader', { name: 'ریاضی' });
    await user.click(screen.getByRole('checkbox', { name: 'نمایش درس‌های بایگانی‌شده' }));
    expect(await screen.findByText('درس بایگانی‌شده‌ای وجود ندارد')).toBeInTheDocument();
    await user.click(screen.getByRole('checkbox', { name: 'نمایش درس‌های بایگانی‌شده' }));
    expect(screen.queryByText('درس بایگانی‌شده‌ای وجود ندارد')).not.toBeInTheDocument();
  });

  it('has no add form, edit or archive for an archived student, but keeps the history link', async () => {
    setup({ archivedStudent: true });
    const row = (await screen.findByRole('rowheader', { name: 'ریاضی' })).closest(
      'tr',
    ) as HTMLElement;
    expect(within(row).getByRole('link', { name: 'روند ریاضی' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'ویرایش ریاضی' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'بایگانی ریاضی' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'افزودن ردیف' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'افزودن درس‌ها' })).not.toBeInTheDocument();
    expect(screen.queryByLabelText('نام درس')).not.toBeInTheDocument();
  });

  it('shows the empty text, not an add form, for an archived student without subjects', async () => {
    setup({ active: [], archivedStudent: true });
    expect(await screen.findByText('هنوز درسی تعریف نشده است')).toBeInTheDocument();
    expect(screen.queryByLabelText('نام درس')).not.toBeInTheDocument();
  });
});
