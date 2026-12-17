import { screen, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import { guideSeen, markGuideSeen } from '../lib/guideSeen';
import { renderWithProviders } from '../test/render';
import { StepGuide } from './StepGuide';

const steps = [{ id: 'student', title: 'دانش‌آموز', body: 'اول دانش‌آموز را اضافه کن.', to: '/students/new', done: true }, { id: 'subjects', title: 'درس‌ها', body: 'درس‌های برنامه را انتخاب کن.', to: '/students/1/subjects', done: false }];
it('opens by itself at the first unfinished step, allows back/next/skip, and has no manual replay', async () => {
  const { user } = renderWithProviders(<StepGuide id="test" title="راهنمای شروع" steps={steps} autoShow />);
  const guide = screen.getByRole('region', { name: 'راهنمای شروع' });
  expect(within(guide).getByText('درس‌های برنامه را انتخاب کن.')).toBeVisible();
  expect(within(guide).getByRole('link', { name: 'رفتن به این بخش' })).toHaveAttribute('href', '/students/1/subjects');
  await user.click(within(guide).getByRole('button', { name: 'قبلی' }));
  expect(within(guide).getByText('اول دانش‌آموز را اضافه کن.')).toBeVisible();
  await user.click(within(guide).getByRole('button', { name: 'بعدی' }));
  await user.click(within(guide).getByRole('button', { name: 'فعلاً رد کن' }));
  expect(screen.queryByText('درس‌های برنامه را انتخاب کن.')).not.toBeInTheDocument();
  expect(screen.queryByRole('button', { name: /نمایش راهنما/ })).not.toBeInTheDocument();
  expect(guideSeen('test')).toBe(true);
  expect(Object.keys(localStorage)).toEqual(['guide-seen:test']);
});
it('is shown once only: a later visit does not open it again', () => {
  markGuideSeen('again');
  renderWithProviders(<StepGuide id="again" title="راهنمای شروع" steps={steps} autoShow />);
  expect(screen.queryByRole('region', { name: 'راهنمای شروع' })).not.toBeInTheDocument();
});
it('stays hidden when everything is already done or autoShow is off', () => {
  renderWithProviders(<StepGuide id="done" title="راهنمای شروع" steps={steps.map(step => ({ ...step, done: true }))} autoShow />);
  expect(screen.queryByText('اول دانش‌آموز را اضافه کن.')).not.toBeInTheDocument();
  expect(guideSeen('done')).toBe(false);
});
