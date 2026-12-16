import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import { useState } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { apiError, mockApi } from '../test/mockApi';
import { renderWithProviders } from '../test/render';
import type { ReportDraft } from './ReportDrafts';
import { usePersistentReportDraft } from './usePersistentReportDraft';
import { DraftStatus } from './DraftStatus';

afterEach(() => { vi.useRealTimers(); vi.restoreAllMocks(); vi.unstubAllGlobals(); });
const serverDraft = (note: string, revision: number) => ({ editable: true, expires_at: null, report_revision: 0, draft: { plan_id: 5, date: '2026-10-08', revision, base_report_revision: 0, task_revision: 'tasks', data: { values: { note }, reportRevision: 0, taskRevision: 'tasks' }, updated_at: '2026-10-08T12:00:00+03:30' } });
function Editor() {
  const [draft, setDraft] = useState<ReportDraft>({ values: { note: '' }, reportRevision: 0, taskRevision: 'tasks' });
  const persistence = usePersistentReportDraft({ planId: 5, date: '2026-10-08', draft, onRestore: setDraft, active: true, hasLocalDraft: false });
  return <><input aria-label="یادداشت آزمایشی" value={draft.values.note ?? ''} onChange={e => setDraft({ ...draft, values: { note: e.target.value } })} onBlur={() => void persistence.save()} /><DraftStatus persistence={persistence} draft={draft} /></>;
}
it('restores a server draft and autosaves new edits only after acknowledgement', async () => {
  const api = mockApi({ 'GET /s/me/report-drafts/5/2026-10-08': { json: serverDraft('ذخیره قبلی', 1) }, 'PUT /s/me/report-drafts/5/2026-10-08': ({ body }) => { expect(body).toMatchObject({ revision: 1, base_report_revision: 0, data: { values: { note: 'ویرایش تازه' } } }); return { json: serverDraft('ویرایش تازه', 2) }; } });
  renderWithProviders(<Editor />);
  await waitFor(() => expect(screen.getByLabelText('یادداشت آزمایشی')).toHaveValue('ذخیره قبلی'));
  vi.useFakeTimers(); fireEvent.change(screen.getByLabelText('یادداشت آزمایشی'), { target: { value: 'ویرایش تازه' } });
  await act(async () => { await vi.advanceTimersByTimeAsync(3100); }); vi.useRealTimers();
  expect(await screen.findByText('پیش‌نویس روی سرور ذخیره شد.')).toBeInTheDocument();
  expect(api.calls.filter(c => c.method === 'PUT')).toHaveLength(1);
});
it('preserves local and other-device versions until the student chooses explicitly', async () => {
  let changed = false;
  mockApi({ 'GET /s/me/report-drafts/5/2026-10-08': () => ({ json: serverDraft(changed ? 'نسخه دستگاه دیگر' : 'نسخه اول', changed ? 2 : 1) }), 'PUT /s/me/report-drafts/5/2026-10-08': ({ body }) => { const input = body as { revision: number }; if (input.revision === 1) { changed = true; return apiError(409, 'draft_changed'); } expect(input.revision).toBe(2); return { json: serverDraft('متن خودم', 3) }; } });
  const { user } = renderWithProviders(<Editor />);
  await waitFor(() => expect(screen.getByLabelText('یادداشت آزمایشی')).toHaveValue('نسخه اول'));
  fireEvent.change(screen.getByLabelText('یادداشت آزمایشی'), { target: { value: 'متن خودم' } }); fireEvent.blur(screen.getByLabelText('یادداشت آزمایشی'));
  await screen.findByRole('button', { name: 'نگه‌داشتن نسخهٔ من' });
  expect(screen.getByLabelText('یادداشت آزمایشی')).toHaveValue('متن خودم');
  expect(screen.getByText('نسخه دستگاه دیگر')).toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'نگه‌داشتن نسخهٔ من' }));
  expect(await screen.findByText('پیش‌نویس روی سرور ذخیره شد.')).toBeInTheDocument();
});
it('shows failed autosave without losing local edits and retries cleanly', async () => {
  let fail = true;
  mockApi({ 'GET /s/me/report-drafts/5/2026-10-08': { json: { editable: true, expires_at: null, report_revision: 0, draft: null } }, 'PUT /s/me/report-drafts/5/2026-10-08': () => fail ? apiError(503, 'backend_unavailable') : { json: serverDraft('متن محفوظ', 1) } });
  const { user } = renderWithProviders(<Editor />);
  const input = await screen.findByLabelText('یادداشت آزمایشی');
  await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('پیش‌نویس با گزارش نهایی تفاوت دارد'));
  await user.type(input, 'متن محفوظ');
  fireEvent.blur(input);
  expect(await screen.findByText('ذخیرهٔ پیش‌نویس تأیید نشد؛ ورودی‌های این تب حفظ شده‌اند.')).toBeInTheDocument();
  expect(input).toHaveValue('متن محفوظ');
  fail = false;
  await user.click(screen.getByRole('button', { name: 'تلاش دوبارهٔ پیش‌نویس' }));
  expect(await screen.findByText('پیش‌نویس روی سرور ذخیره شد.')).toBeInTheDocument();
});
it('keeps newer local edits pending when an older save response returns late', async () => {
  let resolvePut!: (res: Response) => void;
  mockApi({ 'GET /s/me/report-drafts/5/2026-10-08': { json: { editable: true, expires_at: null, report_revision: 0, draft: null } } });
  const real = globalThis.fetch;
  vi.stubGlobal('fetch', vi.fn((input: RequestInfo | URL, init?: RequestInit) => (init?.method ?? 'GET') === 'PUT' ? new Promise<Response>(r => { resolvePut = r; }) : real(input, init)));
  renderWithProviders(<Editor />);
  const input = await screen.findByLabelText('یادداشت آزمایشی');
  await waitFor(() => expect(screen.getByRole('status')).toHaveTextContent('پیش‌نویس با گزارش نهایی تفاوت دارد'));
  fireEvent.change(input, { target: { value: 'نسخه اول' } });
  fireEvent.blur(input);
  await screen.findByText('در حال ذخیرهٔ پیش‌نویس…');
  fireEvent.change(input, { target: { value: 'نسخه دوم جدیدتر' } });
  await act(async () => { resolvePut(new Response(JSON.stringify(serverDraft('نسخه اول', 1)), { status: 200, headers: { 'Content-Type': 'application/json' } })); });
  expect(input).toHaveValue('نسخه دوم جدیدتر');
  expect(screen.getByRole('status')).toHaveTextContent('تغییرات در انتظار ذخیرهٔ پیش‌نویس است.');
});
it('loads the other-device version when chosen in a conflict', async () => {
  let changed = false;
  mockApi({ 'GET /s/me/report-drafts/5/2026-10-08': () => ({ json: serverDraft(changed ? 'نسخه سرور' : 'نسخه پایه', changed ? 2 : 1) }), 'PUT /s/me/report-drafts/5/2026-10-08': () => { changed = true; return apiError(409, 'draft_changed'); } });
  const { user } = renderWithProviders(<Editor />);
  const input = await screen.findByLabelText('یادداشت آزمایشی');
  await waitFor(() => expect(input).toHaveValue('نسخه پایه'));
  fireEvent.change(input, { target: { value: 'تغییر این تب' } });
  fireEvent.blur(input);
  await user.click(await screen.findByRole('button', { name: 'استفاده از نسخهٔ ذخیره‌شده' }));
  expect(input).toHaveValue('نسخه سرور');
  expect(screen.getByText('پیش‌نویس روی سرور ذخیره شد.')).toBeInTheDocument();
});
