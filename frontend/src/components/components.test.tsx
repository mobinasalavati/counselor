import { type UseQueryResult, useQuery } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { MemoryRouter, useLocation, useNavigate } from 'react-router';
import { vi } from 'vitest';
import { ApiError } from '../api/client';
import { renderWithProviders } from '../test/render';
import { ConfirmDialog } from './ConfirmDialog';
import { CopyButton } from './CopyButton';
import { FieldMessage, fieldProps } from './FieldMessage';
import { JalaliDate } from './JalaliDate';
import { Count, Pct, Score } from './Num';
import { OneTimeSecretDialog } from './OneTimeSecretDialog';
import { QueryState } from './QueryState';
import { RouteNotice } from './RouteNotice';
import { StatusChip } from './StatusChip';

describe('StatusChip', () => {
  it('shows the label for a color and exposes it for styling', () => {
    render(<StatusChip color="red" />);
    const chip = screen.getByText('نیاز به توجه');
    expect(chip).toHaveAttribute('data-color', 'red');
  });

  it('shows «شروع نشده» for null and honours notStartedText', () => {
    const { rerender } = render(<StatusChip color={null} />);
    expect(screen.getByText('شروع نشده')).toBeInTheDocument();
    rerender(<StatusChip color={null} notStartedText="بدون برنامه" />);
    expect(screen.getByText('بدون برنامه')).toBeInTheDocument();
  });
});

describe('numbers', () => {
  it('Score null is a dash with an accessible name', () => {
    render(<Score value={null} />);
    expect(screen.getByText('—')).toBeInTheDocument();
    expect(screen.getByLabelText('تستی زده نشده')).toBeInTheDocument();
  });

  it('Score 0 is a real zero, not the dash', () => {
    render(<Score value={0} />);
    const el = screen.getByText('۰٪');
    expect(el).not.toHaveClass('num-negative');
    expect(screen.queryByText('—')).not.toBeInTheDocument();
  });

  it('Score negative gets num-negative', () => {
    render(<Score value={-33.33} />);
    expect(screen.getByText('−۳۳٫۳۳٪')).toHaveClass('num-negative');
  });

  it('Score decides num-negative from the rounded value so class and text agree', () => {
    const { rerender } = render(<Score value={-0.004} />);
    expect(screen.getByText('۰٪')).not.toHaveClass('num-negative');
    rerender(<Score value={-0.005} />);
    expect(screen.getByText('−۰٫۰۱٪')).toHaveClass('num-negative');
  });

  it('Pct and Count use Persian digits', () => {
    render(
      <>
        <Pct value={86.67} />
        <Count value={12345} />
      </>,
    );
    expect(screen.getByText('۸۶٫۶۷٪')).toBeInTheDocument();
    expect(screen.getByText('۱۲٬۳۴۵')).toBeInTheDocument();
  });
});

describe('JalaliDate', () => {
  it('renders a <time> with the ISO date and the Jalali text', () => {
    render(<JalaliDate iso="2026-10-08" />);
    const time = screen.getByText('۱۶ مهر ۱۴۰۵');
    expect(time.tagName).toBe('TIME');
    expect(time).toHaveAttribute('datetime', '2026-10-08');
  });

  it('adds the weekday on request', () => {
    render(<JalaliDate iso="2026-10-08" weekday />);
    expect(screen.getByText('پنجشنبه ۱۶ مهر ۱۴۰۵')).toBeInTheDocument();
  });
});

describe('FieldMessage', () => {
  it('renders nothing without a message', () => {
    const { container } = render(<FieldMessage id="x" />);
    expect(container).toBeEmptyDOMElement();
  });

  it('renders the message under id-error and fieldProps points at it', () => {
    render(<FieldMessage id="x" message="الزامی است" />);
    expect(screen.getByText('الزامی است')).toHaveAttribute('id', 'x-error');
    expect(fieldProps('x', 'الزامی است')).toEqual({
      id: 'x',
      'aria-invalid': true,
      'aria-describedby': 'x-error',
    });
    expect(fieldProps('x')).toEqual({
      id: 'x',
      'aria-invalid': false,
      'aria-describedby': undefined,
    });
  });
});

function Probe({
  fn,
  empty,
  emptyText,
  home,
  errorText,
}: {
  fn: () => Promise<string[]>;
  empty?: boolean;
  emptyText?: string;
  home?: { to: string; label: string };
  errorText?: (e: unknown) => string;
}) {
  const query: UseQueryResult<string[]> = useQuery({
    queryKey: ['probe'],
    queryFn: fn,
  });
  return (
    <QueryState
      query={query}
      isEmpty={empty ? (d) => d.length === 0 : undefined}
      emptyText={emptyText}
      home={home}
      errorText={errorText}
    >
      {(data) => <p>{data.join('،')}</p>}
    </QueryState>
  );
}

function StatefulPage({ fn }: { fn: () => Promise<string[]> }) {
  const query = useQuery({ queryKey: ['stateful'], queryFn: fn });
  return <QueryState query={query}>{() => <input aria-label="یادداشت" />}</QueryState>;
}

describe('QueryState', () => {
  it('shows a status while pending', async () => {
    renderWithProviders(<Probe fn={() => new Promise(() => {})} />);
    expect(await screen.findByRole('status')).toHaveTextContent(
      'در حال بارگذاری…',
    );
  });

  it('shows the not-found notice and a dashboard link on 404', async () => {
    renderWithProviders(
      <Probe
        fn={() => Promise.reject(new ApiError(404, 'not_found', 'not_found'))}
      />,
    );
    expect(
      await screen.findByText(
        'موردی پیدا نشد؛ ممکن است حذف شده باشد یا به شما تعلق نداشته باشد.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'بازگشت به داشبورد' })).toHaveAttribute(
      'href',
      '/',
    );
  });

  it('links the 404 notice to a custom home', async () => {
    renderWithProviders(
      <Probe
        fn={() => Promise.reject(new ApiError(404, 'not_found', 'not_found'))}
        home={{ to: '/me', label: 'بازگشت به برنامه' }}
      />,
    );
    expect(await screen.findByRole('link', { name: 'بازگشت به برنامه' })).toHaveAttribute(
      'href',
      '/me',
    );
    expect(screen.queryByRole('link', { name: 'بازگشت به داشبورد' })).not.toBeInTheDocument();
  });

  it('shows an alert on another error and retries', async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockRejectedValueOnce(new ApiError(500, 'internal_error', 'x'))
      .mockResolvedValueOnce(['الف']);
    const { user } = renderWithProviders(<Probe fn={fn} />);
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.');
    await user.click(screen.getByRole('button', { name: 'تلاش دوباره' }));
    expect(await screen.findByText('الف')).toBeInTheDocument();
    expect(fn).toHaveBeenCalledTimes(2);
  });

  it('keeps the data and shows a retryable alert when a refetch fails', async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockResolvedValueOnce(['الف'])
      .mockRejectedValueOnce(new ApiError(500, 'internal_error', 'x'))
      .mockResolvedValueOnce(['ب']);
    const { user, queryClient } = renderWithProviders(<Probe fn={fn} />);
    expect(await screen.findByText('الف')).toBeInTheDocument();

    await queryClient.invalidateQueries({ queryKey: ['probe'] });
    expect(await screen.findByRole('alert')).toHaveTextContent(
      'خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.',
    );
    expect(screen.getByText('الف')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'تلاش دوباره' }));
    expect(await screen.findByText('ب')).toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('words both error branches with errorText when given', async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockRejectedValueOnce(new ApiError(500, 'internal_error', 'x'))
      .mockResolvedValueOnce(['الف'])
      .mockRejectedValueOnce(new ApiError(500, 'internal_error', 'x'));
    const { user, queryClient } = renderWithProviders(
      <Probe fn={fn} errorText={() => 'متن سفارشی'} />,
    );
    // No data: the error replaces the page.
    expect(await screen.findByRole('alert')).toHaveTextContent('متن سفارشی');
    await user.click(screen.getByRole('button', { name: 'تلاش دوباره' }));
    expect(await screen.findByText('الف')).toBeInTheDocument();

    // Data and a failed refetch: the banner.
    await queryClient.invalidateQueries({ queryKey: ['probe'] });
    expect(await screen.findByRole('alert')).toHaveTextContent('متن سفارشی');
    expect(screen.getByText('الف')).toBeInTheDocument();
    expect(screen.queryByText('خطای داخلی سرور؛ کمی بعد دوباره تلاش کنید.')).not.toBeInTheDocument();
  });

  it('does not remount the children when a refetch fails (their local state survives)', async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockResolvedValueOnce(['الف'])
      .mockRejectedValueOnce(new ApiError(500, 'internal_error', 'x'));
    const { user, queryClient } = renderWithProviders(<StatefulPage fn={fn} />);
    const input = await screen.findByLabelText('یادداشت');
    await user.type(input, 'متن');
    await queryClient.invalidateQueries({ queryKey: ['stateful'] });
    await screen.findByRole('alert');
    expect(screen.getByLabelText('یادداشت')).toBe(input);
    expect(input).toHaveValue('متن');
  });

  it('keeps the data when a refetch answers 404', async () => {
    const fn = vi
      .fn<() => Promise<string[]>>()
      .mockResolvedValueOnce(['الف'])
      .mockRejectedValueOnce(new ApiError(404, 'not_found', 'x'));
    const { queryClient } = renderWithProviders(<Probe fn={fn} />);
    expect(await screen.findByText('الف')).toBeInTheDocument();
    await queryClient.invalidateQueries({ queryKey: ['probe'] });
    expect(await screen.findByRole('alert')).toHaveTextContent('موردی پیدا نشد');
    expect(screen.getByText('الف')).toBeInTheDocument();
  });

  it('shows the empty text when empty', async () => {
    renderWithProviders(
      <Probe fn={async () => []} empty emptyText="چیزی نیست" />,
    );
    expect(await screen.findByText('چیزی نیست')).toBeInTheDocument();
  });

  it('renders the data otherwise', async () => {
    renderWithProviders(<Probe fn={async () => ['الف', 'ب']} empty />);
    expect(await screen.findByText('الف،ب')).toBeInTheDocument();
  });
});

function DialogHost({
  onCancel = () => {},
  onConfirm = () => {},
  busy = false,
  error,
}: {
  onCancel?: () => void;
  onConfirm?: () => void;
  busy?: boolean;
  error?: string;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" onClick={() => setOpen(true)}>
        باز کن
      </button>
      <ConfirmDialog
        open={open}
        title="حذف؟"
        confirmLabel="حذف"
        tone="danger"
        busy={busy}
        error={error}
        onConfirm={onConfirm}
        onCancel={() => {
          onCancel();
          setOpen(false);
        }}
      >
        <p>این کار برگشت‌پذیر نیست.</p>
      </ConfirmDialog>
    </>
  );
}

describe('ConfirmDialog', () => {
  it('is a labelled modal dialog with focus on cancel', async () => {
    const user = userEvent.setup();
    render(<DialogHost />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'باز کن' }));
    const dialog = screen.getByRole('dialog', { name: 'حذف؟' });
    expect(dialog).toHaveAttribute('aria-modal', 'true');
    expect(screen.getByRole('button', { name: 'انصراف' })).toHaveFocus();
  });

  it('closes on Escape and returns focus to the opener', async () => {
    const user = userEvent.setup();
    const onCancel = vi.fn();
    render(<DialogHost onCancel={onCancel} />);
    const opener = screen.getByRole('button', { name: 'باز کن' });
    await user.click(opener);
    await user.keyboard('{Escape}');
    expect(onCancel).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(opener).toHaveFocus();
  });

  it('cancel button cancels, confirm confirms', async () => {
    const user = userEvent.setup();
    const onConfirm = vi.fn();
    const onCancel = vi.fn();
    render(<DialogHost onConfirm={onConfirm} onCancel={onCancel} />);
    await user.click(screen.getByRole('button', { name: 'باز کن' }));
    await user.click(screen.getByRole('button', { name: 'حذف' }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole('button', { name: 'انصراف' }));
    expect(onCancel).toHaveBeenCalledTimes(1);
  });

  it('disables confirm while busy and shows the error in an alert', async () => {
    const user = userEvent.setup();
    render(<DialogHost busy error="شکست خورد" />);
    await user.click(screen.getByRole('button', { name: 'باز کن' }));
    expect(screen.getByRole('button', { name: 'حذف' })).toBeDisabled();
    expect(screen.getByRole('alert')).toHaveTextContent('شکست خورد');
  });

  it('keeps Tab focus inside the dialog', async () => {
    const user = userEvent.setup();
    render(<DialogHost />);
    await user.click(screen.getByRole('button', { name: 'باز کن' }));
    await user.tab();
    expect(screen.getByRole('button', { name: 'حذف' })).toHaveFocus();
    await user.tab();
    expect(screen.getByRole('button', { name: 'انصراف' })).toHaveFocus();
  });
});

describe('CopyButton', () => {
  it('copies the text and announces success', async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });
    render(<CopyButton text="abc" label="کپی لینک" />);
    await user.click(screen.getByRole('button', { name: 'کپی لینک' }));
    expect(writeText).toHaveBeenCalledWith('abc');
    expect(await screen.findByRole('status')).toHaveTextContent('کپی شد');
  });

  it('falls back to a selected textarea over plain http, where navigator.clipboard is missing', async () => {
    const user = userEvent.setup();
    Object.defineProperty(navigator, 'clipboard', { value: undefined, configurable: true });
    let copied = '';
    const exec = vi.fn(() => {
      copied = (document.activeElement as HTMLTextAreaElement).value;
      return true;
    });
    Object.defineProperty(document, 'execCommand', { value: exec, configurable: true });
    render(<CopyButton text="https://x.test/s/token" label="کپی پیوند" />);
    await user.click(screen.getByRole('button', { name: 'کپی پیوند' }));
    expect(exec).toHaveBeenCalledWith('copy');
    expect(copied).toBe('https://x.test/s/token');
    expect(await screen.findByRole('status')).toHaveTextContent('کپی شد');
    expect(document.querySelector('textarea')).toBeNull();
    Reflect.deleteProperty(document, 'execCommand');
  });

  it('shows a manual-copy hint on failure', async () => {
    const user = userEvent.setup();
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: vi.fn().mockRejectedValue(new Error('denied')) },
      configurable: true,
    });
    render(<CopyButton text="abc" label="کپی لینک" />);
    await user.click(screen.getByRole('button', { name: 'کپی لینک' }));
    expect(
      await screen.findByText('کپی نشد؛ متن را دستی انتخاب کنید'),
    ).toBeInTheDocument();
    expect(screen.getByRole('status')).not.toHaveTextContent('کپی شد');
  });
});

describe('OneTimeSecretDialog', () => {
  it('shows the PIN left-to-right with the warning and closes', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(
      <OneTimeSecretDialog
        open
        title="دانش‌آموز ساخته شد"
        secretLabel="PIN"
        secret="4821"
        link="https://x.test/s/tok"
        onClose={onClose}
      />,
    );
    const dialog = screen.getByRole('dialog', { name: 'دانش‌آموز ساخته شد' });
    const pin = screen.getByText('4821');
    expect(pin.tagName).toBe('BDI');
    expect(pin).toHaveAttribute('dir', 'ltr');
    expect(
      screen.getByText(
        'این PIN فقط همین یک بار نمایش داده می‌شود؛ آن را همین حالا به دانش‌آموز بدهید.',
      ),
    ).toBeInTheDocument();
    expect(screen.getByText('https://x.test/s/tok')).toBeInTheDocument();
    expect(dialog).toContainElement(pin);
    await user.click(screen.getByRole('button', { name: 'بستن' }));
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it('renders nothing when closed and keeps nothing in web storage', () => {
    render(
      <OneTimeSecretDialog
        open={false}
        title="t"
        secretLabel="PIN"
        secret="4821"
        onClose={() => {}}
      />,
    );
    expect(screen.queryByText('4821')).not.toBeInTheDocument();
    expect(JSON.stringify({ ...localStorage, ...sessionStorage })).not.toContain(
      '4821',
    );
  });
});

function StateProbe() {
  const { pathname, state } = useLocation();
  return <div data-testid="loc">{`${pathname}|${JSON.stringify(state)}`}</div>;
}

describe('RouteNotice', () => {
  it('shows the notice once and clears the router state', async () => {
    const { unmount } = render(
      <MemoryRouter
        initialEntries={[{ pathname: '/students/3', state: { notice: 'ذخیره شد' } }]}
      >
        <RouteNotice />
        <StateProbe />
      </MemoryRouter>,
    );
    expect(await screen.findByRole('status')).toHaveTextContent('ذخیره شد');
    await waitFor(() =>
      expect(screen.getByTestId('loc')).toHaveTextContent('/students/3|null'),
    );
    expect(screen.getByRole('status')).toHaveTextContent('ذخیره شد');
    unmount();

    render(
      <MemoryRouter initialEntries={['/students/3']}>
        <RouteNotice />
      </MemoryRouter>,
    );
    expect(screen.queryByText('ذخیره شد')).not.toBeInTheDocument();
  });

  it('disappears on a later navigation without a notice while staying mounted', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter
        initialEntries={[{ pathname: '/a', state: { notice: 'ذخیره شد' } }]}
      >
        <RouteNotice />
        <StateProbe />
        <GoTo to="/b" label="برو" />
      </MemoryRouter>,
    );
    expect(await screen.findByText('ذخیره شد')).toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId('loc')).toHaveTextContent('/a|null'));
    await user.click(screen.getByRole('button', { name: 'برو' }));
    expect(screen.getByTestId('loc')).toHaveTextContent('/b|null');
    expect(screen.queryByText('ذخیره شد')).not.toBeInTheDocument();
  });

  it('replaces the notice when a navigation carries a new one', async () => {
    const user = userEvent.setup();
    render(
      <MemoryRouter initialEntries={[{ pathname: '/a', state: { notice: 'اول' } }]}>
        <RouteNotice />
        <StateProbe />
        <GoTo to="/b" state={{ notice: 'دوم' }} label="برو" />
      </MemoryRouter>,
    );
    expect(await screen.findByText('اول')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'برو' }));
    expect(await screen.findByText('دوم')).toBeInTheDocument();
    expect(screen.queryByText('اول')).not.toBeInTheDocument();
    await waitFor(() => expect(screen.getByTestId('loc')).toHaveTextContent('/b|null'));
    expect(screen.getByText('دوم')).toBeInTheDocument();
  });
});

function GoTo({
  to,
  state,
  label,
}: {
  to: string;
  state?: unknown;
  label: string;
}) {
  const navigate = useNavigate();
  return (
    <button type="button" onClick={() => navigate(to, { state })}>
      {label}
    </button>
  );
}
