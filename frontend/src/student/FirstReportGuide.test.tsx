import { screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { renderWithProviders } from '../test/render';
import { FirstReportGuide } from './FirstReportGuide';

it('explains amount, time and final send without hiding the usable report form', async () => {
  const { user } = renderWithProviders(<><FirstReportGuide first /><input aria-label="گزارش من" /></>);
  expect(screen.getByText(/صفر اولیه با نوشتن عددت جایگزین می‌شه/)).toBeVisible();
  await user.type(screen.getByLabelText('گزارش من'), '۱۲');
  expect(screen.getByLabelText('گزارش من')).toHaveValue('۱۲');
  await user.click(screen.getByRole('button', { name: 'بعدی' }));
  expect(screen.getByText(/ساعت و دقیقه/)).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'بعدی' }));
  expect(screen.getByText(/پیش‌نویس به معنی ارسال نیست/)).toBeVisible();
});
