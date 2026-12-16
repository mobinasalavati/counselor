import { screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { aCounselor, aStats, aStudentDetail } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';
import { setupPlanPage } from '../plans/planTestSetup';

it('opens the personal deadline control directly with a clear student heading', async () => {
  mockApi({ 'GET /auth/me': { json: aCounselor() }, 'GET /students/4': { json: aStudentDetail({ id: 4 }) }, 'GET /students/4/plans': { json: { plans: [] } }, 'GET /students/4/stats': { json: aStats() } });
  renderApp('/students/4/reporting');
  expect(await screen.findByRole('heading', { level: 1, name: 'سارا احمدی' })).toBeInTheDocument();
  expect(await screen.findByLabelText('آخرین ساعت ارسال گزارش')).toHaveValue('23:00');
  expect(screen.getByRole('link', { name: 'گزارش‌ها' })).toHaveAttribute('aria-current', 'page');
});

it('puts charts and deadline access above plan details with a named plan heading', async () => {
  setupPlanPage();
  expect(await screen.findByRole('heading', { level: 1, name: 'برنامهٔ سارا احمدی' })).toBeInTheDocument();
  expect(screen.getByRole('link', { name: 'تنظیم مهلت گزارش' })).toHaveAttribute('href', '/students/4/reports?settings=1');
  expect(screen.getByRole('link', { name: 'گزارش‌ها و نمودارها' })).toHaveAttribute('href', '/students/4/reports');
});
