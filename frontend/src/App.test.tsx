import { render, screen } from '@testing-library/react';
import { App } from './App';

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('App health status', () => {
  it('shows the checking state while the request is pending', () => {
    vi.stubGlobal('fetch', vi.fn(() => new Promise(() => {})));
    render(<App />);
    expect(screen.getByText('در حال بررسی…')).toBeInTheDocument();
  });

  it('shows ready when /api/v1/healthz returns 200', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true } as Response);
    vi.stubGlobal('fetch', fetchMock);
    render(<App />);
    expect(await screen.findByText('سرور آماده است')).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/healthz', expect.anything());
  });

  it('shows unavailable when the server answers 503', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false } as Response));
    render(<App />);
    expect(await screen.findByText('سرور در دسترس نیست')).toBeInTheDocument();
  });

  it('shows unavailable on a network error', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('network')));
    render(<App />);
    expect(await screen.findByText('سرور در دسترس نیست')).toBeInTheDocument();
  });
});
