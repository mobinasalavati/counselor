import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { vi } from 'vitest';
import { JalaliDateField } from './JalaliDateField';

function Host({
  initial = '',
  onChange,
  ...rest
}: {
  initial?: string;
  onChange: (iso: string) => void;
  optional?: boolean;
  error?: string;
  yearRange?: [number, number];
}) {
  const [value, setValue] = useState(initial);
  return (
    <JalaliDateField
      id="d"
      label="تاریخ شروع"
      value={value}
      onChange={(iso) => {
        setValue(iso);
        onChange(iso);
      }}
      {...rest}
    />
  );
}

describe('JalaliDateField', () => {
  it('shows the parts of the value, each select reachable by its label', () => {
    render(<Host initial="2026-10-08" onChange={() => {}} />);
    expect(screen.getByRole('group', { name: 'تاریخ شروع' })).toBeInTheDocument();
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('۱۶');
    expect(screen.getByLabelText('ماه')).toHaveDisplayValue('مهر');
    expect(screen.getByLabelText('سال')).toHaveDisplayValue('۱۴۰۵');
  });

  it('emits only when all three parts are chosen, and clamps the day on month change', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host onChange={onChange} yearRange={[1400, 1410]} />);
    await user.selectOptions(screen.getByLabelText('سال'), '۱۴۰۵');
    await user.selectOptions(screen.getByLabelText('ماه'), 'فروردین');
    expect(onChange).not.toHaveBeenCalled();
    await user.selectOptions(screen.getByLabelText('روز'), '۳۱');
    expect(onChange).toHaveBeenLastCalledWith('2026-04-20');
    await user.selectOptions(screen.getByLabelText('ماه'), 'مهر');
    expect(onChange).toHaveBeenLastCalledWith('2026-10-22');
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('۳۰');
  });

  it('clamps 30 Esfand 1403 to 29 when the year becomes 1404', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host onChange={onChange} yearRange={[1400, 1410]} />);
    await user.selectOptions(screen.getByLabelText('سال'), '۱۴۰۳');
    await user.selectOptions(screen.getByLabelText('ماه'), 'اسفند');
    await user.selectOptions(screen.getByLabelText('روز'), '۳۰');
    expect(onChange).toHaveBeenLastCalledWith('2025-03-20');
    await user.selectOptions(screen.getByLabelText('سال'), '۱۴۰۴');
    expect(onChange).toHaveBeenLastCalledWith('2026-03-20');
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('۲۹');
  });

  it('widens the year range to include the current value', () => {
    render(<Host initial="2000-01-01" onChange={() => {}} />);
    expect(screen.getByLabelText('سال')).toHaveDisplayValue('۱۳۷۸');
  });

  it('honours an explicit yearRange', () => {
    render(
      <JalaliDateField
        id="d"
        label="تاریخ"
        value=""
        onChange={() => {}}
        yearRange={[1400, 1402]}
      />,
    );
    const years = screen
      .getByLabelText('سال')
      .querySelectorAll('option:not([value=""])');
    expect(Array.from(years, (o) => o.textContent)).toEqual([
      '۱۴۰۰',
      '۱۴۰۱',
      '۱۴۰۲',
    ]);
  });

  it('offers «بدون تاریخ» only when optional and clears to an empty string', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    const { rerender } = render(
      <Host initial="2026-10-08" onChange={onChange} />,
    );
    expect(
      screen.queryByRole('button', { name: 'بدون تاریخ' }),
    ).not.toBeInTheDocument();
    rerender(<Host initial="2026-10-08" onChange={onChange} optional />);
    await user.click(screen.getByRole('button', { name: 'بدون تاریخ' }));
    expect(onChange).toHaveBeenLastCalledWith('');
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('—');
  });

  it('wires the error to the selects', () => {
    render(<Host onChange={() => {}} error="تاریخ نامعتبر است" />);
    const message = screen.getByText('تاریخ نامعتبر است');
    for (const name of ['روز', 'ماه', 'سال']) {
      const select = screen.getByLabelText(name);
      expect(select).toHaveAttribute('aria-invalid', 'true');
      expect(select).toHaveAccessibleDescription('تاریخ نامعتبر است');
    }
    expect(message).toHaveAttribute('id', 'd-error');
  });

  it('emits an empty string when a complete date becomes incomplete, then nothing while it stays incomplete', async () => {
    const user = userEvent.setup();
    const onChange = vi.fn();
    render(<Host initial="2026-10-08" onChange={onChange} />);
    await user.selectOptions(screen.getByLabelText('ماه'), '');
    expect(onChange).toHaveBeenCalledTimes(1);
    expect(onChange).toHaveBeenLastCalledWith('');
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('۱۶');
    expect(screen.getByLabelText('سال')).toHaveDisplayValue('۱۴۰۵');
    await user.selectOptions(screen.getByLabelText('روز'), '');
    expect(onChange).toHaveBeenCalledTimes(1);
    await user.selectOptions(screen.getByLabelText('ماه'), 'آبان');
    expect(onChange).toHaveBeenCalledTimes(1);
  });

  it('follows the value when the parent changes it', () => {
    const { rerender } = render(
      <JalaliDateField id="d" label="t" value="2026-10-08" onChange={() => {}} />,
    );
    rerender(
      <JalaliDateField id="d" label="t" value="2026-03-21" onChange={() => {}} />,
    );
    expect(screen.getByLabelText('روز')).toHaveDisplayValue('۱');
    expect(screen.getByLabelText('ماه')).toHaveDisplayValue('فروردین');
    expect(screen.getByLabelText('سال')).toHaveDisplayValue('۱۴۰۵');
  });
});
