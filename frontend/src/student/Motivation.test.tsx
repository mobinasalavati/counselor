import { act, screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import { aReport, aStudentPlanTask } from '../test/fixtures';
import { mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import { ReportSummary } from './ReportSummary';
import { MotivationPanel } from './MotivationPanel';
import { CounselorReportReview } from '../features/review/CounselorReportReview';
import { PlanExplanationEditor } from '../features/plans/PlanExplanationEditor';
import { FeedbackReceipt } from '../components/ReportFeedback';
import { StudentPlanExplanation } from '../components/PlanExplanation';
import { apiError } from '../test/mockApi';

const week = { start: '2026-10-03', end: '2026-10-09', closed: false, eligible: 5, progress: 3, due: 3, on_time: 2, requested_target: 4, target: 4, target_adjusted: false, corrections: 0 };
const status = { server_time: '2026-10-08T12:00:00+03:30', today: '2026-10-08', enrolled_at: '2026-10-01T00:00:00+03:30', current: week, previous: { ...week, start: '2026-09-26', end: '2026-10-02', closed: true, progress: 2, on_time: 2, due: 5 }, goal_week: { ...week, start: '2026-10-10', end: '2026-10-16' }, goal_editable: true, points: 8, streak: 2, best_streak: 5, badges: [{ code: 'first_report', earned_at: '2026-10-01T20:00:00+03:30' }] };

it('keeps records collapsed and resets goal selection when the server week changes', async () => {
  mockApi({ 'GET /s/me/motivation': { json: status } });
  const { user, queryClient } = renderWithProviders(<MotivationPanel />);
  const records = await screen.findByText('بهترین رکوردت');
  expect(records.closest('details')).not.toBeNull();
  expect(records.closest('details')).not.toHaveAttribute('open');
  await user.click(screen.getByText('بیشتر ببین'));
  await user.selectOptions(screen.getByLabelText('هدف هفتهٔ بعدت'), '3');
  act(() => queryClient.setQueryData(['student', 'motivation'], { ...status, current: { ...week, start: '2026-10-10', end: '2026-10-16' }, goal_week: { ...status.goal_week, target: 2 } }));
  await waitFor(() => expect(screen.getByLabelText('هدف این هفته‌ات')).toHaveValue('2'));
});

it('refreshes the goal period before saving and never writes an old selection into a new period', async () => {
  let rolled = false;
  const api = mockApi({ 'GET /s/me/motivation': () => ({ json: rolled ? { ...status, current: { ...week, start: '2026-10-10', end: '2026-10-16' }, goal_week: { ...status.goal_week, target: 2 } } : status }), 'PUT /s/me/motivation/goal': { json: status } });
  const { user } = renderWithProviders(<MotivationPanel />);
  await screen.findByText('۳ از ۴ گزارش به‌موقع این هفته');
  await user.click(screen.getByText('بیشتر ببین'));
  await user.selectOptions(screen.getByLabelText('هدف هفتهٔ بعدت'), '3');
  rolled = true;
  await user.click(screen.getByRole('button', { name: 'ذخیره هدف' }));
  expect(await screen.findByText(/زمان یا تعداد روزهای هدفت تغییر کرده/)).toBeVisible();
  expect(api.calls.filter(call => call.method === 'PUT')).toHaveLength(0);
});

it('summarizes the accepted receipt without calling missing historical minutes zero', () => {
  renderWithProviders(<ReportSummary report={aReport({ entries: [{ task_id: 100, amount: 2, correct: null, wrong: null, blank: null, minutes: null }] })} tasks={[aStudentPlanTask()]} />);
  expect(screen.getByText(/زمان مطالعه نامشخص است/)).toBeInTheDocument();
  expect(screen.queryByText(/۰ دقیقه/)).not.toBeInTheDocument();
});
it('gives an honest no-study report its own receipt', () => {
  renderWithProviders(<ReportSummary report={aReport({ activity_kind: 'no_study', entries: [] })} tasks={[]} />);
  expect(screen.getByText(/گزارش صادقانهٔ این روز ثبت شده/)).toBeInTheDocument();
});
it('shows immediate goal progress separately from due-only adherence and keeps earlier success', async () => {
  mockApi({ 'GET /s/me/motivation': { json: status }, 'PUT /s/me/motivation/goal': ({ body }) => { expect(body).toEqual({ target: 3 }); return { json: { ...status, goal_week: { ...status.goal_week, target: 3, requested_target: 3 } } }; } });
  const { user } = renderWithProviders(<MotivationPanel />);
  expect(await screen.findByText('۳ از ۴ گزارش به‌موقع این هفته')).toBeInTheDocument();
  await user.click(screen.getByText('بیشتر ببین'));
  expect(screen.getByText(/از ۳ روزی که تا حالا مهلت گزارشش تموم شده، ۲ روز/)).toBeInTheDocument();
  expect(screen.getByText('بهترین رکوردت').closest('dl')).toHaveTextContent('۵ روز');
  expect(screen.getByText('امتیازهای تو').closest('dl')).toHaveTextContent('۸');
  await user.selectOptions(screen.getByLabelText('هدف هفتهٔ بعدت'), '3');
  await user.click(screen.getByRole('button', { name: 'ذخیره هدف' }));
  expect(await screen.findByText(/هدفت برای هفتهٔ/)).toBeInTheDocument();
});
it('records counselor feedback only on the actual explicit action and sends the viewed revision', async () => {
  const api = mockApi({ 'GET /plans/5/reports/2026-10-07/review': { json: { review: null, current: false, report_revision: 1 } }, 'PUT /plans/5/reports/2026-10-07/review': ({ body }) => { expect(body).toMatchObject({ report_revision: 1, reaction: 'encourage' }); return { json: { current: true, report_revision: 1, review: { report_revision: 1, reaction: 'encourage', message: '', counselor_name: 'مشاور', reviewed_at: status.server_time, updated_at: status.server_time } } }; } });
  const { user } = renderWithProviders(<CounselorReportReview report={aReport({ revision: 1 })} />);
  const button = await screen.findByRole('button', { name: 'ادامه بده' });
  await waitFor(() => expect(button).toBeEnabled());
  expect(api.calls.filter(c => c.method === 'PUT')).toHaveLength(0);
  await user.click(button);
  await waitFor(() => expect(api.calls.filter(c => c.method === 'PUT')).toHaveLength(1));
  expect(await screen.findByText(/بازخورد ثبت شد/)).toBeInTheDocument();
});
it('saves a program explanation against the plan version shown to the counselor', async () => {
  mockApi({ 'GET /plans/5/explanation': { json: { explanation: null, current: false, content_hash: 'a'.repeat(32) } }, 'PUT /plans/5/explanation': ({ body }) => { expect(body).toEqual({ content_hash: 'a'.repeat(32), message: 'حجم ریاضی تنظیم شد' }); return { json: { current: true, content_hash: 'a'.repeat(32), explanation: { message: 'حجم ریاضی تنظیم شد', counselor_name: 'مشاور', updated_at: status.server_time } } }; } });
  const { user } = renderWithProviders(<PlanExplanationEditor planId={5} editable />);
  const input = await screen.findByRole('textbox', { name: 'توضیح مشاور دربارهٔ برنامه' });
  await waitFor(() => expect(input).toBeEnabled());
  await user.type(input, 'حجم ریاضی تنظیم شد');
  await user.click(screen.getByRole('button', { name: 'ذخیره توضیح برنامه' }));
  expect(await screen.findByText('توضیح برنامه ذخیره شد.')).toBeInTheDocument();
});
it('labels a review for an older report version and disables stale counselor reactions', async () => {
  mockApi({ 'GET /plans/5/reports/2026-10-07/review': { json: { current: false, report_revision: 2, review: { report_revision: 1, reaction: 'seen', message: 'خوب بود', counselor_name: 'مشاور', reviewed_at: status.server_time, updated_at: status.server_time } } } });
  renderWithProviders(<FeedbackReceipt value={{ current: false, report_revision: 2, review: { report_revision: 1, reaction: 'seen', message: 'خوب بود', counselor_name: 'مشاور', reviewed_at: status.server_time, updated_at: status.server_time } }} />);
  expect(screen.getByText(/این بازخورد برای نسخهٔ قبلی گزارش است/)).toBeInTheDocument();
  renderWithProviders(<CounselorReportReview report={aReport({ revision: 1 })} />);
  expect(await screen.findByRole('button', { name: 'دریافت نسخهٔ تازهٔ گزارش' })).toBeInTheDocument();
  expect(screen.getByRole('button', { name: 'گزارشت را دیدم' })).toBeDisabled();
});
it('shows the counselor explanation to the student and flags outdated program content', async () => {
  mockApi({ 'GET /s/me/plans/5/explanation': { json: { current: false, content_hash: 'b'.repeat(32), explanation: { message: 'تست ریاضی بیشتر شد', counselor_name: 'مشاور', updated_at: status.server_time } } } });
  renderWithProviders(<StudentPlanExplanation planId={5} />);
  expect(await screen.findByText('تست ریاضی بیشتر شد')).toBeInTheDocument();
  expect(screen.getByText(/مربوط به نسخهٔ قبلی برنامه/)).toBeInTheDocument();
});
it('handles adjusted target, late-waiver note, zero eligible days and unavailable motivation state', async () => {
  mockApi({ 'GET /s/me/motivation': { json: { ...status, current: { ...week, requested_target: 5, target: 3, target_adjusted: true }, previous: { ...week, start: '2026-09-26', end: '2026-10-02', closed: true, on_time: 4, due: 5, corrections: 1 } } } });
  renderWithProviders(<MotivationPanel />);
  expect(await screen.findByText(/هدفت از ۵ به ۳ گزارش رسیده/)).toBeInTheDocument();
  expect(screen.getByText(/بعد از پایان هفته، برای ۱ روز معافیت ثبت شد/)).toBeInTheDocument();

  mockApi({ 'GET /s/me/motivation': { json: { ...status, current: { ...week, eligible: 0, target: 0, requested_target: 0 }, previous: null, goal_editable: false } } });
  renderWithProviders(<MotivationPanel />);
  expect(await screen.findByText(/فعلاً برای این هفته هدف گزارش‌دادن نداری/)).toBeInTheDocument();

  mockApi({ 'GET /s/me/motivation': apiError(503, 'backend_unavailable') });
  renderWithProviders(<MotivationPanel />);
  expect(await screen.findByText(/فعلاً نتونستیم خلاصهٔ گزارش‌هات رو بگیریم/)).toBeInTheDocument();
});
