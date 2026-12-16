import { render, screen } from '@testing-library/react';
import { tehranToday } from '../../lib/dates';
import { toFaDigits } from '../../lib/digits';
import { isoToJalali } from '../../lib/jalali';
import { StudentForm } from './StudentForm';
import userEvent from '@testing-library/user-event';

describe('StudentForm', () => {
  it('offers exam years up to four years ahead, so a 10th grader can enter a far exam date', async () => {
    const user = userEvent.setup();
    render(
      <StudentForm submitLabel="ثبت" onSubmit={() => Promise.resolve()} pending={false} />,
    );
    const thisYear = isoToJalali(tehranToday()).jy;
    await user.click(screen.getByRole('button', { name: 'تاریخ کنکور' }));
    const years = Array.from(
      screen.getByLabelText('سال تقویم').querySelectorAll('option:not([value=""])'),
      (o) => o.textContent,
    );
    expect(years[0]).toBe(toFaDigits(String(thisYear - 1)));
    expect(years).toContain(toFaDigits(String(thisYear + 3)));
    expect(years.at(-1)).toBe(toFaDigits(String(thisYear + 4)));
  });
});
