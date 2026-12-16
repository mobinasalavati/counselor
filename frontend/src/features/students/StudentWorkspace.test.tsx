import { screen, within } from '@testing-library/react';
import { expect, it } from 'vitest';
import { aCounselor, aDashboardCard, aStats, aStudentDetail } from '../../test/fixtures';
import { mockApi } from '../../test/mockApi';
import { renderApp } from '../../test/render';

function setup(path = '/students/4') {
  mockApi({
    'GET /auth/me': { json: aCounselor() },
    'GET /students/4': { json: aStudentDetail({ id: 4, name: 'سارا احمدی' }) },
    'GET /students/4/plans': { json: { plans: [] } },
    'GET /students/4/subjects': { json: { subjects: [] } },
    'GET /students/4/stats': ({ url }) => ({ json: aStats({ scale: url.searchParams.get('scale') as 'day' | 'week' | 'month' }) }),
    'GET /dashboard': { json: { today: '2026-10-08', students: [aDashboardCard({ student_id: 4 })] } },
  });
  return renderApp(path);
}

it('opens a compact overview and gives each management area a separate URL', async () => {
  setup();
  await screen.findByRole('heading', { name: 'سارا احمدی', level: 1 });
  const nav = screen.getByRole('navigation', { name: 'پروندهٔ دانش‌آموز' });
  expect(within(nav).getByRole('link', { name: 'نمای کلی' })).toHaveAttribute('aria-current', 'page');
  expect(within(nav).getByRole('link', { name: 'گزارش‌ها' })).toHaveAttribute('href', '/students/4/reports');
  expect(within(nav).getByRole('link', { name: 'دسترسی دانش‌آموز' })).toHaveAttribute('href', '/students/4/access');
  expect(screen.queryByRole('button', { name: 'ساخت لینک جدید' })).not.toBeInTheDocument();
  await screen.findByRole('heading', { name: 'وضعیت امروز' });
});

it('preserves a profile edit while switching sections', async () => {
  const { user } = setup();
  await user.click(await screen.findByRole('button', { name: 'ویرایش' }));
  await user.clear(screen.getByLabelText('نام')); await user.type(screen.getByLabelText('نام'), 'نام در حال ویرایش');
  await user.click(screen.getByRole('link', { name: 'درس‌ها' }));
  await screen.findByRole('heading', { name: 'درس‌ها' });
  await user.click(screen.getByRole('link', { name: 'نمای کلی' }));
  expect(screen.getByRole('textbox', { name: 'نام' })).toHaveValue('نام در حال ویرایش');
});

it('combines complete charts and visible deadline settings within reports', async () => {
  const { user } = setup('/students/4/reports');
  await screen.findByRole('img', { name: /ساعت مطالعهٔ روزانه/ });
  const settings = screen.getByRole('button', { name: 'تنظیم مهلت گزارش' });
  expect(settings).toHaveAttribute('aria-expanded', 'false');
  await user.click(settings);
  expect(await screen.findByLabelText('آخرین ساعت ارسال گزارش')).toHaveValue('23:00');
});
