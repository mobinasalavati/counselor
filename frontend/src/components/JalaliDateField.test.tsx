import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { vi } from 'vitest';
import { JalaliDateField } from './JalaliDateField';

function Host({ initial = '', onChange = vi.fn(), optional = false, yearRange }: {
  initial?: string;
  onChange?: (iso: string) => void;
  optional?: boolean;
  yearRange?: [number, number];
}) {
  const [value, setValue] = useState(initial);
  return <JalaliDateField id="d" label="تاریخ شروع" value={value}
    onChange={(iso) => { setValue(iso); onChange(iso); }} optional={optional} yearRange={yearRange} />;
}

describe('JalaliDateField calendar', () => {
  it('shows one date control and opens a Saturday-first monthly calendar with the selected day', async () => {
    const user = userEvent.setup();
    render(<Host initial="2026-10-08" />);
    const trigger = screen.getByRole('button', { name: 'تاریخ شروع' });
    expect(trigger).toHaveTextContent('۱۶ مهر ۱۴۰۵');
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
    await user.click(trigger);
    const calendar = screen.getByRole('dialog', { name: 'تقویم تاریخ شروع' });
    expect(within(calendar).getAllByRole('columnheader').map((th) => th.textContent))
      .toEqual(['ش', 'ی', 'د', 'س', 'چ', 'پ', 'ج']);
    expect(within(calendar).getByRole('button', { name: 'پنجشنبه ۱۶ مهر ۱۴۰۵' }))
      .toHaveAttribute('aria-pressed', 'true');
    const first = within(calendar).getByRole('button', { name: 'چهارشنبه ۱ مهر ۱۴۰۵' });
    expect(first.closest('tr')?.children[4]).toContainElement(first);
  });

  it('chooses a day as ISO and closes the calendar with focus on the trigger', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host initial="2026-10-08" onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    await user.click(screen.getByRole('button', { name: 'دوشنبه ۲۰ مهر ۱۴۰۵' }));
    expect(onChange).toHaveBeenLastCalledWith('2026-10-12');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'تاریخ شروع' })).toHaveFocus();
    expect(screen.getByRole('button', { name: 'تاریخ شروع' })).toHaveTextContent('۲۰ مهر ۱۴۰۵');
  });

  it('navigates across the year boundary without changing the date until a day is chosen', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host initial="2025-03-20" onChange={onChange} yearRange={[1403, 1404]} />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    expect(screen.getByRole('button', { name: 'پنجشنبه ۳۰ اسفند ۱۴۰۳' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'ماه بعد' }));
    expect(onChange).not.toHaveBeenCalled();
    await user.click(screen.getByRole('button', { name: 'جمعه ۱ فروردین ۱۴۰۴' }));
    expect(onChange).toHaveBeenLastCalledWith('2025-03-21');
  });

  it('honours leap years and the allowed year range', async () => {
    const user = userEvent.setup();
    render(<Host initial="2026-03-20" yearRange={[1403, 1404]} />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    expect(screen.queryByRole('button', { name: /۳۰ اسفند/ })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'ماه بعد' })).toBeDisabled();
    expect(screen.getByLabelText('سال تقویم')).toHaveDisplayValue('۱۴۰۴');
    await user.selectOptions(screen.getByLabelText('سال تقویم'), '1403');
    expect(screen.getByRole('button', { name: /۳۰ اسفند ۱۴۰۳/ })).toBeInTheDocument();
  });

  it('supports keyboard day selection and Escape without changing the date', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host initial="2026-10-08" onChange={onChange} />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    expect(screen.getByRole('button', { name: 'پنجشنبه ۱۶ مهر ۱۴۰۵' })).toHaveFocus();
    await user.keyboard('{ArrowLeft}{Enter}');
    expect(onChange).toHaveBeenLastCalledWith('2026-10-09');
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('clears optional dates and follows changes from the parent', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const { rerender } = render(<JalaliDateField id="d" label="تاریخ شروع" value="2000-01-01" onChange={onChange} optional />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    expect(screen.getByLabelText('سال تقویم')).toHaveDisplayValue('۱۳۷۸');
    await user.click(screen.getByRole('button', { name: 'بدون تاریخ' }));
    expect(onChange).toHaveBeenLastCalledWith('');
    rerender(<JalaliDateField id="d" label="تاریخ شروع" value="2026-03-21" onChange={onChange} />);
    expect(screen.getByRole('button', { name: 'تاریخ شروع' })).toHaveTextContent('۱ فروردین ۱۴۰۵');
  });

  it('associates validation errors with the date control', () => {
    render(<JalaliDateField id="d" label="تاریخ شروع" value="" onChange={() => {}} error="تاریخ نامعتبر است" />);
    expect(screen.getByRole('button', { name: 'تاریخ شروع' })).toHaveAttribute('aria-invalid', 'true');
    expect(screen.getByRole('button', { name: 'تاریخ شروع' })).toHaveAccessibleDescription('تاریخ نامعتبر است');
  });

  it('keeps an empty picker inside an explicit historical year range', async () => {
    const user = userEvent.setup();
    render(<Host yearRange={[1400, 1402]} />);
    await user.click(screen.getByRole('button', { name: 'تاریخ شروع' }));
    expect(Array.from(screen.getByLabelText('سال تقویم').querySelectorAll('option'), (o) => o.textContent))
      .toEqual(['۱۴۰۰', '۱۴۰۱', '۱۴۰۲']);
    expect(screen.getByRole('button', { name: 'امروز' })).toBeDisabled();
  });
});
