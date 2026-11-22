import { screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aCopyMessage } from '../../test/fixtures';
import { apiError, mockApi } from '../../test/mockApi';
import { renderWithProviders } from '../../test/render';
import { CopyMessagePanel } from './CopyMessagePanel';
import { holdRequests } from './planTestSetup';

const BUILD = 'ساخت پیام برای دانش‌آموز';
const ROUTE = 'GET /plans/7/copy-message';
const MESSAGE = 'سلام سارا جان\nکارهای این هفته:\n- ریاضی: ۳۰ صفحه';
const TEMPLATE_NOTE = 'سرویس هوش مصنوعی در دسترس نبود؛ پیام با قالب ساده ساخته شد.';
const COPY_FAILED = 'کپی خودکار ممکن نشد؛ متن را انتخاب و کپی کنید.';

function setup(routes: Parameters<typeof mockApi>[0] = {}) {
  const api = mockApi({ [ROUTE]: { json: aCopyMessage({ plan_id: 7, message: MESSAGE }) }, ...routes });
  return { api, ...renderWithProviders(<CopyMessagePanel planId={7} />) };
}

function stubClipboard(writeText: () => Promise<void>) {
  const spy = vi.fn(writeText);
  Object.defineProperty(navigator, 'clipboard', { value: { writeText: spy }, configurable: true });
  return spy;
}

afterEach(() => {
  vi.restoreAllMocks();
});

describe('CopyMessagePanel', () => {
  it('sends no request on mount, only a button', () => {
    const { api } = setup();
    expect(screen.getByRole('button', { name: BUILD })).toBeEnabled();
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(api.calls).toEqual([]);
  });

  it('asks once on click, shows a status while pending, then the message in a read-only textarea', async () => {
    const { api, user } = setup();
    const gate = holdRequests(ROUTE);
    await user.click(screen.getByRole('button', { name: BUILD }));
    expect(await screen.findByRole('status')).toHaveTextContent('در حال ساخت پیام… (تا ۹۰ ثانیه)');
    expect(screen.getByRole('button', { name: BUILD })).toBeDisabled();

    gate.release();
    const box = await screen.findByLabelText('پیام آماده');
    expect(box.tagName).toBe('TEXTAREA');
    expect(box).toHaveAttribute('readonly');
    expect(box).toHaveValue(MESSAGE);
    expect(screen.queryByText(TEMPLATE_NOTE)).not.toBeInTheDocument();
    expect(screen.queryByText('در حال ساخت پیام… (تا ۹۰ ثانیه)')).not.toBeInTheDocument();
    expect(api.calls.map((c) => `${c.method} ${c.path}`)).toEqual([ROUTE]);
  });

  it('sends a single request on a double click', async () => {
    const { api, user } = setup();
    const gate = holdRequests(ROUTE);
    await user.dblClick(screen.getByRole('button', { name: BUILD }));
    gate.release();
    await screen.findByLabelText('پیام آماده');
    expect(gate.held()).toBe(1);
    expect(api.calls).toHaveLength(1);
  });

  it('notes that a template message was used when the AI was unavailable', async () => {
    const { user } = setup({
      [ROUTE]: { json: aCopyMessage({ plan_id: 7, message: MESSAGE, source: 'template' }) },
    });
    await user.click(screen.getByRole('button', { name: BUILD }));
    expect(await screen.findByText(TEMPLATE_NOTE)).toBeInTheDocument();
    expect(screen.getByLabelText('پیام آماده')).toHaveValue(MESSAGE);
  });

  it('copies the exact message with the clipboard and confirms it', async () => {
    const { user } = setup();
    const writeText = stubClipboard(() => Promise.resolve());
    await user.click(screen.getByRole('button', { name: BUILD }));
    await screen.findByLabelText('پیام آماده');
    await user.click(screen.getByRole('button', { name: 'کپی پیام' }));
    expect(writeText).toHaveBeenCalledTimes(1);
    expect(writeText).toHaveBeenCalledWith(MESSAGE);
    expect(await screen.findByText('پیام کپی شد')).toBeInTheDocument();
    expect(screen.queryByText(COPY_FAILED)).not.toBeInTheDocument();
  });

  it('selects the text and tells the counselor to copy by hand when the clipboard rejects', async () => {
    const { user } = setup();
    stubClipboard(() => Promise.reject(new Error('denied')));
    await user.click(screen.getByRole('button', { name: BUILD }));
    const box = (await screen.findByLabelText('پیام آماده')) as HTMLTextAreaElement;
    await user.click(screen.getByRole('button', { name: 'کپی پیام' }));
    expect(await screen.findByText(COPY_FAILED)).toBeInTheDocument();
    expect(screen.queryByText('پیام کپی شد')).not.toBeInTheDocument();
    expect(box).toHaveFocus();
    expect(box.selectionStart).toBe(0);
    expect(box.selectionEnd).toBe(MESSAGE.length);
  });

  it('words a 409 plan_not_active for the message, not for closing a plan, and lets the counselor retry', async () => {
    const { user } = setup({ [ROUTE]: apiError(409, 'plan_not_active', { status: 'completed' }) });
    await user.click(screen.getByRole('button', { name: BUILD }));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('پیام فقط برای برنامهٔ فعال ساخته می‌شود.');
    expect(alert).not.toHaveTextContent('می‌توان بست');
    expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: BUILD })).toBeEnabled();
  });

  it('writes nothing to localStorage or sessionStorage', async () => {
    const local = vi.spyOn(Storage.prototype, 'setItem');
    const { user } = setup();
    stubClipboard(() => Promise.resolve());
    await user.click(screen.getByRole('button', { name: BUILD }));
    await screen.findByLabelText('پیام آماده');
    await user.click(screen.getByRole('button', { name: 'کپی پیام' }));
    await screen.findByText('پیام کپی شد');
    expect(local).not.toHaveBeenCalled();
    expect(localStorage).toHaveLength(0);
    expect(sessionStorage).toHaveLength(0);
  });
});
