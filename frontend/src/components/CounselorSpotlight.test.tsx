import { fireEvent, screen, waitFor } from '@testing-library/react';
import { afterEach, expect, it, vi } from 'vitest';
import { useState } from 'react';
import { renderWithProviders } from '../test/render';
import { guideSeen } from '../lib/guideSeen';
import { CounselorSpotlight } from './CounselorSpotlight';

const steps = [{ id: 'one', target: '[data-tour="one"]', title: 'اول', body: 'توضیح اول' }, { id: 'two', target: '[data-tour="two"]', title: 'دوم', body: 'توضیح دوم' }];
afterEach(() => vi.restoreAllMocks());
function renderTour() {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 30, y: 80, left: 30, top: 80, right: 150, bottom: 120, width: 120, height: 40, toJSON() {} });
  const action = vi.fn();
  const view = renderWithProviders(<><button data-tour="one" type="button" onClick={action}>کنترل اول</button><button data-tour="two" type="button">کنترل دوم</button><button type="button">بیرون</button><CounselorSpotlight id="test-tour" title="راهنمای مشاور" steps={steps} autoShow /></>);
  return { ...view, action };
}
it('manual next changes only the explanation and leaves the original target usable', async () => {
  const { user, action } = renderTour();
  expect(await screen.findByText('توضیح اول')).toBeVisible();
  expect(screen.getByRole('dialog')).not.toHaveAttribute('aria-modal', 'true');
  await user.click(screen.getByRole('button', { name: 'بعدی' }));
  expect(screen.getByText('توضیح دوم')).toBeVisible(); expect(action).not.toHaveBeenCalled();
  await user.click(screen.getByRole('button', { name: 'قبلی' }));
  await user.click(screen.getByRole('button', { name: 'کنترل اول' }));
  expect(action).toHaveBeenCalledTimes(1);
  await user.click(screen.getByRole('button', { name: 'رد کردن راهنما' }));
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  // There is no manual replay: the guide is gone for good, now and on the next visit.
  expect(screen.queryByRole('button', { name: /نمایش راهنما/ })).not.toBeInTheDocument();
  expect(guideSeen('test-tour')).toBe(true);
});
it('opens by itself once and never again on a later visit', async () => {
  const first = renderTour();
  expect(await screen.findByText('توضیح اول')).toBeVisible();
  first.unmount();
  renderTour();
  await new Promise(resolve => setTimeout(resolve, 50));
  expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
});
it('yields to real modals and cleans inert/focus restrictions', async () => {
  const { unmount } = renderTour();
  await screen.findByText('توضیح اول');
  const modal = document.createElement('div'); modal.setAttribute('role', 'dialog'); modal.setAttribute('aria-modal', 'true'); document.body.append(modal);
  await waitFor(() => expect(document.querySelector('[data-spotlight-root]')).toBeNull());
  modal.remove(); unmount(); expect(document.querySelector('[inert]')).toBeNull();
});
it('releases the overlay when the active target becomes hidden', async () => {
  renderTour(); await screen.findByText('توضیح اول');
  screen.getByRole('button', { name: 'کنترل اول' }).hidden = true;
  fireEvent(window, new Event('resize'));
  await waitFor(() => expect(document.querySelector('[data-spotlight-root]')).toBeNull());
  expect(Object.keys(localStorage).filter(key => !key.startsWith('guide-seen:'))).toEqual([]); expect(sessionStorage.length).toBe(0);
});
it('waits for the next offscreen target to scroll into view instead of closing', async () => {
  const { user } = renderTour(); await screen.findByText('توضیح اول');
  const target = screen.getByRole('button', { name: 'کنترل دوم', hidden: true });
  let arrived = false;
  vi.spyOn(target, 'getBoundingClientRect').mockImplementation(() => ({ x: 30, y: arrived ? 80 : 1600, left: 30, top: arrived ? 80 : 1600, right: 150, bottom: arrived ? 120 : 1640, width: 120, height: 40, toJSON() {} }));
  const timer = setTimeout(() => { arrived = true; }, 150);
  await user.click(screen.getByRole('button', { name: 'بعدی' }));
  expect(await screen.findByText('توضیح دوم')).toBeVisible(); clearTimeout(timer);
});
function Settings() {
    const [expanded, setExpanded] = useState(false);
    return <><button type="button" data-tour="settings" onClick={() => setExpanded(true)}>تنظیمات</button><CounselorSpotlight id="settings" title="راهنمای تنظیمات" autoShow steps={[{ id: 'settings', target: '[data-tour="settings"]', title: 'مهلت', body: expanded ? 'فرم باز است' : 'فرم را باز کن', yieldOnClick: true }]} /></>;
}
it('hands the page back when the highlighted control is used and never offers the guide again', async () => {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 30, y: 80, left: 30, top: 80, right: 150, bottom: 120, width: 120, height: 40, toJSON() {} });
  const { user } = renderWithProviders(<Settings />);
  await screen.findByText('فرم را باز کن');
  await user.click(screen.getByRole('button', { name: 'تنظیمات' }));
  // Using the highlighted control hands the page back to the user; the guide is not offered again.
  await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  expect(screen.queryByRole('button', { name: /نمایش راهنما/ })).not.toBeInTheDocument();
});
it('marks a step the counselor has already finished and not an unfinished one', async () => {
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({ x: 30, y: 80, left: 30, top: 80, right: 150, bottom: 120, width: 120, height: 40, toJSON() {} });
  const done = [{ ...steps[0]!, done: true }, { ...steps[1]!, done: false }];
  const { user } = renderWithProviders(<><button data-tour="one" type="button">کنترل اول</button><button data-tour="two" type="button">کنترل دوم</button><CounselorSpotlight id="done-tour" title="راهنمای مشاور" steps={done} autoShow /></>);
  expect(await screen.findByText('این مرحله انجام شده است.')).toBeVisible();
  await user.click(screen.getByRole('button', { name: 'بعدی' }));
  expect(await screen.findByText('توضیح دوم')).toBeVisible();
  expect(screen.queryByText('این مرحله انجام شده است.')).not.toBeInTheDocument();
});
