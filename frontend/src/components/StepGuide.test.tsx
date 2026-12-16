import { screen, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import { renderWithProviders } from '../test/render';
import { StepGuide } from './StepGuide';

const steps = [{ id: 'student', title: 'دانش‌آموز', body: 'اول دانش‌آموز را اضافه کن.', to: '/students/new', done: true }, { id: 'subjects', title: 'درس‌ها', body: 'درس‌های برنامه را انتخاب کن.', to: '/students/1/subjects', done: false }];
it('opens at the first unfinished step, allows back/skip/replay and writes no browser storage', async () => {
  const { user, queryClient, unmount } = renderWithProviders(<StepGuide id="test" title="راهنمای شروع" steps={steps} autoShow />);
  const guide = screen.getByRole('region', { name: 'راهنمای شروع' });
  expect(within(guide).getByText('درس‌های برنامه را انتخاب کن.')).toBeVisible();
  expect(within(guide).getByRole('link', { name: 'رفتن به این بخش' })).toHaveAttribute('href', '/students/1/subjects');
  await user.click(within(guide).getByRole('button', { name: 'قبلی' }));
  expect(within(guide).getByText('اول دانش‌آموز را اضافه کن.')).toBeVisible();
  await user.click(within(guide).getByRole('button', { name: 'بعدی' }));
  await user.click(within(guide).getByRole('button', { name: 'فعلاً رد کن' }));
  expect(screen.queryByText('درس‌های برنامه را انتخاب کن.')).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'نمایش راهنمای شروع' }));
  expect(screen.getByText('درس‌های برنامه را انتخاب کن.')).toBeVisible();
  expect(localStorage.length).toBe(0); expect(sessionStorage.length).toBe(0);
  expect(queryClient.getQueryData(['ui-guide', 'test'])).toBe(true);
  unmount(); queryClient.clear();
  expect(queryClient.getQueryData(['ui-guide', 'test'])).toBeUndefined();
});
it('keeps completed setup collapsed and lets the user replay it', async () => {
  const { user } = renderWithProviders(<StepGuide id="done" title="راهنمای شروع" steps={steps.map(step => ({ ...step, done: true }))} autoShow={false} />);
  expect(screen.queryByText('اول دانش‌آموز را اضافه کن.')).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'نمایش راهنمای شروع' }));
  expect(screen.getByText('اول دانش‌آموز را اضافه کن.')).toBeVisible();
});
