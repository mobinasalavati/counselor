import { useState } from 'react';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it } from 'vitest';
import { aStudentPlanTask } from '../test/fixtures';
import { ReportTaskFields } from './ReportTaskFields';
import { type FieldValues, initialValues } from './reportForm';

function Form({ existing = false }: { existing?: boolean }) {
  const study = aStudentPlanTask();
  const test = aStudentPlanTask({ id: 101, task_type: 'test', unit: 'question' });
  const [values, setValues] = useState<FieldValues>(() => ({ ...initialValues([study, test], undefined), ...(existing ? { '100.amount': '12.5', '100.minutes': '' } : {}) }));
  return <>{[study, test].map(task => <ReportTaskFields key={task.id} task={task} values={values} errors={{}} readOnly={false} onChange={(key, value) => setValues(old => ({ ...old, [key]: value }))} />)}</>;
}

it('lets a student type directly over the initial zero with pointer or keyboard', async () => {
  const user = userEvent.setup();
  render(<Form />);
  const amount = screen.getByLabelText('مقدار این روز (صفحه)');
  await user.type(amount, '12.5');
  expect(amount).toHaveValue('12.5');
  await user.tab();
  await user.keyboard('۱');
  expect(screen.getAllByLabelText('ساعت')[0]).toHaveValue('۱');
  await user.tab();
  await user.keyboard('۳۰');
  expect(screen.getAllByLabelText('دقیقه')[0]).toHaveValue('۳۰');
  for (const label of ['درست', 'غلط', 'نزده']) {
    const input = screen.getByLabelText(label);
    await user.type(input, '15');
    expect(input).toHaveValue('15');
  }
});

it('preserves existing nonzero values and leaves unknown historical time empty on focus', async () => {
  const user = userEvent.setup();
  render(<Form existing />);
  const amount = screen.getByLabelText('مقدار این روز (صفحه)');
  await user.click(amount);
  expect(amount).toHaveValue('12.5');
  expect((amount as HTMLInputElement).selectionStart).toBe((amount as HTMLInputElement).selectionEnd);
  await user.click(screen.getAllByLabelText('دقیقه')[0]!);
  expect(screen.getAllByLabelText('دقیقه')[0]).toHaveValue('');
});
